package middleware

import (
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
)

const BrowserSessionHeader = "X-Zhishu-Browser-Session"

// BrowserSessionOrigin protects cookie issuance and consumption. Browser
// requests must opt in and originate from the same externally visible host.
func BrowserSessionOrigin(c *gin.Context) {
	if c.GetHeader(BrowserSessionHeader) != "1" {
		c.Next()
		return
	}
	raw := c.GetHeader("Origin")
	origin, err := url.Parse(raw)
	if err != nil || origin.User != nil || origin.Host == "" ||
		!strings.EqualFold(origin.Host, c.Request.Host) ||
		raw != origin.Scheme+"://"+origin.Host {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"message": "Browser session origin rejected"})
		return
	}

	if !setBrowserSessionOrigin(c, origin) {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"message": "Browser sessions require HTTPS"})
		return
	}
	c.Next()
}

// BrowserSessionOIDCCallback enables cookie issuance only after the caller
// has authenticated the OIDC state and its browser-binding nonce.
func BrowserSessionOIDCCallback(c *gin.Context, redirectURI string) bool {
	uri, err := url.Parse(redirectURI)
	return err == nil && uri.User == nil && uri.Path == "/api/v1/auth/oidc/callback" &&
		uri.RawQuery == "" && uri.Fragment == "" && strings.EqualFold(uri.Host, c.Request.Host) &&
		setBrowserSessionOrigin(c, uri)
}

func setBrowserSessionOrigin(c *gin.Context, origin *url.URL) bool {
	secure := origin.Scheme == "https"
	host := origin.Hostname()
	ip := net.ParseIP(host)
	loopback := strings.EqualFold(host, "localhost") || (ip != nil && ip.IsLoopback())
	if !secure && (origin.Scheme != "http" || !loopback || c.Request.TLS != nil) {
		return false
	}
	c.Set(browserSessionKey, secure)
	return true
}

const browserSessionKey = "zhishu.browser_session_secure"

// BrowserSession reports whether an origin-validated request opted in.
func BrowserSession(c *gin.Context) (enabled, secure bool) {
	value, enabled := c.Get(browserSessionKey)
	return enabled, enabled && value == true
}
