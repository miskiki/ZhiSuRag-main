package handler

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Tencent/WeKnora/internal/middleware"
	"github.com/Tencent/WeKnora/internal/report/app"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/gin-gonic/gin"
)

// stubReportService 记录调用参数，便于断言 handler 把请求翻译对了。
type stubReportService struct {
	submitFn func(ctx context.Context, tenantID uint64, req app.Request, mats []app.Material) (app.View, error)
	getFn    func(ctx context.Context, tenantID uint64, id string) (app.View, error)
	openFn   func(ctx context.Context, tenantID uint64, id, format string) (io.ReadCloser, app.Artifact, error)

	gotTenant   uint64
	gotReq      app.Request
	gotMaterial []app.Material
}

func (s *stubReportService) Submit(
	ctx context.Context, tenantID uint64, req app.Request, mats []app.Material,
) (app.View, error) {
	s.gotTenant, s.gotReq, s.gotMaterial = tenantID, req, mats
	if s.submitFn != nil {
		return s.submitFn(ctx, tenantID, req, mats)
	}
	return app.View{ID: "rep_x", Status: app.StatusQueued}, nil
}

func (s *stubReportService) List(_ context.Context, _ uint64) []app.View { return nil }

func (s *stubReportService) Get(ctx context.Context, tenantID uint64, id string) (app.View, error) {
	if s.getFn != nil {
		return s.getFn(ctx, tenantID, id)
	}
	return app.View{ID: id}, nil
}

func (s *stubReportService) Open(
	ctx context.Context, tenantID uint64, id, format string,
) (io.ReadCloser, app.Artifact, error) {
	if s.openFn != nil {
		return s.openFn(ctx, tenantID, id, format)
	}
	return io.NopCloser(strings.NewReader("PDF")), app.Artifact{Name: "报告.pdf", Size: 3}, nil
}

func (s *stubReportService) Templates() []string     { return []string{"monitoring"} }
func (s *stubReportService) MaxMaterialBytes() int64 { return 1 << 20 }

func newReportEngine(h *ReportHandler, tenant uint64) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(middleware.ErrorHandler())
	// 认证中间件在真实链路里注入租户；这里直接塞进上下文。
	r.Use(func(c *gin.Context) {
		if tenant != 0 {
			c.Request = c.Request.WithContext(
				context.WithValue(c.Request.Context(), types.TenantIDContextKey, tenant))
		}
		c.Next()
	})
	r.POST("/reports", h.Create)
	r.GET("/reports", h.List)
	r.GET("/reports/:id", h.Get)
	r.GET("/reports/:id/download", h.Download)
	return r
}

func multipartRequest(t *testing.T, fields map[string]string, files map[string]string) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for k, v := range fields {
		if err := w.WriteField(k, v); err != nil {
			t.Fatal(err)
		}
	}
	for name, content := range files {
		fw, err := w.CreateFormFile("files", name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := fw.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/reports", &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	return req
}

func TestReportCreateAcceptsMultipart(t *testing.T) {
	svc := &stubReportService{}
	engine := newReportEngine(NewReportHandler(svc, nil, nil), 42)

	req := multipartRequest(t,
		map[string]string{
			"template_id": "monitoring",
			"title":       "2026年第31期周监测分析报告",
			"formats":     "pdf,docx",
		},
		map[string]string{"材料.xlsx": "col1,col2\n1,2\n"},
	)
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, req)

	if w.Code != http.StatusAccepted {
		t.Fatalf("状态码 = %d，应为 202，响应: %s", w.Code, w.Body.String())
	}
	if svc.gotTenant != 42 {
		t.Errorf("租户 = %d，应为 42", svc.gotTenant)
	}
	if svc.gotReq.TemplateID != "monitoring" || svc.gotReq.Title == "" {
		t.Errorf("请求翻译错误: %+v", svc.gotReq)
	}
	if len(svc.gotReq.Formats) != 2 {
		t.Errorf("格式解析错误: %v", svc.gotReq.Formats)
	}
	if len(svc.gotMaterial) != 1 {
		t.Fatalf("材料数量 = %d", len(svc.gotMaterial))
	}

	// 上传内容必须能被编排层读到——这里决定成文有没有数据。
	rc, err := svc.gotMaterial[0].Open()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rc.Close() }()
	body, _ := io.ReadAll(rc)
	if !strings.Contains(string(body), "col1") {
		t.Errorf("材料内容 = %q", body)
	}
}

