package service

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/Tencent/WeKnora/internal/logger"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
)

const (
	workbenchRecentKBLimit       = 4
	workbenchRecentAgentLimit    = 2
	workbenchActivityLimit       = 8
	workbenchAuditScanLimit      = 100
	workbenchAgentActivityWindow = 90 * 24 * time.Hour
	workbenchDocumentGroupWindow = 10 * time.Minute
)

type workbenchService struct {
	kbService     interfaces.KnowledgeBaseService
	knowledgeRepo interfaces.KnowledgeRepository
	agentService  interfaces.CustomAgentService
	orgService    interfaces.OrganizationService
	auditService  interfaces.AuditLogService
	userService   interfaces.UserService
	tenantService interfaces.TenantService
}

// NewWorkbenchService builds the dashboard aggregator. Every dependency is
// tenant-scoped; the service never accepts a tenant ID from the caller.
func NewWorkbenchService(
	kbService interfaces.KnowledgeBaseService,
	knowledgeRepo interfaces.KnowledgeRepository,
	agentService interfaces.CustomAgentService,
	orgService interfaces.OrganizationService,
	auditService interfaces.AuditLogService,
	userService interfaces.UserService,
	tenantService interfaces.TenantService,
) interfaces.WorkbenchService {
	return &workbenchService{
		kbService:     kbService,
		knowledgeRepo: knowledgeRepo,
		agentService:  agentService,
		orgService:    orgService,
		auditService:  auditService,
		userService:   userService,
		tenantService: tenantService,
	}
}

func (s *workbenchService) GetWorkbench(ctx context.Context) (*types.WorkbenchData, error) {
	tenantID := types.MustTenantIDFromContext(ctx)
	now := time.Now()
	data := &types.WorkbenchData{GeneratedAt: now}

	kbs, err := s.kbService.ListKnowledgeBases(ctx)
	if err != nil {
		logger.ErrorWithFields(ctx, err, map[string]interface{}{"tenant_id": tenantID})
		return nil, err
	}
	sortedKBs := append([]*types.KnowledgeBase(nil), kbs...)
	sort.SliceStable(sortedKBs, func(i, j int) bool {
		return knowledgeBaseActivityAt(sortedKBs[i]).After(knowledgeBaseActivityAt(sortedKBs[j]))
	})
	data.Overview.KnowledgeBases = len(sortedKBs)

	if count, countErr := s.knowledgeRepo.CountKnowledgeByTenantID(ctx, tenantID); countErr != nil {
		logger.Warnf(ctx, "[workbench] count documents failed: %v", countErr)
	} else {
		data.Overview.Documents = count
	}

	agents, agentErr := s.agentService.ListAgents(ctx)
	if agentErr != nil {
		logger.Warnf(ctx, "[workbench] list agents failed: %v", agentErr)
		agents = nil
	}
	data.Overview.Agents = len(agents)

	orgs, orgErr := s.orgService.ListTenantOrganizations(ctx, tenantID)
	if orgErr != nil {
		logger.Warnf(ctx, "[workbench] list organizations failed: %v", orgErr)
		orgs = nil
	}
	data.Overview.Spaces = len(orgs)

	if tenant, tenantErr := s.tenantService.GetTenantByID(ctx, tenantID); tenantErr == nil && tenant != nil {
		data.Overview.StorageUsed = tenant.StorageUsed
		data.Overview.StorageQuota = tenant.StorageQuota
	}

	data.RecentKnowledgeBases = s.recentKnowledgeBases(ctx, tenantID, sortedKBs)
	data.RecentAgents = s.recentAgents(ctx, agents)
	data.Activity = s.buildActivity(ctx, tenantID, sortedKBs, agents)
	return data, nil
}

func knowledgeBaseActivityAt(kb *types.KnowledgeBase) time.Time {
	if kb == nil {
		return time.Time{}
	}
	if !kb.UpdatedAt.IsZero() {
		return kb.UpdatedAt
	}
	return kb.CreatedAt
}

