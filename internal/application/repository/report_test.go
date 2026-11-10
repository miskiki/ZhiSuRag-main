package repository

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/Tencent/WeKnora/internal/enterpriseaccess"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func reportTestRepo(t *testing.T) (*ReportRepository, context.Context) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+uuid.NewString()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&types.Session{}, &types.Message{}, &types.Report{}, &types.ReportVersion{}))
	ctx := context.WithValue(context.Background(), types.TenantIDContextKey, uint64(7))
	ctx = context.WithValue(ctx, types.UserIDContextKey, "owner")
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&types.Session{ID: "s1", TenantID: 7, UserID: "owner"}).Error)
	snapshot, err := types.NewReportSnapshot("就业报告", "# 就业报告\n\n初始正文", "employment")
	require.NoError(t, err)
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&types.Message{ID: "m1", SessionID: "s1", Role: "assistant", Content: "基于材料生成以下报告。\n\n" + snapshot.BodyMarkdown, ReportSnapshot: snapshot, IsCompleted: true, CreatedAt: time.Now()}).Error)
	return NewReportRepository(db), ctx
}

func TestResolveInitialSnapshot(t *testing.T) {
	r, ctx := reportTestRepo(t)
	got, err := r.ResolveSnapshot(ctx, "m1", nil)
	require.NoError(t, err)
	require.Equal(t, 1, got.Revision)
	require.False(t, got.Saved)
	require.Equal(t, "# 就业报告\n\n初始正文", got.BodyMarkdown)
	list, total, err := r.List(ctx, 1, 20)
	require.NoError(t, err)
	require.Empty(t, list)
	require.Zero(t, total)
}

func TestReportShadowResolvesPersistedReferencesAgainstCurrentRecords(t *testing.T) {
	r, ctx := reportTestRepo(t)
	require.NoError(t, r.db.Exec(`CREATE TABLE knowledges (
id TEXT PRIMARY KEY, tenant_id INTEGER, knowledge_base_id TEXT, deleted_at DATETIME)`).Error)
	require.NoError(t, r.db.Exec(`INSERT INTO knowledges VALUES ('k1', 9, 'kb1', NULL), ('k2', 7, 'kb2', CURRENT_TIMESTAMP)`).Error)
	refs := types.References{{KnowledgeID: "k1", KnowledgeBaseID: "kb1"}, {KnowledgeID: "k2", KnowledgeBaseID: "kb2"}}
	require.NoError(t, r.db.Model(&types.Message{}).Where("id = ?", "m1").Update("knowledge_references", refs).Error)
	var got enterpriseaccess.ResourceObservation
	ctx = enterpriseaccess.WithResourceObserver(ctx, func(_ context.Context, event enterpriseaccess.ResourceObservation) { got = event })
	_, err := r.ResolveSnapshot(ctx, "m1", nil)
	require.NoError(t, err)
	require.Equal(t, "saved_report_linked_sources", got.Stage)
	require.Equal(t, 1, got.Unknown)
	require.Equal(t, []enterpriseaccess.KnowledgeSource{{WorkspaceID: 9, KnowledgeBaseID: "kb1"}}, got.KnowledgeBases)
}

func TestSaveCreatesV1AndV2(t *testing.T) {
	r, ctx := reportTestRepo(t)
	got, err := r.SaveVersion(ctx, "m1", 1, "就业报告", "# 就业报告\n\n编辑正文")
	require.NoError(t, err)
	require.Equal(t, 2, got.Revision)
	require.True(t, got.Saved)
	latest, err := r.ResolveSnapshot(ctx, "m1", nil)
	require.NoError(t, err)
	require.Equal(t, got.BodyHash, latest.BodyHash)
	rev := 1
	original, err := r.ResolveSnapshot(ctx, "m1", &rev)
	require.NoError(t, err)
	require.Contains(t, original.BodyMarkdown, "初始正文")
	list, total, err := r.List(ctx, 1, 20)
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.EqualValues(t, 1, total)
	versions, err := r.Versions(ctx, got.ReportID)
	require.NoError(t, err)
	require.Len(t, versions, 2)
	// Resolving or exporting never consumes an in-memory draft or adds a version.
	latest, err = r.ResolveSnapshot(ctx, "m1", nil)
	require.NoError(t, err)
	require.Equal(t, 2, latest.Revision)
}

func TestUnchangedSaveIsIdempotent(t *testing.T) {
	r, ctx := reportTestRepo(t)
	original, err := r.ResolveSnapshot(ctx, "m1", nil)
	require.NoError(t, err)
	saved, err := r.SaveVersion(ctx, "m1", 1, original.Title, original.BodyMarkdown)
	require.NoError(t, err)
	require.Equal(t, 1, saved.Revision)
	require.True(t, saved.Saved)
	again, err := r.SaveVersion(ctx, "m1", 1, original.Title, original.BodyMarkdown)
	require.NoError(t, err)
	require.Equal(t, saved.ReportID, again.ReportID)
	versions, err := r.Versions(ctx, saved.ReportID)
	require.NoError(t, err)
	require.Len(t, versions, 1)
}

