// Package openai 实现 translator.Translator 的 OpenAI Provider，通过
// chat completions 接口发起翻译请求。
package openai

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

const defaultEndpoint = "https://api.openai.com/v1/chat/completions"

const defaultModel = "gpt-4o-mini"

func init() {
	translator.Register(translator.ProviderOpenAI, New)
}

// New 构造 OpenAI Provider，apiKey 必填；Model/BaseURL 为空时分别用
// gpt-4o-mini 和官方地址（BaseURL 非空时用于接入 Azure OpenAI、代理等
// OpenAI 兼容端点）。
func New(opts translator.Options) (translator.Translator, error) {
	if strings.TrimSpace(opts.APIKey) == "" {
		return nil, fmt.Errorf("openai: 需要在配置的 openai.apiKey 中填写 API Key 才能使用")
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
	}
	payload, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("openai: 构造请求失败: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.apiKey)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("openai: 请求失败: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("openai: 读取响应失败: %w", err)
	}

	var parsed chatResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", fmt.Errorf("openai: 解析响应失败: %w", err)
	}
	if parsed.Error != nil {
		return "", fmt.Errorf("openai: 接口返回错误: %s", parsed.Error.Message)
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("openai: 接口返回状态码 %d: %s", resp.StatusCode, string(body))
	}
	if len(parsed.Choices) == 0 {
		return "", fmt.Errorf("openai: 响应中没有翻译结果")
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
