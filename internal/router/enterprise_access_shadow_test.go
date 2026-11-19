package router

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/Tencent/WeKnora/internal/config"
	"github.com/Tencent/WeKnora/internal/enterpriseaccess"
	apperrors "github.com/Tencent/WeKnora/internal/errors"
	"github.com/Tencent/WeKnora/internal/handler"
	"github.com/Tencent/WeKnora/internal/handler/session"
	"github.com/Tencent/WeKnora/internal/logger"
	"github.com/Tencent/WeKnora/internal/middleware"
	"github.com/Tencent/WeKnora/internal/types"
)

func TestFileTrialRejectsMisconfiguration(t *testing.T) {
	t.Setenv("WEKNORA_ENTERPRISE_FILE_TRIAL_WORKSPACE_ID", "42")
	t.Setenv("WEKNORA_ENTERPRISE_ACCESS_SHADOW_LAB", "false")
	if _, err := NewRouter(RouterParams{}); err == nil {
		t.Fatal("file trial silently started without its required configuration")
	}
}

func TestEnterpriseShadowRoutesMatchRegisteredEndpoints(t *testing.T) {
	engine := gin.New()
	v1 := engine.Group("/api/v1")
	guards := newRBACGuards(&config.Config{}, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	RegisterChatRoutes(v1, &session.Handler{}, guards)
	RegisterKnowledgeRoutes(v1, &handler.KnowledgeHandler{}, guards)
	RegisterReportRoutes(v1, &handler.ReportHandler{}, guards)
	RegisterReportDocumentRoutes(v1, &handler.ReportDocumentHandler{}, guards)
	counts := map[enterpriseaccess.Action]int{}
	for _, route := range engine.Routes() {
		if action := enterpriseShadowAction(route.Method, route.Path); action != "" {
			counts[action]++
		}
	}
	for action, want := range map[enterpriseaccess.Action]int{
		enterpriseaccess.ReadKnowledge: 2, enterpriseaccess.RunAgent: 1,
		enterpriseaccess.DownloadFile: 1, enterpriseaccess.ExportReport: 2,
	} {
		if counts[action] != want {
			t.Errorf("%s registered observations = %d, want %d", action, counts[action], want)
		}
	}
}

func TestResourceShadowRechecksGrantAndKeepsUncertainSourcesSeparate(t *testing.T) {
	granted := true
	var events []resourceShadowEvent
	observer := newResourceShadowObserver(17, func(_ context.Context, action enterpriseaccess.Action) (bool, string) {
		if action != enterpriseaccess.ReadKnowledge {
			t.Fatalf("unexpected action: %s", action)
		}
		return granted, ""
	}, func(_ context.Context, event resourceShadowEvent) { events = append(events, event) }, nil)
	ctx := enterpriseaccess.WithResourceObserver(context.Background(), observer)
	detached := logger.CloneContext(ctx)
	observe := enterpriseaccess.ResourceObserverFromContext(detached)
	if observe == nil {
		t.Fatal("detached chat lost resource observer")
	}
	metadata := enterpriseaccess.ResourceObservation{
		Stage: "retrieval_hydrated", Action: enterpriseaccess.ReadKnowledge, SourceWorkspaces: []uint64{17, 18, 0}, Unknown: 1,
	}
	observe(detached, metadata)
	granted = false
	observe(detached, metadata)
	if len(events) != 2 || events[0].LocalGrant != "matched" || events[1].LocalGrant != "missing" {
		t.Fatalf("resource lookup failed to see changed permission: %+v", events)
	}
	for _, event := range events {
		if event.Local != 1 || event.CrossWorkspace != 1 || event.Unknown != 2 {
			t.Fatalf("uncertain provenance was misclassified: %+v", event)
		}
	}
}

func TestEnterpriseShadowPreservesLegacyResponse(t *testing.T) {
	for _, tt := range []struct {
		name        string
		legacy      int
		grant       bool
		queryErr    error
		systemAdmin bool
		apiKey      bool
		appError    bool
		path        string
		want        string
	}{
		{name: "legacy allows without grant", legacy: 200, want: "http_accepted_without_grant"},
		{name: "legacy allows with grant", legacy: 200, grant: true, want: "http_accepted_with_grant"},
		{name: "legacy denies despite grant", legacy: 403, grant: true, want: "http_forbidden_with_grant"},
		{name: "legacy denies without grant", legacy: 403, want: "http_forbidden_without_grant"},
		{name: "outer middleware translates denial", legacy: 403, appError: true, grant: true, want: "http_forbidden_with_grant"},
		{name: "not found is inconclusive", legacy: 404, grant: true, want: "http_outcome_not_comparable"},
		{name: "lookup error leaves success intact", legacy: 200, queryErr: context.DeadlineExceeded, want: "lookup_unavailable"},
		{name: "system administrator skipped", legacy: 200, systemAdmin: true},
		{name: "api key skipped", legacy: 200, apiKey: true},
		{name: "other route skipped", legacy: 200, path: "/api/v1/health"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			engine := gin.New()
			engine.Use(middleware.ErrorHandler())
			var events []enterpriseShadowEvent
			lookups := 0
			engine.Use(enterpriseAccessShadow(
				func(ctx context.Context, _ *sql.DB, user string, workspace uint64, action enterpriseaccess.Action, at time.Time) ([]enterpriseaccess.GrantSource, error) {
					lookups++
					if user != "employee" || workspace != 17 || action != enterpriseaccess.DownloadFile || at.IsZero() {
						t.Fatalf("unexpected lookup: %q %d %q %v", user, workspace, action, at)
					}
					if deadline, ok := ctx.Deadline(); !ok || deadline.Sub(at) > time.Second {
						t.Fatal("shadow lookup lacks bounded context")
					}
					if tt.grant {
						return []enterpriseaccess.GrantSource{{GrantID: "test"}}, tt.queryErr
					}
					return nil, tt.queryErr
				}, nil, func(_ context.Context, event enterpriseShadowEvent) { events = append(events, event) }, enterpriseShadowOptions{},
			))
			legacy := func(c *gin.Context) {
				c.Header("X-Legacy", "original")
				if tt.appError {
					_ = c.Error(apperrors.NewForbiddenError("original body"))
					return
				}
				c.String(tt.legacy, "original body")
			}
			engine.GET("/api/v1/knowledge/:id/download", legacy)
			engine.GET("/api/v1/health", legacy)
			path := tt.path
			if path == "" {
				path = "/api/v1/knowledge/private-document/download"
			}
			ctx := context.WithValue(context.Background(), types.UserIDContextKey, "employee")
			ctx = context.WithValue(ctx, types.TenantIDContextKey, uint64(17))
			ctx = context.WithValue(ctx, types.SystemAdminContextKey, tt.systemAdmin)
			if tt.apiKey {
				ctx = types.WithTenantAPIKeyScope(ctx, types.TenantAPIKeyScope{})
			}
			req := httptest.NewRequest(http.MethodGet, path, nil).WithContext(ctx)
			req.Header.Set("X-Tenant-ID", "99")
			rec := httptest.NewRecorder()
			engine.ServeHTTP(rec, req)
			bodyOK := rec.Body.String() == "original body"
			if tt.appError {
				bodyOK = rec.Header().Get("Content-Type") == "application/json; charset=utf-8"
			}
			if rec.Code != tt.legacy || !bodyOK || rec.Header().Get("X-Legacy") != "original" {
				t.Fatalf("legacy response changed: %d %q %v", rec.Code, rec.Body.String(), rec.Header())
			}
			if tt.want == "" {
				if lookups != 0 || len(events) != 0 {
					t.Fatal("unexpected observation")
				}
				return
			}
			if lookups != 1 || len(events) != 1 || events[0].Comparison != tt.want ||
				events[0].HTTPStatus != tt.legacy || events[0].Route != "/api/v1/knowledge/:id/download" {
				t.Fatalf("unexpected observation: %v", events)
			}
		})
	}
}

