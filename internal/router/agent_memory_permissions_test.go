package router

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Tencent/WeKnora/internal/handler"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestWorkspaceRolesCannotAccessAgentAuthoringOrMemorySwitch(t *testing.T) {
	for _, role := range []types.TenantRole{types.TenantRoleOwner, types.TenantRoleAdmin, types.TenantRoleContributor, types.TenantRoleViewer} {
		t.Run(string(role), func(t *testing.T) {
			engine := gin.New()
			engine.Use(func(c *gin.Context) {
				ctx := context.WithValue(c.Request.Context(), types.TenantRoleContextKey, role)
				c.Request = c.Request.WithContext(ctx)
			})
			group := engine.Group("/api/v1")
			guards := &rbacGuards{}
			RegisterCustomAgentRoutes(group, &handler.CustomAgentHandler{}, guards)
			RegisterMemoryRoutes(group, &handler.MemoryHandler{}, guards)
			for _, route := range []struct{ method, path string }{
				{http.MethodGet, "/agents/example"},
				{http.MethodPost, "/agents"},
				{http.MethodPut, "/agents/example"},
				{http.MethodDelete, "/agents/example"},
				{http.MethodPost, "/agents/example/copy"},
				{http.MethodPut, "/memory/settings"},
			} {
				rec := httptest.NewRecorder()
				engine.ServeHTTP(rec, httptest.NewRequest(route.method, "/api/v1"+route.path, nil))
				require.Equal(t, http.StatusForbidden, rec.Code, route.path)
			}
		})
	}
}
