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
	// 顺序对应：engine, sourceLang, targetLang, translateTargetLang,
	// translationMode, displayMode, shellIntegration
	input := "deepseek\nja\nzh-CN\ny\nwhole\ntranslationOnly\nforward\n"
	cfg := runWizard(strings.NewReader(input), io.Discard)

	if cfg.Engine != "deepseek" {
		t.Errorf("Engine = %q, want deepseek", cfg.Engine)
	}
	if cfg.SourceLang != "ja" {
		t.Errorf("SourceLang = %q, want ja", cfg.SourceLang)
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
	if cfg.ShellIntegration != config.ShellIntegrationForward {
		t.Errorf("ShellIntegration = %q, want forward", cfg.ShellIntegration)
	}
	// 次要限制类参数不在向导范围内，应保持默认值。
	if cfg.Limits != config.Default().Limits {
		t.Errorf("Limits 不应被向导改动: %+v", cfg.Limits)
	}
}
