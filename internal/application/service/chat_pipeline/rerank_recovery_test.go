package chatpipeline

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"

	"github.com/Tencent/WeKnora/internal/models/rerank"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
)

type recoveryReranker struct {
	responses [][]rerank.RankResult
	errors    []error
	queries   []string
	documents [][]string
}

func (r *recoveryReranker) Rerank(_ context.Context, query string, documents []string) ([]rerank.RankResult, error) {
	r.queries = append(r.queries, query)
	r.documents = append(r.documents, append([]string(nil), documents...))
	idx := len(r.queries) - 1
	if idx < len(r.errors) && r.errors[idx] != nil {
		return nil, r.errors[idx]
	}
	if idx >= len(r.responses) {
		return nil, nil
	}
	return r.responses[idx], nil
}

func (*recoveryReranker) GetModelName() string { return "test-reranker" }
func (*recoveryReranker) GetModelID() string   { return "rerank-1" }

type recoveryModelService struct {
	interfaces.ModelService
	model rerank.Reranker
}

func (s *recoveryModelService) GetRerankModel(context.Context, string) (rerank.Reranker, error) {
	return s.model, nil
}

type recoveryKnowledgeBaseService struct {
	interfaces.KnowledgeBaseService
	mu      sync.Mutex
	results []*types.SearchResult
	err     error
	calls   []recoverySearchCall
}

type recoverySearchCall struct {
	kbID   string
	params types.SearchParams
}

func (s *recoveryKnowledgeBaseService) HybridSearch(_ context.Context, kbID string, params types.SearchParams) ([]*types.SearchResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, recoverySearchCall{kbID: kbID, params: params})
	results := make([]*types.SearchResult, 0, len(s.results))
	for _, result := range s.results {
		if result == nil {
			continue
		}
		copy := *result
		results = append(results, &copy)
	}
	return results, s.err
}

func TestBuildRecoveryQueries_BoundedAndUnique(t *testing.T) {
	chatManage := &types.ChatManage{
		PipelineRequest: types.PipelineRequest{
			Query: "项目的需求调研确认进度及空室情况",
		},
		PipelineState: types.PipelineState{
			RewriteQuery: "需求调研确认进度 空室情况",
		},
	}

	queries := buildRecoveryQueries(context.Background(), chatManage)
	if len(queries) == 0 || len(queries) > 2 {
		t.Fatalf("recovery queries count = %d, want 1..2: %#v", len(queries), queries)
	}
	if queries[0] != chatManage.Query {
		t.Fatalf("first recovery query = %q, want original query %q", queries[0], chatManage.Query)
	}
	seen := make(map[string]bool)
	for _, query := range queries {
		if seen[query] {
			t.Fatalf("duplicate recovery query %q in %#v", query, queries)
		}
		seen[query] = true
	}
}

func TestSearchExpandedQueries_RespectsGlobalMatchCountBudget(t *testing.T) {
	kb := &recoveryKnowledgeBaseService{results: []*types.SearchResult{
		{ID: "chunk-1", Content: "first"},
		{ID: "chunk-2", Content: "second"},
		{ID: "chunk-3", Content: "third"},
		{ID: "chunk-4", Content: "fourth"},
	}}
	chatManage := newRecoveryChatManage(true)
	chatManage.SearchTargets = types.SearchTargets{
		{Type: types.SearchTargetTypeKnowledgeBase, KnowledgeBaseID: "kb-1"},
		{Type: types.SearchTargetTypeKnowledgeBase, KnowledgeBaseID: "kb-2"},
	}

	results := searchExpandedQueries(context.Background(), kb, chatManage, []string{"original wording", "keyword wording"}, 10, 0.4, 3)
	if len(results) != 3 {
		t.Fatalf("results = %d, want the global result cap of 3", len(results))
	}
	if len(kb.calls) != 3 {
		t.Fatalf("hybrid search calls = %d, want 3 bounded jobs", len(kb.calls))
	}
	var requestedResults int
	seenTargets := make(map[string]bool)
	for _, call := range kb.calls {
		requestedResults += call.params.MatchCount
		seenTargets[call.kbID] = true
	}
	if requestedResults != 3 {
		t.Fatalf("sum of HybridSearch MatchCount = %d, want global budget 3", requestedResults)
	}
	if !seenTargets["kb-1"] || !seenTargets["kb-2"] {
		t.Fatalf("budget failed to cover each target once: %#v", seenTargets)
	}
}

