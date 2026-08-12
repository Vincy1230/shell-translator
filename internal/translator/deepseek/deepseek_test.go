package deepseek

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Vincy1230/shell-translator/internal/translator"
)

func TestNewRequiresAPIKey(t *testing.T) {
	if _, err := New(translator.Options{}); err == nil {
		t.Fatal("空 API Key 应该报错，实际没有")
	}
}

func TestNewUsesCustomModelAndBaseURL(t *testing.T) {
	tr, err := New(translator.Options{APIKey: "k", Model: "custom-model", BaseURL: "https://example.com/v1"})
	if err != nil {
		t.Fatal(err)
	}
	c := tr.(*client)
	if c.model != "custom-model" {
		t.Errorf("model = %q, want custom-model", c.model)
	}
	if c.endpoint != "https://example.com/v1" {
		t.Errorf("endpoint = %q, want https://example.com/v1", c.endpoint)
	}
}

func TestNewFallsBackToDefaults(t *testing.T) {
	tr, err := New(translator.Options{APIKey: "k"})
	if err != nil {
		t.Fatal(err)
	}
	c := tr.(*client)
	if c.model != defaultModel {
		t.Errorf("model = %q, want %q", c.model, defaultModel)
	}
	if c.endpoint != defaultEndpoint {
		t.Errorf("endpoint = %q, want %q", c.endpoint, defaultEndpoint)
	}
}

func TestTranslateSendsExpectedRequestAndParsesResponse(t *testing.T) {
	var gotReq chatRequest
	var gotAuth string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		if err := json.NewDecoder(r.Body).Decode(&gotReq); err != nil {
			t.Fatalf("解析请求体失败: %v", err)
		}
		resp := chatResponse{
			Choices: []struct {
				Message chatMessage `json:"message"`
			}{
				{Message: chatMessage{Role: "assistant", Content: "  你好，世界  \n"}},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	c := &client{
		apiKey:     "test-key",
		endpoint:   srv.URL,
		model:      defaultModel,
		httpClient: srv.Client(),
	}

	got, err := c.Translate(context.Background(), "Hello, world", "en", "zh-CN")
	if err != nil {
		t.Fatalf("Translate 返回错误: %v", err)
	}
	if got != "你好，世界" {
		t.Errorf("译文 = %q，应去除首尾空白得到 %q", got, "你好，世界")
	}
	if gotAuth != "Bearer test-key" {
		t.Errorf("Authorization header = %q, want %q", gotAuth, "Bearer test-key")
	}
	if gotReq.Model != defaultModel {
		t.Errorf("model = %q, want %q", gotReq.Model, defaultModel)
	}
	if len(gotReq.Messages) != 2 || gotReq.Messages[1].Content != "Hello, world" {
		t.Errorf("messages 构造不符合预期: %+v", gotReq.Messages)
	}
}

func TestTranslateReportsAPIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"error": map[string]string{"message": "Invalid API key"},
		})
	}))
	defer srv.Close()

	c := &client{apiKey: "bad-key", endpoint: srv.URL, model: defaultModel, httpClient: srv.Client()}
	_, err := c.Translate(context.Background(), "hi", "en", "zh-CN")
	if err == nil {
		t.Fatal("期望返回错误，实际没有")
	}
}

func TestTranslateEmptyTextSkipsRequest(t *testing.T) {
	called := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
	}))
	defer srv.Close()

	c := &client{apiKey: "k", endpoint: srv.URL, model: defaultModel, httpClient: srv.Client()}
	got, err := c.Translate(context.Background(), "   ", "en", "zh-CN")
	if err != nil {
		t.Fatalf("空文本不应报错: %v", err)
	}
	if got != "" {
		t.Errorf("空文本应返回空字符串，实际 %q", got)
	}
	if called {
		t.Error("空文本不应该真的发起 HTTP 请求")
	}
}
