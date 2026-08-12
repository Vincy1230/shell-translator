package cli

import (
	"errors"
	"flag"
)

// parse 解析 --text/--file/--config/--install/--help/--version 等互斥的
// 顶层动作 flag；不带任何动作 flag 时默认为 ActionStdin（从标准输入读取
// 文本翻译）。
func parse(progName string, args []string) (*Options, error) {
	fs := flag.NewFlagSet(progName, flag.ContinueOnError)
	fs.SetOutput(new(discardWriter))

	var doConfig, doInstall, showHelp, showVersion bool
	var text, file string

	fs.StringVar(&text, "text", "", "")
	fs.StringVar(&text, "t", "", "")
	fs.StringVar(&file, "file", "", "")
	fs.StringVar(&file, "f", "", "")
	fs.BoolVar(&doConfig, "config", false, "")
	fs.BoolVar(&doConfig, "c", false, "")
	fs.BoolVar(&doInstall, "install", false, "")
	fs.BoolVar(&doInstall, "init", false, "")
	fs.BoolVar(&showHelp, "help", false, "")
	fs.BoolVar(&showHelp, "h", false, "")
	fs.BoolVar(&showVersion, "version", false, "")
	fs.BoolVar(&showVersion, "v", false, "")

	if err := fs.Parse(args); err != nil {
		return nil, err
	}

	count := 0
	for _, set := range []bool{text != "", file != "", doConfig, doInstall, showHelp, showVersion} {
		if set {
			count++
		}
	}
	if count > 1 {
		return nil, errors.New("--text/--file/--config/--install/--help/--version 只能指定一个")
	}

	switch {
	case showHelp:
		return &Options{Action: ActionHelp}, nil
	case showVersion:
		return &Options{Action: ActionVersion}, nil
	case doConfig:
		return &Options{Action: ActionConfig}, nil
	case doInstall:
		return &Options{Action: ActionInstall}, nil
	case text != "":
		return &Options{Action: ActionText, Text: text}, nil
	case file != "":
		return &Options{Action: ActionFile, File: file}, nil
	default:
		return &Options{Action: ActionStdin}, nil
	}
}

// discardWriter 让 flag 包内置的错误输出保持沉默，统一由 cli.Run 处理错误展示。
type discardWriter struct{}

func (*discardWriter) Write(p []byte) (int, error) { return len(p), nil }
