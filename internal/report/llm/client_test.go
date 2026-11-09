package llm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newTestClient(srv *httptest.Server) *Client {
	c := New()
	c.endpoint = srv.URL
	return c
}

func TestCompleteSuccess(t *testing.T) {
	var gotBody chatRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"映射结果"}}]}`))
	}))
	defer srv.Close()

	got, err := newTestClient(srv).Complete(context.Background(), "系统提示", "用户提示")
	if err != nil {
		t.Fatal(err)
	}
	if got != "映射结果" {
		t.Errorf("内容 = %q", got)
	}
	if gotBody.Temperature != 0 {
		t.Errorf("温度必须为 0（映射任务要确定性），实际 %v", gotBody.Temperature)
	}
	if len(gotBody.Messages) != 2 || gotBody.Messages[0].Role != "system" || gotBody.Messages[1].Role != "user" {
		t.Errorf("消息结构错误: %+v", gotBody.Messages)
	}
	if gotBody.Messages[1].Content != "用户提示" {
		t.Errorf("用户消息未正确传递: %q", gotBody.Messages[1].Content)
	}
}

func TestCompleteHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("model not loaded"))
	}))
	defer srv.Close()

	_, err := newTestClient(srv).Complete(context.Background(), "s", "u")
	if err == nil {
		t.Fatal("非 200 应报错")
	}
	if !strings.Contains(err.Error(), "500") {
		t.Errorf("错误信息应含状态码，实际: %v", err)
	}
}

func TestCompleteMalformedJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`<html>502 Bad Gateway</html>`))
	}))
	defer srv.Close()

	if _, err := newTestClient(srv).Complete(context.Background(), "s", "u"); err == nil {
		t.Fatal("非 JSON 响应应报错")
	}
}

func TestCompleteNoChoices(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"choices":[]}`))
	}))
	defer srv.Close()

	if _, err := newTestClient(srv).Complete(context.Background(), "s", "u"); err == nil {
		t.Fatal("空 choices 应报错")
	}
}

func TestCompleteServiceError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"error":{"message":"context length exceeded"}}`))
	}))
	defer srv.Close()

	_, err := newTestClient(srv).Complete(context.Background(), "s", "u")
	if err == nil || !strings.Contains(err.Error(), "context length") {
		t.Errorf("应透出服务端错误信息，实际: %v", err)
	}
}

func TestCompleteContextCancelled(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"x"}}]}`))
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := newTestClient(srv).Complete(ctx, "s", "u"); err == nil {
		t.Fatal("已取消的 ctx 应报错")
	}
}

func TestEnvDefaults(t *testing.T) {
	c := New()
	if c.model == "" {
		t.Error("默认模型名不应为空")
	}
	if !strings.Contains(c.endpoint, "/v1/chat/completions") {
		t.Errorf("默认端点应为 OpenAI 兼容路径，实际 %s", c.endpoint)
	}
}
