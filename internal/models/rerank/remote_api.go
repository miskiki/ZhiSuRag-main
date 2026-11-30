package rerank

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/Tencent/WeKnora/internal/logger"
	secutils "github.com/Tencent/WeKnora/internal/utils"
)

// OpenAIReranker implements a reranking system based on OpenAI models
type OpenAIReranker struct {
	modelName     string       // Name of the model used for reranking
	modelID       string       // Unique identifier of the model
	apiKey        string       // API key for authentication
	baseURL       string       // Base URL for API requests
	client        *http.Client // HTTP client for making API requests
	customHeaders map[string]string
	// truncatePromptTokens, when > 0, is sent as the vLLM-specific
	// truncate_prompt_tokens request field. It must never be sent by default:
	// providers that honor it (e.g. SiliconFlow) keep only the LAST N tokens of
	// the templated rerank prompt, which cuts the query off long documents and
	// collapses every relevance score to near zero (issue #2143).
	truncatePromptTokens int
}

// SetCustomHeaders 设置用户自定义 HTTP 请求头（类似 OpenAI Python SDK 的 extra_headers）。
func (r *OpenAIReranker) SetCustomHeaders(headers map[string]string) {
	r.customHeaders = headers
}

// RerankRequest represents a request to rerank documents based on relevance to a query
type RerankRequest struct {
	Model                string                 `json:"model"`                            // Model to use for reranking
	Query                string                 `json:"query"`                            // Query text to compare documents against
	Documents            []string               `json:"documents"`                        // List of document texts to rerank
	AdditionalData       map[string]interface{} `json:"additional_data,omitempty"`        // Optional additional data for the model
	TruncatePromptTokens int                    `json:"truncate_prompt_tokens,omitempty"` // Maximum prompt tokens to use (vLLM-specific, opt-in)
}

// RerankResponse represents the response from a reranking request
type RerankResponse struct {
	ID      string       `json:"id"`      // Request ID
	Model   string       `json:"model"`   // Model used for reranking
	Usage   UsageInfo    `json:"usage"`   // Token usage information
	Results []RankResult `json:"results"` // Ranked results with relevance scores
}

// UsageInfo contains information about token usage in the API request
type UsageInfo struct {
	TotalTokens int `json:"total_tokens"` // Total tokens consumed
}

// NewOpenAIReranker creates a new instance of OpenAI reranker with the provided configuration
func NewOpenAIReranker(config *RerankerConfig) (*OpenAIReranker, error) {
	apiKey := config.APIKey
	baseURL := "https://api.openai.com/v1"
	if url := config.BaseURL; url != "" {
		baseURL = url
	}
	if err := validateRerankBaseURL(baseURL); err != nil {
		return nil, err
	}

	// Optional opt-in for vLLM-style deployments that need server-side prompt
	// truncation. Configured via extra_config; never enabled by default.
	truncatePromptTokens := 0
	if config.ExtraConfig != nil {
		if raw := strings.TrimSpace(config.ExtraConfig["truncate_prompt_tokens"]); raw != "" {
			n, err := strconv.Atoi(raw)
			if err != nil || n <= 0 {
				return nil, fmt.Errorf("invalid truncate_prompt_tokens in extra_config: %q", raw)
			}
			truncatePromptTokens = n
		}
	}

	return &OpenAIReranker{
		modelName:            config.ModelName,
		modelID:              config.ModelID,
		apiKey:               apiKey,
		baseURL:              baseURL,
		client:               newRerankHTTPClient(0),
		truncatePromptTokens: truncatePromptTokens,
	}, nil
}

// Rerank performs document reranking based on relevance to the query
func (r *OpenAIReranker) Rerank(ctx context.Context, query string, documents []string) ([]RankResult, error) {
	if isQwen3CausalReranker(r.modelName) {
		return r.rerankQwen3Causal(ctx, query, documents)
	}

	// Build the request body. truncate_prompt_tokens is only included when
	// explicitly configured: sending it unconditionally corrupts scores on
	// providers that honor it (see OpenAIReranker.truncatePromptTokens).
	requestBody := &RerankRequest{
		Model:                r.modelName,
		Query:                query,
		Documents:            documents,
		TruncatePromptTokens: r.truncatePromptTokens,
	}

	jsonData, err := json.Marshal(requestBody)
	if err != nil {
		return nil, fmt.Errorf("marshal request body: %w", err)
	}

	// Send the request
	req, err := http.NewRequestWithContext(ctx, "POST", fmt.Sprintf("%s/rerank", r.baseURL), bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", r.apiKey))
	secutils.ApplyCustomHeaders(req, r.customHeaders)

	logger.Debugf(ctx, "%s", buildRerankRequestDebug(r.modelName, fmt.Sprintf("%s/rerank", r.baseURL), query, documents))

	resp, err := r.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("do request: %w", err)
	}
	defer resp.Body.Close()

	// Read the response
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response body: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Rerank API error: Http Status: %s", resp.Status)
	}

	var response RerankResponse
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, fmt.Errorf("unmarshal response: %w", err)
	}
	return response.Results, nil
}

type qwen3CompletionRequest struct {
	Model       string   `json:"model"`
	Prompt      []string `json:"prompt"`
	Temperature float64  `json:"temperature"`
	MaxTokens   int      `json:"max_tokens"`
	NProbs      int      `json:"n_probs"`
}

type qwen3CompletionResponse struct {
	Choices []qwen3CompletionChoice `json:"choices"`
}

