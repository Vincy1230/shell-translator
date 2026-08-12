// Package google 实现 translator.Translator 的 Google Provider。
//
// 默认（apiKey 为空）走 translate.googleapis.com 的免费接口，开箱即用；
// Google Cloud Translation 官方 API（apiKey 非空时）尚未实现。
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

// New 构造 Google Provider。apiKey 非空时对应官方 Cloud Translation API，
// 目前尚未实现；留空使用免费接口。
func New(apiKey string) (translator.Translator, error) {
	if apiKey != "" {
		return nil, fmt.Errorf("google: 官方 Cloud Translation API 尚未实现，请清空 apiKeys.google 以使用免费接口")
	}
	return &freeTranslator{httpClient: &http.Client{Timeout: 15 * time.Second}}, nil
}

type freeTranslator struct {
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

	reqURL := "https://translate.googleapis.com/translate_a/single?" + q.Encode()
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

	return parseResponse(body)
}

// parseResponse 解析形如 [[["译文","原文",null,null,...], ...], null, "en", ...] 的响应，
// 把所有译文片段按顺序拼接起来。
func parseResponse(body []byte) (string, error) {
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
