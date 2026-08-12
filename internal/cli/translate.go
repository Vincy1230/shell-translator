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

var blankLineSplit = regexp.MustCompile(`\n[ \t\r]*\n+`)

// ansiRegexp 覆盖常见的 CSI/OSC/字符集选择等转义序列，用于翻译前剥离颜色等
// 控制字符（stdin 默认翻译路径接收的是命令的原始终端输出，可能带颜色）；
// 不追求 100% 覆盖 ECMA-48 全部边角情形。
var ansiRegexp = regexp.MustCompile(`\x1b\[[0-9;?]*[a-zA-Z]|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)|\x1b[()][A-Za-z0-9]|\x1b[=>]`)

func stripANSI(s string) string {
	return ansiRegexp.ReplaceAllString(s, "")
}

// splitSegments 按翻译模式把文本切分成待翻译的最小单元，顺序保持不变。
//
// 用于 --text/--file，以及 stdin 默认翻译路径在 whole 模式下的一次性
// 翻译；逐段/逐行模式下的并发保序流式翻译见 stream.go 的 runStreaming。
func splitSegments(text string, mode config.TranslationMode) []string {
	switch mode {
	case config.TranslationModeWhole:
		return []string{text}
	case config.TranslationModeLine:
		lines := strings.Split(text, "\n")
		// 去掉文件末尾换行符产生的多余空元素，但保留文本中间的空行。
		if strings.HasSuffix(text, "\n") && len(lines) > 0 && lines[len(lines)-1] == "" {
			lines = lines[:len(lines)-1]
		}
		return lines
	default: // segment：按连续空行分段
		parts := blankLineSplit.Split(strings.TrimSpace(text), -1)
		out := make([]string, 0, len(parts))
		for _, p := range parts {
			if p = strings.TrimSpace(p); p != "" {
				out = append(out, p)
			}
		}
		return out
	}
}

// checkLimits 校验 text 是否超出配置的总长度限制，以及切分后每个片段是否
// 超出单片段长度限制，长度均按字符（rune）数计算。超限时不发起任何翻译
// 请求，直接返回明确的错误。
func checkLimits(cfg config.Config, text string, segments []string) error {
	if max := cfg.Limits.MaxTotalLength; max > 0 && utf8.RuneCountInString(text) > max {
		return fmt.Errorf("内容总长度超出 limits.maxTotalLength（%d 字符）", max)
	}
	if max := cfg.Limits.MaxSegmentLength; max > 0 {
		for _, seg := range segments {
			if utf8.RuneCountInString(seg) > max {
				return fmt.Errorf("存在片段长度超出 limits.maxSegmentLength（%d 字符），"+
					"可调整翻译模式（如改用逐行）或放宽该限制", max)
			}
		}
	}
	return nil
}

// translateAndPrint 按配置的翻译模式切分 text，依次翻译并按显示模式打印。
func translateAndPrint(cfg config.Config, text string, stdout io.Writer) error {
	segments := splitSegments(text, cfg.TranslationMode)
	if err := checkLimits(cfg, text, segments); err != nil {
		return err
	}

	tr, err := buildTranslator(cfg)
	if err != nil {
		return err
	}

	for _, seg := range segments {
		result, err := tr.Translate(context.Background(), stripANSI(seg), cfg.SourceLang, cfg.TargetLang)
		if err != nil {
			return err
		}
		if cfg.DisplayMode != config.DisplayModeTranslationOnly {
			fmt.Fprintln(stdout, seg)
		}
		fmt.Fprintln(stdout, renderTranslation(result))
	}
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
