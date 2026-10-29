package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/Tencent/WeKnora/internal/models/embedding"
	"github.com/Tencent/WeKnora/internal/types"
)

func TestTableMetadataChunksApplyUploadConfigAndPreserveContent(t *testing.T) {
	for _, strategy := range []string{"auto", "heading", "heuristic", "recursive", "legacy"} {
		t.Run(strategy, func(t *testing.T) {
			r := &extractionResources{knowledge: &types.Knowledge{ID: "doc", KnowledgeBaseID: "kb", TenantID: 1, Title: "监测表.xlsx"}, knowledgeBase: &types.KnowledgeBase{ChunkingConfig: types.ChunkingConfig{ChunkSize: 512}}}
			err := r.knowledge.SetProcessOverrides(&types.KnowledgeProcessOverrides{ChunkingConfig: &types.ChunkingConfig{ChunkSize: 64, ChunkOverlap: 8, Strategy: strategy, TokenLimit: 100}})
			if err != nil {
				t.Fatal(err)
			}
			summary := strings.Repeat("表格用于监测帮扶情况。", 30)
			columns := "**帮扶金额（元）**\n" + strings.Repeat("记录实际发放金额，单位为元。", 40) + "\n\n**人数（人）**\n" + strings.Repeat("记录覆盖人数。", 20)
			budget := embedding.InputBudget{Limit: 120, Count: func(_ context.Context, s string) (int, error) { return utf8.RuneCountInString(s), nil }}
			chunks, err := buildTableMetadataChunks(context.Background(), r, summary, columns, budget)
			if err != nil {
				t.Fatal(err)
			}
			if len(chunks) <= 2 {
				t.Fatalf("upload size ignored: %d chunks", len(chunks))
			}
			for i, c := range chunks {
				if c.KnowledgeID != "doc" || c.ChunkIndex != i || c.ContextHeader == "" {
					t.Fatalf("missing identity/context: %+v", c)
				}
				if utf8.RuneCountInString(c.Content) > 64 {
					t.Fatalf("size ignored: %d", utf8.RuneCountInString(c.Content))
				}
				if utf8.RuneCountInString(c.EmbeddingContent()) > 100 {
					t.Fatal("final input exceeds upload token budget")
				}
				if i > 0 && c.PreChunkID != chunks[i-1].ID {
					t.Fatal("broken previous link")
				}
				if i+1 < len(chunks) && c.NextChunkID != chunks[i+1].ID {
					t.Fatal("broken next link")
				}
			}
			for kind, original := range map[types.ChunkType]string{types.ChunkTypeTableSummary: summary, types.ChunkTypeTableColumn: columns} {
				covered := make([]bool, utf8.RuneCountInString(original))
				runes := []rune(original)
				for _, c := range chunks {
					if c.ChunkType != kind {
						continue
					}
					if string(runes[c.StartAt:c.EndAt]) != c.Content {
						t.Fatal("source offsets/content changed")
					}
					for j := c.StartAt; j < c.EndAt; j++ {
						covered[j] = true
					}
				}
				for j, ok := range covered {
					if !ok {
						t.Fatalf("lost source rune %d", j)
					}
				}
			}
		})
	}
}

// Opt-in smoke test for a reachable model; never stores files or vectors.
func TestTableMetadataChunksLiveEmbedding(t *testing.T) {
	baseURL := os.Getenv("ZHISHU_TEST_EMBEDDING_URL")
	model := os.Getenv("ZHISHU_TEST_EMBEDDING_MODEL")
	if baseURL == "" || model == "" {
		t.Skip("set ZHISHU_TEST_EMBEDDING_URL and ZHISHU_TEST_EMBEDDING_MODEL for live smoke test")
	}
	parsed, err := url.Parse(baseURL)
	if err != nil {
		t.Fatal(err)
	}
	withSSRFWhitelist(t, parsed.Hostname())
	e, err := embedding.NewOpenAIEmbedder("", baseURL, model, 511, 0, "live-smoke", nil)
	if err != nil {
		t.Fatal(err)
	}
	r := &extractionResources{knowledge: &types.Knowledge{ID: "live-smoke", Title: "帮扶情况表.xlsx"}, knowledgeBase: &types.KnowledgeBase{ChunkingConfig: types.ChunkingConfig{ChunkSize: 256, ChunkOverlap: 30, Strategy: "auto"}}}
	budget := embedding.NewInputBudget(e)
	summary := strings.Repeat("表格记录各乡镇帮扶金额和覆盖人数，供统计分析使用。", 30)
	columns := "**帮扶金额（元）**\n" + strings.Repeat("记录实际发放金额，单位为元，按发放日期统计。", 40) + "\n\n**覆盖人数（人）**\n" + strings.Repeat("记录享受帮扶政策的人数，单位为人。", 30)
	originalTokens, err := budget.Count(context.Background(), columns)
	if err != nil {
		t.Fatal(err)
	}
	if originalTokens <= 512 {
		t.Fatalf("live sample should exceed the original batch limit: %d", originalTokens)
	}
	chunks, err := buildTableMetadataChunks(context.Background(), r, summary, columns, budget)
	if err != nil {
		t.Fatal(err)
	}
	maxTokens, dimension := 0, 0
	for _, c := range chunks {
		n, err := budget.Count(context.Background(), c.EmbeddingContent())
		if err != nil {
			t.Fatal(err)
		}
		if n > 511 {
			t.Fatalf("oversized final input: %d", n)
		}
		maxTokens = max(maxTokens, n)
		vector, err := e.Embed(context.Background(), c.EmbeddingContent())
		if err != nil {
			t.Fatalf("chunk %d: %v", c.ChunkIndex, err)
		}
		if len(vector) == 0 {
			t.Fatal("empty embedding")
		}
		if dimension != 0 && len(vector) != dimension {
			t.Fatal("inconsistent dimensions")
		}
		dimension = len(vector)
	}
	t.Logf("original column metadata=%d tokens; live model accepted %d chunks; maximum final input=%d tokens; vector dimensions=%d", originalTokens, len(chunks), maxTokens, dimension)
}

