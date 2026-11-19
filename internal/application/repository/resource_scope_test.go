package repository

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestResourceKnowledgeBaseImageRequiresExactLiveScope(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	checkKnowledgeBaseImageScope(t, db)
}

func checkKnowledgeBaseImageScope(t *testing.T, db *gorm.DB) {
	t.Helper()
	require.NoError(t, db.Exec("CREATE TABLE knowledges (id TEXT, tenant_id INTEGER, knowledge_base_id TEXT, deleted_at TIMESTAMP)").Error)
	require.NoError(t, db.Exec("CREATE TABLE chunks (tenant_id INTEGER, knowledge_base_id TEXT, knowledge_id TEXT, image_info TEXT, deleted_at TIMESTAMP)").Error)
	require.NoError(t, db.Exec("INSERT INTO knowledges (id, tenant_id, knowledge_base_id) VALUES (?, ?, ?)", "doc", 7, "kb").Error)
	const ref = "local://7/exports/older_image%.png"
	require.NoError(t, db.Exec("INSERT INTO chunks (tenant_id, knowledge_base_id, knowledge_id, image_info) VALUES (?, ?, ?, ?)",
		7, "kb", "doc", "[{\"url\":\""+ref+"\"},{\"url\":\"resource://AbCdEfGhIjKlMnOpQrStUv\"}]").Error)
	repo := NewResourceRepository(db)
	ctx := context.Background()
	for _, tc := range []struct {
		tenant  uint64
		kb, ref string
		want    bool
	}{
		{7, "kb", ref, true},
		{7, "kb", "resource://AbCdEfGhIjKlMnOpQrStUv", true},
		{7, "other", ref, false},
		{8, "kb", ref, false},
		{7, "kb", "local://7/exports/older_image", false},
		{7, "kb", "local://7/exports/older-image%.png", false},
	} {
		got, err := repo.HasKnowledgeBaseImage(ctx, tc.tenant, tc.kb, tc.ref)
		require.NoError(t, err)
		require.Equal(t, tc.want, got)
	}
	require.NoError(t, db.Exec("UPDATE knowledges SET deleted_at = CURRENT_TIMESTAMP WHERE id = ?", "doc").Error)
	got, err := repo.HasKnowledgeBaseImage(ctx, 7, "kb", ref)
	require.NoError(t, err)
	require.False(t, got)
}

func TestResourceMessageFileRequiresExactLiveOwner(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	checkMessageFileScope(t, db)
}

func checkMessageFileScope(t *testing.T, db *gorm.DB) {
	t.Helper()
	require.NoError(t, db.Exec("CREATE TABLE sessions (id TEXT, tenant_id INTEGER, user_id TEXT, deleted_at TIMESTAMP)").Error)
	jsonType := "TEXT"
	if db.Dialector.Name() == "postgres" {
		jsonType = "JSONB"
	}
	require.NoError(t, db.Exec("CREATE TABLE messages (session_id TEXT, images "+jsonType+", artifacts "+jsonType+", knowledge_references "+jsonType+", deleted_at TIMESTAMP)").Error)
	require.NoError(t, db.Exec("INSERT INTO sessions (id, tenant_id, user_id) VALUES (?, ?, ?)", "chat", 7, "alice").Error)
	const ref = "local://7/exports/owner_100%.png"
	require.NoError(t, db.Exec("INSERT INTO messages (session_id, artifacts) VALUES (?, ?)",
		"chat", `[{"url":"`+ref+`"}]`).Error)
	repo := NewResourceRepository(db)
	ctx := context.Background()
	for _, tc := range []struct {
		tenant     uint64
		owner, ref string
		want       bool
	}{
		{7, "alice", ref, true},
		{7, "bob", ref, false},
		{8, "alice", ref, false},
		{7, "alice", "local://7/exports/owner_100", false},
	} {
		got, err := repo.HasOwnedMessageFile(ctx, tc.tenant, tc.owner, tc.ref)
		require.NoError(t, err)
		require.Equal(t, tc.want, got)
	}
	require.NoError(t, db.Exec("UPDATE sessions SET deleted_at = CURRENT_TIMESTAMP").Error)
	got, err := repo.HasOwnedMessageFile(ctx, 7, "alice", ref)
	require.NoError(t, err)
	require.False(t, got)
}
