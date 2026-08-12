package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/charmbracelet/huh"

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

// lineAtATimeReader 每次 Read 最多吐出"下一整行"（含换行符），底层用一个
// 跨越整个向导生命周期、只创建一次的 *bufio.Reader。
//
// huh 的 accessible（非真实终端时的降级）问答模式，每个字段内部都会
// 新建一个 bufio.Scanner 包住传入的 io.Reader；如果直接把原始 stdin
// 传给 huh，第一个字段的 Scanner 在它自己内部的缓冲区里会一次性吃掉
// 后面所有字段的答案（bufio.Scanner 对 Read 没有"只读一行"的保证），
// 等这个 Scanner 用完被丢弃，后续字段用全新的 Scanner 去读同一个
// reader 时，那些字节已经没了——所有后续字段都会读到 EOF、只能退回
// 默认值。用这个包装类型把"每次最多给一行"的边界钉在我们自己持有、
// 贯穿整个向导（含引擎专属设置表单）生命周期的单个 bufio.Reader 上，
// 就不会被 huh 每个字段各自新建的 Scanner 抢先吃掉数据。
type lineAtATimeReader struct {
	br *bufio.Reader
}

func newLineAtATimeReader(r io.Reader) *lineAtATimeReader {
	return &lineAtATimeReader{br: bufio.NewReader(r)}
}

func (l *lineAtATimeReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	line, err := l.br.ReadBytes('\n')
	if len(line) > len(p) {
		line = line[:len(p)]
	}
	n := copy(p, line)
	return n, err
}

// stdinIsTerminal 判断 r 是不是一个连着真实终端（键盘）的 *os.File。
// huh 的默认交互模式基于 Bubble Tea，需要真实终端做原始模式渲染；
// 不是真实终端时（例如测试里传入的 strings.Reader，或者 stdin 被
// 重定向/管道接了别的数据源）要退回 WithAccessible(true) 的纯文本
// 顺序问答模式，否则会渲染失败或者读不到预期的输入。
func stdinIsTerminal(r io.Reader) bool {
	f, ok := r.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}

// runWizard 交互式收集配置：先问主要的通用配置项，再根据选定的翻译引擎
// 追问该引擎专属的设置（尤其是 AI 类引擎的 API Key/模型/接口地址）。
// 非交互场景（stdin 不是真实终端）自动退化成纯文本顺序问答，行为不变。
func runWizard(stdin io.Reader, stdout io.Writer) config.Config {
	cfg := config.Default()
	accessible := !stdinIsTerminal(stdin)

	in := stdin
	if accessible {
		// 只在非真实终端（降级问答）时需要这层包装；真实终端走 huh 自己的
		// Bubble Tea 全屏 TUI，直接读原始 stdin 做按键级别的原始输入。
		in = newLineAtATimeReader(stdin)
	}

	fmt.Fprintln(stdout, "首次运行 shell-translator，快速设置一下：")

	engine := cfg.Engine
	sourceLang := cfg.SourceLang
	targetLang := cfg.TargetLang
	translateTarget := cfg.TranslateTargetLang
	mode := string(cfg.TranslationMode)
	display := string(cfg.DisplayMode)

	mainForm := huh.NewForm(
		huh.NewGroup(
			huh.NewSelect[string]().
				Title("翻译引擎").
				Options(
					huh.NewOption("Google 翻译（默认，免费接口，填 API Key 可升级官方版）", "google"),
					huh.NewOption("DeepSeek（推荐）", "deepseek"),
					huh.NewOption("OpenAI", "openai"),
					huh.NewOption("DeepL", "deepl"),
				).
				Value(&engine),
			huh.NewInput().
				Title("源语言").
				Description("auto 表示自动识别").
				Value(&sourceLang),
			huh.NewInput().
				Title("目标语言").
				Value(&targetLang),
			huh.NewConfirm().
				Title("目标语言本身的内容是否也参与翻译").
				Value(&translateTarget),
			huh.NewSelect[string]().
				Title("翻译模式").
				Options(
					huh.NewOption("逐段（按连续空行分段，默认）", "segment"),
					huh.NewOption("整体", "whole"),
					huh.NewOption("逐行", "line"),
				).
				Value(&mode),
			huh.NewSelect[string]().
				Title("显示模式").
				Options(
					huh.NewOption("双语对照（默认）", "bilingual"),
					huh.NewOption("仅译文", "translationOnly"),
				).
				Value(&display),
		),
	).WithAccessible(accessible).WithInput(in).WithOutput(stdout)

	if err := mainForm.Run(); err != nil {
		fmt.Fprintf(stdout, "（向导中断: %v，其余项使用默认值）\n", err)
		return cfg
	}

	cfg.Engine = engine
	cfg.SourceLang = sourceLang
	cfg.TargetLang = targetLang
	cfg.TranslateTargetLang = translateTarget
	cfg.TranslationMode = config.TranslationMode(mode)
	cfg.DisplayMode = config.DisplayMode(display)

	runEngineSetupForm(&cfg, engine, in, stdout, accessible)

	return cfg
}

