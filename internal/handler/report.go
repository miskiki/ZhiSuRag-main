package handler

import (
	"context"
	"encoding/json"
	stderrors "errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/Tencent/WeKnora/internal/enterpriseaccess"
	"github.com/Tencent/WeKnora/internal/errors"
	"github.com/Tencent/WeKnora/internal/logger"
	"github.com/Tencent/WeKnora/internal/report/app"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"github.com/gin-gonic/gin"
)

// multipartMemory 是表单在内存中保留的上限，超出部分落临时文件。
// 业务材料常是几十兆的 Excel，全放内存没必要。
const multipartMemory = 32 << 20

// ReportService 是报告编排能力的抽象。
//
// 用接口而不是具体类型：handler 只负责 HTTP 语义，测试时用假实现就能
// 把参数校验、状态码、响应头单独验清楚，不必拉起整条生成链路。
type ReportService interface {
	Submit(ctx context.Context, tenantID uint64, req app.Request, materials []app.Material) (app.View, error)
	List(ctx context.Context, tenantID uint64) []app.View
	Get(ctx context.Context, tenantID uint64, id string) (app.View, error)
	Open(ctx context.Context, tenantID uint64, id, format string) (io.ReadCloser, app.Artifact, error)
	Templates() []string
	MaxMaterialBytes() int64
}

// ReportHandler 暴露分析报告的提交、查询与下载接口。
//
// 生成是后台任务：提交立即返回任务号，前端轮询详情。
type ReportHandler struct {
	svc       ReportService
	knowledge interfaces.KnowledgeService
	files     interfaces.FileService
}

// NewReportHandler 构造报告接口。
func NewReportHandler(
	svc ReportService, knowledge interfaces.KnowledgeService, files interfaces.FileService,
) *ReportHandler {
	return &ReportHandler{svc: svc, knowledge: knowledge, files: files}
}

// Create godoc
// @Summary      提交分析报告任务
// @Description  上传材料或指定知识库文件，异步生成 PDF / Word 报告
// @Tags         报告
// @Accept       multipart/form-data
// @Produce      json
// @Success      202  {object}  map[string]interface{}
// @Failure      400  {object}  errors.AppError
// @Failure      429  {object}  errors.AppError
// @Security     Bearer
// @Router       /reports [post]
func (h *ReportHandler) Create(c *gin.Context) {
	ctx := c.Request.Context()
	tenantID, ok := types.TenantIDFromContext(ctx)
	if !ok {
		c.Error(errors.NewUnauthorizedError("未登录"))
		return
	}

	// 请求体上限由编排层的材料上限派生：表单本身还有少量文本字段，
	// 留 8MB 余量。真正的逐文件校验在 Submit 里做。
	if h.svc != nil {
		// 多留 8MB 给表单文本字段与 multipart 边界。
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, h.svc.MaxMaterialBytes()+(8<<20))
	}

	req, materials, err := h.parseSubmit(ctx, c)
	if err != nil {
		h.fail(c, err)
		return
	}

	view, err := h.svc.Submit(ctx, tenantID, req, materials)
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"success": true, "data": view})
}

// List godoc
// @Summary      列出报告任务
// @Description  当前工作空间最近的任务，附带可用模板列表
// @Tags         报告
// @Produce      json
// @Success      200  {object}  map[string]interface{}
// @Security     Bearer
// @Router       /reports [get]
func (h *ReportHandler) List(c *gin.Context) {
	ctx := c.Request.Context()
	tenantID, ok := types.TenantIDFromContext(ctx)
	if !ok {
		c.Error(errors.NewUnauthorizedError("未登录"))
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data": gin.H{
			"items":     h.svc.List(ctx, tenantID),
			"templates": h.svc.Templates(),
		},
	})
}

