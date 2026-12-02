package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	apperrors "github.com/Tencent/WeKnora/internal/errors"
	"github.com/Tencent/WeKnora/internal/middleware"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
)

// CreateKnowledgeBase typed-error preservation — the handler must surface
// the typed AppError (ErrVectorStoreBindingInvalid / ErrVectorStoreUnavailable)
// returned by validateVectorStoreBinding instead of stripping it into a
// generic 500 via NewInternalServerError. Without the IsAppError unwrap in
// the handler, the typed error codes would be silently nullified at the
// HTTP boundary and clients would lose the ability to branch on the cause.
//
// Shared-KB UUID suppression — responses for cross-tenant shared KBs must
// not leak the owner tenant's vector_store_id UUID. SharedStoreDisplay
// suppresses store name + engine_type for cross-tenant callers, but the
// underlying KnowledgeBase.MarshalJSON still emits the UUID; the
// buildKBResponse strip closes the gap so the UUID cannot be correlated
// across multiple shared KBs.

// stubKBCreateService drives CreateKnowledgeBase end-to-end with a
// service that returns a chosen error. Embedding the interface keeps
// any other method nil-panic'ing on purpose.
type stubKBCreateService struct {
	interfaces.KnowledgeBaseService
	createErr       error
	defaultsApplied bool
	defaultGraph    bool
	created         *types.KnowledgeBase
}

func (s *stubKBCreateService) ApplyManagedCreationDefaults(_ context.Context, kb *types.KnowledgeBase) error {
	s.defaultsApplied = true
	kb.IndexingStrategy = types.DefaultIndexingStrategy()
	kb.ExtractConfig = &types.ExtractConfig{CustomInstructions: "platform rules"}
	kb.SetGraphEnabled(s.defaultGraph)
	return nil
}

func (s *stubKBCreateService) CreateKnowledgeBase(_ context.Context, kb *types.KnowledgeBase) (*types.KnowledgeBase, error) {
	if s.createErr != nil {
		return nil, s.createErr
	}
	kb.ID = "kb-new"
	kb.TenantID = 1
	s.created = kb
	return kb, nil
}

func newCreateKBRouter(svc interfaces.KnowledgeBaseService) *gin.Engine {
	return newCreateKBRouterForRole(svc, types.TenantRoleViewer, false)
}

func newCreateKBRouterForRole(svc interfaces.KnowledgeBaseService, role types.TenantRole, systemAdmin bool, graphAvailable ...bool) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(middleware.ErrorHandler())
	r.Use(func(c *gin.Context) {
		c.Set(types.TenantIDContextKey.String(), uint64(1))
		c.Set(types.UserIDContextKey.String(), "u-test")
		ctx := context.WithValue(c.Request.Context(), types.TenantRoleContextKey, role)
		ctx = context.WithValue(ctx, types.SystemAdminContextKey, systemAdmin)
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	})
	h := &KnowledgeBaseHandler{service: svc, graphAvailable: len(graphAvailable) > 0 && graphAvailable[0]}
	r.POST("/knowledge-bases", h.CreateKnowledgeBase)
	return r
}

func TestCreateKB_ContributorGraphSelectionOverridesOnlyTheDefaultSwitch(t *testing.T) {
	for _, tc := range []struct {
		name, body             string
		available, wantEnabled bool
		wantStatus             int
	}{
		{"inherit", `{"name":"kb"}`, true, true, http.StatusCreated},
		{"disable", `{"name":"kb","graph_enabled":false}`, true, false, http.StatusCreated},
		{"enable", `{"name":"kb","graph_enabled":true,"extract_config":{"custom_instructions":"client"}}`, true, true, http.StatusCreated},
		{"unavailable", `{"name":"kb","graph_enabled":true}`, false, false, http.StatusBadRequest},
		{"FAQ", `{"name":"kb","type":"faq","graph_enabled":true}`, true, false, http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &stubKBCreateService{defaultGraph: tc.name != "enable"}
			w := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/knowledge-bases", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			newCreateKBRouterForRole(svc, types.TenantRoleContributor, false, tc.available).ServeHTTP(w, req)
			if w.Code != tc.wantStatus {
				t.Fatalf("expected %d, got %d: %s", tc.wantStatus, w.Code, w.Body.String())
			}
			if tc.wantStatus == http.StatusCreated && (svc.created == nil || svc.created.IsGraphEnabled() != tc.wantEnabled ||
				svc.created.ExtractConfig.CustomInstructions != "platform rules") {
				t.Fatalf("unexpected knowledge base: %+v", svc.created)
			}
		})
	}
}