// Exercise the real OpenAI-compatible HTTP client against an upstream which
// rejects oversized inputs, rather than asserting only estimated chunk sizes.
func TestTableMetadataChunksEmbeddingRoundTrip(t *testing.T) {
	withSSRFWhitelist(t, "127.0.0.1")
	embedded := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/tokenize" {
			var body struct {
				Content string `json:"content"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			json.NewEncoder(w).Encode(map[string]any{"tokens": make([]int, len([]byte(body.Content))+2)})
			return
		}
		if r.URL.Path != "/v1/embeddings" {
			t.Errorf("unexpected path: %s", r.URL.Path)
			w.WriteHeader(404)
			return
		}
		var body struct {
			Input []string `json:"input"`
		}
		json.NewDecoder(r.Body).Decode(&body)
		var data []map[string]any
		for i, s := range body.Input {
			if len([]byte(s))+2 > 512 {
				w.WriteHeader(500)
				t.Error("oversized input reached embedding")
				return
			}
			embedded++
			data = append(data, map[string]any{"index": i, "embedding": []float32{0.1, 0.2}})
		}
		json.NewEncoder(w).Encode(map[string]any{"data": data})
	}))
	defer server.Close()
	e, err := embedding.NewOpenAIEmbedder("", server.URL+"/v1", "Qwen3-Embedding", 511, 2, "model", nil)
	if err != nil {
		t.Fatal(err)
	}
	r := &extractionResources{knowledge: &types.Knowledge{ID: "doc", Title: "帮扶情况表.xlsx"}, knowledgeBase: &types.KnowledgeBase{ChunkingConfig: types.ChunkingConfig{ChunkSize: 256, ChunkOverlap: 30, Strategy: "auto"}}}
	chunks, err := buildTableMetadataChunks(context.Background(), r, strings.Repeat("表格记录帮扶金额及人数。", 80), "**帮扶金额（元）**\n"+strings.Repeat("金额单位为元，按实际发放金额统计。", 100), embedding.NewInputBudget(e))
	if err != nil {
		t.Fatal(err)
	}
	var inputs []string
	for _, c := range chunks {
		inputs = append(inputs, c.EmbeddingContent())
	}
	vectors, err := e.BatchEmbed(context.Background(), inputs)
	if err != nil || len(vectors) != len(chunks) || embedded != len(chunks) {
		t.Fatalf("embedding roundtrip failed: %d/%d %v", embedded, len(chunks), err)
	}
}

func TestTableMetadataChunksBoundUnicodeAndContext(t *testing.T) {
	r := &extractionResources{knowledge: &types.Knowledge{ID: "doc", Title: strings.Repeat("超长表名", 100)}, knowledgeBase: &types.KnowledgeBase{ChunkingConfig: types.ChunkingConfig{ChunkSize: 256}}}
	b := embedding.InputBudget{Limit: 80, Count: func(_ context.Context, s string) (int, error) { return len([]byte(s)) + 2, nil }}
	chunks, err := buildTableMetadataChunks(context.Background(), r, "摘要", "**金额（元）**\n"+strings.Repeat("金额🧪", 100), b)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range chunks {
		if !utf8.ValidString(c.Content) || len([]byte(c.EmbeddingContent()))+2 > 80 {
			t.Fatal("unsafe input")
		}
		if c.ChunkType == types.ChunkTypeTableColumn && !strings.Contains(c.ContextHeader, "金额") {
			t.Fatal("long title displaced field identity")
		}
	}
}

func TestTableMetadataChunksDefaultsAndCounterErrors(t *testing.T) {
	r := &extractionResources{knowledge: &types.Knowledge{ID: "doc", Title: "数据表"}, knowledgeBase: &types.KnowledgeBase{}}
	chunks, err := buildTableMetadataChunks(context.Background(), r, "摘要", "字段说明", embedding.NewInputBudget(nil))
	if err != nil || len(chunks) != 2 {
		t.Fatalf("legacy short descriptions: %d %v", len(chunks), err)
	}
	if chunks[1].ParentChunkID != chunks[0].ID {
		t.Fatal("table link lost")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := buildTableMetadataChunks(ctx, r, "摘要", "字段", embedding.NewInputBudget(nil)); err != context.Canceled {
		t.Fatalf("cancellation lost: %v", err)
	}
}