type qwen3CompletionChoice struct {
	Index    int                     `json:"index"`
	Text     string                  `json:"text"`
	Logprobs *qwen3CompletionLogprob `json:"logprobs"`
}

type qwen3CompletionLogprob struct {
	Content []qwen3CompletionTokenScores `json:"content"`
}

type qwen3CompletionTokenScores struct {
	TopLogprobs []qwen3TokenLogprob `json:"top_logprobs"`
}

type qwen3TokenLogprob struct {
	Token   string  `json:"token"`
	Logprob float64 `json:"logprob"`
}

const qwen3RerankInstruction = "Given a web search query, retrieve relevant passages that answer the query"

func isQwen3CausalReranker(modelName string) bool {
	return strings.Contains(strings.ToLower(modelName), "qwen3-reranker")
}

func (r *OpenAIReranker) rerankQwen3Causal(ctx context.Context, query string, documents []string) ([]RankResult, error) {
	if len(documents) == 0 {
		return []RankResult{}, nil
	}

	prompts := make([]string, len(documents))
	for i, document := range documents {
		prompts[i] = buildQwen3RerankPrompt(query, document)
	}
	requestBody := qwen3CompletionRequest{
		Model:       r.modelName,
		Prompt:      prompts,
		Temperature: 0,
		MaxTokens:   1,
		NProbs:      20,
	}
	jsonData, err := json.Marshal(requestBody)
	if err != nil {
		return nil, fmt.Errorf("marshal Qwen3 rerank request: %w", err)
	}

	endpoint := fmt.Sprintf("%s/completions", r.baseURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, fmt.Errorf("create Qwen3 rerank request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", r.apiKey))
	secutils.ApplyCustomHeaders(req, r.customHeaders)

	logger.Debugf(ctx, "%s", buildRerankRequestDebug(r.modelName, endpoint, query, documents))

	resp, err := r.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("send Qwen3 rerank request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read Qwen3 rerank response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Qwen3 rerank API error: HTTP status %s", resp.Status)
	}

	var response qwen3CompletionResponse
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, fmt.Errorf("unmarshal Qwen3 rerank response: %w", err)
	}
	if len(response.Choices) != len(documents) {
		return nil, fmt.Errorf("Qwen3 rerank response returned %d choices for %d documents", len(response.Choices), len(documents))
	}

	results := make([]RankResult, 0, len(response.Choices))
	seen := make(map[int]struct{}, len(response.Choices))
	for _, choice := range response.Choices {
		if choice.Index < 0 || choice.Index >= len(documents) {
			return nil, fmt.Errorf("Qwen3 rerank response index %d is out of range for %d documents", choice.Index, len(documents))
		}
		if _, exists := seen[choice.Index]; exists {
			return nil, fmt.Errorf("Qwen3 rerank response contains duplicate index %d", choice.Index)
		}
		seen[choice.Index] = struct{}{}

		score, err := qwen3RelevanceScore(choice)
		if err != nil {
			return nil, fmt.Errorf("score Qwen3 rerank result %d: %w", choice.Index, err)
		}
		results = append(results, RankResult{
			Index:          choice.Index,
			Document:       DocumentInfo{Text: documents[choice.Index]},
			RelevanceScore: score,
		})
	}
	if len(seen) != len(documents) {
		return nil, fmt.Errorf("Qwen3 rerank response omitted one or more document indexes")
	}
	sort.SliceStable(results, func(i, j int) bool {
		return results[i].RelevanceScore > results[j].RelevanceScore
	})
	return results, nil
}

func buildQwen3RerankPrompt(query, document string) string {
	return "<|im_start|>system\n" +
		"Judge whether the Document meets the requirements based on the Query and the Instruct provided. Note that the answer can only be \"yes\" or \"no\"." +
		"<|im_end|>\n<|im_start|>user\n" +
		"<Instruct>: " + qwen3RerankInstruction + "\n\n" +
		"<Query>: " + query + "\n\n" +
		"<Document>: " + document + "<|im_end|>\n" +
		"<|im_start|>assistant\n<think>\n\n</think>\n\n"
}

func qwen3RelevanceScore(choice qwen3CompletionChoice) (float64, error) {
	var yesLogprob, noLogprob float64
	yesFound, noFound := false, false
	if choice.Logprobs != nil && len(choice.Logprobs.Content) > 0 {
		for _, token := range choice.Logprobs.Content[0].TopLogprobs {
			switch token.Token {
			case "yes":
				yesLogprob, yesFound = token.Logprob, true
			case "no":
				noLogprob, noFound = token.Logprob, true
			}
		}
	}

	// Match Qwen's reference scoring: use a low finite floor when one of the
	// yes/no tokens is outside the returned top probabilities.
	if !yesFound {
		yesLogprob = -10
	}
	if !noFound {
		noLogprob = -10
	}
	if !yesFound && !noFound {
		switch strings.ToLower(strings.TrimSpace(choice.Text)) {
		case "yes":
			return 1, nil
		case "no":
			return 0, nil
		default:
			return 0, fmt.Errorf("completion did not return yes/no tokens or probabilities")
		}
	}

	maxLogprob := math.Max(yesLogprob, noLogprob)
	yesWeight := math.Exp(yesLogprob - maxLogprob)
	noWeight := math.Exp(noLogprob - maxLogprob)
	return yesWeight / (yesWeight + noWeight), nil
}

// GetModelName returns the name of the reranking model
func (r *OpenAIReranker) GetModelName() string {
	return r.modelName
}

// GetModelID returns the unique identifier of the reranking model
func (r *OpenAIReranker) GetModelID() string {
	return r.modelID
}