func TestCreateKB_AppliesManagedDefaultsToEveryNonSystemAdmin(t *testing.T) {
	for _, role := range []types.TenantRole{types.TenantRoleOwner, types.TenantRoleAdmin, types.TenantRoleContributor} {
		t.Run(string(role), func(t *testing.T) {
			svc := &stubKBCreateService{}
			w := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/knowledge-bases",
				strings.NewReader(`{"name":"kb"}`))
			req.Header.Set("Content-Type", "application/json")
			newCreateKBRouterForRole(svc, role, false).ServeHTTP(w, req)
			if w.Code != http.StatusCreated {
				t.Fatalf("expected 201, got %d body=%s", w.Code, w.Body.String())
			}
			if !svc.defaultsApplied {
				t.Fatal("managed defaults must be applied for every non-system-admin role")
			}
		})
	}
}

func TestCreateKB_SystemAdminKeepsPerKnowledgeBaseSettings(t *testing.T) {
	svc := &stubKBCreateService{}
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/knowledge-bases",
		strings.NewReader(`{"name":"kb","chunking_config":{"chunk_size":777}}`))
	req.Header.Set("Content-Type", "application/json")
	newCreateKBRouterForRole(svc, types.TenantRoleContributor, true).ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d body=%s", w.Code, w.Body.String())
	}
	if svc.defaultsApplied {
		t.Fatal("system administrators may configure an individual knowledge base")
	}
}

type stubKBUpdateService struct {
	interfaces.KnowledgeBaseService
	kb            *types.KnowledgeBase
	updatedConfig *types.KnowledgeBaseConfig
	updateCalled  bool
}

func (s *stubKBUpdateService) GetKnowledgeBaseByID(context.Context, string) (*types.KnowledgeBase, error) {
	return s.kb, nil
}

func (s *stubKBUpdateService) UpdateKnowledgeBase(_ context.Context, _ string, name, description string, config *types.KnowledgeBaseConfig) (*types.KnowledgeBase, error) {
	s.updateCalled = true
	s.updatedConfig = config
	s.kb.Name = name
	s.kb.Description = description
	return s.kb, nil
}

func newUpdateKBRouter(svc interfaces.KnowledgeBaseService, role types.TenantRole, systemAdmin bool) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(middleware.ErrorHandler())
	r.Use(func(c *gin.Context) {
		c.Set(types.TenantIDContextKey.String(), uint64(1))
		c.Set(types.UserIDContextKey.String(), "u-test")
		ctx := context.WithValue(c.Request.Context(), types.TenantRoleContextKey, role)
		ctx = context.WithValue(ctx, types.SystemAdminContextKey, systemAdmin)
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	})
	h := &KnowledgeBaseHandler{service: svc}
	r.PUT("/knowledge-bases/:id", h.UpdateKnowledgeBase)
	return r
}

func TestUpdateKB_NonSystemAdminCannotChangeTechnicalSettings(t *testing.T) {
	for name, body := range map[string]string{
		"processing config": `{"name":"after","config":{"chunking_config":{"chunk_size":777}}}`,
		"graph config":      `{"name":"after","graph_config":{"enabled":true}}`,
	} {
		t.Run(name, func(t *testing.T) {
			svc := &stubKBUpdateService{kb: &types.KnowledgeBase{ID: "kb-1", TenantID: 1, Name: "before", Type: types.KnowledgeBaseTypeDocument}}
			w := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPut, "/knowledge-bases/kb-1", strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			newUpdateKBRouter(svc, types.TenantRoleAdmin, false).ServeHTTP(w, req)
			if w.Code != http.StatusForbidden {
				t.Fatalf("expected 403, got %d body=%s", w.Code, w.Body.String())
			}
			if svc.updateCalled {
				t.Fatal("technical configuration must not reach the update service")
			}
		})
	}
}

