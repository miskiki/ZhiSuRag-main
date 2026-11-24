package repository

import (
	"context"
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestAccountDeletionPreviewIncludesWholeAuthoredKnowledgeBase(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&types.User{}, &types.Tenant{}, &types.TenantMember{},
		&types.KnowledgeBase{}, &types.Knowledge{}, &types.AuditLog{}, &types.CustomAgent{}))
	require.NoError(t, db.Create(&types.User{ID: "target", Email: "target@example.test"}).Error)
	require.NoError(t, db.Create(&types.Tenant{ID: 10, Name: "Shared"}).Error)
	require.NoError(t, db.Create(&types.KnowledgeBase{ID: "owned", TenantID: 10, CreatorID: "target", Name: "Owned"}).Error)
	require.NoError(t, db.Create(&types.KnowledgeBase{ID: "other", TenantID: 10, CreatorID: "other", Name: "Other"}).Error)
	require.NoError(t, db.Create(&types.Knowledge{ID: "in-owned", TenantID: 10, KnowledgeBaseID: "owned"}).Error)
	require.NoError(t, db.Create(&types.Knowledge{ID: "attributed", TenantID: 10, KnowledgeBaseID: "other"}).Error)
	require.NoError(t, db.Create(&types.Knowledge{ID: "unattributed", TenantID: 10, KnowledgeBaseID: "other"}).Error)
	require.NoError(t, db.Create(&types.AuditLog{TenantID: 10, ActorUserID: "target",
		Action: types.AuditActionKnowledgeCreated, TargetType: "knowledge", TargetID: "attributed"}).Error)

	preview, err := (&userRepository{db: db}).AccountDeletionPreview(context.Background(), "target")
	require.NoError(t, err)
	require.Len(t, preview.KnowledgeBases, 1)
	require.Equal(t, "owned", preview.KnowledgeBases[0].ID)
	require.EqualValues(t, 1, preview.KnowledgeBases[0].Documents)
	require.EqualValues(t, 1, preview.OtherDocuments)
	var remaining int64
	require.NoError(t, db.Model(&types.Knowledge{}).Count(&remaining).Error)
	require.EqualValues(t, 3, remaining)
}
