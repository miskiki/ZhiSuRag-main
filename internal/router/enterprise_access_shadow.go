package router

import (
	"context"
	"database/sql"
	stderrors "errors"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/Tencent/WeKnora/internal/enterpriseaccess"
	"github.com/Tencent/WeKnora/internal/errors"
	"github.com/Tencent/WeKnora/internal/logger"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
)

type enterpriseShadowEvent struct {
	Route       string
	WorkspaceID uint64
	Action      enterpriseaccess.Action
	HTTPStatus  int
	Comparison  string
}

func logEnterpriseShadow(ctx context.Context, event enterpriseShadowEvent) {
	logger.Infof(ctx, "enterprise_access_shadow scope=workspace_http route=%q workspace_id=%d action=%s status=%d comparison=%s",
		event.Route, event.WorkspaceID, event.Action, event.HTTPStatus, event.Comparison)
}

type workspaceGrantLookup func(context.Context, *sql.DB, string, uint64, enterpriseaccess.Action, time.Time) ([]enterpriseaccess.GrantSource, error)

type enterpriseShadowOptions struct {
	shares             interfaces.KBShareService
	fileTrialWorkspace uint64
}

func checkSharedResource(ctx context.Context, shares interfaces.KBShareService, workspace uint64, role types.TenantRole, action enterpriseaccess.Action, source enterpriseaccess.KnowledgeSource) (bool, error) {
	if shares == nil || source.KnowledgeBaseID == "" {
		return false, stderrors.New("knowledge share verification unavailable")
	}
	required := types.OrgRoleViewer
	if action == enterpriseaccess.DownloadFile {
		required = types.OrgRoleEditor
	}
	owner, err := shares.GetKBSourceTenant(ctx, source.KnowledgeBaseID)
	if err != nil {
		return false, err
	}
	if owner == 0 || owner != source.WorkspaceID {
		return false, stderrors.New("knowledge source workspace does not match share")
	}
	permission, shared, err := shares.CheckTenantKBPermission(ctx, source.KnowledgeBaseID, workspace, role)
	return shared && permission.HasPermission(required), err
}

// enterpriseAccessShadow compares a workspace grant to the legacy HTTP outcome.
// It is an entry-point diagnostic. A 2xx stream only means the HTTP stream
// opened, and this layer has no information about individual source objects.
func enterpriseAccessShadow(
	lookup workspaceGrantLookup,
	db *sql.DB,
	record func(context.Context, enterpriseShadowEvent),
	options enterpriseShadowOptions,
) gin.HandlerFunc {
	slots := make(chan struct{}, 4)
	return func(c *gin.Context) {
		route := c.FullPath()
		action := enterpriseShadowAction(c.Request.Method, route)
		ctx := c.Request.Context()
		user, userOK := types.UserIDFromContext(ctx)
		workspace, workspaceOK := types.TenantIDFromContext(ctx)
		_, apiKey := types.TenantAPIKeyScopeFromContext(ctx)
		if action == "" || !userOK || !workspaceOK || workspace == 0 || apiKey ||
			types.IsSyntheticUserID(user) || types.IsSystemAdminFromContext(ctx) {
			c.Next()
			return
		}

		event := enterpriseShadowEvent{Route: route, WorkspaceID: workspace, Action: action}
		evaluate := func(ctx context.Context, action enterpriseaccess.Action) (bool, string) {
			select {
			case slots <- struct{}{}:
				defer func() { <-slots }()
				now := time.Now()
				queryCtx, cancel := context.WithTimeout(ctx, 75*time.Millisecond)
				defer cancel()
				sources, err := lookup(queryCtx, db, user, workspace, action, now)
				if err != nil {
					return false, "lookup_unavailable"
				}
				return len(sources) > 0, ""
			default:
				return false, "lookup_busy"
			}
		}
		hasGrant, outcome := evaluate(ctx, action)
		event.Comparison = outcome
		role := types.TenantRoleFromContext(ctx)
		checkShare := func(checkCtx context.Context, action enterpriseaccess.Action, source enterpriseaccess.KnowledgeSource) (bool, error) {
			return checkSharedResource(checkCtx, options.shares, workspace, role, action, source)
		}
		resourceCtx := enterpriseaccess.WithResourceObserver(ctx, newResourceShadowObserver(workspace, evaluate, logResourceShadow, checkShare))
		if workspace == options.fileTrialWorkspace && action == enterpriseaccess.DownloadFile {
			resourceCtx = enterpriseaccess.WithFileTrial(resourceCtx, func(ctx context.Context, source enterpriseaccess.KnowledgeSource) (allowed bool, err error) {
				defer func() {
					if err != nil {
						event.Comparison = "file_trial_unavailable"
					} else if !allowed {
						event.Comparison = "file_trial_blocked"
					}
				}()
				if source.WorkspaceID == 0 || source.KnowledgeBaseID == "" {
					return false, nil
				}
				checkCtx, cancel := context.WithTimeout(ctx, 250*time.Millisecond)
				defer cancel()
				sources, err := lookup(checkCtx, db, user, workspace, enterpriseaccess.DownloadFile, time.Now())
				if err != nil || len(sources) == 0 {
					return false, err
				}
				if source.WorkspaceID == workspace {
					return true, nil
				}
				return checkShare(checkCtx, enterpriseaccess.DownloadFile, source)
			})
		}
		c.Request = c.Request.WithContext(resourceCtx)

		c.Next()
		event.HTTPStatus = c.Writer.Status()
		// The outer ErrorHandler translates c.Error after this observer returns.
		// An already committed streaming status remains the HTTP result.
		if last := c.Errors.Last(); !c.Writer.Written() && last != nil {
			event.HTTPStatus = http.StatusInternalServerError
			if appErr, ok := errors.IsAppError(last.Err); ok {
				event.HTTPStatus = appErr.HTTPCode
			}
		}
		if event.Comparison == "" {
			switch {
			case c.Writer.Written() && event.HTTPStatus >= 200 && event.HTTPStatus < 300:
				event.Comparison = "http_accepted_without_grant"
				if hasGrant {
					event.Comparison = "http_accepted_with_grant"
				}
			case event.HTTPStatus == http.StatusForbidden:
				event.Comparison = "http_forbidden_without_grant"
				if hasGrant {
					event.Comparison = "http_forbidden_with_grant"
				}
			default:
				event.Comparison = "http_outcome_not_comparable"
			}
		}
		record(ctx, event)
	}
}

