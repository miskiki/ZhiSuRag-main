package router

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Tencent/WeKnora/internal/config"
	"github.com/Tencent/WeKnora/internal/handler"
	"github.com/Tencent/WeKnora/internal/middleware"
	"github.com/Tencent/WeKnora/internal/report/app"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/gin-gonic/gin"
)

// TestReportEndToEnd 走完整 HTTP 链路：提交真实材料 → 轮询 → 下载产物。
//
// 需要本地模型服务与真实材料，默认跳过：
//
//	REPORT_E2E=1 REPORT_LIVE_XLSX=<path> go test ./internal/router/ -run TestReportEndToEnd -v -timeout 15m
func TestReportEndToEnd(t *testing.T) {
	xlsx := os.Getenv("REPORT_LIVE_XLSX")
	if os.Getenv("REPORT_E2E") == "" || xlsx == "" {
		t.Skip("需同时设置 REPORT_E2E=1 与 REPORT_LIVE_XLSX")
	}
	if _, err := os.Stat(xlsx); err != nil {
		t.Skipf("材料不存在: %v", err)
	}

	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	svc, err := app.New(app.Config{
		WorkDir:     t.TempDir(),
		TemplateDir: filepath.Join(root, "config", "report_templates"),
		AnchorFile:  filepath.Join(root, "config", "report_anchors.yaml"),
		JobTimeout:  12 * time.Minute,
	})
	if err != nil {
		t.Fatalf("构造服务失败: %v", err)
	}
	t.Cleanup(func() { _ = svc.Close() })

	gin.SetMode(gin.TestMode)
	enabled := true
	guards := &rbacGuards{cfg: &config.Config{Tenant: &config.TenantConfig{EnableRBAC: &enabled}}}
	engine := gin.New()
	engine.Use(middleware.ErrorHandler())
	engine.Use(func(c *gin.Context) {
		ctx := c.Request.Context()
		ctx = context.WithValue(ctx, types.TenantIDContextKey, uint64(1))
		ctx = context.WithValue(ctx, types.TenantRoleContextKey, types.TenantRoleOwner)
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	})
	RegisterReportRoutes(engine.Group("/api/v1"), handler.NewReportHandler(svc, nil, nil), guards)

	// 1. 提交
	raw, err := os.ReadFile(xlsx)
	if err != nil {
		t.Fatal(err)
	}
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fields := map[string]string{
		"template_id": "monitoring",
		"title":       "端到端验证报告",
		"period":      "（2026 年第 31 期）",
		"formats":     "pdf,docx",
	}
	for k, v := range fields {
		if err := mw.WriteField(k, v); err != nil {
			t.Fatal(err)
		}
	}
	fw, err := mw.CreateFormFile("files", filepath.Base(xlsx))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write(raw); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/reports", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("提交失败，状态码 %d: %s", rec.Code, rec.Body.String())
	}

	var created struct {
		Data app.View `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("解析响应失败: %v，原文 %s", err, rec.Body.String())
	}
	id := created.Data.ID
	t.Logf("任务已受理: %s", id)

	// 2. 轮询
	deadline := time.Now().Add(10 * time.Minute)
	var final app.View
	for {
		if time.Now().After(deadline) {
			t.Fatalf("等待超时，最后状态 %s / %s / %s", final.Status, final.Stage, final.Error)
		}
		time.Sleep(3 * time.Second)

		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/reports/"+id, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("查询失败，状态码 %d: %s", rec.Code, rec.Body.String())
		}
		var got struct {
			Data app.View `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("解析详情失败: %v", err)
		}
		final = got.Data
		t.Logf("  %-10s %3d%%  %s", final.Stage, final.Progress, final.Message)

		if final.Status.Terminal() {
			break
		}
	}

	if final.Status != app.StatusSucceeded {
		t.Fatalf("生成失败: %s", final.Error)
	}
	if final.Stats.Sections == 0 {
		t.Error("没有成文任何章节")
	}
	if len(final.Artifacts) != 2 {
		t.Fatalf("产物数量 = %d，期望 pdf 与 docx", len(final.Artifacts))
	}
	t.Logf("统计: 表 %d / SQL 字段 %d / 派生 %d / 缺失 %d / 成文 %d 节",
		final.Stats.Tables, final.Stats.FieldsSQL, final.Stats.FieldsDerived,
		final.Stats.FieldsMissing, final.Stats.Sections)

	// 3. 下载并校验文件头
	for _, format := range []string{"pdf", "docx"} {
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, httptest.NewRequest(
			http.MethodGet, "/api/v1/reports/"+id+"/download?format="+format, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("下载 %s 失败，状态码 %d: %s", format, rec.Code, rec.Body.String())
		}
		data, _ := io.ReadAll(rec.Body)
		if len(data) < 1024 {
			t.Errorf("%s 只有 %d 字节，明显不完整", format, len(data))
		}
		magic := string(data[:4])
		if format == "pdf" && magic != "%PDF" {
			t.Errorf("PDF 文件头 = %q", magic)
		}
		if format == "docx" && magic[:2] != "PK" {
			t.Errorf("DOCX 文件头 = %q", magic)
		}
		if cd := rec.Header().Get("Content-Disposition"); cd == "" {
			t.Error("缺少 Content-Disposition")
		}
		t.Logf("%s: %d 字节", format, len(data))
	}
}
