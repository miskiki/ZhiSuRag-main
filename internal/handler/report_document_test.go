package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Tencent/WeKnora/internal/application/repository"
	"github.com/Tencent/WeKnora/internal/enterpriseaccess"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type reportDocumentStub struct {
	content     types.ReportContent
	err         error
	gotRevision *int
	gotBase     int
}

func (s *reportDocumentStub) ResolveSnapshot(_ context.Context, _ string, revision *int) (types.ReportContent, error) {
	s.gotRevision = revision
	return s.content, s.err
}
func (s *reportDocumentStub) SaveVersion(_ context.Context, _ string, base int, _, _ string) (types.ReportContent, error) {
	s.gotBase = base
	return s.content, s.err
}
func (s *reportDocumentStub) List(context.Context, int, int) ([]types.ReportContent, int64, error) {
	return []types.ReportContent{s.content}, 1, s.err
}
func (s *reportDocumentStub) Versions(context.Context, string) ([]types.ReportContent, error) {
	return []types.ReportContent{s.content}, s.err
}
func reportDocumentTestRouter(s *reportDocumentStub) *gin.Engine {
	gin.SetMode(gin.TestMode)
	h := &ReportDocumentHandler{repo: s}
	r := gin.New()
	r.GET("/messages/:message_id", h.Get)
	r.POST("/messages/:message_id/versions", h.Save)
	r.GET("/messages/:message_id/export", h.Export)
	return r
}
func TestReportDocumentExportUsesStoredSnapshot(t *testing.T) {
	s := &reportDocumentStub{content: types.ReportContent{Title: "就业报告", BodyMarkdown: "# 就业报告\n\n已保存 V2", Revision: 2}}
	r := reportDocumentTestRouter(s)
	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/messages/m/export?format=docx&revision=2", nil)
	ctx := context.WithValue(req.Context(), types.TenantIDContextKey, uint64(42))
	var observed []enterpriseaccess.ResourceObservation
	ctx = enterpriseaccess.WithResourceObserver(ctx, func(_ context.Context, event enterpriseaccess.ResourceObservation) {
		observed = append(observed, event)
	})
	r.ServeHTTP(w, req.WithContext(ctx))
	require.Equal(t, http.StatusOK, w.Code)
	require.True(t, strings.HasPrefix(w.Body.String(), "PK"))
	require.Equal(t, 2, *s.gotRevision)
	require.Contains(t, w.Header().Get("Content-Disposition"), "filename*=UTF-8''")
	require.Equal(t, []enterpriseaccess.ResourceObservation{{
		Stage: "saved_report_delivery", Action: enterpriseaccess.ExportReport, SourceWorkspaces: []uint64{42}, Unknown: 1,
	}}, observed)
}
func TestReportDocumentRejectsDraftAndInvalidFormat(t *testing.T) {
	for _, query := range []string{"format=html", "format=pdf&revision=0", "format=pdf&revision=abc"} {
		w := httptest.NewRecorder()
		reportDocumentTestRouter(&reportDocumentStub{}).ServeHTTP(w, httptest.NewRequest("GET", "/messages/m/export?"+query, nil))
		require.Equal(t, 400, w.Code)
	}
}
func TestReportDocumentConflictAndNotFound(t *testing.T) {
	s := &reportDocumentStub{err: repository.ErrReportConflict}
	w := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/messages/m/versions", strings.NewReader(`{"base_revision":1,"title":"报告","body_markdown":"正文"}`))
	req.Header.Set("Content-Type", "application/json")
	reportDocumentTestRouter(s).ServeHTTP(w, req)
	require.Equal(t, 409, w.Code)
	require.Equal(t, 1, s.gotBase)
	s.err = gorm.ErrRecordNotFound
	w = httptest.NewRecorder()
	reportDocumentTestRouter(s).ServeHTTP(w, httptest.NewRequest("GET", "/messages/m", nil))
	require.Equal(t, 404, w.Code)
	var payload map[string]interface{}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &payload))
	require.Equal(t, false, payload["success"])
}
