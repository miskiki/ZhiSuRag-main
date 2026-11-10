package handler

import (
	"context"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/Tencent/WeKnora/internal/application/repository"
	"github.com/Tencent/WeKnora/internal/config"
	"github.com/Tencent/WeKnora/internal/enterpriseaccess"
	reportexport "github.com/Tencent/WeKnora/internal/report/export"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type reportDocumentStore interface {
	ResolveSnapshot(context.Context, string, *int) (types.ReportContent, error)
	SaveVersion(context.Context, string, int, string, string) (types.ReportContent, error)
	List(context.Context, int, int) ([]types.ReportContent, int64, error)
	Versions(context.Context, string) ([]types.ReportContent, error)
}

type ReportDocumentHandler struct {
	repo                       reportDocumentStore
	referenceDir, pdfConverter string
}

func NewReportDocumentHandler(repo *repository.ReportRepository) *ReportDocumentHandler {
	return &ReportDocumentHandler{repo: repo}
}

func NewConfiguredReportDocumentHandler(repo *repository.ReportRepository, cfg *config.Config) *ReportDocumentHandler {
	h := NewReportDocumentHandler(repo)
	if cfg.Report != nil {
		h.referenceDir = cfg.Report.ReferenceDir
		h.pdfConverter = cfg.Report.PDFConverter
	}
	return h
}

func reportDocumentError(c *gin.Context, err error) {
	code := http.StatusInternalServerError
	message := "报告操作失败，请重试"
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		code = http.StatusNotFound
		message = "报告不存在或无权访问"
	case errors.Is(err, repository.ErrReportConflict):
		code = http.StatusConflict
		message = err.Error()
	case errors.Is(err, types.ErrInvalidReport):
		code = http.StatusBadRequest
		message = err.Error()
	}
	c.JSON(code, gin.H{"success": false, "message": message, "error": message})
}
func (h *ReportDocumentHandler) Get(c *gin.Context) {
	revision, err := reportRevision(c)
	if err != nil {
		c.JSON(400, gin.H{"success": false, "message": err.Error()})
		return
	}
	content, err := h.repo.ResolveSnapshot(c.Request.Context(), c.Param("message_id"), revision)
	if err != nil {
		reportDocumentError(c, err)
		return
	}
	c.JSON(200, gin.H{"success": true, "data": content})
}
func (h *ReportDocumentHandler) Save(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	var req struct {
		BaseRevision int    `json:"base_revision"`
		Title        string `json:"title"`
		BodyMarkdown string `json:"body_markdown"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.BaseRevision < 1 {
		c.JSON(400, gin.H{"success": false, "message": "报告保存参数无效"})
		return
	}
	content, err := h.repo.SaveVersion(c.Request.Context(), c.Param("message_id"), req.BaseRevision, req.Title, req.BodyMarkdown)
	if err != nil {
		reportDocumentError(c, err)
		return
	}
	c.JSON(200, gin.H{"success": true, "data": content})
}
func reportRevision(c *gin.Context) (*int, error) {
	raw, exists := c.GetQuery("revision")
	if !exists {
		return nil, nil
	}
	revision, err := strconv.Atoi(raw)
	if err != nil || revision < 1 {
		return nil, fmt.Errorf("报告版本必须为正整数")
	}
	return &revision, nil
}
func (h *ReportDocumentHandler) Export(c *gin.Context) {
	format := c.Query("format")
	if format != "docx" && format != "pdf" {
		c.JSON(400, gin.H{"success": false, "message": "仅支持 Word 或 PDF 导出"})
		return
	}
	revision, err := reportRevision(c)
	if err != nil {
		c.JSON(400, gin.H{"success": false, "message": err.Error()})
		return
	}
	content, err := h.repo.ResolveSnapshot(c.Request.Context(), c.Param("message_id"), revision)
	if err != nil {
		reportDocumentError(c, err)
		return
	}
	body, err := reportexport.RenderWithMasters(c.Request.Context(), content.Title, content.BodyMarkdown, format, content.TemplateID, h.referenceDir, h.pdfConverter)
	if err != nil {
		c.JSON(422, gin.H{"success": false, "message": err.Error(), "error": err.Error()})
		return
	}
	ctx := c.Request.Context()
	if observe := enterpriseaccess.ResourceObserverFromContext(ctx); observe != nil {
		workspace, _ := types.TenantIDFromContext(ctx)
		// The saved snapshot authorizes ownership of the report, but does
		// not persist verified source dependencies per revision.
		observe(ctx, enterpriseaccess.ResourceObservation{
			Stage: "saved_report_delivery", Action: enterpriseaccess.ExportReport,
			SourceWorkspaces: []uint64{workspace}, Unknown: 1,
		})
	}
	name := strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, content.Title)
	name = strings.Trim(name, " .")
	if name == "" {
		name = "报告"
	}
	name += "." + format
	c.Header("Content-Disposition", "attachment; filename=report."+format+"; filename*=UTF-8''"+url.PathEscape(name))
	c.Header("Cache-Control", "private, no-store")
	c.Header("X-Report-Revision", strconv.Itoa(content.Revision))
	mimeType := mime.TypeByExtension("." + format)
	if format == "docx" {
		mimeType = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	}
	if format == "pdf" {
		mimeType = "application/pdf"
	}
	c.Data(200, mimeType, body)
}
func (h *ReportDocumentHandler) List(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	items, total, err := h.repo.List(c.Request.Context(), page, size)
	if err != nil {
		reportDocumentError(c, err)
		return
	}
	c.JSON(200, gin.H{"success": true, "data": gin.H{"items": items, "total": total}})
}
func (h *ReportDocumentHandler) Versions(c *gin.Context) {
	items, err := h.repo.Versions(c.Request.Context(), c.Param("id"))
	if err != nil {
		reportDocumentError(c, err)
		return
	}
	c.JSON(200, gin.H{"success": true, "data": items})
}
