package cli

import (
	"errors"
	"flag"
)

// aliasName 是 --call 的命令别名：以此名字（或 Windows 下带 .exe 后缀）调用
// 二进制时，其后所有参数原样作为要执行的命令，等价于 `--call <command...>`。
const aliasName = "trans"

// parseAlias 处理以 trans 别名调用的场景：所有参数都是要执行的命令本身。
func parseAlias(args []string) (*Options, error) {
	if len(args) == 0 {
		return nil, errors.New("trans: 缺少要执行的命令")
	}
	return &Options{Action: ActionCall, Command: args}, nil
}

// parse 处理以 shell-translator 本名调用的场景，解析 --call/--text/--file/
// --setting/--help/--version 等互斥的顶层动作 flag。
func parse(progName string, args []string) (*Options, error) {
	fs := flag.NewFlagSet(progName, flag.ContinueOnError)
	fs.SetOutput(new(discardWriter))

	var call, setting, showHelp, showVersion bool
	var text, file string

	fs.BoolVar(&call, "call", false, "")
	fs.BoolVar(&call, "c", false, "")
	fs.StringVar(&text, "text", "", "")
	fs.StringVar(&text, "t", "", "")
	fs.StringVar(&file, "file", "", "")
	fs.StringVar(&file, "f", "", "")
	fs.BoolVar(&setting, "setting", false, "")
	fs.BoolVar(&setting, "s", false, "")
	fs.BoolVar(&showHelp, "help", false, "")
	fs.BoolVar(&showHelp, "h", false, "")
	fs.BoolVar(&showVersion, "version", false, "")
	fs.BoolVar(&showVersion, "v", false, "")

	if err := fs.Parse(args); err != nil {
		return nil, err
	}

	count := 0
	for _, set := range []bool{call, text != "", file != "", setting, showHelp, showVersion} {
		if set {
			count++
		}
	}
	if count > 1 {
		return nil, errors.New("--call/--text/--file/--setting/--help/--version 只能指定一个")
	}

	switch {
	case showHelp:
		return &Options{Action: ActionHelp}, nil
	case showVersion:
		return &Options{Action: ActionVersion}, nil
	case setting:
		return &Options{Action: ActionSetting}, nil
	case call:
		if fs.NArg() == 0 {
			return nil, errors.New("--call/-c 需要指定要执行的命令")
		}
		return &Options{Action: ActionCall, Command: fs.Args()}, nil
	case text != "":
		return &Options{Action: ActionText, Text: text}, nil
	case file != "":
		return &Options{Action: ActionFile, File: file}, nil
	default:
		return &Options{Action: ActionHelp}, nil
	}
}

// discardWriter 让 flag 包内置的错误输出保持沉默，统一由 cli.Run 处理错误展示。
type discardWriter struct{}

func (*discardWriter) Write(p []byte) (int, error) { return len(p), nil }