func TestSaveConflictKeepsLatest(t *testing.T) {
	r, ctx := reportTestRepo(t)
	v2, err := r.SaveVersion(ctx, "m1", 1, "就业报告", "修改版本二")
	require.NoError(t, err)
	_, err = r.SaveVersion(ctx, "m1", 1, "就业报告", "过期窗口的草稿")
	require.True(t, errors.Is(err, ErrReportConflict))
	latest, err := r.ResolveSnapshot(ctx, "m1", nil)
	require.NoError(t, err)
	require.Equal(t, v2.BodyHash, latest.BodyHash)
}

func TestReportSaveRetryAfterLostResponseReturnsExistingVersion(t *testing.T) {
	r, ctx := reportTestRepo(t)
	first, err := r.SaveVersion(ctx, "m1", 1, "就业报告", "新正文")
	require.NoError(t, err)
	retry, err := r.SaveVersion(ctx, "m1", 1, "就业报告", "新正文")
	require.NoError(t, err)
	require.Equal(t, first.ReportID, retry.ReportID)
	require.Equal(t, 2, retry.Revision)
	versions, err := r.Versions(ctx, first.ReportID)
	require.NoError(t, err)
	require.Len(t, versions, 2)
}

func TestReportAccessRequiresSessionPermission(t *testing.T) {
	r, ctx := reportTestRepo(t)
	for _, other := range []context.Context{
		context.WithValue(ctx, types.UserIDContextKey, "someone-else"),
		context.WithValue(ctx, types.TenantIDContextKey, uint64(8)),
		context.Background(),
	} {
		_, err := r.ResolveSnapshot(other, "m1", nil)
		require.ErrorIs(t, err, gorm.ErrRecordNotFound)
		_, err = r.SaveVersion(other, "m1", 1, "报告", "正文")
		require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	}
	require.NoError(t, r.db.Delete(&types.Session{}, "id = ?", "s1").Error)
	_, err := r.ResolveSnapshot(ctx, "m1", nil)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
}

func TestReportRejectsEmptyAndInvalidRevision(t *testing.T) {
	r, ctx := reportTestRepo(t)
	_, err := r.SaveVersion(ctx, "m1", 1, "报告", "  ")
	require.ErrorIs(t, err, types.ErrInvalidReport)
	rev := 0
	_, err = r.ResolveSnapshot(ctx, "m1", &rev)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
}

func TestReportKnowledgePinsDisplayedVersion(t *testing.T) {
	r, ctx := reportTestRepo(t)
	v1, err := r.ResolveSnapshot(ctx, "m1", nil)
	require.NoError(t, err)
	source := &types.ReportKnowledgeSource{MessageID: "m1", Revision: 1, BodyHash: v1.BodyHash}
	_, err = r.SaveVersion(ctx, "m1", 1, "就业报告", "新版本正文")
	require.NoError(t, err)
	pinned, err := r.ValidateKnowledgeSource(ctx, source)
	require.NoError(t, err)
	require.Equal(t, 1, pinned.Revision)
	require.Equal(t, v1.BodyMarkdown, pinned.BodyMarkdown)
	source.BodyHash = "forged"
	_, err = r.ValidateKnowledgeSource(ctx, source)
	require.ErrorIs(t, err, types.ErrInvalidReport)
	source.BodyHash = v1.BodyHash
	source.ReportID = "foreign-report"
	_, err = r.ValidateKnowledgeSource(ctx, source)
	require.ErrorIs(t, err, types.ErrInvalidReport)
	source.ReportID = ""
	_, err = r.ValidateKnowledgeSource(context.WithValue(ctx, types.UserIDContextKey, "other"), source)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
}

func TestReportKnowledgeDuplicateScope(t *testing.T) {
	r, ctx := reportTestRepo(t)
	require.NoError(t, r.db.AutoMigrate(&types.Knowledge{}))
	source := types.ReportKnowledgeSource{MessageID: "m1", Revision: 1, BodyHash: "body"}
	hash := types.ReportCollectionHash(source, "标题", "正文")
	withID := source
	withID.ReportID = "assigned-after-first-collection"
	require.Equal(t, hash, types.ReportCollectionHash(withID, "标题", "正文"))
	require.NotEqual(t, hash, types.ReportCollectionHash(source, "标题", "编辑后的知识库正文"))
	require.NoError(t, r.db.Create(&types.Knowledge{TenantID: 7, KnowledgeBaseID: "kb1", Type: types.KnowledgeTypeManual, Title: "标题", FileHash: hash, ParseStatus: "draft"}).Error)
	repo := NewKnowledgeRepository(r.db)
	found, _, err := repo.CheckKnowledgeExists(ctx, 7, "kb1", &types.KnowledgeCheckParams{Type: types.KnowledgeTypeManual, FileHash: hash})
	require.NoError(t, err)
	require.True(t, found)
	found, _, err = repo.CheckKnowledgeExists(ctx, 7, "kb2", &types.KnowledgeCheckParams{Type: types.KnowledgeTypeManual, FileHash: hash})
	require.NoError(t, err)
	require.False(t, found)
}

