package embedding

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	secutils "github.com/Tencent/WeKnora/internal/utils"
)

func allowInputBudgetTestServer(t *testing.T) {
	t.Helper()
	t.Setenv("SSRF_WHITELIST", "127.0.0.1")
	secutils.ResetSSRFWhitelistForTest()
	t.Cleanup(secutils.ResetSSRFWhitelistForTest)
}

func TestInputBudgetUsesTokenizerThroughWrappers(t *testing.T) {
	allowInputBudgetTestServer(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/tokenize" || r.Header.Get("Authorization") != "Bearer test" {
			t.Errorf("wrong tokenizer request: %s", r.URL.Path)
		}
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		if body["add_special"] != true || body["content"] != "金额" {
			t.Errorf("wrong body: %v", body)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"tokens":[1,2,3]}`))
	}))
	defer server.Close()
	e, err := NewOpenAIEmbedder("test", server.URL+"/v1", "qwen", 511, 0, "id", nil)
	if err != nil {
		t.Fatal(err)
	}
	b := NewInputBudget(&debugEmbedder{inner: &langfuseEmbedder{inner: &concurrencyEmbedder{inner: e}}})
	n, err := b.Count(context.Background(), "金额")
	if err != nil || n != 3 || b.Limit != 511 {
		t.Fatalf("budget=%d count=%d error=%v", b.Limit, n, err)
	}
}
func TestInputBudgetUnsupportedTokenizerFallsBackOnce(t *testing.T) {
	allowInputBudgetTestServer(t)
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls++; http.NotFound(w, r) }))
	defer server.Close()
	e, err := NewOpenAIEmbedder("", server.URL+"/v1", "qwen", 0, 0, "id", nil)
	if err != nil {
		t.Fatal(err)
	}
	b := NewInputBudget(e)
	for i := 0; i < 2; i++ {
		n, err := b.Count(context.Background(), "金额🧪")
		if err != nil || n != 12 {
			t.Fatalf("fallback count=%d error=%v", n, err)
		}
	}
	if calls != 1 {
		t.Fatalf("unsupported tokenizer probed %d times", calls)
	}
}
func TestInputBudgetOptionalTokenizerFailureUsesConservativeBudget(t *testing.T) {
	allowInputBudgetTestServer(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(500) }))
	defer server.Close()
	e, _ := NewOpenAIEmbedder("", server.URL, "qwen", 0, 0, "id", nil)
	if n, err := NewInputBudget(e).Count(context.Background(), "text"); err != nil || n != 6 {
		t.Fatalf("optional tokenizer failure blocked ingestion: %d %v", n, err)
	}
}

func TestInputBudgetCapsConfiguredModelWindowAndHonorsCancellation(t *testing.T) {
	e := &OpenAIEmbedder{truncatePromptTokens: 8192}
	b := NewInputBudget(e)
	if b.Limit != 511 {
		t.Fatalf("unsafe default physical-batch budget %d", b.Limit)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := NewInputBudget(nil).Count(ctx, "text"); err != context.Canceled {
		t.Fatalf("cancellation lost: %v", err)
	}
}

func TestInputBudgetOptionalTokenizerMalformedResponseFallsBack(t *testing.T) {
	allowInputBudgetTestServer(t)
	for _, body := range []string{`{"data":[]}`, `<html>gateway fallback</html>`, `{"tokens":[]}`} {
		t.Run(body, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(body)) }))
			defer server.Close()
			e, err := NewOpenAIEmbedder("", server.URL, "qwen", 0, 0, "id", nil)
			if err != nil {
				t.Fatal(err)
			}
			n, err := NewInputBudget(e).Count(context.Background(), "金额")
			if err != nil || n != 8 {
				t.Fatalf("optional response blocked safe fallback: %d %v", n, err)
			}
		})
	}
}