func TestUpdateKB_ContributorCanDisableGraphWithoutEditingTechnicalSettings(t *testing.T) {
	svc := &stubKBUpdateService{kb: &types.KnowledgeBase{ID: "kb-1", TenantID: 1, Name: "kb", Type: types.KnowledgeBaseTypeDocument}}
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/knowledge-bases/kb-1", strings.NewReader(`{"name":"kb","graph_enabled":false}`))
	req.Header.Set("Content-Type", "application/json")
	newUpdateKBRouter(svc, types.TenantRoleContributor, false).ServeHTTP(w, req)
	if w.Code != http.StatusOK || svc.updatedConfig == nil || svc.updatedConfig.GraphEnabled == nil || *svc.updatedConfig.GraphEnabled || svc.updatedConfig.GraphOnly != nil {
		t.Fatalf("expected only a graph switch: code=%d config=%+v body=%s", w.Code, svc.updatedConfig, w.Body.String())
	}
}

func TestCreateKB_ContributorCanEnableWikiWithoutNeo4j(t *testing.T) {
	svc := &stubKBCreateService{}
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/knowledge-bases", strings.NewReader(`{"name":"kb","wiki_enabled":true}`))
	req.Header.Set("Content-Type", "application/json")
	newCreateKBRouterForRole(svc, types.TenantRoleContributor, false).ServeHTTP(w, req)
	if w.Code != http.StatusCreated || svc.created == nil || !svc.created.IsWikiEnabled() || svc.created.IsGraphEnabled() {
		t.Fatalf("expected only Wiki enabled: %d %s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), `"wiki_enabled":true`) || strings.Contains(w.Body.String(), `"wiki_config"`) {
		t.Fatalf("expected Wiki status without technical settings: %s", w.Body.String())
	}
}

func TestUpdateKB_WikiSwitchRespectsKnowledgeBaseAccess(t *testing.T) {
	for _, tc := range []struct {
		name, kind string
		tenant     uint64
		wantStatus int
	}{
		{"own workspace", types.KnowledgeBaseTypeDocument, 1, http.StatusOK},
		{"foreign workspace", types.KnowledgeBaseTypeDocument, 2, http.StatusForbidden},
		{"FAQ", types.KnowledgeBaseTypeFAQ, 1, http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &stubKBUpdateService{kb: &types.KnowledgeBase{ID: "kb-1", TenantID: tc.tenant, Type: tc.kind}}
			w := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPut, "/knowledge-bases/kb-1", strings.NewReader(`{"name":"kb","wiki_enabled":true,"graph_enabled":false}`))
			req.Header.Set("Content-Type", "application/json")
			newUpdateKBRouter(svc, types.TenantRoleContributor, false).ServeHTTP(w, req)
			if w.Code != tc.wantStatus {
				t.Fatalf("expected %d, got %d: %s", tc.wantStatus, w.Code, w.Body.String())
			}
			if tc.wantStatus == http.StatusOK && (svc.updatedConfig == nil || svc.updatedConfig.WikiEnabled == nil || !*svc.updatedConfig.WikiEnabled ||
				svc.updatedConfig.GraphEnabled == nil || *svc.updatedConfig.GraphEnabled) {
				t.Fatalf("expected only the requested switches: %+v", svc.updatedConfig)
			}
			if tc.wantStatus != http.StatusOK && svc.updateCalled {
				t.Fatal("invalid requests must not reach the update service")
			}
		})
	}
}

func TestUpdateKB_SystemAdminCanChangeTechnicalSettings(t *testing.T) {
	svc := &stubKBUpdateService{kb: &types.KnowledgeBase{ID: "kb-1", TenantID: 1, Name: "before", Type: types.KnowledgeBaseTypeDocument}}
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/knowledge-bases/kb-1",
		strings.NewReader(`{"name":"after","config":{"chunking_config":{"chunk_size":777}}}`))
	req.Header.Set("Content-Type", "application/json")
	newUpdateKBRouter(svc, types.TenantRoleViewer, true).ServeHTTP(w, req)
	if w.Code != http.StatusOK || !svc.updateCalled || svc.updatedConfig == nil {
		t.Fatalf("system admin technical update should pass: code=%d body=%s config=%#v", w.Code, w.Body.String(), svc.updatedConfig)
	}
}

