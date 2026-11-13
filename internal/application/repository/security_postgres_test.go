package repository

import (
	"net/url"
	"os"
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Use a disposable database. Fixtures are confined to a fresh schema.
func TestSecurityPostgresAcceptance(t *testing.T) {
	dsn := os.Getenv("ZHISHU_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("ZHISHU_TEST_POSTGRES_DSN is unset")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	adminConn, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = adminConn.Close() })
	schema := "security_acceptance_" + uuid.NewString()[:8]
	require.NoError(t, db.Exec("CREATE SCHEMA "+schema).Error)
	adminDB := db
	t.Cleanup(func() { require.NoError(t, adminDB.Exec("DROP SCHEMA "+schema+" CASCADE").Error) })

	scopedDSN, err := url.Parse(dsn)
	require.NoError(t, err)
	query := scopedDSN.Query()
	query.Set("search_path", schema)
	scopedDSN.RawQuery = query.Encode()
	db, err = gorm.Open(postgres.Open(scopedDSN.String()), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	conn, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	conn.SetMaxOpenConns(4)
	var currentSchema string
	require.NoError(t, db.Raw("SELECT current_schema()").Scan(&currentSchema).Error)
	require.Equal(t, schema, currentSchema)
	t.Run("knowledge base image scope", func(t *testing.T) { checkKnowledgeBaseImageScope(t, db) })
	t.Run("message file scope", func(t *testing.T) { checkMessageFileScope(t, db) })
	t.Run("wiki sort", func(t *testing.T) {
		require.NoError(t, db.AutoMigrate(&types.WikiPage{}))
		require.NoError(t, db.Exec("ALTER TABLE wiki_pages ALTER COLUMN category_path TYPE JSONB USING category_path::jsonb").Error)
		checkWikiPathSort(t, db)
	})
	t.Run("concurrent token rotation and rollback", func(t *testing.T) { checkTokenRotation(t, db) })
}