// Get godoc
// @Summary      查询报告任务详情
// @Tags         报告
// @Produce      json
// @Success      200  {object}  map[string]interface{}
// @Failure      404  {object}  errors.AppError
// @Security     Bearer
// @Router       /reports/{id} [get]
func (h *ReportHandler) Get(c *gin.Context) {
	ctx := c.Request.Context()
	tenantID, ok := types.TenantIDFromContext(ctx)
	if !ok {
		c.Error(errors.NewUnauthorizedError("未登录"))
		return
	}
	if err := h.authorizeReportSources(ctx, tenantID, c.Param("id")); err != nil {
		h.fail(c, err)
		return
	}
	view, err := h.svc.Get(ctx, tenantID, c.Param("id"))
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": view})
}

func (h *ReportHandler) authorizeReportSources(ctx context.Context, tenantID uint64, id string) error {
	observe := enterpriseaccess.ResourceObserverFromContext(ctx)
	observation := enterpriseaccess.ResourceObservation{Stage: "report_linked_sources", Action: enterpriseaccess.ReadKnowledge}
	scoped, ok := h.svc.(interface {
		SourceIDs(context.Context, uint64, string) ([]string, error)
	})
	if !ok {
		if observe != nil {
			observation.Unknown = 1
			observe(ctx, observation)
		}
		return nil
	}
	ids, err := scoped.SourceIDs(ctx, tenantID, id)
	if err != nil {
		return err
	}
	for _, source := range ids {
		if h.knowledge == nil {
			return app.ErrNotFound
		}
		k, err := h.knowledge.GetKnowledgeByID(ctx, source)
		if err != nil || k == nil || k.TenantID != tenantID {
			return app.ErrNotFound
		}
		if observe != nil {
			observation.KnowledgeBases = append(observation.KnowledgeBases, enterpriseaccess.KnowledgeSource{
				WorkspaceID: k.TenantID, KnowledgeBaseID: k.KnowledgeBaseID,
			})
		}
	}
	if observe != nil {
		if len(ids) == 0 {
			observation.Unknown = 1
		}
		observe(ctx, observation)
	}
	return nil
}

func (h *ReportHandler) Retry(c *gin.Context) { h.changeTask(c, false) }
func (h *ReportHandler) Pause(c *gin.Context) { h.changeTask(c, true) }

func (h *ReportHandler) Chapters(c *gin.Context) {
	ctx := c.Request.Context()
	tenant, ok := types.TenantIDFromContext(ctx)
	if !ok {
		c.Error(errors.NewUnauthorizedError("未登录"))
		return
	}
	svc, ok := h.svc.(*app.Service)
	if !ok {
		h.fail(c, app.ErrNotFound)
		return
	}
	id := c.Param("id")
	if err := h.authorizeReportSources(ctx, tenant, id); err != nil {
		h.fail(c, err)
		return
	}
	if c.Request.Method == http.MethodPost {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 128<<10)
		var edit app.ChapterEdit
		if err := c.ShouldBindJSON(&edit); err != nil {
			c.Error(errors.NewBadRequestError("章节编辑参数无效或超过大小上限"))
			return
		}
		view, err := svc.EditChapter(ctx, tenant, id, edit)
		if err != nil {
			h.fail(c, err)
			return
		}
		c.JSON(http.StatusAccepted, gin.H{"success": true, "data": view})
		return
	}
	var index *int
	if q := c.Query("index"); q != "" {
		i, err := strconv.Atoi(q)
		if err != nil {
			c.Error(errors.NewBadRequestError("章节序号无效"))
			return
		}
		index = &i
	}
	view, err := svc.Chapters(ctx, tenant, id, index)
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": view})
}

func (h *ReportHandler) changeTask(c *gin.Context, pause bool) {
	ctx := c.Request.Context()
	tenant, ok := types.TenantIDFromContext(ctx)
	if !ok {
		c.Error(errors.NewUnauthorizedError("未登录"))
		return
	}
	svc, ok := h.svc.(*app.Service)
	if !ok {
		h.fail(c, app.ErrNotFound)
		return
	}
	id := c.Param("id")
	if err := h.authorizeReportSources(ctx, tenant, id); err != nil {
		h.fail(c, err)
		return
	}
	action := svc.Retry
	if pause {
		action = svc.Pause
	}
	view, err := action(ctx, tenant, id)
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"success": true, "data": view})
}