func TestPluginRerank_RecoversWhenInitialRerankRejectsAll(t *testing.T) {
	reranker := &recoveryReranker{responses: [][]rerank.RankResult{
		{{Index: 0, RelevanceScore: 0.01}},
		{{Index: 1, RelevanceScore: 0.9}},
	}}
	kb := &recoveryKnowledgeBaseService{results: []*types.SearchResult{{ID: "recovered", Content: "项目进度达到百分之八十"}}}
	plugin := NewPluginRerank(&EventManager{}, &recoveryModelService{model: reranker}, kb)
	chatManage := newRecoveryChatManage(true)
	chatManage.RerankThreshold = 0.5
	chatManage.SearchResult = []*types.SearchResult{{ID: "initial", Content: "空室情况未明确"}}

	err := plugin.OnEvent(context.Background(), types.CHUNK_RERANK, chatManage, func() *PluginError { return nil })
	if err != nil {
		t.Fatalf("OnEvent() error = %#v, want nil", err)
	}
	if len(kb.calls) == 0 {
		t.Fatal("recovery did not call hybrid search")
	}
	if len(reranker.queries) != 2 {
		t.Fatalf("reranker calls = %d, want exactly 2 (no threshold-degradation retry)", len(reranker.queries))
	}
	if len(reranker.documents[1]) != 2 {
		t.Fatalf("recovery rerank candidates = %d, want initial and recovered candidates", len(reranker.documents[1]))
	}
	if !reflect.DeepEqual([]string{chatManage.RerankResult[0].ID}, []string{"recovered"}) {
		t.Fatalf("rerank results = %#v, want recovered chunk", chatManage.RerankResult)
	}
	if chatManage.RerankThreshold != 0.5 {
		t.Fatalf("rerank threshold changed to %v, want configured threshold 0.5", chatManage.RerankThreshold)
	}
}

func TestPluginRerank_SkipsRecoveryWhenInitialRerankPasses(t *testing.T) {
	reranker := &recoveryReranker{responses: [][]rerank.RankResult{{{Index: 0, RelevanceScore: 0.9}}}}
	kb := &recoveryKnowledgeBaseService{}
	plugin := NewPluginRerank(&EventManager{}, &recoveryModelService{model: reranker}, kb)
	chatManage := newRecoveryChatManage(true)
	chatManage.SearchResult = []*types.SearchResult{{ID: "initial", Content: "项目进度达到百分之八十"}}

	err := plugin.OnEvent(context.Background(), types.CHUNK_RERANK, chatManage, func() *PluginError { return nil })
	if err != nil {
		t.Fatalf("OnEvent() error = %#v, want nil", err)
	}
	if len(kb.calls) != 0 || len(reranker.queries) != 1 {
		t.Fatalf("search calls = %d, reranker calls = %d; want 0 and 1", len(kb.calls), len(reranker.queries))
	}
}

func TestPluginRerank_SkipsRecoveryWhenQueryExpansionDisabled(t *testing.T) {
	reranker := &recoveryReranker{responses: [][]rerank.RankResult{{{Index: 0, RelevanceScore: 0.01}}}}
	kb := &recoveryKnowledgeBaseService{results: []*types.SearchResult{{ID: "recovered", Content: "不得进入结果"}}}
	plugin := NewPluginRerank(&EventManager{}, &recoveryModelService{model: reranker}, kb)
	chatManage := newRecoveryChatManage(false)
	chatManage.SearchResult = []*types.SearchResult{{ID: "initial", Content: "空室情况未明确"}}

	err := plugin.OnEvent(context.Background(), types.CHUNK_RERANK, chatManage, func() *PluginError { return nil })
	if err != ErrSearchNothing {
		t.Fatalf("OnEvent() error = %#v, want ErrSearchNothing", err)
	}
	if len(kb.calls) != 0 || len(reranker.queries) != 1 {
		t.Fatalf("search calls = %d, reranker calls = %d; want 0 and 1", len(kb.calls), len(reranker.queries))
	}
}