func TestReportConcurrentFirstSaveHasOneWinningVersion(t *testing.T) {
	r, ctx := reportTestRepo(t)
	sqlDB, err := r.db.DB()
	require.NoError(t, err)
	// Mirrors the production SQLite connection policy.
	sqlDB.SetMaxOpenConns(1)
	var group sync.WaitGroup
	results := make(chan error, 2)
	for _, text := range []string{"窗口甲正文", "窗口乙正文"} {
		group.Add(1)
		go func(body string) {
			defer group.Done()
			_, err := r.SaveVersion(ctx, "m1", 1, "就业报告", body)
			results <- err
		}(text)
	}
	group.Wait()
	close(results)
	successes, conflicts := 0, 0
	for err := range results {
		if err == nil {
			successes++
		} else if errors.Is(err, ErrReportConflict) {
			conflicts++
		} else {
			require.NoError(t, err)
		}
	}
	require.Equal(t, 1, successes)
	require.Equal(t, 1, conflicts)
	latest, err := r.ResolveSnapshot(ctx, "m1", nil)
	require.NoError(t, err)
	require.Equal(t, 2, latest.Revision)
	versions, err := r.Versions(ctx, latest.ReportID)
	require.NoError(t, err)
	require.Len(t, versions, 2)
}

func TestReportSQLiteMigrationRoundTrip(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.Exec("CREATE TABLE messages (id TEXT PRIMARY KEY)").Error)
	up, err := os.ReadFile(filepath.Join("..", "..", "..", "migrations", "sqlite", "000014_chat_reports.up.sql"))
	require.NoError(t, err)
	require.NoError(t, db.Exec(string(up)).Error)
	var count int64
	require.NoError(t, db.Raw("SELECT COUNT(*) FROM pragma_table_info('messages') WHERE name='report_snapshot'").Scan(&count).Error)
	require.EqualValues(t, 1, count)
	require.NoError(t, db.Exec("INSERT INTO reports (id,tenant_id,owner_user_id,session_id,message_id,latest_revision) VALUES ('r',7,'u','s','m',1)").Error)
	require.NoError(t, db.Exec("INSERT INTO report_versions (report_id,revision,title,body_markdown,body_hash,editor_user_id) VALUES ('r',1,'报告','正文','hash','u')").Error)
	down, err := os.ReadFile(filepath.Join("..", "..", "..", "migrations", "sqlite", "000014_chat_reports.down.sql"))
	require.NoError(t, err)
	require.NoError(t, db.Exec(string(down)).Error)
	require.NoError(t, db.Raw("SELECT COUNT(*) FROM pragma_table_info('messages') WHERE name='report_snapshot'").Scan(&count).Error)
	require.Zero(t, count)
}

func TestCanceledReportIsNotReclassifiedAsLegacyOnReload(t *testing.T) {
	r, ctx := reportTestRepo(t)
	now := time.Now()
	require.NoError(t, r.db.Session(&gorm.Session{SkipHooks: true}).Create(&types.Message{ID: "u", SessionID: "s1", Role: "user", Content: "生成就业分析报告", CreatedAt: now.Add(-time.Minute), IsCompleted: true}).Error)
	require.NoError(t, r.db.Model(&types.Message{}).Where("id = ?", "m1").Updates(map[string]interface{}{"report_snapshot": nil, "report_checked": true, "content": "# 就业分析报告\n\n未完成的正文片段", "created_at": now}).Error)
	_, err := r.ResolveSnapshot(ctx, "m1", nil)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
}
func TestTaskReportSavesVersionsThroughReply(t *testing.T) {
	r, ctx := reportTestRepo(t)
	require.NoError(t, r.db.Session(&gorm.Session{SkipHooks: true}).Create(&types.Message{ID: "task-message", SessionID: "s1", Role: "assistant", Content: "任务已完成", IsCompleted: true}).Error)
	original, err := types.NewReportSnapshot("就业分析报告", "## 一、就业情况\n\n就业帮扶252748人。", "employment")
	require.NoError(t, err)
	loads := 0
	r = NewTaskReportRepository(r.db, func(_ context.Context, tenant uint64, id string) (*types.ReportSnapshot, error) {
		require.Equal(t, uint64(7), tenant)
		require.Equal(t, "task-message", id)
		loads++
		return original, nil
	})
	other := context.WithValue(ctx, types.UserIDContextKey, "other")
	_, err = r.ResolveSnapshot(other, "task-message", nil)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	require.Zero(t, loads)
	v2, err := r.SaveVersion(ctx, "task-message", 1, original.Title, original.BodyMarkdown+"\n\n补充核验说明。")
	require.NoError(t, err)
	require.Equal(t, 2, v2.Revision)
	require.True(t, v2.Saved)
	r = NewReportRepository(r.db)
	v1 := 1
	content, err := r.ResolveSnapshot(ctx, "task-message", &v1)
	require.NoError(t, err)
	require.Equal(t, original.BodyMarkdown, content.BodyMarkdown)
	items, count, err := r.List(ctx, 1, 20)
	require.NoError(t, err)
	require.EqualValues(t, 1, count)
	require.Equal(t, v2.BodyMarkdown, items[0].BodyMarkdown)
	require.Equal(t, 1, loads)
}
