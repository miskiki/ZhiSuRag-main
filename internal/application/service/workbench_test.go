package service

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type workbenchStubKBService struct {
	interfaces.KnowledgeBaseService
	kbs []*types.KnowledgeBase
}

func (s *workbenchStubKBService) ListKnowledgeBases(context.Context) ([]*types.KnowledgeBase, error) {
	return s.kbs, nil
}

type workbenchStubKnowledgeRepo struct {
	interfaces.KnowledgeRepository
	tenantCount int64
	kbCounts    map[string]int64
}

func (s *workbenchStubKnowledgeRepo) CountKnowledgeByTenantID(context.Context, uint64) (int64, error) {
	return s.tenantCount, nil
}

func (s *workbenchStubKnowledgeRepo) CountKnowledgeByKnowledgeBaseIDs(
	context.Context, uint64, []string,
) (map[string]int64, error) {
	return s.kbCounts, nil
}

type workbenchStubAgentService struct {
	interfaces.CustomAgentService
	agents []*types.CustomAgent
}

func (s *workbenchStubAgentService) ListAgents(context.Context) ([]*types.CustomAgent, error) {
	return s.agents, nil
}

type workbenchStubOrgService struct {
	interfaces.OrganizationService
	orgs []*types.Organization
	byID map[string]*types.Organization
}

func (s *workbenchStubOrgService) ListTenantOrganizations(context.Context, uint64) ([]*types.Organization, error) {
	return s.orgs, nil
}

func (s *workbenchStubOrgService) GetOrganization(_ context.Context, id string) (*types.Organization, error) {
	if org, ok := s.byID[id]; ok {
		return org, nil
	}
	return nil, ErrModelNotFound
}

type workbenchStubAuditService struct {
	interfaces.AuditLogService
	rows []*types.AuditLog
}

func (s *workbenchStubAuditService) List(
	context.Context, uint64, *interfaces.AuditLogQuery,
) ([]*types.AuditLog, error) {
	return s.rows, nil
}

type workbenchStubUserService struct {
	interfaces.UserService
	users map[string]*types.User
}

func (s *workbenchStubUserService) GetUsersByIDs(context.Context, []string) (map[string]*types.User, error) {
	return s.users, nil
}

type workbenchStubTenantService struct {
	interfaces.TenantService
	tenant *types.Tenant
}

func (s *workbenchStubTenantService) GetTenantByID(context.Context, uint64) (*types.Tenant, error) {
	return s.tenant, nil
}

func workbenchTestContext(role types.TenantRole) context.Context {
	ctx := context.WithValue(context.Background(), types.TenantIDContextKey, uint64(7))
	ctx = context.WithValue(ctx, types.UserIDContextKey, "user-1")
	return context.WithValue(ctx, types.TenantRoleContextKey, role)
}

func auditDetails(t *testing.T, values map[string]any) types.JSON {
	t.Helper()
	raw, err := json.Marshal(values)
	require.NoError(t, err)
	return types.JSON(raw)
}

func newWorkbenchTestService(
	ctx context.Context,
	kbs []*types.KnowledgeBase,
	agents []*types.CustomAgent,
	rows []*types.AuditLog,
) interfaces.WorkbenchService {
	now := time.Now()
	orgID := "org-1"
	kbCounts := map[string]int64{}
	for _, kb := range kbs {
		kbCounts[kb.ID] = 3
	}
	_ = now
	return NewWorkbenchService(
		&workbenchStubKBService{kbs: kbs},
		&workbenchStubKnowledgeRepo{tenantCount: 42, kbCounts: kbCounts},
		&workbenchStubAgentService{agents: agents},
		&workbenchStubOrgService{
			orgs: []*types.Organization{{ID: orgID, Name: "协作空间"}},
			byID: map[string]*types.Organization{orgID: {ID: orgID, Name: "协作空间"}},
		},
		&workbenchStubAuditService{rows: rows},
		&workbenchStubUserService{users: map[string]*types.User{
			"user-1": {ID: "user-1", Username: "我"},
			"user-2": {ID: "user-2", Username: "同事"},
			"user-3": {ID: "user-3", Username: "新成员"},
		}},
		&workbenchStubTenantService{tenant: &types.Tenant{ID: 7, StorageUsed: 100, StorageQuota: 1000}},
	)
}

