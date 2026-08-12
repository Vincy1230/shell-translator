package cli

import (
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/Vincy1230/shell-translator/internal/config"
)

func TestRunWizardEmptyInputYieldsDefaults(t *testing.T) {
	cfg := runWizard(strings.NewReader(""), io.Discard)
	def := config.Default()
	if !reflect.DeepEqual(cfg, def) {
		t.Fatalf("空输入应得到与 Default() 完全一致的配置\ngot:  %+v\nwant: %+v", cfg, def)
	}
}

func TestRunWizardCustomAnswersOverrideDefaults(t *testing.T) {
	// 顺序对应：engine, deepseek.apiKey, deepseek.model, deepseek.baseUrl,
	// sourceLang, targetLang, translateTargetLang, translationMode, displayMode。
	// 引擎一旦选定（deepseek）就紧接着追问它的专属设置，然后才是其余通用项。
	input := "deepseek\nsk-test123\ndeepseek-reasoner\n\nja\nzh-CN\ny\nwhole\ntranslationOnly\n"
	cfg := runWizard(strings.NewReader(input), io.Discard)

	if cfg.Engine != "deepseek" {
		t.Errorf("Engine = %q, want deepseek", cfg.Engine)
	}
	if cfg.DeepSeek.APIKey != "sk-test123" {
		t.Errorf("DeepSeek.APIKey = %q, want sk-test123", cfg.DeepSeek.APIKey)
	}
	if cfg.DeepSeek.Model != "deepseek-reasoner" {
		t.Errorf("DeepSeek.Model = %q, want deepseek-reasoner", cfg.DeepSeek.Model)
	}
	if cfg.DeepSeek.BaseURL != "" {
		t.Errorf("DeepSeek.BaseURL = %q, 留空应保持默认值", cfg.DeepSeek.BaseURL)
	}
	if cfg.SourceLang != "ja" {
		t.Errorf("SourceLang = %q, want ja", cfg.SourceLang)
	}
	if cfg.TargetLang != "zh-CN" {
		t.Errorf("TargetLang = %q, want zh-CN", cfg.TargetLang)
	}
	if !cfg.TranslateTargetLang {
		t.Errorf("TranslateTargetLang = false, want true")
	}
	if cfg.TranslationMode != config.TranslationModeWhole {
		t.Errorf("TranslationMode = %q, want whole", cfg.TranslationMode)
	}
	if cfg.DisplayMode != config.DisplayModeTranslationOnly {
		t.Errorf("DisplayMode = %q, want translationOnly", cfg.DisplayMode)
	}
	// 次要限制类参数不在向导范围内，应保持默认值。
	if cfg.Limits != config.Default().Limits {
		t.Errorf("Limits 不应被向导改动: %+v", cfg.Limits)
	}
	// google/openai/deepl 未被选中，专属设置应保持默认零值。
	if cfg.Google != (config.GoogleConfig{}) {
		t.Errorf("Google 配置不应被改动: %+v", cfg.Google)
	}
}

func TestRunWizardEngineSetupExpandsImmediatelyAfterEngineChoice(t *testing.T) {
	// deepseek API Key 是必填项：如果没有紧接着被追问，输入里的下一行
	// （本该是 API Key 的答案）就会被后续问题错误地消费掉，断言会连锁失败。
	input := "deepseek\nsk-abc\n"
	cfg := runWizard(strings.NewReader(input), io.Discard)
	if cfg.DeepSeek.APIKey != "sk-abc" {
		t.Fatalf("引擎专属设置未紧跟在引擎选择之后：DeepSeek.APIKey = %q, want sk-abc", cfg.DeepSeek.APIKey)
	}
}

func TestAskerRequiredRetriesOnBlankThenAcceptsAnswer(t *testing.T) {
	a := newAsker(strings.NewReader("\n\nreal-value\n"), io.Discard)
	got := a.required("字段")
	if got != "real-value" {
		t.Fatalf("required() = %q, want real-value（应跳过空行重试）", got)
	}
}

func TestAskerRequiredGivesUpOnEOF(t *testing.T) {
	a := newAsker(strings.NewReader(""), io.Discard)
	if got := a.required("字段"); got != "" {
		t.Fatalf("required() = %q, 输入耗尽时应返回空字符串而不是死循环", got)
	}
}

func TestAskerSelectOptFallsBackToDefaultOnUnknownInput(t *testing.T) {
	a := newAsker(strings.NewReader("not-an-option\n"), io.Discard)
	got := a.selectOpt("选项", []option{{"a", "A"}, {"b", "B"}}, "a")
	if got != "a" {
		t.Fatalf("selectOpt() = %q, want a（未识别输入应回退默认值）", got)
	}
}
