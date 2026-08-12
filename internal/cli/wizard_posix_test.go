//go:build !windows

// survey 的每个字段（哪怕是最简单的文本输入）都要把终端切到 raw 模式读
// 按键，需要一个真实的 tty fd；这在 Windows 上没有对等物（survey 自己
// 的官方测试套件在 Windows 上直接整体跳过：见 survey_windows_test.go 的
// `t.Skip("warning: Windows does not support psuedoterminals")`）。这个
// 文件用同样的思路——伪终端（pty）+ vt10x 虚拟终端 + go-expect 模拟按键
// ——只在 POSIX 上编译/运行，本项目在 WSL 里跑这份测试。
package cli

import (
	"testing"
	"time"

	"github.com/AlecAivazis/survey/v2"
	expect "github.com/Netflix/go-expect"
	pseudotty "github.com/creack/pty"
	"github.com/hinshun/vt10x"

	"github.com/Vincy1230/shell-translator/internal/config"
)

// runWizardOverPTY 开一个真实的伪终端，把 runWizard 接到它上面，procedure
// 在另一个 goroutine 里通过 console 模拟按键；返回 runWizard 收集到的
// 最终配置。
func runWizardOverPTY(t *testing.T, procedure func(c *expect.Console)) config.Config {
	t.Helper()

	pty, tty, err := pseudotty.Open()
	if err != nil {
		t.Fatalf("打开伪终端失败: %v", err)
	}

	term := vt10x.New(vt10x.WithWriter(tty))
	c, err := expect.NewConsole(expect.WithStdin(pty), expect.WithStdout(term), expect.WithCloser(pty, tty))
	if err != nil {
		t.Fatalf("创建 console 失败: %v", err)
	}
	defer c.Close()

	donec := make(chan struct{})
	go func() {
		defer close(donec)
		procedure(c)
	}()

	var cfg config.Config
	resultc := make(chan config.Config, 1)
	go func() {
		resultc <- runWizard(c.Tty(), survey.WithStdio(c.Tty(), c.Tty(), c.Tty()))
	}()

	select {
	case cfg = <-resultc:
	case <-time.After(10 * time.Second):
		t.Fatal("runWizard 在 10 秒内没有返回，怀疑挂死")
	}

	_ = c.Tty().Close()
	<-donec
	return cfg
}

func TestRunWizardEngineSetupExpandsImmediatelyAfterEngineChoice(t *testing.T) {
	cfg := runWizardOverPTY(t, func(c *expect.Console) {
		mustExpect(t, c, "翻译引擎")
		// 输入 deepseek 过滤出唯一选项，回车选中——引擎选完的下一题必须
		// 立刻是 DeepSeek 专属设置，不是先问完源语言/目标语言这些通用项。
		c.SendLine("deepseek")
		mustExpect(t, c, "DeepSeek API Key")
		c.SendLine("sk-abc123")
		mustExpect(t, c, "模型名称")
		c.SendLine("") // 留空，用默认值
		mustExpect(t, c, "自定义接口地址")
		c.SendLine("")
		mustExpect(t, c, "源语言")
		c.SendLine("ja")
		mustExpect(t, c, "目标语言")
		c.SendLine("zh-CN")
		mustExpect(t, c, "目标语言本身")
		c.SendLine("y")
		mustExpect(t, c, "翻译模式")
		c.SendLine("whole")
		mustExpect(t, c, "显示模式")
		c.SendLine("translationOnly")
	})

	if cfg.Engine != "deepseek" {
		t.Errorf("Engine = %q, want deepseek", cfg.Engine)
	}
	if cfg.DeepSeek.APIKey != "sk-abc123" {
		t.Errorf("引擎专属设置未紧跟在引擎选择之后：DeepSeek.APIKey = %q, want sk-abc123", cfg.DeepSeek.APIKey)
	}
	if cfg.DeepSeek.Model != config.Default().DeepSeek.Model {
		t.Errorf("DeepSeek.Model = %q, 留空应保持默认值 %q", cfg.DeepSeek.Model, config.Default().DeepSeek.Model)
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
	if cfg.Limits != config.Default().Limits {
		t.Errorf("Limits 不应被向导改动: %+v", cfg.Limits)
	}
	if cfg.Google != (config.GoogleConfig{}) {
		t.Errorf("Google 配置不应被改动: %+v", cfg.Google)
	}
}

func TestRunWizardAllDefaultsOnEnterOnly(t *testing.T) {
	def := config.Default()
	cfg := runWizardOverPTY(t, func(c *expect.Console) {
		mustExpect(t, c, "翻译引擎")
		c.SendLine("") // 默认 google
		mustExpect(t, c, "Google Cloud Translation API Key")
		c.SendLine("")
		mustExpect(t, c, "源语言")
		c.SendLine("")
		mustExpect(t, c, "目标语言")
		c.SendLine("")
		mustExpect(t, c, "目标语言本身")
		c.SendLine("")
		mustExpect(t, c, "翻译模式")
		c.SendLine("")
		mustExpect(t, c, "显示模式")
		c.SendLine("")
	})

	if cfg != def {
		t.Fatalf("全部直接回车应得到与 Default() 完全一致的配置\ngot:  %+v\nwant: %+v", cfg, def)
	}
}

func mustExpect(t *testing.T, c *expect.Console, s string) {
	t.Helper()
	if _, err := c.Expect(expect.String(s)); err != nil {
		t.Fatalf("等待终端输出 %q 失败: %v", s, err)
	}
}