func (s *workbenchService) recentKnowledgeBases(
	ctx context.Context, tenantID uint64, kbs []*types.KnowledgeBase,
) []types.WorkbenchKnowledgeBase {
	if len(kbs) == 0 {
		return []types.WorkbenchKnowledgeBase{}
	}
	limit := workbenchRecentKBLimit
	if len(kbs) < limit {
		limit = len(kbs)
	}
	recent := kbs[:limit]
	ids := make([]string, 0, len(recent))
	for _, kb := range recent {
		if kb != nil && strings.TrimSpace(kb.ID) != "" {
			ids = append(ids, kb.ID)
		}
	}
	counts := make(map[string]int64, len(ids))
	if len(ids) > 0 {
		if got, err := s.knowledgeRepo.CountKnowledgeByKnowledgeBaseIDs(ctx, tenantID, ids); err != nil {
			logger.Warnf(ctx, "[workbench] count KB documents failed: %v", err)
		} else {
			counts = got
		}
	}
	out := make([]types.WorkbenchKnowledgeBase, 0, len(recent))
	for _, kb := range recent {
		if kb == nil {
			continue
		}
		out = append(out, types.WorkbenchKnowledgeBase{
			ID:             kb.ID,
			Name:           kb.Name,
			Description:    kb.Description,
			Type:           kb.Type,
			KnowledgeCount: counts[kb.ID],
			UpdatedAt:      knowledgeBaseActivityAt(kb),
		})
	}
	return out
}

func (s *workbenchService) recentAgents(
	ctx context.Context, agents []*types.CustomAgent,
) []types.WorkbenchAgent {
	if len(agents) == 0 {
		return []types.WorkbenchAgent{}
	}
	currentUser, _ := types.UserIDFromContext(ctx)

	custom := make([]*types.CustomAgent, 0, len(agents))
	for _, agent := range agents {
		if agent != nil && !agent.IsBuiltin {
			custom = append(custom, agent)
		}
	}
	sort.SliceStable(custom, func(i, j int) bool {
		return custom[i].CreatedAt.After(custom[j].CreatedAt)
	})

	picked := make([]*types.CustomAgent, 0, workbenchRecentAgentLimit)
	for _, agent := range custom {
		if currentUser != "" && agent.CreatedBy == currentUser {
			picked = append(picked, agent)
			if len(picked) >= workbenchRecentAgentLimit {
				break
			}
		}
	}
	if len(picked) == 0 {
		if len(custom) > workbenchRecentAgentLimit {
			picked = append(picked, custom[:workbenchRecentAgentLimit]...)
		} else {
			picked = append(picked, custom...)
		}
	}
	if len(picked) < workbenchRecentAgentLimit {
		for _, agent := range agents {
			if agent != nil && agent.IsBuiltin {
				picked = append(picked, agent)
				if len(picked) >= workbenchRecentAgentLimit {
					break
				}
			}
		}
	}
	if len(picked) == 0 {
		picked = append(picked, agents...)
		if len(picked) > workbenchRecentAgentLimit {
			picked = picked[:workbenchRecentAgentLimit]
		}
	}

	out := make([]types.WorkbenchAgent, 0, len(picked))
	for _, agent := range picked {
		if agent == nil {
			continue
		}
		out = append(out, types.WorkbenchAgent{
			ID:          agent.ID,
			Name:        agent.Name,
			Avatar:      agent.Avatar,
			Description: agent.Description,
			IsBuiltin:   agent.IsBuiltin,
		})
	}
	return out
}

