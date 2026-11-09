package router

import (
	"github.com/Tencent/WeKnora/internal/handler"
	"github.com/gin-gonic/gin"
)

// RegisterReportRoutes 挂载分析报告接口。
//
// 未开启报告能力时 handler 为 nil，整个前缀都不注册。相比返回"功能未开启"，
// 404 更符合"这套部署没有这个能力"的语义——前端靠能力探测隐藏入口。
func RegisterReportRoutes(r *gin.RouterGroup, h *handler.ReportHandler, g *rbacGuards) {
	if h == nil {
		return
	}
	reports := g.apiKeyGroup(r.Group("/reports"), apiKeyFullAccess())
	{
		// 查看任务与下载产物是只读动作，工作空间成员都可以。
		reports.GET("", g.Viewer(), h.List)
		reports.GET("/:id", g.Viewer(), h.Get)
		reports.GET("/:id/download", g.Viewer(), h.Download)
		reports.GET("/:id/chapters", g.Viewer(), h.Chapters)

		// 发起生成会占用模型与队列，提到 Contributor 门槛，
		// 避免只读成员把队列打满。
		reports.POST("", g.Contributor(), h.Create)
		reports.POST("/:id/retry", g.Contributor(), h.Retry)
		reports.POST("/:id/pause", g.Contributor(), h.Pause)
		reports.POST("/:id/chapters", g.Contributor(), h.Chapters)
	}
}

// Saved chat reports have no dependency on the legacy background generation queue.
func RegisterReportDocumentRoutes(r *gin.RouterGroup, h *handler.ReportDocumentHandler, g *rbacGuards) {
	if h == nil {
		return
	}
	reports := g.apiKeyGroup(r.Group("/report-documents"), apiKeyFullAccess())
	reports.GET("", g.Viewer(), h.List)
	reports.GET("/by-message/:message_id", g.Viewer(), h.Get)
	reports.POST("/by-message/:message_id/versions", g.Contributor(), h.Save)
	reports.GET("/by-message/:message_id/export", g.Viewer(), h.Export)
	reports.GET("/:id/versions", g.Viewer(), h.Versions)
}
