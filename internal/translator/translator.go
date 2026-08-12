// Package translator 定义翻译引擎的统一抽象接口，以及各 Provider 的可插拔注册机制。
//
// 具体 Provider（Google/DeepSeek/OpenAI/DeepL 等）的实现在核心功能开发阶段落地，
// 本文件只提供接口与注册表骨架。
package translator

import (
	"context"
	"fmt"
)

// Provider 标识一种翻译引擎。
type Provider string

const (
	ProviderGoogle   Provider = "google"
	ProviderDeepSeek Provider = "deepseek"
	ProviderOpenAI   Provider = "openai"
	ProviderDeepL    Provider = "deepl"
)

// Translator 是所有翻译引擎 Provider 必须实现的统一接口。
type Translator interface {
	// Translate 将 text 从 sourceLang 翻译为 targetLang；sourceLang 为空字符串
	// 或 "auto" 表示自动识别源语言。
	Translate(ctx context.Context, text, sourceLang, targetLang string) (string, error)
}

// Options 是构造 Translator 实例的可选参数，各 Provider 按需读取、忽略不
// 相关的字段（例如 Google 不需要 Model/BaseURL）。
type Options struct {
	// APIKey 为空字符串时，Provider 需自行决定是否降级为免费/公共接口，
	// 或者返回错误（如 DeepSeek/OpenAI/DeepL 通常强制要求 APIKey）。
	APIKey string
	// Model 为空字符串时 Provider 使用自己的默认模型。
	Model string
	// BaseURL 为空字符串时 Provider 使用自己的官方接口地址；非空时用于
	// 接入兼容端点（自建代理、Azure OpenAI 等）。
	BaseURL string
}

// Factory 根据 Options 构造一个 Provider 对应的 Translator 实例。
type Factory func(Options) (Translator, error)

var registry = make(map[Provider]Factory)

// Register 注册一个 Provider 的构造函数，供 New 查找使用。
// 各 Provider 实现应在自己的 init() 中调用 Register。
func Register(p Provider, f Factory) {
	registry[p] = f
}

// New 按名称构造一个 Translator 实例。
func New(p Provider, opts Options) (Translator, error) {
	f, ok := registry[p]
	if !ok {
		return nil, fmt.Errorf("未知或尚未实现的翻译引擎: %s", p)
	}
	return f(opts)
}
