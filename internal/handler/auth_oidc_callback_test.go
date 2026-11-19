package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	secutils "github.com/Tencent/WeKnora/internal/utils"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type oidcCallbackTestService struct {
	interfaces.UserService
	nonce string
}

func (s *oidcCallbackTestService) LoginWithOIDC(_ context.Context, _, _, nonce string, _ types.TenantProvisioningMode) (*types.OIDCCallbackResponse, error) {
	s.nonce = nonce
	return &types.OIDCCallbackResponse{Success: true, Token: "access-test-value", RefreshToken: "refresh-test-value"}, nil
}

func TestOIDCCallbackStoresSessionWithoutURLCredentials(t *testing.T) {
	const callback = "https://app.example/api/v1/auth/oidc/callback"
	svc := &oidcCallbackTestService{}
	h := &AuthHandler{userService: svc}
	r := gin.New()
	r.GET("/api/v1/auth/oidc/callback", h.OIDCRedirectCallback)

	state, err := secutils.SignOIDCState(&secutils.OIDCStatePayload{Nonce: "test-nonce", RedirectURI: callback})
	require.NoError(t, err)
	query := url.Values{"state": {state}, "code": {"test-code"}}
	req := httptest.NewRequest(http.MethodGet, callback+"?"+query.Encode(), nil)
	req.AddCookie(&http.Cookie{Name: oidcNonceCookieName, Value: "test-nonce"})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusFound, w.Code)
	require.Equal(t, "/#oidc_complete=1", w.Header().Get("Location"))
	require.Equal(t, "test-nonce", svc.nonce)
	require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
	var found bool
	for _, cookie := range w.Result().Cookies() {
		if cookie.Name == secureBrowserRefreshCookie {
			found = true
			require.True(t, cookie.HttpOnly && cookie.Secure)
			require.Equal(t, "refresh-test-value", cookie.Value)
		}
	}
	require.True(t, found)
	require.NotContains(t, w.Body.String(), "access-test-value")
	require.NotContains(t, w.Body.String(), "refresh-test-value")
}
