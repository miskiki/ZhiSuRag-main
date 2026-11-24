package handler

import (
	"context"
	"net/http"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/gin-gonic/gin"
)

type accountAdministration interface {
	SetAccountAdmin(context.Context, string, bool) error
	RecordAccountActivity(context.Context, string) error
	AccountOverview(context.Context) (types.AccountOverview, error)
	ResetDelegatedAccountPassword(context.Context, string, string) error
}

func (h *SystemHandler) accountAdministration(c *gin.Context) (accountAdministration, bool) {
	svc, ok := h.userSvc.(accountAdministration)
	if !ok {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Account administration unavailable"})
	}
	return svc, ok
}

func (h *SystemHandler) SetAccountAdmin(c *gin.Context) {
	svc, ok := h.accountAdministration(c)
	if !ok {
		return
	}
	var request struct {
		Enabled *bool `json:"enabled" binding:"required"`
	}
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "An enabled value is required"})
		return
	}
	ctx := c.Request.Context()
	user, err := h.userSvc.GetUserByID(ctx, c.Param("user_id"))
	if err != nil {
		h.adminUserError(c, err)
		return
	}
	if user.IsSystemAdmin {
		c.JSON(http.StatusForbidden, gin.H{"error": "Super administrator roles cannot be changed here"})
		return
	}
	if err := svc.SetAccountAdmin(ctx, user.ID, *request.Enabled); err != nil {
		h.adminUserError(c, err)
		return
	}
	h.emitAdminAudit(ctx, types.AuditActionSystemUserUpdated, user, map[string]any{
		"is_account_admin_before": user.IsAccountAdmin,
		"is_account_admin_after":  *request.Enabled,
	})
	c.Status(http.StatusNoContent)
}

func (h *SystemHandler) AccountOverview(c *gin.Context) {
	svc, ok := h.accountAdministration(c)
	if !ok {
		return
	}
	overview, err := svc.AccountOverview(c.Request.Context())
	if err != nil {
		h.adminUserError(c, err)
		return
	}
	c.JSON(http.StatusOK, overview)
}

func (h *SystemHandler) RecordAccountActivity(c *gin.Context) {
	ctx := c.Request.Context()
	principal, _ := types.PrincipalFromContext(ctx)
	if principal.Type != types.PrincipalWebUser {
		c.AbortWithStatus(http.StatusForbidden)
		return
	}
	svc, ok := h.accountAdministration(c)
	if !ok {
		return
	}
	if err := svc.RecordAccountActivity(ctx, principal.ID); err != nil {
		h.adminUserError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