type resourceShadowEvent struct {
	Stage                                       string
	Action                                      enterpriseaccess.Action
	Workspace                                   uint64
	Local, CrossWorkspace, Unknown              int
	LocalGrant                                  string
	SharedMatched, SharedMissing, SharedPending int
}

func newResourceShadowObserver(workspace uint64, evaluate func(context.Context, enterpriseaccess.Action) (bool, string), record func(context.Context, resourceShadowEvent), checkShare func(context.Context, enterpriseaccess.Action, enterpriseaccess.KnowledgeSource) (bool, error)) enterpriseaccess.ResourceObserver {
	var calls atomic.Int64
	var shareChecks atomic.Int64
	return func(ctx context.Context, observation enterpriseaccess.ResourceObservation) {
		// Agent tools can run multiple concurrent retrievals. Bound the extra
		// diagnostic reads per request, including detached tool calls.
		call := calls.Add(1)
		if call > 9 {
			return
		}
		event := resourceShadowEvent{Stage: observation.Stage, Action: observation.Action,
			Workspace: workspace, Unknown: observation.Unknown, LocalGrant: "not_evaluated"}
		if call == 9 {
			event.LocalGrant = "budget_exhausted"
			record(ctx, event)
			return
		}
		for _, source := range observation.SourceWorkspaces {
			switch source {
			case 0:
				event.Unknown++
			case workspace:
				event.Local++
			default:
				event.CrossWorkspace++
				event.SharedPending++
			}
		}
		var shared []enterpriseaccess.KnowledgeSource
		for _, source := range observation.KnowledgeBases {
			switch source.WorkspaceID {
			case 0:
				event.Unknown++
			case workspace:
				event.Local++
			default:
				event.CrossWorkspace++
				shared = append(shared, source)
			}
		}
		var allowed bool
		var state string
		if event.Local > 0 || len(shared) > 0 {
			allowed, state = evaluate(ctx, observation.Action)
		}
		if event.Local > 0 {
			switch {
			case state != "":
				event.LocalGrant = state
			case allowed:
				event.LocalGrant = "matched"
			default:
				event.LocalGrant = "missing"
			}
		}
		for _, source := range shared {
			switch {
			case state != "" || checkShare == nil:
				event.SharedPending++
			case !allowed:
				event.SharedMissing++
			case shareChecks.Add(1) > 4:
				event.SharedPending++
			default:
				shareCtx, cancel := context.WithTimeout(ctx, 75*time.Millisecond)
				ok, err := checkShare(shareCtx, observation.Action, source)
				cancel()
				switch {
				case err != nil:
					event.SharedPending++
				case ok:
					event.SharedMatched++
				default:
					event.SharedMissing++
				}
			}
		}
		record(ctx, event)
	}
}

func logResourceShadow(ctx context.Context, event resourceShadowEvent) {
	logger.Infof(ctx, "enterprise_access_shadow scope=resource stage=%s workspace_id=%d action=%s local=%d shared_matched=%d shared_missing=%d shared_pending=%d unknown_provenance=%d local_grant=%s",
		event.Stage, event.Workspace, event.Action, event.Local, event.SharedMatched, event.SharedMissing, event.SharedPending, event.Unknown, event.LocalGrant)
}

func enterpriseShadowAction(method, route string) enterpriseaccess.Action {
	switch method + " " + route {
	case "POST /api/v1/knowledge-chat/:session_id", "POST /api/v1/knowledge-search":
		return enterpriseaccess.ReadKnowledge
	case "POST /api/v1/agent-chat/:session_id":
		return enterpriseaccess.RunAgent
	case "GET /api/v1/knowledge/:id/download":
		return enterpriseaccess.DownloadFile
	case "GET /api/v1/reports/:id/download", "GET /api/v1/report-documents/by-message/:message_id/export":
		return enterpriseaccess.ExportReport
	default:
		return ""
	}
}
