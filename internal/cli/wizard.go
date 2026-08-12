package cli

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/AlecAivazis/survey/v2"

	"github.com/Vincy1230/shell-translator/internal/config"
)

// loadConfig 是 --text/--file/--config 共用的配置加载入口：配置文件已
// 存在时直接读取；不存在时（首次运行）跑一遍交互式向导收集主要配置项，
// 再把结果写入磁盘。
//
// 不带任何动作 flag 的默认动作（从 stdin 读取文本翻译）不走这个函数——
// 见 cli.go 的 runStdinAction，那条路径的 stdin 本身就是待翻译的正文，
// 不能被向导的交互提问占用。
func loadConfig(stdout io.Writer) (config.Config, error) {
	path, err := config.DefaultPath()
	if err != nil {
		return config.Config{}, err
	}

	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		cfg := runWizard(stdout)
		if err := config.WriteFile(path, cfg); err != nil {
			return config.Config{}, fmt.Errorf("写入配置文件失败: %w", err)
		}
		fmt.Fprintf(stdout, "\n配置已写入 %s，之后可用 --config/-c 随时修改。\n"+
			"另外别忘了执行一次 shell-translator --install，把 trans 函数装进你当前 shell 的配置文件，"+
			"这样才能在 shell 里直接用 trans <命令> 翻译命令输出。\n\n", path)
		return cfg, nil
	} else if err != nil {
		return config.Config{}, fmt.Errorf("读取配置文件状态失败: %w", err)
	}

	return config.LoadFrom(path)
}

var engineOptions = []string{"google", "deepseek", "openai", "deepl"}

var engineDescriptions = map[string]string{
	"google":   "Google 翻译（免费接口，填 API Key 可升级官方版）",
	"deepseek": "DeepSeek（推荐，需要 API Key）",
	"openai":   "OpenAI（需要 API Key）",
	"deepl":    "DeepL（需要 API Key）",
}

// askFunc 问一道题并把答案写进 target；返回 false 表示中断（比如用户按
// Ctrl+C），调用方应停止追问、直接使用目前为止已经收集到的值。extra 只
// 在测试里用来把交互重定向到伪终端（见 wizard_posix_test.go），生产路径
// 传的是空切片，survey 默认走真实的 os.Stdin/os.Stdout/os.Stderr。
type askFunc func(p survey.Prompt, target interface{}, opts ...survey.AskOpt) bool

// runWizard 顺序问答收集配置：先问翻译引擎，选定后立即追问该引擎专属的
// 设置（API Key/模型/接口地址），再问其余通用项。真实终端下由 survey
// 驱动：方向键选择、实时高亮、密码字段真掩码，每题答完折叠成一行留在
// 滚动记录里——风格参照 yarn init，不清屏、不整屏重绘。
func runWizard(stdout io.Writer, extra ...survey.AskOpt) config.Config {
	cfg := config.Default()
	fmt.Fprintln(stdout, "首次运行 shell-translator，快速设置一下：")

	ask := func(p survey.Prompt, target interface{}, opts ...survey.AskOpt) bool {
		all := append(append([]survey.AskOpt{}, extra...), opts...)
		if err := survey.AskOne(p, target, all...); err != nil {
			fmt.Fprintf(stdout, "（向导中断: %v，其余项使用默认值）\n", err)
			return false
		}
		return true
	}

	if !ask(&survey.Select{
		Message:     "翻译引擎",
		Options:     engineOptions,
		Default:     cfg.Engine,
		Description: func(value string, _ int) string { return engineDescriptions[value] },
	}, &cfg.Engine) {
		return cfg
	}

	if !runEngineSetup(&cfg, ask) {
		return cfg
	}

	if !ask(&survey.Input{Message: "源语言（auto 表示自动识别）", Default: cfg.SourceLang}, &cfg.SourceLang) {
		return cfg
	}
	if !ask(&survey.Input{Message: "目标语言", Default: cfg.TargetLang}, &cfg.TargetLang) {
		return cfg
	}
	if !ask(&survey.Confirm{Message: "目标语言本身的内容是否也参与翻译", Default: cfg.TranslateTargetLang}, &cfg.TranslateTargetLang) {
		return cfg
	}

	mode := string(cfg.TranslationMode)
	if !ask(&survey.Select{
		Message: "翻译模式",
		Options: []string{"segment", "whole", "line"},
		Default: mode,
		Description: func(value string, _ int) string {
			switch value {
			case "segment":
				return "逐段（按连续空行分段）"
			case "whole":
				return "整体"
			default:
				return "逐行"
			}
		},
	}, &mode) {
		return cfg
	}
	cfg.TranslationMode = config.TranslationMode(mode)

	display := string(cfg.DisplayMode)
	if !ask(&survey.Select{
		Message: "显示模式",
		Options: []string{"bilingual", "translationOnly"},
		Default: display,
		Description: func(value string, _ int) string {
			if value == "bilingual" {
				return "双语对照"
			}
			return "仅译文"
		},
	}, &display) {
		return cfg
	}
	cfg.DisplayMode = config.DisplayMode(display)

	return cfg
}

// runEngineSetup 追问选定引擎的专属设置（API Key/模型/接口地址等），
// 不属于所选引擎的其它引擎设置保持默认值不问。
func runEngineSetup(cfg *config.Config, ask askFunc) bool {
	switch cfg.Engine {
	case "google":
		return ask(&survey.Input{
			Message: "Google Cloud Translation API Key（可选，留空用免费接口）",
			Default: cfg.Google.APIKey,
		}, &cfg.Google.APIKey)

	case "deepseek":
		if !ask(&survey.Password{Message: "DeepSeek API Key（必填，没有免费公共接口）"}, &cfg.DeepSeek.APIKey, survey.WithValidator(survey.Required)) {
			return false
		}
		if !ask(&survey.Input{Message: "模型名称", Default: cfg.DeepSeek.Model}, &cfg.DeepSeek.Model) {
			return false
		}
		return ask(&survey.Input{Message: "自定义接口地址（可选，留空用官方地址）", Default: cfg.DeepSeek.BaseURL}, &cfg.DeepSeek.BaseURL)

	case "openai":
		if !ask(&survey.Password{Message: "OpenAI API Key（必填）"}, &cfg.OpenAI.APIKey, survey.WithValidator(survey.Required)) {
			return false
		}
		if !ask(&survey.Input{Message: "模型名称", Default: cfg.OpenAI.Model}, &cfg.OpenAI.Model) {
			return false
		}
		return ask(&survey.Input{
			Message: "自定义接口地址（可选，留空用官方地址，可接 Azure OpenAI/代理等兼容端点）",
			Default: cfg.OpenAI.BaseURL,
		}, &cfg.OpenAI.BaseURL)

	case "deepl":
		return ask(&survey.Password{
			Message: "DeepL API Key（必填，免费版 Key 以 :fx 结尾会自动使用免费版接口地址）",
		}, &cfg.DeepL.APIKey, survey.WithValidator(survey.Required))
	}
	return true
}