// runEngineSetupForm 追问选定引擎的专属设置（API Key、模型、接口地址等），
// 不属于所选引擎的其它引擎设置保持默认值不问。
func runEngineSetupForm(cfg *config.Config, engine string, stdin io.Reader, stdout io.Writer, accessible bool) {
	requireNonEmpty := func(label string) func(string) error {
		return func(s string) error {
			if strings.TrimSpace(s) == "" {
				return fmt.Errorf("%s 不能为空", label)
			}
			return nil
		}
	}

	// EchoModePassword 在 accessible（非真实终端）模式下需要一个带文件
	// 描述符的真实 tty 才能读取，拿不到时会直接返回错误、连字段标题都
	// 不打印就跳过；真实终端下才用密码回显掩藏输入，非真实终端场景
	// （包括测试）退回明文输入，否则整个字段会被静默跳过。
	echoMode := huh.EchoModePassword
	if accessible {
		echoMode = huh.EchoModeNormal
	}

	var group *huh.Group
	switch engine {
	case "google":
		apiKey := cfg.Google.APIKey
		group = huh.NewGroup(
			huh.NewInput().
				Title("Google Cloud Translation API Key（可选）").
				Description("留空使用免费接口；填写后自动切换到官方 Cloud Translation API").
				EchoMode(echoMode).
				Value(&apiKey),
		)
		defer func() { cfg.Google.APIKey = apiKey }()

	case "deepseek":
		apiKey := cfg.DeepSeek.APIKey
		model := cfg.DeepSeek.Model
		baseURL := cfg.DeepSeek.BaseURL
		group = huh.NewGroup(
			huh.NewInput().
				Title("DeepSeek API Key").
				Description("必填，DeepSeek 没有免费公共接口").
				EchoMode(echoMode).
				Validate(requireNonEmpty("API Key")).
				Value(&apiKey),
			huh.NewInput().Title("模型名称").Value(&model),
			huh.NewInput().
				Title("自定义接口地址（可选）").
				Description("留空使用官方地址；用于接入兼容端点/自建代理").
				Value(&baseURL),
		)
		defer func() {
			cfg.DeepSeek.APIKey = apiKey
			cfg.DeepSeek.Model = model
			cfg.DeepSeek.BaseURL = baseURL
		}()

	case "openai":
		apiKey := cfg.OpenAI.APIKey
		model := cfg.OpenAI.Model
		baseURL := cfg.OpenAI.BaseURL
		group = huh.NewGroup(
			huh.NewInput().
				Title("OpenAI API Key").
				Description("必填").
				EchoMode(echoMode).
				Validate(requireNonEmpty("API Key")).
				Value(&apiKey),
			huh.NewInput().Title("模型名称").Value(&model),
			huh.NewInput().
				Title("自定义接口地址（可选）").
				Description("留空使用官方地址；用于接入 Azure OpenAI、代理等兼容端点").
				Value(&baseURL),
		)
		defer func() {
			cfg.OpenAI.APIKey = apiKey
			cfg.OpenAI.Model = model
			cfg.OpenAI.BaseURL = baseURL
		}()

	case "deepl":
		apiKey := cfg.DeepL.APIKey
		group = huh.NewGroup(
			huh.NewInput().
				Title("DeepL API Key").
				Description("必填；免费版 Key 以 :fx 结尾，会自动使用免费版接口地址").
				EchoMode(echoMode).
				Validate(requireNonEmpty("API Key")).
				Value(&apiKey),
		)
		defer func() { cfg.DeepL.APIKey = apiKey }()

	default:
		return
	}

	form := huh.NewForm(group).WithAccessible(accessible).WithInput(stdin).WithOutput(stdout)
	if err := form.Run(); err != nil {
		fmt.Fprintf(stdout, "（%s 设置向导中断: %v，可稍后用 --config 补填）\n", engine, err)
	}
}