func TestEnterpriseShadowLookupFailureDoesNotAbortStreaming(t *testing.T) {
	engine := gin.New()
	engine.Use(enterpriseAccessShadow(
		func(context.Context, *sql.DB, string, uint64, enterpriseaccess.Action, time.Time) ([]enterpriseaccess.GrantSource, error) {
			return nil, errors.New("unavailable")
		}, nil, func(_ context.Context, event enterpriseShadowEvent) {
			if event.Comparison != "lookup_unavailable" || event.HTTPStatus != http.StatusOK {
				t.Fatalf("unexpected stream observation: %+v", event)
			}
		}, enterpriseShadowOptions{},
	))
	engine.POST("/api/v1/agent-chat/:session_id", func(c *gin.Context) {
		c.Header("Content-Type", "text/event-stream")
		c.Writer.Flush()
		_, _ = c.Writer.WriteString("data: ready\n\n")
	})
	ctx := context.WithValue(context.Background(), types.UserIDContextKey, "employee")
	ctx = context.WithValue(ctx, types.TenantIDContextKey, uint64(17))
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/agent-chat/session", nil).WithContext(ctx))
	if !rec.Flushed || rec.Body.String() != "data: ready\n\n" {
		t.Fatalf("legacy stream changed: %q", rec.Body.String())
	}
}
