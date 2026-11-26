package service

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/Tencent/WeKnora/internal/application/repository"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestBuiltinAgentUsesPlatformSettingsAcrossWorkspaces(t *testing.T) {
	require.NoError(t, types.LoadBuiltinAgentsConfig(filepath.Join("..", "..", "..", "config")))
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&types.User{}, &types.Model{}, &types.CustomAgent{}))
	const adminSpace, memberSpace uint64 = 21, 22
	admin := context.WithValue(context.WithValue(context.Background(), types.TenantIDContextKey, adminSpace), types.SystemAdminContextKey, true)
	member := context.WithValue(context.Background(), types.TenantIDContextKey, memberSpace)
	require.NoError(t, db.Create(&types.User{ID: "platform-admin", Email: "admin@example.test", TenantID: adminSpace, IsActive: true, IsSystemAdmin: true}).Error)
	require.NoError(t, db.Create(&types.Model{ID: "shared-chat", Name: "Shared chat", TenantID: adminSpace,
		Type: types.ModelTypeKnowledgeQA, IsBuiltin: true, IsDefault: true, Status: types.ModelStatusActive}).Error)
	require.NoError(t, db.Create(&types.Model{ID: "private-chat", Name: "Private chat", TenantID: adminSpace,
		Type: types.ModelTypeKnowledgeQA, Status: types.ModelStatusActive}).Error)
	id := types.BuiltinQuickAnswerID
	require.NoError(t, db.Create(&types.CustomAgent{ID: id, Name: "Saved quick answer", IsBuiltin: true, TenantID: adminSpace,
		Config: types.CustomAgentConfig{ModelID: "shared-chat", Temperature: 0.4, KBSelectionMode: "selected",
			KnowledgeBases: []string{"admin-kb"}, MCPServices: []string{"admin-tool"}, SandboxConfigID: "admin-sandbox"}}).Error)
	require.NoError(t, db.Create(&types.CustomAgent{ID: id, Name: "Old local config", IsBuiltin: true, TenantID: memberSpace,
		Config: types.CustomAgentConfig{ModelID: "private-chat", Temperature: 0.9, KBSelectionMode: "selected", KnowledgeBases: []string{"member-kb"}}}).Error)

	svc := &customAgentService{repo: repository.NewCustomAgentRepository(db), modelRepo: repository.NewModelRepository(db)}
	got, err := svc.GetAgentByID(member, id)
	require.NoError(t, err)
	require.Equal(t, "shared-chat", got.Config.ModelID)
	require.Equal(t, 0.4, got.Config.Temperature)
	require.Equal(t, memberSpace, got.TenantID)
	require.Equal(t, []string{"member-kb"}, got.Config.KnowledgeBases)
	require.Empty(t, got.Config.MCPServices)
	require.Empty(t, got.Config.SandboxConfigID)

	change := &types.CustomAgent{ID: id, Config: got.Config}
	change.Config.Temperature = 0.2
	change.Config.VectorThreshold = 0.61
	change.Config.KBSelectionMode = "all"
	change.Config.KnowledgeBases = []string{"admin-kb"}
	_, err = svc.UpdateAgent(member, change)
	require.ErrorIs(t, err, ErrPlatformBuiltinAgentForbidden)
	_, err = svc.UpdateAgent(admin, change)
	require.NoError(t, err)

	fresh := context.WithValue(context.Background(), types.TenantIDContextKey, uint64(23))
	report, err := svc.GetAgentByID(fresh, types.BuiltinReportAnalystID)
	require.NoError(t, err)
	require.Contains(t, report.Config.SelectedSkills, "report-monitoring")
	require.Equal(t, "shared-chat", report.Config.ModelID)
	for _, ctx := range []context.Context{member, fresh} {
		list, err := svc.ListAgents(ctx)
		require.NoError(t, err)
		var found *types.CustomAgent
		for _, agent := range list {
			if agent.ID == id {
				found = agent
			}
		}
		require.NotNil(t, found)
		require.Equal(t, "shared-chat", found.Config.ModelID)
		require.Equal(t, 0.2, found.Config.Temperature)
		require.Equal(t, 0.61, found.Config.VectorThreshold)
		require.NotContains(t, found.Config.KnowledgeBases, "admin-kb")
	}
	shared, err := svc.GetAgentByIDAndTenant(fresh, id, memberSpace)
	require.NoError(t, err)
	require.Equal(t, "selected", shared.Config.KBSelectionMode)
	require.Equal(t, []string{"member-kb"}, shared.Config.KnowledgeBases)
	change.Config.ModelID = "private-chat"
	_, err = svc.UpdateAgent(admin, change)
	require.ErrorIs(t, err, ErrPlatformBuiltinAgentModel)
}
