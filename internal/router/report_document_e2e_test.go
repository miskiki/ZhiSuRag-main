package router

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Tencent/WeKnora/internal/application/repository"
	"github.com/Tencent/WeKnora/internal/config"
	"github.com/Tencent/WeKnora/internal/handler"
	pdfrender "github.com/Tencent/WeKnora/internal/report/render/pdf"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestReportDocumentHTTPRoundTripAndPermissions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open("file:"+uuid.NewString()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&types.Message{}, &types.Session{}, &types.Report{}, &types.ReportVersion{}))
	snapshot, err := types.NewReportSnapshot("就业分析报告", "# 就业分析报告\n\n## 总体情况\n\n初始正文。", "employment")
	require.NoError(t, err)
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&types.Session{ID: "s", TenantID: 1, UserID: "owner"}).Error)
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&types.Message{ID: "m", SessionID: "s", Role: "assistant", IsCompleted: true, ReportSnapshot: snapshot, CreatedAt: time.Now()}).Error)
	repo := repository.NewReportRepository(db)
	converter := os.Getenv("REPORT_TEST_PDF_CONVERTER")
	h := handler.NewConfiguredReportDocumentHandler(repo, &config.Config{Report: &config.ReportConfig{
		ReferenceDir: filepath.Join("..", "..", "config", "analysis_report_templates"),
		PDFConverter: converter,
	}})
	enabled := true
	guards := &rbacGuards{cfg: &config.Config{Tenant: &config.TenantConfig{EnableRBAC: &enabled}}}
	engine := gin.New()
	engine.Use(func(c *gin.Context) {
		user := c.GetHeader("X-Test-User")
		if user == "" {
			user = "owner"
		}
		role := types.TenantRoleContributor
		if c.GetHeader("X-Test-Viewer") == "1" {
			role = types.TenantRoleViewer
		}
		ctx := context.WithValue(c.Request.Context(), types.TenantIDContextKey, uint64(1))
		ctx = context.WithValue(ctx, types.UserIDContextKey, user)
		ctx = context.WithValue(ctx, types.TenantRoleContextKey, role)
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	})
	RegisterReportDocumentRoutes(engine.Group("/api/v1"), h, guards)
	caps := deploymentCapabilitiesFromRouter(RouterParams{ReportDocumentHandler: h})
	require.True(t, caps.Capabilities["reports"].Supported, "new report documents do not require legacy task generation")
	call := func(method, path, body string, headers map[string]string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "/api/v1/report-documents"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		for key, value := range headers {
			req.Header.Set(key, value)
		}
		response := httptest.NewRecorder()
		engine.ServeHTTP(response, req)
		return response
	}
	read := func(response *httptest.ResponseRecorder) types.ReportContent {
		require.Equal(t, 200, response.Code, response.Body.String())
		var data struct {
			Data types.ReportContent `json:"data"`
		}
		require.NoError(t, json.Unmarshal(response.Body.Bytes(), &data))
		return data.Data
	}
	readWord := func(path, revision string) string {
		download := call("GET", path, "", nil)
		require.Equal(t, 200, download.Code)
		require.Equal(t, revision, download.Header().Get("X-Report-Revision"))
		archive, err := zip.NewReader(bytes.NewReader(download.Body.Bytes()), int64(download.Body.Len()))
		require.NoError(t, err)
		for _, file := range archive.File {
			if file.Name == "word/document.xml" {
				stream, err := file.Open()
				require.NoError(t, err)
				body, err := io.ReadAll(stream)
				require.NoError(t, err)
				require.NoError(t, stream.Close())
				return string(body)
			}
		}
		t.Fatal("Word export is missing word/document.xml")
		return ""
	}
	v1 := read(call("GET", "/by-message/m", "", nil))
	require.False(t, v1.Saved)
	require.Equal(t, 1, v1.Revision)
	require.Contains(t, v1.BodyMarkdown, "## 一、总体情况")
	const wordExport = "/by-message/m/export?format=docx"
	require.Contains(t, readWord(wordExport, "1"), "初始正文")
	require.Contains(t, readWord(wordExport, "1"), "一、总体情况")
	list := call("GET", "", "", nil)
	require.Equal(t, 200, list.Code)
	require.Contains(t, list.Body.String(), `"total":0`)
	edited := `{"base_revision":1,"title":"就业分析报告","body_markdown":"# 就业分析报告\n\n## 总体情况\n\n已保存的第二版。"}`
	v2 := read(call("POST", "/by-message/m/versions", edited, nil))
	require.Equal(t, 2, v2.Revision)
	require.Equal(t, v2.BodyHash, read(call("GET", "/by-message/m", "", nil)).BodyHash)
	require.Equal(t, v1.BodyHash, read(call("GET", "/by-message/m?revision=1", "", nil)).BodyHash)
	require.Equal(t, 2, read(call("POST", "/by-message/m/versions", edited, nil)).Revision, "lost-response retry is idempotent")
	document := readWord(wordExport, "2")
	require.Contains(t, document, `w:eastAsia="方正小标宋_GBK"`)
	require.Contains(t, document, `w:footerReference`)
	require.Contains(t, document, `firstLineChars="200"`, "paragraph formatting must come from the Word master")
	require.Contains(t, document, "已保存的第二版")
	require.Contains(t, document, "一、总体情况")
	require.NotContains(t, document, "初始正文")
	require.Contains(t, readWord(wordExport+"&revision=1", "1"), "初始正文")
	require.Equal(t, 404, call("GET", "/by-message/m", "", map[string]string{"X-Test-User": "other"}).Code)
	require.Equal(t, 403, call("POST", "/by-message/m/versions", edited, map[string]string{"X-Test-Viewer": "1"}).Code)
	require.Equal(t, 409, call("POST", "/by-message/m/versions", `{"base_revision":1,"title":"报告","body_markdown":"过期窗口草稿"}`, nil).Code)
	require.Equal(t, 400, call("GET", "/by-message/m/export?format=html", "", nil).Code)
	history := call("GET", "/"+v2.ReportID+"/versions", "", nil)
	require.Equal(t, 200, history.Code)
	require.Contains(t, history.Body.String(), "初始正文")
	t.Run("PDF downloads the requested saved revision", func(t *testing.T) {
		if converter == "" {
			if _, err := pdfrender.ResolveFonts(pdfrender.Fonts{}); err != nil {
				t.Skip(err)
			}
		}
		latest := call("GET", "/by-message/m/export?format=pdf", "", nil)
		original := call("GET", "/by-message/m/export?format=pdf&revision=1", "", nil)
		require.Equal(t, 200, latest.Code, latest.Body.String())
		require.Equal(t, 200, original.Code, original.Body.String())
		require.Equal(t, "application/pdf", latest.Header().Get("Content-Type"))
		require.Contains(t, latest.Header().Get("Content-Disposition"), "attachment; filename=report.pdf")
		require.Equal(t, "2", latest.Header().Get("X-Report-Revision"))
		require.Equal(t, "1", original.Header().Get("X-Report-Revision"))
		require.True(t, bytes.HasPrefix(latest.Body.Bytes(), []byte("%PDF-")))
		require.True(t, bytes.HasPrefix(original.Body.Bytes(), []byte("%PDF-")))
		require.NotEqual(t, latest.Body.Bytes(), original.Body.Bytes())
	})
}
