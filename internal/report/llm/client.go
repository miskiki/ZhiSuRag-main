// Package llm 提供一个 OpenAI 兼容的最小补全客户端。
//
// 只做一件事：发 system + user 两条消息，取回文本。不绑定任何厂商 SDK——
// 本地 llama.cpp、vLLM、云端 OpenAI 兼容接口都走这套协议。
package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// 环境变量，便于在不同部署环境切换模型而无需改代码。
const (
	envEndpoint = "REPORT_LLM_ENDPOINT"
	envModel    = "REPORT_LLM_MODEL"
	envTimeout  = "REPORT_LLM_TIMEOUT"
)

// 默认指向本地 llama.cpp 服务。
const (
	defaultEndpoint = "http://127.0.0.1:8081/v1/chat/completions"
	defaultModel    = "qwen3.6-35b-a3b"
	defaultTimeout  = 120 * time.Second
	contextWindow   = 32768
	contextReserve  = 4096
	defaultOutput   = 4096
	responseLimit   = 4 << 20
)

var (
	ErrContextBudget = errors.New("报告模型请求超过上下文预算")
	ErrOutputLimit   = errors.New("报告模型响应被截断")
)

// Fits reserves the output budget and framing overhead. Use UTF-8 byte count
// as a conservative fallback when no provider tokenizer is available.
func Fits(system, user string, outputTokens int) bool {
	if outputTokens <= 0 {
		outputTokens = defaultOutput
	}
	return outputTokens <= contextWindow-contextReserve &&
		len(system)+len(user) <= contextWindow-contextReserve-outputTokens
}

// Client 是 OpenAI 兼容的补全客户端。
type Client struct {
	endpoint  string
	model     string
	maxTokens int
	http      *http.Client
}

// Options 是构造客户端的显式配置。
//
// 每个字段都可以留空：留空时依次回退到环境变量、内置默认值。这样配置文件
// 只写关心的项也不会把其它项打空。
type Options struct {
	// BaseURL 是服务地址，可以是根地址（http://host:8081/v1），
	// 也可以是完整的 .../chat/completions。
	BaseURL string
	Model   string
	// Timeout 是单次请求超时。<= 0 视为未设置。
	Timeout time.Duration
}

// New 按环境变量构造客户端，未设置时使用本地默认值。
func New() *Client {
	return NewWith(Options{})
}

// NewWith 按显式配置构造客户端，未配置的项回退到环境变量与默认值。
func NewWith(o Options) *Client {
	ep := o.BaseURL
	if ep == "" {
		ep = os.Getenv(envEndpoint)
	}
	if ep == "" {
		ep = defaultEndpoint
	}
	ep = normalizeEndpoint(ep)

	m := o.Model
	if m == "" {
		m = os.Getenv(envModel)
	}
	if m == "" {
		m = defaultModel
	}

	timeout := o.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
		if v := os.Getenv(envTimeout); v != "" {
			if d, err := time.ParseDuration(v); err == nil && d > 0 {
				timeout = d
			}
		}
	}
	return &Client{
		endpoint:  ep,
		model:     m,
		maxTokens: defaultOutput,
		http:      &http.Client{Timeout: timeout},
	}
}

// completionsSuffix 是 OpenAI 兼容接口的补全路径。
const completionsSuffix = "/chat/completions"

// normalizeEndpoint 把服务根地址补成完整的补全地址。
// 已经带 /chat/completions 的原样返回，避免拼成两层路径。
func normalizeEndpoint(raw string) string {
	s := strings.TrimRight(strings.TrimSpace(raw), "/")
	if strings.HasSuffix(s, completionsSuffix) {
		return s
	}
	return s + completionsSuffix
}

// WithMaxTokens 覆盖单次输出上限。语义匹配的输出长度与字段数成正比，
// 批大时可上调。
func (c *Client) WithMaxTokens(n int) *Client {
	if n > 0 {
		c.maxTokens = n
	}
	return c
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model       string        `json:"model"`
	Messages    []chatMessage `json:"messages"`
	Temperature float64       `json:"temperature"`
	MaxTokens   int           `json:"max_tokens"`
}

type chatResponse struct {
	Choices []struct {
		Message      chatMessage `json:"message"`
		FinishReason string      `json:"finish_reason"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

// Complete 发送一次补全请求。
func (c *Client) Complete(ctx context.Context, system, user string) (string, error) {
	if !Fits(system, user, c.maxTokens) {
		return "", ErrContextBudget
	}
	body, err := json.Marshal(chatRequest{
		Model: c.model,
		Messages: []chatMessage{
			{Role: "system", Content: system},
			{Role: "user", Content: user},
		},
		// 温度取 0：映射任务要的是确定性，同一输入反复问应得到同一答案。
		Temperature: 0,
		MaxTokens:   c.maxTokens,
	})
	if err != nil {
		return "", fmt.Errorf("llm: 序列化请求失败: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("报告成文服务暂时不可用")
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", fmt.Errorf("报告成文服务暂时不可用")
	}
	defer func() { _ = resp.Body.Close() }()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, responseLimit+1))
	if err != nil {
		return "", fmt.Errorf("llm: 读取响应失败: %w", err)
	}
	if len(raw) > responseLimit {
		return "", ErrOutputLimit
	}

	if resp.StatusCode != http.StatusOK {
		if resp.StatusCode == http.StatusRequestEntityTooLarge || isContextBudgetMessage(string(raw)) {
			return "", fmt.Errorf("%w（HTTP %d）", ErrContextBudget, resp.StatusCode)
		}
		return "", fmt.Errorf("llm: 服务返回 HTTP %d", resp.StatusCode)
	}

	var out chatResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", fmt.Errorf("llm: 响应不是合法 JSON: %w", err)
	}
	if out.Error != nil {
		if isContextBudgetMessage(out.Error.Message) {
			return "", ErrContextBudget
		}
		return "", fmt.Errorf("报告成文服务暂时不可用")
	}
	if len(out.Choices) == 0 {
		return "", fmt.Errorf("llm: 响应不含任何 choice")
	}
	switch out.Choices[0].FinishReason {
	case "", "stop":
	case "length", "max_tokens":
		return "", ErrOutputLimit
	default:
		return "", fmt.Errorf("报告成文未正常结束")
	}
	return out.Choices[0].Message.Content, nil
}

func isContextBudgetMessage(message string) bool {
	message = strings.ToLower(message)
	return strings.Contains(message, "exceed_context_size") ||
		strings.Contains(message, "context_length_exceeded") ||
		strings.Contains(message, "maximum context length") ||
		strings.Contains(message, "context length exceeded")
}
