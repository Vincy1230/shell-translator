package cli

import (
	"context"
	"fmt"
	"io"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/Vincy1230/shell-translator/internal/config"
	"github.com/Vincy1230/shell-translator/internal/translator"
)

// ansiRegexp 覆盖常见的 CSI/OSC/字符集选择等转义序列，用于翻译前剥离颜色等
// 控制字符（本工具接收的经常是命令的原始终端输出，可能带颜色）；不追求
// 100% 覆盖 ECMA-48 全部边角情形。
var ansiRegexp = regexp.MustCompile(`\x1b\[[0-9;?]*[a-zA-Z]|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)|\x1b[()][A-Za-z0-9]|\x1b[=>]`)

func stripANSI(s string) string {
	return ansiRegexp.ReplaceAllString(s, "")
}

// translateWhole 把 text 整体当一个单元翻译（不做任何切分），对应
// translationMode=whole：--text/--file/stdin 默认路径统一走这里
// （逐段/逐行模式统一走 stream.go 的 runStreaming，见 translateReader）。
// 原文按原样打印（保留内部的空行、颜色转义序列），译文另起一行、按
// renderTranslation 加以样式区分。
func translateWhole(cfg config.Config, text string, stdout io.Writer) error {
	if max := cfg.Limits.MaxTotalLength; max > 0 && utf8.RuneCountInString(text) > max {
		return fmt.Errorf("内容总长度超出 limits.maxTotalLength（%d 字符）", max)
	}
	if max := cfg.Limits.MaxSegmentLength; max > 0 && utf8.RuneCountInString(text) > max {
		return fmt.Errorf("内容长度超出 limits.maxSegmentLength（%d 字符），"+
			"可调整翻译模式（如改用逐段/逐行）或放宽该限制", max)
	}

	tr, err := buildTranslator(cfg)
	if err != nil {
		return err
	}
	result, err := tr.Translate(context.Background(), stripANSI(text), cfg.SourceLang, cfg.TargetLang)
	if err != nil {
		return err
	}

	if cfg.DisplayMode != config.DisplayModeTranslationOnly {
		fmt.Fprint(stdout, text) // 原样输出，保留内部空行、原始颜色透传
		if !strings.HasSuffix(text, "\n") {
			fmt.Fprintln(stdout)
		}
	}
	fmt.Fprintln(stdout, renderTranslation(result))
	return nil
}

// buildTranslator 按配置里选定的引擎，取该引擎自己的设置块构造 Translator 实例。
func buildTranslator(cfg config.Config) (translator.Translator, error) {
	provider := translator.Provider(cfg.Engine)
	return translator.New(provider, providerOptions(cfg))
}

// providerOptions 从各引擎分开存放的设置块（而不是杂糅的 apiKey map）里
// 取出当前选定引擎需要的 Options。
func providerOptions(cfg config.Config) translator.Options {
	switch translator.Provider(cfg.Engine) {
	case translator.ProviderGoogle:
		return translator.Options{APIKey: cfg.Google.APIKey}
	case translator.ProviderDeepSeek:
		return translator.Options{APIKey: cfg.DeepSeek.APIKey, Model: cfg.DeepSeek.Model, BaseURL: cfg.DeepSeek.BaseURL}
	case translator.ProviderOpenAI:
		return translator.Options{APIKey: cfg.OpenAI.APIKey, Model: cfg.OpenAI.Model, BaseURL: cfg.OpenAI.BaseURL}
	case translator.ProviderDeepL:
		return translator.Options{APIKey: cfg.DeepL.APIKey}
	default:
		return translator.Options{}
	}
}
