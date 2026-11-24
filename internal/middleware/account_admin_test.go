package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/gin-gonic/gin"
)

func TestRequireAccountAdmin(t *testing.T) {
	for _, tc := range []struct {
		name      string
		user      types.User
		principal string
		want      int
	}{
		{"ordinary", types.User{}, types.PrincipalWebUser, 403},
		{"workspace superuser", types.User{CanAccessAllTenants: true}, types.PrincipalWebUser, 403},
		{"account administrator", types.User{IsAccountAdmin: true}, types.PrincipalWebUser, 204},
		{"super administrator", types.User{IsSystemAdmin: true}, types.PrincipalWebUser, 204},
		{"platform API key", types.User{IsSystemAdmin: true}, types.PrincipalAPIPlatform, 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			router := gin.New()
			router.GET("/", RequireAccountAdmin(), func(c *gin.Context) { c.Status(204) })
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			ctx := context.WithValue(req.Context(), types.UserContextKey, &tc.user)
			ctx = types.WithPrincipal(ctx, types.Principal{Type: tc.principal, ID: "test-user"})
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req.WithContext(ctx))
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d", rec.Code, tc.want)
			}
		})
	}
}