// Download godoc
// @Summary      下载报告产物
// @Tags         报告
// @Produce      application/octet-stream
// @Success      200  {file}  binary
// @Failure      404  {object}  errors.AppError
// @Security     Bearer
// @Router       /reports/{id}/download [get]
func (h *ReportHandler) Download(c *gin.Context) {
	ctx := c.Request.Context()
	tenantID, ok := types.TenantIDFromContext(ctx)
	if !ok {
		c.Error(errors.NewUnauthorizedError("未登录"))
		return
	}

	format := strings.ToLower(strings.TrimSpace(c.DefaultQuery("format", app.FormatPDF)))
	if err := h.authorizeReportSources(ctx, tenantID, c.Param("id")); err != nil {
		h.fail(c, err)
		return
	}
	var rc io.ReadCloser
	var art app.Artifact
	var err error
	if q := c.Query("revision"); q != "" {
		revision, parseErr := strconv.Atoi(q)
		svc, ok := h.svc.(*app.Service)
		if !ok || parseErr != nil || revision < 1 {
			c.Error(errors.NewBadRequestError("报告版本号无效"))
			return
		}
		rc, art, err = svc.OpenRevision(ctx, tenantID, c.Param("id"), format, revision)
	} else {
		rc, art, err = h.svc.Open(ctx, tenantID, c.Param("id"), format)
	}
	if err != nil {
		h.fail(c, err)
		return
	}
	defer func() { _ = rc.Close() }()

	if observe := enterpriseaccess.ResourceObserverFromContext(ctx); observe != nil {
		observe(ctx, enterpriseaccess.ResourceObservation{
			Stage: "report_artifact_delivery", Action: enterpriseaccess.ExportReport,
			SourceWorkspaces: []uint64{tenantID},
		})
	}

	c.Header("Cache-Control", "private, no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Type", contentType(format))
	c.Header("Content-Disposition", contentDisposition(art.Name))
	c.Header("Content-Length", strconv.FormatInt(art.Size, 10))
	c.Status(http.StatusOK)
	if _, err := io.Copy(c.Writer, rc); err != nil {
		// 响应头已发出，无法再改成错误码，只能记录后中断。
		logger.ErrorWithFields(ctx, err, map[string]interface{}{"report_id": c.Param("id")})
	}
}

// parseSubmit 解析 multipart 表单。
//
// 上传文件与知识库文件在编排层看来是同一种材料，区别只在这里：
// 前者读 multipart 流，后者从对象存储取。
func (h *ReportHandler) parseSubmit(ctx context.Context, c *gin.Context) (app.Request, []app.Material, error) {
	if err := c.Request.ParseMultipartForm(multipartMemory); err != nil {
		return app.Request{}, nil, &app.ValidationError{
			Msg: fmt.Sprintf("材料上传失败：%v", err),
		}
	}
	form := c.Request.MultipartForm
	if form == nil {
		return app.Request{}, nil, &app.ValidationError{Msg: "请使用 multipart/form-data 提交"}
	}

	req := app.Request{
		TemplateID: field(form, "template_id"),
		Title:      field(form, "title"),
		Period:     field(form, "period"),
		Region:     field(form, "region"),
		Publisher:  field(form, "publisher"),
		DataCutoff: field(form, "data_cutoff"),
		Formats:    splitList(field(form, "formats")),
	}

	materials := make([]app.Material, 0, len(form.File["files"]))
	for _, fh := range form.File["files"] {
		fh := fh
		materials = append(materials, app.Material{
			Name: fh.Filename,
			Size: fh.Size,
			Open: func() (io.ReadCloser, error) { return fh.Open() },
		})
	}

	ids, err := parseIDList(field(form, "knowledge_ids"))
	if err != nil {
		return app.Request{}, nil, &app.ValidationError{Msg: err.Error()}
	}
	if len(ids) > 0 {
		fromKB, err := h.knowledgeMaterials(ctx, ids)
		if err != nil {
			return app.Request{}, nil, err
		}
		materials = append(materials, fromKB...)
	}
	return req, materials, nil
}

