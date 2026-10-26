package handler

import (
	"net/http"

	"github.com/Tencent/WeKnora/internal/errors"
	"github.com/Tencent/WeKnora/internal/logger"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"github.com/gin-gonic/gin"
)

// WorkbenchHandler serves the dashboard aggregate. The payload is fully
// tenant-scoped; the route only needs the standard Viewer guard.
type WorkbenchHandler struct {
	service interfaces.WorkbenchService
}

// NewWorkbenchHandler wires the workbench aggregate into the router.
func NewWorkbenchHandler(service interfaces.WorkbenchService) *WorkbenchHandler {
	return &WorkbenchHandler{service: service}
}

// GetWorkbench godoc
// @Summary      获取工作台聚合数据
// @Description  当前工作空间的统计、最近知识库、推荐智能体与空间动态
// @Tags         工作台
// @Produce      json
// @Success      200  {object}  map[string]interface{}  "工作台数据"
// @Failure      500  {object}  errors.AppError         "服务错误"
// @Security     Bearer
// @Router       /workbench [get]
func (h *WorkbenchHandler) GetWorkbench(c *gin.Context) {
	ctx := c.Request.Context()

	data, err := h.service.GetWorkbench(ctx)
	if err != nil {
		logger.ErrorWithFields(ctx, err, nil)
		c.Error(errors.NewInternalServerError(err.Error()))
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    data,
	})
}
