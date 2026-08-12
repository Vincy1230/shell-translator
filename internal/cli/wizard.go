package cli

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/Vincy1230/shell-translator/internal/config"
)

// loadConfig 是 --text/--file/--config 共用的配置加载入口：配置文件已
// 存在时直接读取；不存在时（首次运行）跑一遍交互式向导收集主要配置项，
// 再把结果写入磁盘。
//
// 不带任何动作 flag 的默认动作（从 stdin 读取文本翻译）不走这个函数——
// 见 cli.go 的 runStdinAction，那条路径的 stdin 本身就是待翻译的正文，
// 不能被向导的交互提问占用。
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
		fmt.Fprintf(stdout, "\n配置已写入 %s，之后可用 --config/-c 随时修改。\n"+
			"另外别忘了执行一次 shell-translator --install，把 trans 函数装进你当前 shell 的配置文件，"+
			"这样才能在 shell 里直接用 trans <命令> 翻译命令输出。\n\n", path)
		return cfg, nil
	} else if err != nil {
		return config.Config{}, fmt.Errorf("读取配置文件状态失败: %w", err)
	}

	return config.LoadFrom(path)
}

// runWizard 顺序问答收集配置：先问翻译引擎，选定后立即追问该引擎专属的
// 设置（API Key/模型/接口地址），再问其余通用项——风格参照 yarn init：
// 逐题打印、答完即留在滚动记录里，不清屏、不整屏重绘。
func runWizard(stdin io.Reader, stdout io.Writer) config.Config {
	cfg := config.Default()
	a := newAsker(stdin, stdout)

	fmt.Fprintln(stdout, "首次运行 shell-translator，快速设置一下：")

	cfg.Engine = a.selectOpt("翻译引擎", []option{
		{"google", "Google 翻译（免费接口，填 API Key 可升级官方版）"},
		{"deepseek", "DeepSeek（推荐，需要 API Key）"},
		{"openai", "OpenAI（需要 API Key）"},
		{"deepl", "DeepL（需要 API Key）"},
	}, cfg.Engine)

	runEngineSetup(&cfg, a)

	cfg.SourceLang = a.text("源语言（auto 表示自动识别）", cfg.SourceLang)
	cfg.TargetLang = a.text("目标语言", cfg.TargetLang)
	cfg.TranslateTargetLang = a.confirm("目标语言本身的内容是否也参与翻译", cfg.TranslateTargetLang)
	cfg.TranslationMode = config.TranslationMode(a.selectOpt("翻译模式", []option{
		{"segment", "逐段（按连续空行分段）"},
		{"whole", "整体"},
		{"line", "逐行"},
	}, string(cfg.TranslationMode)))
	cfg.DisplayMode = config.DisplayMode(a.selectOpt("显示模式", []option{
		{"bilingual", "双语对照"},
		{"translationOnly", "仅译文"},
	}, string(cfg.DisplayMode)))

	return cfg
}

// runEngineSetup 追问选定引擎的专属设置（API Key/模型/接口地址等），
// 不属于所选引擎的其它引擎设置保持默认值不问。
func runEngineSetup(cfg *config.Config, a *asker) {
	switch cfg.Engine {
	case "google":
		cfg.Google.APIKey = a.text("Google Cloud Translation API Key（可选，留空用免费接口）", cfg.Google.APIKey)
	case "deepseek":
		cfg.DeepSeek.APIKey = a.required("DeepSeek API Key（必填，没有免费公共接口）")
		cfg.DeepSeek.Model = a.text("模型名称", cfg.DeepSeek.Model)
		cfg.DeepSeek.BaseURL = a.text("自定义接口地址（可选，留空用官方地址）", cfg.DeepSeek.BaseURL)
	case "openai":
		cfg.OpenAI.APIKey = a.required("OpenAI API Key（必填）")
		cfg.OpenAI.Model = a.text("模型名称", cfg.OpenAI.Model)
		cfg.OpenAI.BaseURL = a.text("自定义接口地址（可选，留空用官方地址，可接 Azure OpenAI/代理等兼容端点）", cfg.OpenAI.BaseURL)
	case "deepl":
		cfg.DeepL.APIKey = a.required("DeepL API Key（必填，免费版 Key 以 :fx 结尾会自动使用免费版接口地址）")
	}
}
