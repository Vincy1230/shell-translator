package cli

import (
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/Vincy1230/shell-translator/internal/config"
)

// 下面这些测试驱动的是 huh 的 accessible（非真实终端时降级）问答协议：
// Select 字段要输入选项的 1 起始序号；Confirm 字段是 y/n；Input 字段是
// 明文一行；每题直接回车（空行）保留当前默认值。这个协议是通过实际跑
// 一遍 wizard、逐行核对输出反推确认的，不是照着文档抄的——huh 文档并
// 没有详细写这套协议，而且它本身还有两个真实 bug（下面两个 helper 类型
// 的注释、以及 wizard.go 里 lineAtATimeReader/echoMode 的注释有详细说明）
// 会导致天真的用法直接读错答案或者静默跳过密码字段，已经在 wizard.go
// 里绕过了。

func TestRunWizardEmptyInputYieldsDefaults(t *testing.T) {
	cfg := runWizard(strings.NewReader(""), io.Discard)
	def := config.Default()
	if !reflect.DeepEqual(cfg, def) {
		t.Fatalf("空输入应得到与 Default() 完全一致的配置\ngot:  %+v\nwant: %+v", cfg, def)
	}
}

func TestRunWizardCustomAnswersForGoogle(t *testing.T) {
	// 主表单：engine=1(google) sourceLang targetLang translateTargetLang
	// mode display；engine 专属表单：google 只有一个可选 apiKey。
	input := "1\nja\nzh-TW\ny\n2\n2\nMY-GOOGLE-KEY\n"
	cfg := runWizard(strings.NewReader(input), io.Discard)

	if cfg.Engine != "google" {
		t.Errorf("Engine = %q, want google", cfg.Engine)
	}
	if cfg.SourceLang != "ja" {
		t.Errorf("SourceLang = %q, want ja", cfg.SourceLang)
	}
	if cfg.TargetLang != "zh-TW" {
		t.Errorf("TargetLang = %q, want zh-TW", cfg.TargetLang)
	}
	if !cfg.TranslateTargetLang {
		t.Error("TranslateTargetLang = false, want true")
	}
	if cfg.TranslationMode != config.TranslationModeWhole {
		t.Errorf("TranslationMode = %q, want whole", cfg.TranslationMode)
	}
	if cfg.DisplayMode != config.DisplayModeTranslationOnly {
		t.Errorf("DisplayMode = %q, want translationOnly", cfg.DisplayMode)
	}
	if cfg.Google.APIKey != "MY-GOOGLE-KEY" {
		t.Errorf("Google.APIKey = %q, want MY-GOOGLE-KEY", cfg.Google.APIKey)
	}
	// 不属于所选引擎的其它引擎设置应保持默认值不受影响。
	if cfg.DeepSeek != (config.DeepSeekConfig{Model: "deepseek-chat"}) {
		t.Errorf("DeepSeek 不应被改动: %+v", cfg.DeepSeek)
	}
}

func TestRunWizardCustomAnswersForDeepSeek(t *testing.T) {
	// engine=2(deepseek)，之后是 deepseek 专属的 apiKey/model/baseUrl 三项。
	input := "2\n\n\n\n\n\nMY-DS-KEY\nMY-MODEL\nhttps://example.com/v1\n"
	cfg := runWizard(strings.NewReader(input), io.Discard)

	if cfg.Engine != "deepseek" {
		t.Errorf("Engine = %q, want deepseek", cfg.Engine)
	}
	if cfg.DeepSeek.APIKey != "MY-DS-KEY" {
		t.Errorf("DeepSeek.APIKey = %q, want MY-DS-KEY", cfg.DeepSeek.APIKey)
	}
	if cfg.DeepSeek.Model != "MY-MODEL" {
		t.Errorf("DeepSeek.Model = %q, want MY-MODEL", cfg.DeepSeek.Model)
	}
	if cfg.DeepSeek.BaseURL != "https://example.com/v1" {
		t.Errorf("DeepSeek.BaseURL = %q, want https://example.com/v1", cfg.DeepSeek.BaseURL)
	}
	// 主表单其余项全部空行，应保持默认值。
	if cfg.SourceLang != "en" || cfg.TargetLang != "zh-CN" {
		t.Errorf("SourceLang/TargetLang 应保持默认值, got %q/%q", cfg.SourceLang, cfg.TargetLang)
	}
}

func TestRunWizardRequiresAPIKeyForDeepL(t *testing.T) {
	// 先交一个空答案触发 Validate 报错重新询问，再交一个非空答案。
	input := "4\n\n\n\n\n\n\nMY-DEEPL-KEY\n"
	cfg := runWizard(strings.NewReader(input), io.Discard)

	if cfg.Engine != "deepl" {
		t.Errorf("Engine = %q, want deepl", cfg.Engine)
	}
	if cfg.DeepL.APIKey != "MY-DEEPL-KEY" {
		t.Errorf("DeepL.APIKey = %q, want MY-DEEPL-KEY（说明空答案被 Validate 正确拒绝并重新询问了）", cfg.DeepL.APIKey)
	}
}

func TestRunWizardLimitsNeverAskedByWizard(t *testing.T) {
	cfg := runWizard(strings.NewReader("2\n\n\n\n\n\nk\n\n\n"), io.Discard)
	if cfg.Limits != config.Default().Limits {
		t.Errorf("次要限制类参数不应被向导改动: %+v", cfg.Limits)
	}
}
