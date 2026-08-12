package deepl

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/Vincy1230/shell-translator/internal/translator"
)

func TestNewRequiresAPIKey(t *testing.T) {
	if _, err := New(translator.Options{}); err == nil {
		t.Fatal("空 API Key 应该报错，实际没有")
	}
}

func TestNewSelectsEndpointByKeySuffix(t *testing.T) {
	free, err := New(translator.Options{APIKey: "abc123:fx"})
	if err != nil {
		t.Fatal(err)
	}
	if got := free.(*client).endpoint; got != freeEndpoint {
		t.Errorf("免费版 Key 应使用 %q，实际 %q", freeEndpoint, got)
	}

	pro, err := New(translator.Options{APIKey: "abc123"})
	if err != nil {
		t.Fatal(err)
	}
	if got := pro.(*client).endpoint; got != proEndpoint {
		t.Errorf("付费版 Key 应使用 %q，实际 %q", proEndpoint, got)
	}
}

func TestNormalizeLang(t *testing.T) {
	cases := map[string]string{
		"":      "",
		"auto":  "",
		"en":    "EN",
		"EN":    "EN",
		"zh-CN": "ZH",
		"ja":    "JA",
		"en-US": "EN-US",
		"pt-BR": "PT-BR",
	}
	for in, want := range cases {
		if got := normalizeLang(in); got != want {
			t.Errorf("normalizeLang(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTranslateSendsExpectedRequestAndParsesResponse(t *testing.T) {
	var gotAuth string
	var gotForm url.Values

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		if err := r.ParseForm(); err != nil {
			t.Fatalf("解析表单失败: %v", err)
		}
		gotForm = r.PostForm
		resp := translateResponse{
			Translations: []struct {
				Text string `json:"text"`
			}{{Text: "你好，世界"}},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	c := &client{apiKey: "test-key", endpoint: srv.URL, httpClient: srv.Client()}

	got, err := c.Translate(context.Background(), "Hello, world", "en", "zh-CN")
	if err != nil {
		t.Fatalf("Translate 返回错误: %v", err)
	}
	if got != "你好，世界" {
		t.Errorf("译文 = %q", got)
	}
	if gotAuth != "DeepL-Auth-Key test-key" {
		t.Errorf("Authorization header = %q", gotAuth)
	}
	if gotForm.Get("target_lang") != "ZH" {
		t.Errorf("target_lang = %q, want ZH", gotForm.Get("target_lang"))
	}
	if gotForm.Get("source_lang") != "EN" {
		t.Errorf("source_lang = %q, want EN", gotForm.Get("source_lang"))
	}
}

func TestTranslateAutoSourceOmitsSourceLang(t *testing.T) {
	var gotForm url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		gotForm = r.PostForm
		_ = json.NewEncoder(w).Encode(translateResponse{
			Translations: []struct {
				Text string `json:"text"`
			}{{Text: "ok"}},
		})
	}))
	defer srv.Close()

	c := &client{apiKey: "k", endpoint: srv.URL, httpClient: srv.Client()}
	if _, err := c.Translate(context.Background(), "hi", "auto", "zh-CN"); err != nil {
		t.Fatal(err)
	}
	if gotForm.Has("source_lang") {
		t.Errorf("source_lang 应该被省略（自动检测），实际值 = %q", gotForm.Get("source_lang"))
	}
}

func TestTranslateReportsAPIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_ = json.NewEncoder(w).Encode(map[string]string{"message": "Wrong endpoint"})
	}))
	defer srv.Close()

	c := &client{apiKey: "k", endpoint: srv.URL, httpClient: srv.Client()}
	_, err := c.Translate(context.Background(), "hi", "en", "zh-CN")
	if err == nil {
		t.Fatal("期望返回错误，实际没有")
	}
}
