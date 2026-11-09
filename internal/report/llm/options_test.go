package llm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// 配置文件里通常只写服务根地址（http://host:8081/v1），
// 客户端要自己补全路径；已经写成完整地址的也不能被改坏。
func TestNewWithNormalizesEndpoint(t *testing.T) {
	cases := []struct{ in, want string }{
		{"http://127.0.0.1:8081/v1", "http://127.0.0.1:8081/v1/chat/completions"},
		{"http://127.0.0.1:8081/v1/", "http://127.0.0.1:8081/v1/chat/completions"},
		{"http://127.0.0.1:8081/v1/chat/completions", "http://127.0.0.1:8081/v1/chat/completions"},
		{"https://api.example.com/openai/v1", "https://api.example.com/openai/v1/chat/completions"},
	}
	for _, c := range cases {
		got := NewWith(Options{BaseURL: c.in}).endpoint
		if got != c.want {
			t.Errorf("BaseURL %q → %q，期望 %q", c.in, got, c.want)
		}
	}
}

// 空字段必须回退到默认值，不能让配置缺项把客户端打成残废。
func TestNewWithFallsBackToDefaults(t *testing.T) {
	t.Setenv(envEndpoint, "")
	t.Setenv(envModel, "")
	t.Setenv(envTimeout, "")

	c := NewWith(Options{})
	if c.endpoint != defaultEndpoint {
		t.Errorf("空 BaseURL 应回退默认端点，实际 %q", c.endpoint)
	}
	if c.model != defaultModel {
		t.Errorf("空 Model 应回退默认模型，实际 %q", c.model)
	}
	if c.http.Timeout != defaultTimeout {
		t.Errorf("非正超时应回退默认值，实际 %v", c.http.Timeout)
	}
}

// 显式配置优先于环境变量——部署方在配置文件里改了模型，就该按配置走。
func TestNewWithOverridesEnv(t *testing.T) {
	t.Setenv(envEndpoint, "http://env-host/v1/chat/completions")
	t.Setenv(envModel, "env-model")

	c := NewWith(Options{BaseURL: "http://cfg-host/v1", Model: "cfg-model", Timeout: 5 * time.Second})
	if c.endpoint != "http://cfg-host/v1/chat/completions" {
		t.Errorf("配置端点未生效: %q", c.endpoint)
	}
	if c.model != "cfg-model" {
		t.Errorf("配置模型未生效: %q", c.model)
	}
	if c.http.Timeout != 5*time.Second {
		t.Errorf("配置超时未生效: %v", c.http.Timeout)
	}
}

// 按配置构造出来的客户端必须能真的发请求。
func TestNewWithClientWorks(t *testing.T) {
	var gotModel string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("请求路径 = %q", r.URL.Path)
		}
		raw, _ := io.ReadAll(r.Body)
		var req chatRequest
		_ = json.Unmarshal(raw, &req)
		gotModel = req.Model
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"好"}}]}`))
	}))
	defer srv.Close()

	c := NewWith(Options{BaseURL: srv.URL + "/v1", Model: "m1"})
	got, err := c.Complete(context.Background(), "s", "u")
	if err != nil {
		t.Fatal(err)
	}
	if got != "好" {
		t.Errorf("内容 = %q", got)
	}
	if gotModel != "m1" {
		t.Errorf("请求携带模型 = %q，期望 m1", gotModel)
	}
}
