package handler

import (
	"net/http"
	"time"

	"github.com/Tencent/WeKnora/internal/handler/dto"
	"github.com/Tencent/WeKnora/internal/middleware"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/gin-gonic/gin"
)

const browserRefreshCookie = "zhishu_refresh"
const secureBrowserRefreshCookie = "__Host-zhishu_refresh"

func browserRefreshToken(c *gin.Context) string {
	enabled, secure := middleware.BrowserSession(c)
	if !enabled {
		return ""
	}
	name := browserRefreshCookie
	if secure {
		name = secureBrowserRefreshCookie
	}
	token, _ := c.Cookie(name)
	return token
}

func setBrowserRefreshCookie(c *gin.Context, token string, maxAge int) bool {
	enabled, secure := middleware.BrowserSession(c)
	if !enabled {
		return false
	}
	name, path := browserRefreshCookie, "/api/v1/auth"
	if secure {
		name, path = secureBrowserRefreshCookie, "/"
	}
	http.SetCookie(c.Writer, &http.Cookie{
		Name: name, Value: token, Path: path,
		MaxAge: maxAge, Secure: secure, HttpOnly: true, SameSite: http.SameSiteStrictMode,
	})
	return true
}

func persistBrowserRefresh(c *gin.Context, token string) bool {
	c.Header("Cache-Control", "no-store")
	return setBrowserRefreshCookie(c, token, int((7*24*time.Hour)/time.Second))
}

func writeLoginResponse(c *gin.Context, status int, response *types.LoginResponse) {
	body := dto.NewAuthLoginResponse(response)
	if body.Success && body.RefreshToken != "" && persistBrowserRefresh(c, body.RefreshToken) {
		body.RefreshToken = ""
	}
	c.JSON(status, body)
}
