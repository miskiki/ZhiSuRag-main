package middleware

import (
	"net/http"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/gin-gonic/gin"
)

// RequireAccountAdmin authorizes only human callers for delegated account operations.
func RequireAccountAdmin() gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx := c.Request.Context()
		principal, _ := types.PrincipalFromContext(ctx)
		user, _ := ctx.Value(types.UserContextKey).(*types.User)
		if principal.Type != types.PrincipalWebUser || user == nil || (!user.IsSystemAdmin && !user.IsAccountAdmin) {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "Account administrator required"})
			return
		}
		c.Next()
	}
}
