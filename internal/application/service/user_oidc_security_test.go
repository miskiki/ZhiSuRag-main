package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Tencent/WeKnora/internal/config"
	secutils "github.com/Tencent/WeKnora/internal/utils"
)

func withOIDCSSRFWhitelist(t *testing.T, raw string) {
	t.Helper()
	t.Setenv("SSRF_WHITELIST", raw)
	secutils.ResetSSRFWhitelistForTest()
	t.Cleanup(secutils.ResetSSRFWhitelistForTest)
}

func TestOIDCRejectsInternalTokenEndpoint(t *testing.T) {
	withOIDCSSRFWhitelist(t, "1.1.1.1")
	cfg := &config.OIDCAuthConfig{
		IssuerURL:             "https://idp.example",
		AuthorizationEndpoint: "https://1.1.1.1/authorize",
		TokenEndpoint:         "https://169.254.169.254/latest/meta-data/",
	}
	err := validateOIDCEndpoints(cfg)
	if err == nil || !strings.Contains(err.Error(), "OIDC token endpoint failed SSRF validation") {
		t.Fatalf("validateOIDCEndpoints error = %v, want token SSRF validation failure", err)
	}
}

func TestOIDCTokenExchangeRejectsRedirects(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "https://idp.example/redirect", nil)
	if err := newOIDCHTTPClient().CheckRedirect(req, nil); err != http.ErrUseLastResponse {
		t.Fatalf("redirect policy = %v, want no redirects", err)
	}
}

func TestOIDCErrorsDoNotEchoSecrets(t *testing.T) {
	withOIDCSSRFWhitelist(t, "127.0.0.1")

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte("client-secret bearer-token"))
	}))
	defer server.Close()

	svc := &userService{}
	cfg := &config.OIDCAuthConfig{TokenEndpoint: server.URL, ClientID: "client-id", ClientSecret: "client-secret"}
	_, err := svc.exchangeOIDCCode(context.Background(), cfg, "code", "https://app.example/callback")
	if err == nil {
		t.Fatalf("exchangeOIDCCode returned nil error")
	}
	if strings.Contains(err.Error(), "client-secret") {
		t.Fatalf("exchangeOIDCCode error leaked secret: %v", err)
	}

	_, err = svc.fetchOIDCUserInfo(context.Background(), server.URL, "bearer-token")
	if err == nil {
		t.Fatalf("fetchOIDCUserInfo returned nil error")
	}
	if strings.Contains(err.Error(), "bearer-token") {
		t.Fatalf("fetchOIDCUserInfo error leaked bearer token: %v", err)
	}
}
