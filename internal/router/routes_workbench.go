package router

import (
	"github.com/Tencent/WeKnora/internal/handler"
	"github.com/gin-gonic/gin"
)

// RegisterWorkbenchRoutes mounts the tenant-scoped dashboard aggregate.
// Viewer is the right floor: every workspace member may see the overview,
// while member-management events are filtered inside the service by role.
func RegisterWorkbenchRoutes(
	r *gin.RouterGroup, workbenchHandler *handler.WorkbenchHandler, g *rbacGuards,
) {
	if workbenchHandler == nil {
		return
	}
	r.GET("/workbench", g.Viewer(), workbenchHandler.GetWorkbench)
}