func TestUpdateKB_NonSystemAdminCanUpdateBasicMetadata(t *testing.T) {
	svc := &stubKBUpdateService{kb: &types.KnowledgeBase{ID: "kb-1", TenantID: 1, Name: "before", Type: types.KnowledgeBaseTypeDocument}}
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/knowledge-bases/kb-1",
		strings.NewReader(`{"name":"after","description":"updated"}`))
	req.Header.Set("Content-Type", "application/json")
	newUpdateKBRouter(svc, types.TenantRoleAdmin, false).ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", w.Code, w.Body.String())
	}
	if !svc.updateCalled || svc.updatedConfig != nil {
		t.Fatalf("expected basic update only, called=%v config=%#v", svc.updateCalled, svc.updatedConfig)
	}
}

func TestCreateKB_PreservesTypedErrorCode_2200(t *testing.T) {
	svc := &stubKBCreateService{
		createErr: apperrors.NewVectorStoreBindingInvalidError("vector store not found"),
	}
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/knowledge-bases",
		strings.NewReader(`{"name":"kb"}`))
	req.Header.Set("Content-Type", "application/json")
	newCreateKBRouter(svc).ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d body=%s", w.Code, w.Body.String())
	}
	body := w.Body.String()
	if !strings.Contains(body, `"code":2200`) {
		t.Fatalf("expected envelope to contain code 2200, got %s", body)
	}
	if strings.Contains(body, `"code":1007`) || strings.Contains(body, `"code":1000`) {
		t.Fatalf("typed error must not be wrapped into a generic code, got %s", body)
	}
}

func TestCreateKB_PreservesTypedErrorCode_2201(t *testing.T) {
	svc := &stubKBCreateService{
		createErr: apperrors.NewVectorStoreUnavailableError(""),
	}
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/knowledge-bases",
		strings.NewReader(`{"name":"kb"}`))
	req.Header.Set("Content-Type", "application/json")
	newCreateKBRouter(svc).ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d body=%s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), `"code":2201`) {
		t.Fatalf("expected envelope to contain code 2201, got %s", w.Body.String())
	}
}

func TestCreateKB_GenericErrorStillFallsThroughTo500(t *testing.T) {
	// A non-AppError must NOT be auto-rewritten to 200/400 — operational
	// monitoring still needs to see infrastructure failures as 5xx.
	svc := &stubKBCreateService{createErr: errSentinel("connection refused")}
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/knowledge-bases",
		strings.NewReader(`{"name":"kb"}`))
	req.Header.Set("Content-Type", "application/json")
	newCreateKBRouter(svc).ServeHTTP(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 for raw infra error, got %d body=%s", w.Code, w.Body.String())
	}
}

type errSentinel string

func (e errSentinel) Error() string { return string(e) }

// ---------------------------------------------------------------------------
// buildKBResponse must strip vector_store_id for shared KB responses
// ---------------------------------------------------------------------------

func TestBuildKBResponse_StripsVectorStoreIDForSharedKB(t *testing.T) {
	storeID := "aaaa-bbbb-cccc-dddd"
	kb := &types.KnowledgeBase{
		ID:               "kb-1",
		Name:             "shared-kb",
		TenantID:         42, // different from caller
		EmbeddingModelID: "e",
		SummaryModelID:   "s",
		VectorStoreID:    &storeID,
	}
	ctx := context.WithValue(context.Background(), types.SystemAdminContextKey, true)
	got := buildKBResponse(ctx, kb, types.SharedStoreDisplay(), nil)
	m, ok := got.(map[string]interface{})
	if !ok {
		t.Fatalf("expected map result, got %T", got)
	}
	if _, exists := m["vector_store_id"]; exists {
		t.Fatalf("shared KB response must not expose vector_store_id, got %v", m["vector_store_id"])
	}
	if _, exists := m["vector_store_name"]; exists {
		t.Fatalf("shared KB response must not expose vector_store_name, got %v", m["vector_store_name"])
	}
	if m["vector_store_source"] != types.StoreSourceShared {
		t.Fatalf("expected vector_store_source=shared, got %v", m["vector_store_source"])
	}
	// Defensive: ensure the source UUID does not appear *anywhere* in
	// the serialized output (paranoid check against future map keys).
	serialized, _ := json.Marshal(m)
	if strings.Contains(string(serialized), storeID) {
		t.Fatalf("shared KB response leaked vector store UUID via some path: %s", serialized)
	}
}

