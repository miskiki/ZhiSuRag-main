package narrative

import (
	"context"
	"errors"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/Tencent/WeKnora/internal/report/source"
)

type fakeSearcher struct {
	hits map[string][]source.SearchHit
	err  error
	seen []source.SearchRequest
}

func (f *fakeSearcher) Search(_ context.Context, req source.SearchRequest) ([]source.SearchHit, error) {
	f.seen = append(f.seen, req)
	if f.err != nil {
		return nil, f.err
	}
	return f.hits[req.Query], nil
}

func TestCollectMergesAndDedupes(t *testing.T) {
	f := &fakeSearcher{hits: map[string][]source.SearchHit{
		"新识别": {
			{ChunkID: "c1", KnowledgeID: "d1", DocTitle: "A.xlsx", Content: "新识别 12 户", Score: 0.6},
			{ChunkID: "c2", KnowledgeID: "d1", DocTitle: "A.xlsx", Content: "新识别 30 人", Score: 0.9},
		},
		"风险消除": {
			{ChunkID: "c2", KnowledgeID: "d1", DocTitle: "A.xlsx", Content: "新识别 30 人", Score: 0.95},
			{ChunkID: "c3", KnowledgeID: "d2", DocTitle: "B.docx", Content: "消除率 88%", Score: 0.7},
		},
	}}

	r := New(f)
	got, err := r.Collect(context.Background(), Options{Queries: []string{"新识别", "风险消除"}})
	if err != nil {
		t.Fatalf("Collect 失败: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("去重后条数 = %d, want 3", len(got))
	}
	// 按分数降序：c2(0.95) > c3(0.7) > c1(0.6)
	wantOrder := []string{"c2", "c3", "c1"}
	for i, e := range got {
		if e.ChunkID != wantOrder[i] {
			t.Errorf("第 %d 条 = %s, want %s", i, e.ChunkID, wantOrder[i])
		}
	}
	// 重复命中的分块应保留较高分
	if got[0].Score != 0.95 {
		t.Errorf("c2 分数 = %v, want 0.95（应保留较高分）", got[0].Score)
	}
}

func TestCollectCapsMaxChunks(t *testing.T) {
	f := &fakeSearcher{hits: map[string][]source.SearchHit{
		"q": {
			{ChunkID: "c1", Content: "1", Score: 0.9},
			{ChunkID: "c2", Content: "2", Score: 0.8},
			{ChunkID: "c3", Content: "3", Score: 0.7},
		},
	}}
	got, err := New(f).Collect(context.Background(), Options{Queries: []string{"q"}, MaxChunks: 2})
	if err != nil {
		t.Fatalf("Collect 失败: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("条数 = %d, want 2", len(got))
	}
}

func TestCollectTruncatesQuoteOnRuneBoundary(t *testing.T) {
	long := strings.Repeat("防止返贫监测", 100) // 600 个字符
	f := &fakeSearcher{hits: map[string][]source.SearchHit{
		"q": {{ChunkID: "c1", Content: long, Score: 0.9}},
	}}
	got, err := New(f).Collect(context.Background(), Options{
		Queries: []string{"q"}, QuoteMaxRunes: 10,
	})
	if err != nil {
		t.Fatalf("Collect 失败: %v", err)
	}
	quote := got[0].Quote
	if n := utf8.RuneCountInString(quote); n > 10 {
		t.Errorf("原文长度 = %d 字符, want <= 10", n)
	}
	if !utf8.ValidString(quote) {
		t.Error("截断后不是合法 UTF-8，说明按字节切断了中文")
	}
	if !strings.HasSuffix(quote, "…") {
		t.Errorf("截断应带省略号，实际: %q", quote)
	}
}

func TestCollectShortQuoteNotTruncated(t *testing.T) {
	f := &fakeSearcher{hits: map[string][]source.SearchHit{
		"q": {{ChunkID: "c1", Content: "短文本", Score: 0.9}},
	}}
	got, err := New(f).Collect(context.Background(), Options{Queries: []string{"q"}, QuoteMaxRunes: 50})
	if err != nil {
		t.Fatal(err)
	}
	if got[0].Quote != "短文本" {
		t.Errorf("未超长不应截断，实际: %q", got[0].Quote)
	}
}

func TestCollectRequiresQueries(t *testing.T) {
	if _, err := New(&fakeSearcher{}).Collect(context.Background(), Options{}); err == nil {
		t.Fatal("空查询列表应报错")
	}
}

func TestCollectEmptyHitsIsNotError(t *testing.T) {
	got, err := New(&fakeSearcher{}).Collect(context.Background(), Options{Queries: []string{"查不到"}})
	if err != nil {
		t.Fatalf("无命中不应报错（应走披露流程）: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("无命中应返回空集合，实际 %d 条", len(got))
	}
}

func TestCollectWrapsSearchError(t *testing.T) {
	f := &fakeSearcher{err: errors.New("索引不可用")}
	_, err := New(f).Collect(context.Background(), Options{Queries: []string{"q"}})
	if err == nil {
		t.Fatal("检索失败应向上返回错误")
	}
	if !strings.Contains(err.Error(), "q") {
		t.Errorf("错误信息应包含失败的查询词，实际: %v", err)
	}
}

func TestCollectPassesScope(t *testing.T) {
	f := &fakeSearcher{}
	if _, err := New(f).Collect(context.Background(), Options{
		Queries:      []string{"q1"},
		KnowledgeIDs: []string{"d1", "d2"},
		TopK:         7,
		Threshold:    0.35,
	}); err != nil {
		t.Fatal(err)
	}
	if len(f.seen) != 1 {
		t.Fatalf("应发起 1 次检索，实际 %d", len(f.seen))
	}
	req := f.seen[0]
	if len(req.KnowledgeIDs) != 2 {
		t.Errorf("范围未透传: %+v", req.KnowledgeIDs)
	}
	if req.TopK != 7 || req.Threshold != 0.35 {
		t.Errorf("检索参数未透传: topK=%d threshold=%v", req.TopK, req.Threshold)
	}
}
