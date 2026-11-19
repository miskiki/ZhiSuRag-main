package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Tencent/WeKnora/internal/middleware"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestBrowserSessionRefreshCookie(t *testing.T) {
	r := gin.New()
	r.POST("/login", middleware.BrowserSessionOrigin, func(c *gin.Context) {
		writeLoginResponse(c, http.StatusOK, &types.LoginResponse{
			Success: true, Token: "access", RefreshToken: "refresh",
		})
	})
	for _, tc := range []struct {
		name, host, origin, header, cookieName string
		status                                 int
	}{
		{"https", "company.example", "https://company.example", "1", "__Host-zhishu_refresh", 200},
		{"loopback", "127.0.0.1:62539", "http://127.0.0.1:62539", "1", "zhishu_refresh", 200},
		{"port mismatch", "127.0.0.1:62539", "http://127.0.0.1:4000", "1", "", 403},
		{"different host", "company.example", "https://other.company.example", "1", "", 403},
		{"no origin", "company.example", "", "1", "", 403},
		{"insecure domain", "company.example", "http://company.example", "1", "", 403},
		{"CLI", "company.example", "", "", "", 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "http://"+tc.host+"/login", strings.NewReader("{}"))
			req.Header.Set("Origin", tc.origin)
			req.Header.Set(middleware.BrowserSessionHeader, tc.header)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			require.Equal(t, tc.status, w.Code)
			cookies := w.Result().Cookies()
			if tc.cookieName == "" {
				require.Empty(t, cookies)
				if tc.status == 200 {
					require.Contains(t, w.Body.String(), `"refresh_token":"refresh"`)
				}
				return
			}
			require.Len(t, cookies, 1)
			cookie := cookies[0]
			require.Equal(t, tc.cookieName, cookie.Name)
			require.Equal(t, "refresh", cookie.Value)
			require.True(t, cookie.HttpOnly)
			require.Equal(t, http.SameSiteStrictMode, cookie.SameSite)
			require.Empty(t, cookie.Domain)
			require.Equal(t, strings.HasPrefix(tc.origin, "https:"), cookie.Secure)
			if cookie.Secure {
				require.Equal(t, "/", cookie.Path)
			} else {
				require.Equal(t, "/api/v1/auth", cookie.Path)
			}
			require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
			var body map[string]any
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
			require.Equal(t, "access", body["token"])
			require.NotContains(t, body, "refresh_token")
		})
	}
}