func TestBuildKBResponse_KeepsVectorStoreIDForOwnerKB(t *testing.T) {
	// Same setup but with the user-source display — owner caller should
	// still see the UUID alongside the resolved metadata.
	storeID := "aaaa-bbbb-cccc-dddd"
	kb := &types.KnowledgeBase{
		ID:               "kb-1",
		Name:             "owner-kb",
		TenantID:         1,
		EmbeddingModelID: "e",
		SummaryModelID:   "s",
		VectorStoreID:    &storeID,
	}
	view := types.StoreDisplay{
		Name:       "prod-es",
		Source:     types.StoreSourceUser,
		EngineType: "elasticsearch",
		Status:     "available",
	}
	ctx := context.WithValue(context.Background(), types.SystemAdminContextKey, true)
	got := buildKBResponse(ctx, kb, view, nil)
	m, ok := got.(map[string]interface{})
	if !ok {
		t.Fatalf("expected map result, got %T", got)
	}
	if m["vector_store_id"] != storeID {
		t.Fatalf("owner KB must keep vector_store_id, got %v", m["vector_store_id"])
	}
	if m["vector_store_name"] != "prod-es" {
		t.Fatalf("owner KB must surface store name, got %v", m["vector_store_name"])
	}
}

func TestBuildKBResponse_OrdinaryRolesGetReadinessWithoutTechnicalSettings(t *testing.T) {
	storageID := "private-storage"
	vectorID := "private-vector"
	kb := &types.KnowledgeBase{
		ID: "kb-1", Name: "Documents", Type: types.KnowledgeBaseTypeDocument,
		SummaryModelID: "private-chat", EmbeddingModelID: "private-embedding",
		StorageBackendID: &storageID, VectorStoreID: &vectorID,
		ChunkingConfig:   types.ChunkingConfig{ChunkSize: 720},
		VLMConfig:        types.VLMConfig{Enabled: true, ModelID: "private-vision"},
		ASRConfig:        types.ASRConfig{Enabled: true},
		ExtractConfig:    &types.ExtractConfig{CustomInstructions: "private graph instructions"},
		IndexingStrategy: types.DefaultIndexingStrategy(),
	}
	kb.SetGraphEnabled(true)
	ctx := context.WithValue(context.Background(), types.TenantRoleContextKey, types.TenantRoleOwner)
	got := buildKBResponse(ctx, kb, types.StoreDisplay{Name: "private store", Source: types.StoreSourceUser},
		map[string]interface{}{"my_permission": "editor"}).(map[string]interface{})
	for _, field := range []string{
		"summary_model_id", "embedding_model_id", "chunking_config", "storage_backend_id", "vector_store_id", "vector_store_name",
	} {
		if _, exists := got[field]; exists {
			t.Errorf("unexpected technical setting %s in response", field)
		}
	}
	if ready := got["readiness"].(gin.H); !ready["models"].(bool) || !ready["storage"].(bool) ||
		!ready["images"].(bool) || ready["audio"].(bool) {
		t.Fatalf("unexpected readiness: %+v", ready)
	}
	if graph := got["extract_config"].(gin.H); len(graph) != 1 || graph["enabled"] != true {
		t.Fatalf("expected graph status only, got %+v", graph)
	}
	if got["my_permission"] != "editor" || got["name"] != "Documents" {
		t.Fatalf("lost business response fields: %+v", got)
	}
}

func TestKnowledgeForCallerPreservesBusinessMetadata(t *testing.T) {
	doc := &types.Knowledge{
		EmbeddingModelID: "private-embedding",
		Metadata:         types.JSON(`{"content":"manual document","process_overrides":{"chunking_config":{"chunk_size":720}}}`),
	}
	public := knowledgeForCaller(context.Background(), doc)
	publicJSON := string(public.Metadata)
	if public.EmbeddingModelID != "" || strings.Contains(publicJSON, "process_overrides") ||
		!strings.Contains(publicJSON, "manual document") {
		t.Fatalf("unexpected ordinary document projection: %s", publicJSON)
	}
	ctx := context.WithValue(context.Background(), types.SystemAdminContextKey, true)
	admin := knowledgeForCaller(ctx, doc)
	if admin.EmbeddingModelID != "private-embedding" || !strings.Contains(string(admin.Metadata), "process_overrides") {
		t.Fatal("the admin response should retain persisted processing settings")
	}
}