// knowledgeMaterials 把知识库文件包装成材料。
func (h *ReportHandler) knowledgeMaterials(ctx context.Context, ids []string) ([]app.Material, error) {
	if h.knowledge == nil || h.files == nil {
		return nil, &app.ValidationError{Msg: "当前部署未配置文件存储，无法读取知识库材料"}
	}
	out := make([]app.Material, 0, len(ids))
	for _, id := range ids {
		k, err := h.knowledge.GetKnowledgeByID(ctx, id)
		if err != nil || k == nil {
			return nil, &app.ValidationError{Msg: fmt.Sprintf("知识库文件 %s 不存在或无权访问", id)}
		}
		if strings.TrimSpace(k.FilePath) == "" {
			return nil, &app.ValidationError{Msg: fmt.Sprintf("「%s」不是可下载的文件，无法作为报告材料", k.FileName)}
		}
		out = append(out, app.Material{
			Name: k.FileName,
			Size: k.FileSize,
			Open: func() (io.ReadCloser, error) {
				reader, _, err := h.knowledge.GetKnowledgeFile(ctx, id)
				return reader, err
			},
		})
	}
	return out, nil
}

// fail 把编排层错误翻译成 HTTP 语义。
func (h *ReportHandler) fail(c *gin.Context, err error) {
	ctx := c.Request.Context()
	var ve *app.ValidationError
	switch {
	case stderrors.Is(err, app.ErrRevisionConflict):
		c.JSON(http.StatusConflict, gin.H{"success": false, "message": err.Error(), "error": err.Error()})
	case stderrors.As(err, &ve):
		c.Error(errors.NewBadRequestError(ve.Msg))
	case stderrors.Is(err, app.ErrNotFound), stderrors.Is(err, app.ErrNoArtifact):
		// 不存在与不属于该租户统一按 404 处理，避免任务号被探测。
		c.Error(errors.NewNotFoundError("报告任务或产物不存在"))
	case stderrors.Is(err, app.ErrQueueFull):
		c.Error(errors.NewTooManyRequestsError(err.Error()))
	case stderrors.Is(err, app.ErrClosed):
		c.Error(errors.NewServiceUnavailableError(err.Error()))
	default:
		logger.ErrorWithFields(ctx, err, nil)
		c.Error(errors.NewInternalServerError(err.Error()))
	}
}

func field(form *multipart.Form, name string) string {
	if form == nil {
		return ""
	}
	if v, ok := form.Value[name]; ok && len(v) > 0 {
		return strings.TrimSpace(v[0])
	}
	return ""
}

func splitList(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == ' ' || r == '，' })
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// parseIDList 接受 JSON 数组或逗号分隔两种写法：前端用前者，
// 手工调接口用后者更省事。
//
// 以 [ 开头却解析不了时直接报错：按逗号切会把 "[abc" 这种残片当成文件 ID，
// 后面只会得到一句"知识库文件不存在"，真正的原因反而被盖住。
func parseIDList(raw string) ([]string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	if strings.HasPrefix(raw, "[") {
		var ids []string
		if err := json.Unmarshal([]byte(raw), &ids); err != nil {
			return nil, fmt.Errorf("knowledge_ids 不是合法的 JSON 数组")
		}
		out := make([]string, 0, len(ids))
		for _, id := range ids {
			if id = strings.TrimSpace(id); id != "" {
				out = append(out, id)
			}
		}
		return out, nil
	}
	return splitList(raw), nil
}

func contentType(format string) string {
	if format == app.FormatPDF {
		return "application/pdf"
	}
	return "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
}

// contentDisposition 生成兼容中文名的下载头。
//
// 只给 filename 时，含中文的文件名在部分浏览器上会变成乱码；RFC 5987 的
// filename* 用百分号编码传 UTF-8，两个都给，旧客户端仍能拿到 ASCII 回退名。
func contentDisposition(name string) string {
	ascii := strings.Map(func(r rune) rune {
		if r < 0x20 || r > 0x7e || r == '"' || r == '\\' {
			return '_'
		}
		return r
	}, name)
	return fmt.Sprintf(`attachment; filename="%s"; filename*=UTF-8''%s`,
		ascii, url.PathEscape(name))
}
