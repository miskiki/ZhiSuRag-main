package handler

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Tencent/WeKnora/internal/enterpriseaccess"
	"github.com/Tencent/WeKnora/internal/middleware"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"github.com/gin-gonic/gin"
)

type previewKnowledgeServiceStub struct {
	interfaces.KnowledgeService
	filename string
}

type closeNotifyRecorder struct {
	*httptest.ResponseRecorder
}

func (r *closeNotifyRecorder) CloseNotify() <-chan bool {
	ch := make(chan bool, 1)
	return ch
}

func (s *previewKnowledgeServiceStub) GetKnowledgeByIDOnly(context.Context, string) (*types.Knowledge, error) {
	return &types.Knowledge{ID: "k1", TenantID: 42, KnowledgeBaseID: "kb1"}, nil
}

func (s *previewKnowledgeServiceStub) GetKnowledgeFile(context.Context, string) (io.ReadCloser, string, error) {
	return io.NopCloser(strings.NewReader(`<html><script>alert(1)</script></html>`)), s.filename, nil
}

func TestPreviewKnowledgeFileForcesActiveContentDownload(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(middleware.ErrorHandler())
	router.Use(func(c *gin.Context) {
		c.Set(types.TenantIDContextKey.String(), uint64(42))
		c.Next()
	})

	h := &KnowledgeHandler{kgService: &previewKnowledgeServiceStub{filename: "payload.html"}}
	router.GET("/knowledge/:id/preview", h.PreviewKnowledgeFile)

	req := httptest.NewRequest(http.MethodGet, "/knowledge/k1/preview", nil)
	w := &closeNotifyRecorder{ResponseRecorder: httptest.NewRecorder()}
	router.ServeHTTP(w, req)

	if got, want := w.Code, http.StatusOK; got != want {
		t.Fatalf("status = %d, want %d; body=%s", got, want, w.Body.String())
	}
	if got := w.Header().Get("Content-Type"); got != "application/octet-stream" {
		t.Fatalf("Content-Type = %q, want application/octet-stream", got)
	}
	if got := w.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("X-Content-Type-Options = %q, want nosniff", got)
	}
	if got := w.Header().Get("Content-Disposition"); !strings.HasPrefix(got, "attachment") {
		t.Fatalf("Content-Disposition = %q, want attachment", got)
	}
}

func TestOriginalFileShadowUsesResolvedKnowledgeWorkspace(t *testing.T) {
	engine := gin.New()
	engine.Use(middleware.ErrorHandler())
	h := &KnowledgeHandler{kgService: &previewKnowledgeServiceStub{filename: "original.html"}}
	engine.GET("/knowledge/:id/download", func(c *gin.Context) {
		c.Set(types.TenantIDContextKey.String(), uint64(42))
		h.DownloadKnowledgeFile(c)
	})
	req := httptest.NewRequest(http.MethodGet, "/knowledge/k1/download", nil)
	var observed enterpriseaccess.ResourceObservation
	ctx := enterpriseaccess.WithResourceObserver(req.Context(), func(_ context.Context, event enterpriseaccess.ResourceObservation) {
		observed = event
	})
	w := &closeNotifyRecorder{ResponseRecorder: httptest.NewRecorder()}
	engine.ServeHTTP(w, req.WithContext(ctx))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "<html>") {
		t.Fatalf("legacy file delivery changed: status=%d body=%q", w.Code, w.Body.String())
	}
	if observed.Stage != "original_file_delivery" || observed.Action != enterpriseaccess.DownloadFile ||
		len(observed.KnowledgeBases) != 1 || observed.KnowledgeBases[0].WorkspaceID != 42 || observed.KnowledgeBases[0].KnowledgeBaseID != "kb1" {
		t.Fatalf("unexpected file observation: %+v", observed)
	}
	checks := 0
	ctx = enterpriseaccess.WithFileTrial(ctx, func(_ context.Context, _ enterpriseaccess.KnowledgeSource) (bool, error) {
		checks++
		return checks == 1, nil
	})
	blocked := &closeNotifyRecorder{ResponseRecorder: httptest.NewRecorder()}
	engine.ServeHTTP(blocked, req.WithContext(ctx))
	if checks != 2 || blocked.Code != http.StatusForbidden || strings.Contains(blocked.Body.String(), "<html>") || blocked.Header().Get("Content-Disposition") != "" {
		t.Fatalf("revoked download emitted file data: status=%d body=%q", blocked.Code, blocked.Body.String())
	}
}
