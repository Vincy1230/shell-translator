// Package deepl 实现 translator.Translator 的 DeepL Provider。
package deepl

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

// DeepL 免费版 API Key 以 ":fx" 结尾，需要走 api-free 域名；付费版走 api 域名。
const (
	freeEndpoint = "https://api-free.deepl.com/v2/translate"
	proEndpoint  = "https://api.deepl.com/v2/translate"
)

func init() {
	translator.Register(translator.ProviderDeepL, New)
}

// New 构造 DeepL Provider，apiKey 必填；免费版 Key（以 :fx 结尾）自动
// 使用免费版接口地址，否则使用付费版地址。
func New(opts translator.Options) (translator.Translator, error) {
	if strings.TrimSpace(opts.APIKey) == "" {
		return nil, fmt.Errorf("deepl: 需要在配置的 deepl.apiKey 中填写 API Key 才能使用")
	}
	endpoint := proEndpoint
	if strings.HasSuffix(opts.APIKey, ":fx") {
		endpoint = freeEndpoint
	}
	return &client{
		apiKey:     opts.APIKey,
		endpoint:   endpoint,
		httpClient: &http.Client{Timeout: 30 * time.Second},
	}, nil
}

type client struct {
	apiKey     string
	endpoint   string
	httpClient *http.Client
}

type translateResponse struct {
	Translations []struct {
		Text string `json:"text"`
	} `json:"translations"`
	Message string `json:"message"`
}

func (c *client) Translate(ctx context.Context, text, sourceLang, targetLang string) (string, error) {
	if strings.TrimSpace(text) == "" {
		return "", nil
	}

	form := url.Values{}
	form.Set("text", text)
	form.Set("target_lang", normalizeLang(targetLang))
	if sl := normalizeLang(sourceLang); sl != "" {
		form.Set("source_lang", sl)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Authorization", "DeepL-Auth-Key "+c.apiKey)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("deepl: 请求失败: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("deepl: 读取响应失败: %w", err)
	}

	var parsed translateResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", fmt.Errorf("deepl: 解析响应失败: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		msg := parsed.Message
		if msg == "" {
			msg = string(body)
		}
		return "", fmt.Errorf("deepl: 接口返回状态码 %d: %s", resp.StatusCode, msg)
	}
	if len(parsed.Translations) == 0 {
		return "", fmt.Errorf("deepl: 响应中没有翻译结果")
	}

	return parsed.Translations[0].Text, nil
}

// deepLRegionVariants 收纳 DeepL 支持、且必须保留地区后缀的语言代码
// （其余语言代码统一只取主标签、大写化，例如 zh-CN -> ZH）。
var deepLRegionVariants = map[string]string{
	"en-us": "EN-US",
	"en-gb": "EN-GB",
	"pt-br": "PT-BR",
	"pt-pt": "PT-PT",
}

// normalizeLang 把本项目通用的语言代码（如 en、zh-CN、auto）转换成 DeepL
// API 期望的大写代码（如 EN、ZH）。auto/空字符串转换为空字符串，调用方
// 据此决定是否省略 source_lang 让 DeepL 自动检测。
func normalizeLang(lang string) string {
	lang = strings.TrimSpace(strings.ToLower(lang))
	if lang == "" || lang == "auto" {
		return ""
	}
	if v, ok := deepLRegionVariants[lang]; ok {
		return v
	}
	if i := strings.IndexByte(lang, '-'); i >= 0 {
		lang = lang[:i]
	}
	return strings.ToUpper(lang)
}
