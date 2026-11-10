package router

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/Tencent/WeKnora/internal/config"
	"github.com/Tencent/WeKnora/internal/types"
)

func TestEnterpriseAccessRoutesRequireHumanSystemAdmin(t *testing.T) {
	engine := gin.New()
	disabled := false
	guards := &rbacGuards{cfg: &config.Config{Tenant: &config.TenantConfig{EnableRBAC: &disabled}}}
	registerEnterpriseAccessRoutes(engine.Group("/api/v1"), nil, guards)

	person := context.WithValue(context.Background(), types.UserIDContextKey, "person")
	admin := context.WithValue(person, types.SystemAdminContextKey, true)
	key := types.WithTenantAPIKeyScope(admin, types.TenantAPIKeyScope{})
	for _, tt := range []struct {
		name string
		ctx  context.Context
		want int
	}{
		{"anonymous", context.Background(), http.StatusForbidden},
		{"ordinary employee", person, http.StatusForbidden},
		{"API key with admin flag", key, http.StatusForbidden},
		{"system administrator reaches validation", admin, http.StatusBadRequest},
	} {
		t.Run(tt.name, func(t *testing.T) {
			for _, endpoint := range []struct{ method, path string }{
				{http.MethodPost, "/api/v1/enterprise/access/changes"},
				{http.MethodGet, "/api/v1/enterprise/access/sources"},
				{http.MethodGet, "/api/v1/enterprise/access/grants"},
				{http.MethodGet, "/api/v1/enterprise/access/subjects"},
			} {
				req := httptest.NewRequest(endpoint.method, endpoint.path, strings.NewReader("{}")).WithContext(tt.ctx)
				req.Header.Set("Content-Type", "application/json")
				rec := httptest.NewRecorder()
				engine.ServeHTTP(rec, req)
				if rec.Code != tt.want {
					t.Fatalf("%s: got %d, want %d, response %s", endpoint.path, rec.Code, tt.want, rec.Body.String())
				}
			}
		})
	}
}
