package cli

import (
	"context"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/Vincy1230/shell-translator/internal/config"
	"github.com/Vincy1230/shell-translator/internal/translator"
)

var blankLineSplit = regexp.MustCompile(`\n[ \t\r]*\n+`)

// splitSegments 按翻译模式把文本切分成待翻译的最小单元，顺序保持不变。
//
// 逐段/逐行模式下，实际的并发保序缓冲机制（见架构文档）留待 --call
// 的流式捕获接入时一并实现；这里先按顺序逐个翻译，保证结果正确。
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

// translateAndPrint 按配置的翻译模式切分 text，依次翻译并按显示模式打印。
func translateAndPrint(cfg config.Config, text string, stdout io.Writer) error {
	tr, err := buildTranslator(cfg)
	if err != nil {
		return err
	}

	for _, seg := range splitSegments(text, cfg.TranslationMode) {
		result, err := tr.Translate(context.Background(), seg, cfg.SourceLang, cfg.TargetLang)
		if err != nil {
			return err
		}
		if cfg.DisplayMode != config.DisplayModeTranslationOnly {
			fmt.Fprintln(stdout, seg)
		}
		fmt.Fprintln(stdout, result)
	}
	return nil
}

// buildTranslator 按配置里选定的引擎和对应 API Key 构造 Translator 实例。
func buildTranslator(cfg config.Config) (translator.Translator, error) {
	provider := translator.Provider(cfg.Engine)
	apiKey := cfg.APIKeys[cfg.Engine]
	return translator.New(provider, apiKey)
}