func TestReportCreateMapsServiceErrors(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want int
	}{
		{"参数错误", &app.ValidationError{Msg: "缺少报告标题"}, http.StatusBadRequest},
		{"队列已满", app.ErrQueueFull, http.StatusTooManyRequests},
		{"任务不存在", app.ErrNotFound, http.StatusNotFound},
		{"服务关闭", app.ErrClosed, http.StatusServiceUnavailable},
		{"内部错误", errors.New("boom"), http.StatusInternalServerError},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			svc := &stubReportService{submitFn: func(
				context.Context, uint64, app.Request, []app.Material,
			) (app.View, error) {
				return app.View{}, c.err
			}}
			engine := newReportEngine(NewReportHandler(svc, nil, nil), 1)

			w := httptest.NewRecorder()
			engine.ServeHTTP(w, multipartRequest(t,
				map[string]string{"template_id": "monitoring", "title": "t"},
				map[string]string{"a.xlsx": "x"}))

			if w.Code != c.want {
				t.Errorf("状态码 = %d，应为 %d，响应: %s", w.Code, c.want, w.Body.String())
			}
		})
	}
}

func TestReportCreateWithoutTenant(t *testing.T) {
	svc := &stubReportService{}
	engine := newReportEngine(NewReportHandler(svc, nil, nil), 0)

	w := httptest.NewRecorder()
	engine.ServeHTTP(w, multipartRequest(t,
		map[string]string{"template_id": "monitoring", "title": "t"},
		map[string]string{"a.xlsx": "x"}))

	if w.Code != http.StatusUnauthorized {
		t.Errorf("未认证应返回 401，实际 %d", w.Code)
	}
}

func TestReportDownloadHeaders(t *testing.T) {
	svc := &stubReportService{openFn: func(
		_ context.Context, _ uint64, _, format string,
	) (io.ReadCloser, app.Artifact, error) {
		if format != "docx" {
			return nil, app.Artifact{}, app.ErrNoArtifact
		}
		return io.NopCloser(strings.NewReader("DOCX")),
			app.Artifact{Format: "docx", Name: "分析报告.docx", Size: 4}, nil
	}}
	engine := newReportEngine(NewReportHandler(svc, nil, nil), 1)

	w := httptest.NewRecorder()
	engine.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/reports/rep_1/download?format=docx", nil))

	if w.Code != http.StatusOK {
		t.Fatalf("状态码 = %d，响应: %s", w.Code, w.Body.String())
	}
	if got := w.Body.String(); got != "DOCX" {
		t.Errorf("响应体 = %q", got)
	}
	cd := w.Header().Get("Content-Disposition")
	if !strings.Contains(cd, "attachment") {
		t.Errorf("缺少 attachment: %q", cd)
	}
	// 中文名必须走 RFC 5987 编码，否则部分浏览器下载下来是乱码
	if !strings.Contains(cd, "filename*=UTF-8''") {
		t.Errorf("缺少 UTF-8 文件名: %q", cd)
	}
	if !strings.Contains(w.Header().Get("Content-Type"), "wordprocessingml") {
		t.Errorf("Content-Type = %q", w.Header().Get("Content-Type"))
	}

	// 未请求的格式要 404，不能返回空文件
	w2 := httptest.NewRecorder()
	engine.ServeHTTP(w2, httptest.NewRequest(http.MethodGet, "/reports/rep_1/download?format=pdf", nil))
	if w2.Code != http.StatusNotFound {
		t.Errorf("缺失产物应返回 404，实际 %d", w2.Code)
	}
}

func TestReportGetNotFound(t *testing.T) {
	svc := &stubReportService{getFn: func(context.Context, uint64, string) (app.View, error) {
		return app.View{}, app.ErrNotFound
	}}
	engine := newReportEngine(NewReportHandler(svc, nil, nil), 1)

	w := httptest.NewRecorder()
	engine.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/reports/rep_missing", nil))
	if w.Code != http.StatusNotFound {
		t.Errorf("状态码 = %d，应为 404", w.Code)
	}
	// 错误体不能让调用方区分"不存在"和"别人的任务"
	if !strings.Contains(w.Body.String(), "不存在") {
		t.Errorf("错误信息 = %s", w.Body.String())
	}
}

func TestParseIDList(t *testing.T) {
	ok := map[string]int{
		`["a","b"]`: 2,
		"a,b":       2,
		" a , b , ": 2,
		"":          0,
	}
	for in, want := range ok {
		got, err := parseIDList(in)
		if err != nil {
			t.Errorf("parseIDList(%q) 不应报错: %v", in, err)
			continue
		}
		if len(got) != want {
			t.Errorf("parseIDList(%q) 得到 %d 项，期望 %d", in, len(got), want)
		}
	}

	// 半截 JSON 必须报错，不能按逗号切成一堆假 ID
	if _, err := parseIDList("[not json]"); err == nil {
		t.Error("非法 JSON 数组应报错")
	}
}

func TestContentDispositionEscapesQuotes(t *testing.T) {
	got := contentDisposition(`a"b.pdf`)
	if strings.Contains(got, `a"b`) {
		t.Errorf("引号未转义: %s", got)
	}
	if !strings.HasPrefix(got, "attachment;") {
		t.Errorf("缺少 attachment: %s", got)
	}
}
