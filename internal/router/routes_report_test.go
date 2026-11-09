package router

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Tencent/WeKnora/internal/config"
	"github.com/Tencent/WeKnora/internal/handler"
	"github.com/Tencent/WeKnora/internal/middleware"
	"github.com/Tencent/WeKnora/internal/report/app"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type stubReportService struct{}

func (stubReportService) Submit(
	context.Context, uint64, app.Request, []app.Material,
) (app.View, error) {
	return app.View{ID: "rep_1", Status: app.StatusQueued}, nil
}

func (stubReportService) List(context.Context, uint64) []app.View {
	return []app.View{{ID: "rep_1", Status: app.StatusSucceeded}}
}

func (stubReportService) Get(_ context.Context, _ uint64, id string) (app.View, error) {
	return app.View{ID: id, Status: app.StatusSucceeded}, nil
}

func (stubReportService) Open(
	context.Context, uint64, string, string,
) (io.ReadCloser, app.Artifact, error) {
	return io.NopCloser(http.NoBody), app.Artifact{Name: "r.pdf"}, nil
}

func (stubReportService) Templates() []string     { return []string{"monitoring"} }
func (stubReportService) MaxMaterialBytes() int64 { return 1 << 20 }

func newReportRouteTestEngine(t *testing.T, role types.TenantRole, h *handler.ReportHandler) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)

	enabled := true
	guards := &rbacGuards{cfg: &config.Config{Tenant: &config.TenantConfig{EnableRBAC: &enabled}}}

	r := gin.New()
	r.Use(middleware.ErrorHandler())
	r.Use(func(c *gin.Context) {
		ctx := c.Request.Context()
		ctx = context.WithValue(ctx, types.TenantIDContextKey, uint64(1))
		ctx = context.WithValue(ctx, types.TenantRoleContextKey, role)
		c.Request = c.Request.WithContext(ctx)
		c.Set(types.TenantIDContextKey.String(), uint64(1))
		c.Next()
	})
	RegisterReportRoutes(r.Group("/api/v1"), h, guards)
	return r
}

// 能力关闭时不注册路由：前缀直接 404，前端靠能力探测隐藏入口。
func TestReportRoutesNotRegisteredWhenDisabled(t *testing.T) {
	engine := newReportRouteTestEngine(t, types.TenantRoleOwner, nil)

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/reports", nil))
	require.Equal(t, http.StatusNotFound, rec.Code)
}

func TestReportRoutesRegisteredWhenEnabled(t *testing.T) {
	h := handler.NewReportHandler(stubReportService{}, nil, nil)
	engine := newReportRouteTestEngine(t, types.TenantRoleViewer, h)

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/reports", nil))
	require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())
	require.Contains(t, rec.Body.String(), "monitoring")

	// 只读成员可以看任务，但不能发起生成——生成会占用模型与队列。
	rec = httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/reports", nil))
	require.Equal(t, http.StatusForbidden, rec.Code, "body=%s", rec.Body.String())
}

// 能力快照要与实际注册保持一致，否则前端会显示一个点了就 404 的入口。
func TestReportCapabilityFollowsHandler(t *testing.T) {
	without := deploymentCapabilitiesFromRouter(RouterParams{})
	require.False(t, without.Capabilities["reports"].Supported)

	with := deploymentCapabilitiesFromRouter(RouterParams{
		ReportHandler: handler.NewReportHandler(stubReportService{}, nil, nil),
	})
	require.True(t, with.Capabilities["reports"].Supported)
	require.Equal(t, "route_not_registered", without.Capabilities["reports"].Reason)
}
