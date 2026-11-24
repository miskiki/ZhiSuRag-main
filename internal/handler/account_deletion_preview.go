package handler

import (
	"context"
	"errors"
	"net/http"

	"github.com/Tencent/WeKnora/internal/application/service"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/gin-gonic/gin"
)

func (h *SystemHandler) AdminAccountDeletionPreview(c *gin.Context) {
	ctx := c.Request.Context()
	if _, apiKey := types.TenantAPIKeyScopeFromContext(ctx); apiKey || !types.IsSystemAdminFromContext(ctx) {
		c.JSON(http.StatusForbidden, gin.H{"error": "System administrator required"})
		return
	}
	svc, ok := h.userSvc.(interface {
		AccountDeletionPreview(context.Context, string) (*types.AccountDeletionPreview, error)
	})
	if !ok {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Account deletion preview unavailable"})
		return
	}
	preview, err := svc.AccountDeletionPreview(ctx, c.Param("user_id"))
	if errors.Is(err, service.ErrAccountDeletionPreviewUnavailable) {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Account deletion preview unavailable"})
		return
	}
	if err != nil {
		h.adminUserError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, preview)
}