func TestWorkbenchOverviewAndRecentKnowledgeBases(t *testing.T) {
	older := time.Now().Add(-2 * time.Hour)
	newer := time.Now().Add(-time.Minute)
	kbs := []*types.KnowledgeBase{
		{ID: "kb-old", Name: "旧库", Type: "document", UpdatedAt: older},
		{ID: "kb-new", Name: "新库", Type: "faq", UpdatedAt: newer},
	}
	svc := newWorkbenchTestService(context.Background(), kbs, nil, nil)

	data, err := svc.GetWorkbench(workbenchTestContext(types.TenantRoleAdmin))
	require.NoError(t, err)
	require.NotNil(t, data)
	assert.Equal(t, 2, data.Overview.KnowledgeBases)
	assert.Equal(t, int64(42), data.Overview.Documents)
	assert.Equal(t, 1, data.Overview.Spaces)
	assert.Equal(t, int64(100), data.Overview.StorageUsed)
	require.Len(t, data.RecentKnowledgeBases, 2)
	assert.Equal(t, "kb-new", data.RecentKnowledgeBases[0].ID)
	assert.Equal(t, int64(3), data.RecentKnowledgeBases[0].KnowledgeCount)
}

func TestWorkbenchGroupsDocumentActivityAndHidesMemberEvents(t *testing.T) {
	now := time.Now()
	kbs := []*types.KnowledgeBase{{ID: "kb-1", Name: "产品手册", UpdatedAt: now}}
	rows := []*types.AuditLog{
		{
			ID: 1, ActorUserID: "user-1", Action: types.AuditActionKBCreated,
			ScopeID: "kb-1", Outcome: types.AuditOutcomeSuccess, CreatedAt: now.Add(-3 * time.Minute),
			Details: auditDetails(t, map[string]any{"name": "产品手册"}),
		},
		{
			ID: 2, ActorUserID: "user-1", Action: types.AuditActionKnowledgeCreated,
			ScopeID: "kb-1", Outcome: types.AuditOutcomeAccepted, CreatedAt: now.Add(-2 * time.Minute),
		},
		{
			ID: 3, ActorUserID: "user-2", Action: types.AuditActionKnowledgeCreated,
			ScopeID: "kb-1", Outcome: types.AuditOutcomeSuccess, CreatedAt: now.Add(-90 * time.Second),
		},
		{
			ID: 4, ActorUserID: "user-1", Action: types.AuditActionMemberAdded,
			TargetUserID: "user-3", Outcome: types.AuditOutcomeSuccess, CreatedAt: now.Add(-time.Minute),
		},
	}
	svc := newWorkbenchTestService(context.Background(), kbs, nil, rows)

	data, err := svc.GetWorkbench(workbenchTestContext(types.TenantRoleViewer))
	require.NoError(t, err)
	assert.Len(t, data.Activity, 2, "document events grouped; member event hidden for viewer")
	assert.Equal(t, types.WorkbenchActivityDocumentAdded, data.Activity[0].Kind)
	assert.Equal(t, 2, data.Activity[0].Count)
	assert.Equal(t, "产品手册", data.Activity[0].ResourceName)
	assert.Equal(t, types.WorkbenchActivityKBCreated, data.Activity[1].Kind)
}

func TestWorkbenchShowsMemberEventsToAdmin(t *testing.T) {
	now := time.Now()
	rows := []*types.AuditLog{
		{
			ID: 9, ActorUserID: "user-1", Action: types.AuditActionMemberAdded,
			TargetUserID: "user-3", Outcome: types.AuditOutcomeSuccess, CreatedAt: now,
		},
		{
			ID: 10, ActorUserID: "user-1", Action: types.AuditActionMemberAdded,
			TargetUserID: "user-1", Outcome: types.AuditOutcomeSuccess, CreatedAt: now.Add(-time.Minute),
		},
	}
	svc := newWorkbenchTestService(context.Background(), nil, nil, rows)

	data, err := svc.GetWorkbench(workbenchTestContext(types.TenantRoleAdmin))
	require.NoError(t, err)
	require.Len(t, data.Activity, 1)
	assert.Equal(t, types.WorkbenchActivityMemberJoined, data.Activity[0].Kind)
	assert.Equal(t, "我", data.Activity[0].ActorName)
	assert.Equal(t, "新成员", data.Activity[0].ResourceName)
}

func TestWorkbenchPrefersOwnAgents(t *testing.T) {
	now := time.Now()
	agents := []*types.CustomAgent{
		{ID: "builtin-quick-answer", Name: "快速问答", IsBuiltin: true},
		{ID: "other", Name: "同事的智能体", CreatedBy: "user-2", CreatedAt: now},
		{ID: "mine", Name: "我的智能体", CreatedBy: "user-1", CreatedAt: now.Add(-time.Hour)},
	}
	svc := newWorkbenchTestService(context.Background(), nil, agents, nil)

	data, err := svc.GetWorkbench(workbenchTestContext(types.TenantRoleViewer))
	require.NoError(t, err)
	require.NotEmpty(t, data.RecentAgents)
	assert.Equal(t, "mine", data.RecentAgents[0].ID)
	assert.Equal(t, 3, data.Overview.Agents)
}
