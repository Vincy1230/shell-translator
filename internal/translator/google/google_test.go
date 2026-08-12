package google

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/Vincy1230/shell-translator/internal/translator"
)

func TestNewSelectsTranslatorByAPIKey(t *testing.T) {
	free, err := New(translator.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := free.(*freeTranslator); !ok {
		t.Errorf("apiKey 为空应返回 *freeTranslator，实际 %T", free)
	}

	cloud, err := New(translator.Options{APIKey: "some-key"})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := cloud.(*cloudTranslator); !ok {
		t.Errorf("apiKey 非空应返回 *cloudTranslator，实际 %T", cloud)
	}
}

func TestFreeTranslatorParsesResponse(t *testing.T) {
	var gotQuery url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.Query()
		// 免费接口的真实响应形状：[[["译文1","原文1",...],["译文2","原文2",...]], null, "en"]
		_, _ = w.Write([]byte(`[[["你好，","Hello, ",null,null,1],["世界","world",null,null,1]],null,"en"]`))
	}))
	defer srv.Close()

	tr := &freeTranslator{endpoint: srv.URL, httpClient: srv.Client()}
	got, err := tr.Translate(context.Background(), "Hello, world", "en", "zh-CN")
	if err != nil {
		t.Fatalf("Translate 返回错误: %v", err)
	}
	if got != "你好，世界" {
		t.Errorf("译文 = %q, want %q", got, "你好，世界")
	}
	if gotQuery.Get("sl") != "en" || gotQuery.Get("tl") != "zh-CN" {
		t.Errorf("查询参数不符合预期: %v", gotQuery)
	}
}

func TestFreeTranslatorDefaultsSourceLangToAuto(t *testing.T) {
	var gotQuery url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.Query()
		_, _ = w.Write([]byte(`[[["ok","hi",null,null,1]],null,"en"]`))
	}))
	defer srv.Close()

	tr := &freeTranslator{endpoint: srv.URL, httpClient: srv.Client()}
	if _, err := tr.Translate(context.Background(), "hi", "", "zh-CN"); err != nil {
		t.Fatal(err)
	}
	if gotQuery.Get("sl") != "auto" {
		t.Errorf("sourceLang 为空时应传 auto，实际 %q", gotQuery.Get("sl"))
	}
}

func TestCloudTranslatorSendsExpectedRequestAndParsesResponse(t *testing.T) {
	var gotKey string
	var gotReq cloudRequest

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey = r.URL.Query().Get("key")
		if err := json.NewDecoder(r.Body).Decode(&gotReq); err != nil {
			t.Fatalf("解析请求体失败: %v", err)
		}
		resp := cloudResponse{}
		resp.Data.Translations = []struct {
			TranslatedText string `json:"translatedText"`
		}{{TranslatedText: "你好，世界"}}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	tr := &cloudTranslator{apiKey: "my-api-key", endpoint: srv.URL, httpClient: srv.Client()}
	got, err := tr.Translate(context.Background(), "Hello, world", "en", "zh-CN")
	if err != nil {
		t.Fatalf("Translate 返回错误: %v", err)
	}
	if got != "你好，世界" {
		t.Errorf("译文 = %q", got)
	}
	if gotKey != "my-api-key" {
		t.Errorf("key 查询参数 = %q, want my-api-key", gotKey)
	}
	if gotReq.Source != "en" || gotReq.Target != "zh-CN" || gotReq.Q != "Hello, world" {
		t.Errorf("请求体不符合预期: %+v", gotReq)
	}
}

func TestCloudTranslatorAutoSourceOmitsSourceField(t *testing.T) {
	var gotReq cloudRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&gotReq)
		resp := cloudResponse{}
		resp.Data.Translations = []struct {
			TranslatedText string `json:"translatedText"`
		}{{TranslatedText: "ok"}}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	tr := &cloudTranslator{apiKey: "k", endpoint: srv.URL, httpClient: srv.Client()}
	if _, err := tr.Translate(context.Background(), "hi", "auto", "zh-CN"); err != nil {
		t.Fatal(err)
	}
	if gotReq.Source != "" {
		t.Errorf("source 应为空（自动检测），实际 %q", gotReq.Source)
	}
}

func TestCloudTranslatorReportsAPIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"error": map[string]string{"message": "API key not valid"},
		})
	}))
	defer srv.Close()

	tr := &cloudTranslator{apiKey: "bad", endpoint: srv.URL, httpClient: srv.Client()}
	_, err := tr.Translate(context.Background(), "hi", "en", "zh-CN")
	if err == nil {
		t.Fatal("期望返回错误，实际没有")
	}
}
