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
	const adminSpace, memberSpace, secondAdminSpace, freshSpace uint64 = 21, 22, 23, 24
	admin := context.WithValue(context.Background(), types.TenantIDContextKey, adminSpace)
	admin = context.WithValue(admin, types.SystemAdminContextKey, true)
	member := context.WithValue(context.Background(), types.TenantIDContextKey, memberSpace)
	secondAdmin := context.WithValue(context.Background(), types.TenantIDContextKey, secondAdminSpace)
	secondAdmin = context.WithValue(secondAdmin, types.SystemAdminContextKey, true)
	require.NoError(t, db.Create(&types.User{ID: "platform-admin", Username: "platform-admin", Email: "admin@example.test", TenantID: adminSpace, IsActive: true, IsSystemAdmin: true}).Error)
	require.NoError(t, db.Create(&types.User{ID: "second-platform-admin", Username: "second-platform-admin", Email: "admin-2@example.test", TenantID: secondAdminSpace, IsActive: true, IsSystemAdmin: true}).Error)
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

	// A second system administrator has a separate workspace-local resource
	// selection. The platform-controlled agent fields should come from the
	// same global row, while those resource references stay local.
	require.NoError(t, db.Create(&types.CustomAgent{ID: id, Name: "Second admin local config", IsBuiltin: true, TenantID: secondAdminSpace,
		Config: types.CustomAgentConfig{ModelID: "private-chat", Temperature: 0.95, KBSelectionMode: "selected", KnowledgeBases: []string{"second-admin-kb"}, MCPServices: []string{"second-admin-tool"}}}).Error)
	secondAdminAgent, err := svc.GetAgentByID(secondAdmin, id)
	require.NoError(t, err)
	require.Equal(t, "shared-chat", secondAdminAgent.Config.ModelID)
	require.Equal(t, 0.2, secondAdminAgent.Config.Temperature)
	require.Equal(t, []string{"second-admin-kb"}, secondAdminAgent.Config.KnowledgeBases)
	require.Equal(t, []string{"second-admin-tool"}, secondAdminAgent.Config.MCPServices)

	secondAdminChange := &types.CustomAgent{ID: id, Config: secondAdminAgent.Config}
	secondAdminChange.Config.Temperature = 0.3
	_, err = svc.UpdateAgent(secondAdmin, secondAdminChange)
	require.NoError(t, err)

	fresh := context.WithValue(context.Background(), types.TenantIDContextKey, freshSpace)
	report, err := svc.GetAgentByID(fresh, types.BuiltinReportAnalystID)
	require.NoError(t, err)
	require.Contains(t, report.Config.SelectedSkills, "report-monitoring")
	require.Equal(t, "shared-chat", report.Config.ModelID)
	for _, tc := range []struct {
		ctx           context.Context
		wantKnowledge []string
	}{
		{ctx: admin, wantKnowledge: []string{"admin-kb"}},
		{ctx: member, wantKnowledge: []string{"member-kb"}},
		{ctx: secondAdmin, wantKnowledge: []string{"second-admin-kb"}},
		{ctx: fresh},
	} {
		list, err := svc.ListAgents(tc.ctx)
		require.NoError(t, err)
		var found *types.CustomAgent
		for _, agent := range list {
			if agent.ID == id {
				found = agent
			}
		}
		require.NotNil(t, found)
		require.Equal(t, "shared-chat", found.Config.ModelID)
		require.Equal(t, 0.3, found.Config.Temperature)
		require.Equal(t, 0.61, found.Config.VectorThreshold)
		require.Equal(t, tc.wantKnowledge, found.Config.KnowledgeBases)
	}
	adminTwoResources, err := svc.GetAgentByID(secondAdmin, id)
	require.NoError(t, err)
	require.Equal(t, []string{"second-admin-kb"}, adminTwoResources.Config.KnowledgeBases)
	shared, err := svc.GetAgentByIDAndTenant(fresh, id, memberSpace)
	require.NoError(t, err)
	require.Equal(t, "selected", shared.Config.KBSelectionMode)
	require.Equal(t, []string{"member-kb"}, shared.Config.KnowledgeBases)
	change.Config.ModelID = "private-chat"
	_, err = svc.UpdateAgent(admin, change)
	require.ErrorIs(t, err, ErrPlatformBuiltinAgentModel)
}
