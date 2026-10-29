package embedding

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	secutils "github.com/Tencent/WeKnora/internal/utils"
)

// InputBudget is used by spreadsheet metadata ingestion only. It does not
// change embedding requests or sizing in existing document/query paths.
type InputBudget struct {
	Limit int
	Count func(context.Context, string) (int, error)
}

// NewInputBudget uses llama.cpp's optional tokenizer on OpenAI-compatible
// endpoints. Other providers fall back to UTF-8 bytes plus special-token room,
// deliberately favoring smaller chunks over a language-based token estimate.
// The returned counter is owned by one ingestion task (not shared concurrently).
func NewInputBudget(model Embedder) InputBudget {
	b := InputBudget{Limit: 511, Count: func(ctx context.Context, s string) (int, error) { return len([]byte(s)) + 2, ctx.Err() }}
	for model != nil {
		switch e := model.(type) {
		case *debugEmbedder:
			model = e.inner
		case *langfuseEmbedder:
			model = e.inner
		case *concurrencyEmbedder:
			model = e.inner
		case *OpenAIEmbedder:
			if e.truncatePromptTokens > 0 && e.truncatePromptTokens < b.Limit {
				b.Limit = e.truncatePromptTokens
			}
			fallback := b.Count
			unsupported := false
			b.Count = func(ctx context.Context, s string) (int, error) {
				if unsupported {
					return fallback(ctx, s)
				}
				body, _ := json.Marshal(map[string]any{"content": s, "add_special": true})
				url := strings.TrimSuffix(strings.TrimRight(e.baseURL, "/"), "/v1") + "/tokenize"
				req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
				if err != nil {
					return 0, err
				}
				req.Header.Set("Content-Type", "application/json")
				req.Header.Set("Authorization", "Bearer "+e.apiKey)
				secutils.ApplyCustomHeaders(req, e.customHeaders)
				resp, err := e.httpClient.Do(req)
				if err != nil {
					if ctx.Err() != nil {
						return 0, ctx.Err()
					}
					unsupported = true
					return fallback(ctx, s)
				}
				defer resp.Body.Close()
				if resp.StatusCode != http.StatusOK {
					unsupported = true
					return fallback(ctx, s)
				}
				var result struct {
					Tokens []json.RawMessage `json:"tokens"`
				}
				if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&result); err != nil {
					unsupported = true
					return fallback(ctx, s)
				}
				if result.Tokens == nil || len(result.Tokens) == 0 && s != "" {
					unsupported = true
					return fallback(ctx, s)
				}
				return len(result.Tokens), nil
			}
			return b
		default:
			return b
		}
	}
	return b
}
