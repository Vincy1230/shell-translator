package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/Vincy1230/shell-translator/internal/config"
)

// loadConfig 是 --text/--file/--config 共用的配置加载入口：配置文件已
// 存在时直接读取；不存在时（首次运行）跑一遍交互式向导收集主要配置项，
// 再把结果写入磁盘。
//
// 不带任何动作 flag 的默认动作（从 stdin 读取文本翻译）不走这个函数——
// 见 cli.go 的 runStdinAction，那条路径的 stdin 本身就是待翻译的正文，
// 不能被向导的交互提问占用。
//
// 向导的每个问题直接回车（或没有更多输入可读，例如 stdin 非交互场景）
// 都会采用默认值，因此非交互环境下会自然降级成写入默认配置，无需单独
// 判断是否为终端。
func loadConfig(stdin io.Reader, stdout io.Writer) (config.Config, error) {
	path, err := config.DefaultPath()
	if err != nil {
		return config.Config{}, err
	}

	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		cfg := runWizard(stdin, stdout)
		if err := config.WriteFile(path, cfg); err != nil {
			return config.Config{}, fmt.Errorf("写入配置文件失败: %w", err)
		}
		fmt.Fprintf(stdout, "配置已写入 %s，之后可用 --config/-c 随时修改。\n"+
			"另外别忘了执行一次 shell-translator --install，把 trans 函数装进你当前 shell 的配置文件，"+
			"这样才能在 shell 里直接用 trans <命令> 翻译命令输出。\n\n", path)
		return cfg, nil
	} else if err != nil {
		return config.Config{}, fmt.Errorf("读取配置文件状态失败: %w", err)
	}

	return config.LoadFrom(path)
}

// runWizard 交互式收集主要配置项，返回填好的 Config；每题直接回车即采用
// 默认值。次要的限制类参数（maxSegmentLength 等）不在向导范围内，使用
// Default() 的值，后续可用 --setting 手动调整。
func runWizard(stdin io.Reader, stdout io.Writer) config.Config {
	cfg := config.Default()
	reader := bufio.NewReader(stdin)

	ask := func(prompt, def string) string {
		fmt.Fprintf(stdout, "%s [%s]: ", prompt, def)
		line, err := reader.ReadString('\n')
		line = strings.TrimSpace(line)
		if line == "" || err != nil {
			return def
		}
		return line
	}
	askBool := func(prompt string, def bool) bool {
		defStr := "y/N"
		if def {
			defStr = "Y/n"
		}
		fmt.Fprintf(stdout, "%s (%s): ", prompt, defStr)
		rawLine, err := reader.ReadString('\n')
		line := strings.ToLower(strings.TrimSpace(rawLine))
		if err != nil {
			line = ""
		}
		switch line {
		case "":
			return def
		case "y", "yes":
			return true
		case "n", "no":
			return false
		default:
			return def
		}
	}

	fmt.Fprintln(stdout, "首次运行 shell-translator，快速设置一下（直接回车使用默认值）：")

	cfg.Engine = ask("翻译引擎 (google/deepseek/openai/deepl)", cfg.Engine)
	cfg.SourceLang = ask("源语言（auto 表示自动识别）", cfg.SourceLang)
	cfg.TargetLang = ask("目标语言", cfg.TargetLang)
	cfg.TranslateTargetLang = askBool("目标语言本身是否也参与翻译", cfg.TranslateTargetLang)
	cfg.TranslationMode = config.TranslationMode(
		ask("翻译模式 (segment 逐段/whole 整体/line 逐行)", string(cfg.TranslationMode)))
	cfg.DisplayMode = config.DisplayMode(
		ask("显示模式 (bilingual 双语对照/translationOnly 仅译文)", string(cfg.DisplayMode)))
	cfg.ShellIntegration = config.ShellIntegrationMode(
		ask("Shell 集成模式 (inherit 继承当前 shell/forward 简单转发)", string(cfg.ShellIntegration)))

	return cfg
}