func (s *workbenchService) buildActivity(
	ctx context.Context,
	tenantID uint64,
	kbs []*types.KnowledgeBase,
	agents []*types.CustomAgent,
) []types.WorkbenchActivity {
	kbNames := make(map[string]string, len(kbs))
	for _, kb := range kbs {
		if kb != nil && !kb.IsTemporary {
			kbNames[kb.ID] = kb.Name
		}
	}

	events := make([]types.WorkbenchActivity, 0, workbenchActivityLimit*2)
	documentEvents := make([]types.WorkbenchActivity, 0, workbenchActivityLimit)
	role := types.TenantRoleFromContext(ctx)
	canSeeMembers := role.HasPermission(types.TenantRoleAdmin)

	rows, err := s.auditService.List(ctx, tenantID, &interfaces.AuditLogQuery{Limit: workbenchAuditScanLimit})
	if err != nil {
		logger.Warnf(ctx, "[workbench] list audit activity failed: %v", err)
		rows = nil
	}
	for _, row := range rows {
		if row == nil {
			continue
		}
		details := map[string]any{}
		if len(row.Details) > 0 {
			_ = json.Unmarshal(row.Details, &details)
		}
		switch row.Action {
		case types.AuditActionKBCreated:
			if row.Outcome != types.AuditOutcomeSuccess {
				continue
			}
			name := detailString(details, "name")
			if name == "" {
				name = kbNames[row.ScopeID]
			}
			if name == "" {
				continue
			}
			events = append(events, types.WorkbenchActivity{
				ID:           fmt.Sprintf("audit:%d", row.ID),
				Kind:         types.WorkbenchActivityKBCreated,
				ActorID:      row.ActorUserID,
				ResourceName: name,
				TargetType:   "knowledge_base",
				TargetID:     row.ScopeID,
				OccurredAt:   row.CreatedAt,
			})
		case types.AuditActionKnowledgeCreated:
			if row.Outcome != types.AuditOutcomeAccepted && row.Outcome != types.AuditOutcomeSuccess {
				continue
			}
			kbID := row.ScopeID
			kbName := kbNames[kbID]
			if kbName == "" {
				continue
			}
			documentEvents = append(documentEvents, types.WorkbenchActivity{
				ID:           fmt.Sprintf("audit:%d", row.ID),
				Kind:         types.WorkbenchActivityDocumentAdded,
				ActorID:      row.ActorUserID,
				ResourceName: kbName,
				Count:        1,
				TargetType:   "knowledge_base",
				TargetID:     kbID,
				OccurredAt:   row.CreatedAt,
			})
		case types.AuditActionKBShareAdded:
			if row.Outcome != types.AuditOutcomeSuccess {
				continue
			}
			kbName := kbNames[row.ScopeID]
			if kbName == "" {
				continue
			}
			events = append(events, types.WorkbenchActivity{
				ID:           fmt.Sprintf("audit:%d", row.ID),
				Kind:         types.WorkbenchActivityKBShared,
				ActorID:      row.ActorUserID,
				ResourceName: kbName,
				TargetType:   "organization",
				TargetID:     detailString(details, "organization_id"),
				OccurredAt:   row.CreatedAt,
			})
		case types.AuditActionMemberAdded:
			if !canSeeMembers || row.Outcome != types.AuditOutcomeSuccess {
				continue
			}
			// Bootstrap/EnsureOwner rows can carry the same actor and target;
			// "X invited X" is noise, not collaboration activity.
			if row.TargetUserID == "" || (row.ActorUserID != "" && row.ActorUserID == row.TargetUserID) {
				continue
			}
			events = append(events, types.WorkbenchActivity{
				ID:         fmt.Sprintf("audit:%d", row.ID),
				Kind:       types.WorkbenchActivityMemberJoined,
				ActorID:    row.ActorUserID,
				TargetType: "user",
				TargetID:   row.TargetUserID,
				OccurredAt: row.CreatedAt,
			})
		}
	}
	// Collapse document uploads per KB within a short window. Grouping on a
	// fixed wall-clock bucket would split uploads that straddle a boundary, so
	// compare consecutive (ascending) events instead.
	sort.SliceStable(documentEvents, func(i, j int) bool {
		return documentEvents[i].OccurredAt.Before(documentEvents[j].OccurredAt)
	})
	documentGroups := make([]*types.WorkbenchActivity, 0, len(documentEvents))
	for _, event := range documentEvents {
		var latest *types.WorkbenchActivity
		for index := len(documentGroups) - 1; index >= 0; index-- {
			if documentGroups[index].TargetID == event.TargetID {
				latest = documentGroups[index]
				break
			}
		}
		if latest != nil && event.OccurredAt.Sub(latest.OccurredAt) <= workbenchDocumentGroupWindow {
			latest.Count++
			latest.OccurredAt = event.OccurredAt
			latest.ActorID = event.ActorID
			continue
		}
		copied := event
		documentGroups = append(documentGroups, &copied)
	}
	for _, group := range documentGroups {
		events = append(events, *group)
	}

	agentCutoff := time.Now().Add(-workbenchAgentActivityWindow)
	for _, agent := range agents {
		if agent == nil || agent.IsBuiltin || agent.CreatedAt.IsZero() || agent.CreatedAt.Before(agentCutoff) {
			continue
		}
		events = append(events, types.WorkbenchActivity{
			ID:           "agent:" + agent.ID,
			Kind:         types.WorkbenchActivityAgentCreated,
			ActorID:      agent.CreatedBy,
			ResourceName: agent.Name,
			TargetType:   "agent",
			TargetID:     agent.ID,
			OccurredAt:   agent.CreatedAt,
		})
	}

	sort.SliceStable(events, func(i, j int) bool {
		return events[i].OccurredAt.After(events[j].OccurredAt)
	})
	if len(events) > workbenchActivityLimit {
		events = events[:workbenchActivityLimit]
	}
	s.enrichActivity(ctx, events)
	return events
}

