package router

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/Tencent/WeKnora/internal/enterpriseaccess"
	"github.com/Tencent/WeKnora/internal/middleware"
	"github.com/Tencent/WeKnora/internal/types"
)

func registerEnterpriseAccessRoutes(r *gin.RouterGroup, db *sql.DB, guards *rbacGuards) {
	organization := r.Group("/enterprise/organization", middleware.DenyAPIKeyPrincipal(), func(c *gin.Context) {
		if user, ok := types.UserIDFromContext(c.Request.Context()); !ok || types.IsSyntheticUserID(user) {
			c.AbortWithStatus(http.StatusForbidden)
		}
	})
	organization.GET("/overview", func(c *gin.Context) {
		ctx := c.Request.Context()
		actor, _ := types.UserIDFromContext(ctx)
		data, err := enterpriseaccess.GetOrganizationOverview(ctx, db, actor, time.Now(), types.IsSystemAdminFromContext(ctx))
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "could not load organization overview"})
			return
		}
		c.JSON(http.StatusOK, data)
	})
	organization.GET("/me", func(c *gin.Context) {
		actor, _ := types.UserIDFromContext(c.Request.Context())
		labels, err := enterpriseaccess.GetOwnIdentity(c.Request.Context(), db, actor, time.Now())
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "could not load identity"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"labels": labels})
	})
	organization.GET("/audit", func(c *gin.Context) {
		before := int64(0)
		if raw := c.Query("before"); raw != "" {
			var err error
			before, err = strconv.ParseInt(raw, 10, 64)
			if err != nil || before <= 0 {
				c.JSON(http.StatusBadRequest, gin.H{"error": "invalid cursor"})
				return
			}
		}
		actor, _ := types.UserIDFromContext(c.Request.Context())
		page, err := enterpriseaccess.ListOrganizationAudit(c.Request.Context(), db, actor, enterpriseaccess.AuditQuery{Before: before, UserID: c.Query("user_id"), Operation: c.Query("operation")}, time.Now(), types.IsSystemAdminFromContext(c.Request.Context()))
		if errors.Is(err, enterpriseaccess.ErrInvalidChange) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid audit query"})
			return
		}
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "could not load organization history"})
			return
		}
		c.JSON(http.StatusOK, page)
	})
	organization.GET("/groups/:kind/:id/members", func(c *gin.Context) {
		ctx := c.Request.Context()
		actor, _ := types.UserIDFromContext(ctx)
		members, err := enterpriseaccess.ListOrganizationGroupMembers(ctx, db, actor, c.Param("kind"), c.Param("id"),
			c.Query("after"), time.Now(), types.IsSystemAdminFromContext(ctx))
		switch {
		case errors.Is(err, enterpriseaccess.ErrOrganizationScope):
			c.JSON(http.StatusForbidden, gin.H{"error": "organization action outside delegated scope"})
		case errors.Is(err, enterpriseaccess.ErrInvalidChange):
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid group or cursor"})
		case err != nil:
			c.JSON(http.StatusInternalServerError, gin.H{"error": "could not load group members"})
		default:
			next := ""
			if len(members) > 50 {
				members = members[:50]
				next = members[49].ID
			}
			c.JSON(http.StatusOK, gin.H{"members": members, "next": next})
		}
	})
	organization.GET("/people", func(c *gin.Context) {
		ctx := c.Request.Context()
		actor, _ := types.UserIDFromContext(ctx)
		after := c.Query("after")
		if len(after) > 36 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid cursor"})
			return
		}
		people, err := enterpriseaccess.ListOrganizationPeople(ctx, db, actor, after, time.Now(), types.IsSystemAdminFromContext(ctx))
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "could not load organization directory"})
			return
		}
		next := ""
		if len(people) > 50 {
			people = people[:50]
			next = people[49].ID
		}
		c.JSON(http.StatusOK, gin.H{"people": people, "next": next})
	})
	organization.POST("/changes", func(c *gin.Context) {
		ctx := c.Request.Context()
		actor, _ := types.UserIDFromContext(ctx)
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
		var change enterpriseaccess.Change
		if err := c.ShouldBindJSON(&change); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid organization request"})
			return
		}
		revision, err := enterpriseaccess.ApplyOrganizationChange(ctx, db, actor, change, time.Now(), types.IsSystemAdminFromContext(ctx))
		switch {
		case errors.Is(err, enterpriseaccess.ErrOrganizationScope):
			c.JSON(http.StatusForbidden, gin.H{"error": "organization action outside delegated scope"})
		case errors.Is(err, enterpriseaccess.ErrInvalidChange):
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid organization change"})
		case errors.Is(err, enterpriseaccess.ErrNotInitialized):
			c.JSON(http.StatusConflict, gin.H{"error": "enterprise profile has not been initialized"})
		case err != nil:
			c.JSON(http.StatusInternalServerError, gin.H{"error": "could not apply organization change"})
		default:
			c.JSON(http.StatusOK, gin.H{"revision": revision})
		}
	})
	group := r.Group("/enterprise/access", middleware.DenyAPIKeyPrincipal(), guards.SystemAdmin())
	group.POST("/changes", func(c *gin.Context) {
		ctx := c.Request.Context()
		actor, ok := types.UserIDFromContext(ctx)
		if !ok || actor == "" {
			c.JSON(http.StatusForbidden, gin.H{"error": "authenticated administrator required"})
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
		var change enterpriseaccess.Change
		if err := c.ShouldBindJSON(&change); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid enterprise access request"})
			return
		}
		revision, err := enterpriseaccess.ApplyChange(ctx, db, actor, change, time.Now())
		switch {
		case errors.Is(err, enterpriseaccess.ErrInvalidChange):
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid enterprise access change"})
		case errors.Is(err, enterpriseaccess.ErrNotInitialized):
			c.JSON(http.StatusConflict, gin.H{"error": "enterprise profile has not been initialized"})
		case errors.Is(err, enterpriseaccess.ErrGrantExists):
			c.JSON(http.StatusConflict, gin.H{"error": "同一对象已有此操作的有效授权，请先核对现有授权"})
		case err != nil:
			c.JSON(http.StatusInternalServerError, gin.H{"error": "could not apply enterprise access change"})
		default:
			c.JSON(http.StatusOK, gin.H{"revision": revision})
		}
	})
	group.GET("/sources", func(c *gin.Context) {
		workspaceID, err := strconv.ParseUint(c.Query("workspace_id"), 10, 63)
		userID := c.Query("user_id")
		if err != nil || workspaceID == 0 || userID == "" || len(userID) > 36 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "valid user_id and workspace_id required"})
			return
		}
		sources, err := enterpriseaccess.LookupWorkspaceGrants(c.Request.Context(), db, userID, workspaceID,
			enterpriseaccess.Action(c.Query("action")), time.Now())
		switch {
		case errors.Is(err, enterpriseaccess.ErrUnknownAction):
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid action"})
		case err != nil:
			c.JSON(http.StatusInternalServerError, gin.H{"error": "could not resolve enterprise access"})
		default:
			c.JSON(http.StatusOK, gin.H{"sources": sources})
		}
	})
	group.GET("/grants", func(c *gin.Context) {
		workspaceID, err := strconv.ParseUint(c.Query("workspace_id"), 10, 63)
		after := c.Query("after")
		if err != nil || workspaceID == 0 || len(after) > 36 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid workspace or cursor"})
			return
		}
		grants, next, err := enterpriseaccess.ListWorkspaceGrants(c.Request.Context(), db, workspaceID, after, time.Now())
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "could not list workspace grants"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"grants": grants, "next": next})
	})
	group.GET("/subjects", func(c *gin.Context) {
		term := strings.TrimSpace(c.Query("q"))
		if len(term) > 255 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid search term"})
			return
		}
		options, err := enterpriseaccess.SearchSubjects(c.Request.Context(), db, c.Query("kind"), term)
		switch {
		case errors.Is(err, enterpriseaccess.ErrInvalidChange):
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid subject type"})
		case err != nil:
			c.JSON(http.StatusInternalServerError, gin.H{"error": "could not search subjects"})
		default:
			c.JSON(http.StatusOK, gin.H{"subjects": options})
		}
	})
}
