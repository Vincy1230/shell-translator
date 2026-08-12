// Package deepseek 实现 translator.Translator 的 DeepSeek Provider，
// 通过与 OpenAI 兼容的 chat completions 接口发起翻译请求。
package deepseek

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Vincy1230/shell-translator/internal/translator"
)

const defaultEndpoint = "https://api.deepseek.com/chat/completions"

const defaultModel = "deepseek-chat"

func init() {
	translator.Register(translator.ProviderDeepSeek, New)
}

// New 构造 DeepSeek Provider。DeepSeek 没有免费公共接口，apiKey 必填；
// Model/BaseURL 为空时分别用 deepseek-chat 和官方地址。
func New(opts translator.Options) (translator.Translator, error) {
	if strings.TrimSpace(opts.APIKey) == "" {
		return nil, fmt.Errorf("deepseek: 需要在配置的 deepseek.apiKey 中填写 API Key 才能使用")
	}
	model := opts.Model
	if model == "" {
		model = defaultModel
	}
	endpoint := opts.BaseURL
	if endpoint == "" {
		endpoint = defaultEndpoint
	}
	return &client{
		apiKey:     opts.APIKey,
		endpoint:   endpoint,
		model:      model,
		httpClient: &http.Client{Timeout: 60 * time.Second},
	}, nil
}

type client struct {
	apiKey     string
	endpoint   string
	model      string
	httpClient *http.Client
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model       string        `json:"model"`
	Messages    []chatMessage `json:"messages"`
	Temperature float64       `json:"temperature"`
	Stream      bool          `json:"stream"`
}

type chatResponse struct {
	Choices []struct {
		Message chatMessage `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func (c *client) Translate(ctx context.Context, text, sourceLang, targetLang string) (string, error) {
	if strings.TrimSpace(text) == "" {
		return "", nil
	}

	reqBody := chatRequest{
		Model: c.model,
		Messages: []chatMessage{
			{Role: "system", Content: systemPrompt(sourceLang, targetLang)},
			{Role: "user", Content: text},
		},
		Temperature: 0,
		Stream:      false,
	}
	payload, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("deepseek: 构造请求失败: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.apiKey)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("deepseek: 请求失败: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("deepseek: 读取响应失败: %w", err)
	}

	var parsed chatResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", fmt.Errorf("deepseek: 解析响应失败: %w", err)
	}
	if parsed.Error != nil {
		return "", fmt.Errorf("deepseek: 接口返回错误: %s", parsed.Error.Message)
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("deepseek: 接口返回状态码 %d: %s", resp.StatusCode, string(body))
	}
	if len(parsed.Choices) == 0 {
		return "", fmt.Errorf("deepseek: 响应中没有翻译结果")
	}

	return strings.TrimSpace(parsed.Choices[0].Message.Content), nil
}

func systemPrompt(sourceLang, targetLang string) string {
	src := "自动识别的源语言"
	if sourceLang != "" && sourceLang != "auto" {
		src = sourceLang
	}
	return fmt.Sprintf(
		"You are a professional translator. Translate the user's text from %s to %s. "+
			"Only output the translated text itself, with no explanations, quotes, or extra commentary. "+
			"Preserve the original line breaks and formatting as much as possible.",
		src, targetLang)
}