func (s *workbenchService) enrichActivity(ctx context.Context, events []types.WorkbenchActivity) {
	if len(events) == 0 {
		return
	}
	userIDs := make([]string, 0, len(events)*2)
	orgIDs := make([]string, 0, len(events))
	seenUsers := make(map[string]bool, len(events)*2)
	seenOrgs := make(map[string]bool, len(events))
	addUser := func(id string) {
		if id == "" || seenUsers[id] {
			return
		}
		seenUsers[id] = true
		userIDs = append(userIDs, id)
	}
	if userID, ok := types.UserIDFromContext(ctx); ok {
		addUser(userID)
	}
	for i := range events {
		addUser(events[i].ActorID)
		if events[i].Kind == types.WorkbenchActivityMemberJoined {
			addUser(events[i].TargetID)
		}
		if events[i].Kind == types.WorkbenchActivityKBShared && events[i].TargetID != "" && !seenOrgs[events[i].TargetID] {
			seenOrgs[events[i].TargetID] = true
			orgIDs = append(orgIDs, events[i].TargetID)
		}
	}

	users := make(map[string]*types.User)
	if len(userIDs) > 0 {
		if got, err := s.userService.GetUsersByIDs(ctx, userIDs); err == nil {
			users = got
		} else {
			logger.Warnf(ctx, "[workbench] batch users failed: %v", err)
		}
	}
	orgNames := make(map[string]string, len(orgIDs))
	for _, id := range orgIDs {
		if org, err := s.orgService.GetOrganization(ctx, id); err == nil && org != nil {
			orgNames[id] = org.Name
		}
	}

	for i := range events {
		if u := users[events[i].ActorID]; u != nil {
			events[i].ActorName = u.Username
		}
		if events[i].Kind == types.WorkbenchActivityMemberJoined {
			if u := users[events[i].TargetID]; u != nil {
				events[i].ResourceName = u.Username
			}
		}
		if events[i].Kind == types.WorkbenchActivityKBShared {
			events[i].OrganizationName = orgNames[events[i].TargetID]
		}
	}
}

func detailString(details map[string]any, key string) string {
	value, ok := details[key]
	if !ok || value == nil {
		return ""
	}
	if text, ok := value.(string); ok {
		return text
	}
	return ""
}
