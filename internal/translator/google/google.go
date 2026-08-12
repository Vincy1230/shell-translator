// Package google 实现 translator.Translator 的 Google Provider。
//
// 默认（apiKey 为空）走 translate.googleapis.com 的免费接口，开箱即用；
// apiKey 非空时自动切换到 Google Cloud Translation 官方 API（更稳定、
// 有 SLA，但需要一个开通了 Cloud Translation API 的 Google Cloud API Key）。
package google

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Vincy1230/shell-translator/internal/translator"
)

func init() {
	translator.Register(translator.ProviderGoogle, New)
}

const freeEndpoint = "https://translate.googleapis.com/translate_a/single"

// New 构造 Google Provider：apiKey 为空使用免费接口，非空使用官方
// Cloud Translation API。
func New(opts translator.Options) (translator.Translator, error) {
	if opts.APIKey == "" {
		return &freeTranslator{endpoint: freeEndpoint, httpClient: &http.Client{Timeout: 15 * time.Second}}, nil
	}
	return &cloudTranslator{
		apiKey:     opts.APIKey,
		endpoint:   cloudTranslateEndpoint,
		httpClient: &http.Client{Timeout: 15 * time.Second},
	}, nil
}

type freeTranslator struct {
	endpoint   string
	httpClient *http.Client
}

func (t *freeTranslator) Translate(ctx context.Context, text, sourceLang, targetLang string) (string, error) {
	if strings.TrimSpace(text) == "" {
		return "", nil
	}

	sl := sourceLang
	if sl == "" {
		sl = "auto"
	}

	q := url.Values{}
	q.Set("client", "gtx")
	q.Set("sl", sl)
	q.Set("tl", targetLang)
	q.Set("dt", "t")
	q.Set("q", text)

	reqURL := t.endpoint + "?" + q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return "", err
	}

	resp, err := t.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("google: 请求失败: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("google: 读取响应失败: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("google: 接口返回状态码 %d: %s", resp.StatusCode, string(body))
	}

	return parseFreeResponse(body)
}

// parseFreeResponse 解析形如 [[["译文","原文",null,null,...], ...], null, "en", ...] 的响应，
// 把所有译文片段按顺序拼接起来。
func parseFreeResponse(body []byte) (string, error) {
	var raw []json.RawMessage
	if err := json.Unmarshal(body, &raw); err != nil {
		return "", fmt.Errorf("google: 解析响应失败: %w", err)
	}
	if len(raw) == 0 {
		return "", fmt.Errorf("google: 响应格式异常")
	}

	var segments []json.RawMessage
	if err := json.Unmarshal(raw[0], &segments); err != nil {
		return "", fmt.Errorf("google: 解析响应片段失败: %w", err)
	}

	var sb strings.Builder
	for _, seg := range segments {
		var parts []json.RawMessage
		if err := json.Unmarshal(seg, &parts); err != nil || len(parts) == 0 {
			continue
		}
		var piece string
		if err := json.Unmarshal(parts[0], &piece); err != nil {
			continue
		}
		sb.WriteString(piece)
	}
	return sb.String(), nil
}

const cloudTranslateEndpoint = "https://translation.googleapis.com/language/translate/v2"

// cloudTranslator 通过 Google Cloud Translation API v2（简单 API Key
// 鉴权方式，不涉及 OAuth/服务账号）发起翻译请求。
type cloudTranslator struct {
	apiKey     string
	endpoint   string
	httpClient *http.Client
}

type cloudRequest struct {
	Q      string `json:"q"`
	Target string `json:"target"`
	Source string `json:"source,omitempty"`
	Format string `json:"format"`
}

type cloudResponse struct {
	Data struct {
		Translations []struct {
			TranslatedText string `json:"translatedText"`
		} `json:"translations"`
	} `json:"data"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func (t *cloudTranslator) Translate(ctx context.Context, text, sourceLang, targetLang string) (string, error) {
	if strings.TrimSpace(text) == "" {
		return "", nil
	}

	reqBody := cloudRequest{
		Q:      text,
		Target: targetLang,
		Format: "text",
	}
	if sourceLang != "" && sourceLang != "auto" {
		reqBody.Source = sourceLang
	}
	payload, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("google: 构造请求失败: %w", err)
	}

	reqURL := t.endpoint + "?key=" + url.QueryEscape(t.apiKey)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, reqURL, strings.NewReader(string(payload)))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := t.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("google: 请求失败: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("google: 读取响应失败: %w", err)
	}

	var parsed cloudResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", fmt.Errorf("google: 解析响应失败: %w", err)
	}
	if parsed.Error != nil {
		return "", fmt.Errorf("google: 接口返回错误: %s", parsed.Error.Message)
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("google: 接口返回状态码 %d: %s", resp.StatusCode, string(body))
	}
	if len(parsed.Data.Translations) == 0 {
		return "", fmt.Errorf("google: 响应中没有翻译结果")
	}

	return parsed.Data.Translations[0].TranslatedText, nil
}