func TestPluginRerank_RecoveryPreservesTargetScope(t *testing.T) {
	reranker := &recoveryReranker{responses: [][]rerank.RankResult{
		{{Index: 0, RelevanceScore: 0.01}},
		{{Index: 1, RelevanceScore: 0.01}},
	}}
	target := &types.SearchTarget{
		Type:            types.SearchTargetTypeKnowledge,
		KnowledgeBaseID: "kb-scoped",
		TenantID:        77,
		KnowledgeIDs:    []string{"doc-1", "doc-2"},
		TagIDs:          []string{"tag-filter"},
		ScopeTagIDs:     []string{"tag-scope"},
	}
	kb := &recoveryKnowledgeBaseService{results: []*types.SearchResult{{ID: "recovered", Content: "回收候选"}}}
	plugin := NewPluginRerank(&EventManager{}, &recoveryModelService{model: reranker}, kb)
	chatManage := newRecoveryChatManage(true)
	chatManage.VectorThreshold = 0.41
	chatManage.KeywordThreshold = 0.52
	chatManage.EmbeddingTopK = 10
	chatManage.RerankTopK = 5
	chatManage.SearchTargets = types.SearchTargets{target}
	chatManage.SearchResult = []*types.SearchResult{{ID: "initial", Content: "空室情况未明确"}}

	err := plugin.OnEvent(context.Background(), types.CHUNK_RERANK, chatManage, func() *PluginError { return nil })
	if err != ErrSearchNothing {
		t.Fatalf("OnEvent() error = %#v, want ErrSearchNothing after recovery rerank rejects all", err)
	}
	if len(kb.calls) == 0 {
		t.Fatal("recovery did not call hybrid search")
	}
	if len(reranker.queries) != 2 {
		t.Fatalf("reranker calls = %d, want 2", len(reranker.queries))
	}
	call := kb.calls[0]
	if call.kbID != target.KnowledgeBaseID {
		t.Fatalf("recovery KB = %q, want %q", call.kbID, target.KnowledgeBaseID)
	}
	params := call.params
	if !reflect.DeepEqual(params.KnowledgeIDs, target.KnowledgeIDs) ||
		!reflect.DeepEqual(params.TagIDs, target.TagIDs) ||
		!reflect.DeepEqual(params.ScopeTagIDs, target.ScopeTagIDs) {
		t.Fatalf("recovery scope lost: params = %#v", params)
	}
	if params.VectorThreshold != chatManage.VectorThreshold || params.KeywordThreshold != chatManage.KeywordThreshold*0.8 {
		t.Fatalf("recovery thresholds = (%v, %v), want (%v, %v)", params.VectorThreshold, params.KeywordThreshold, chatManage.VectorThreshold, chatManage.KeywordThreshold*0.8)
	}
	var requestedResults int
	for _, searchCall := range kb.calls {
		requestedResults += searchCall.params.MatchCount
	}
	if requestedResults > max(chatManage.EmbeddingTopK*2, chatManage.RerankTopK*2) {
		t.Fatalf("recovery requested %d candidates, exceeding the global expansion budget", requestedResults)
	}
}

func TestPluginRerank_RecoveryErrorDoesNotExposeRawCandidates(t *testing.T) {
	reranker := &recoveryReranker{
		responses: [][]rerank.RankResult{{{Index: 0, RelevanceScore: 0.01}}},
		errors:    []error{nil, errors.New("reranker unavailable")},
	}
	recovered := &types.SearchResult{ID: "recovered", Content: "不应绕过重排进入回答"}
	kb := &recoveryKnowledgeBaseService{results: []*types.SearchResult{recovered}}
	plugin := NewPluginRerank(&EventManager{}, &recoveryModelService{model: reranker}, kb)
	chatManage := newRecoveryChatManage(true)
	chatManage.SearchResult = []*types.SearchResult{{ID: "initial", Content: "空室情况未明确"}}

	err := plugin.OnEvent(context.Background(), types.CHUNK_RERANK, chatManage, func() *PluginError { return nil })
	if err != ErrSearchNothing {
		t.Fatalf("OnEvent() error = %#v, want ErrSearchNothing", err)
	}
	if len(kb.calls) == 0 || len(reranker.queries) != 2 {
		t.Fatalf("recovery calls = search %d, rerank %d; want 1+", len(kb.calls), len(reranker.queries))
	}
	if len(chatManage.RerankResult) != 0 {
		t.Fatalf("raw candidates exposed as rerank result: %#v", chatManage.RerankResult)
	}
}

func newRecoveryChatManage(queryExpansion bool) *types.ChatManage {
	return &types.ChatManage{
		PipelineRequest: types.PipelineRequest{
			Query:                "空室情况是什么",
			SearchTargets:        types.SearchTargets{{Type: types.SearchTargetTypeKnowledgeBase, KnowledgeBaseID: "kb-1"}},
			RerankModelID:        "rerank-1",
			RerankTopK:           5,
			RerankThreshold:      0.3,
			EnableQueryExpansion: queryExpansion,
		},
		PipelineState: types.PipelineState{
			RewriteQuery: "空室情况",
		},
	}
}
