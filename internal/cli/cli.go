// Package cli 实现 shell-translator 的命令行入口：参数解析与动作分发。
package cli

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/Vincy1230/shell-translator/internal/config"
	"github.com/Vincy1230/shell-translator/internal/version"
)

// Run 是程序的统一入口：解析 argv 并分发到对应动作，返回进程退出码。
func Run(argv []string, stdout, stderr io.Writer) int {
	progName := strings.TrimSuffix(filepath.Base(argv[0]), filepath.Ext(argv[0]))

	var opts *Options
	var err error
	if strings.EqualFold(progName, aliasName) {
		opts, err = parseAlias(argv[1:])
	} else {
		opts, err = parse(progName, argv[1:])
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		fmt.Fprintln(stderr)
		printUsage(stderr, displayName(progName))
		return 2
	}

	switch opts.Action {
	case ActionHelp:
		printUsage(stdout, displayName(progName))
		return 0
	case ActionVersion:
		fmt.Fprintln(stdout, version.String())
		return 0
	case ActionSetting:
		return runSetting(stdout, stderr)
	case ActionCall:
		cfg, err := loadConfig(os.Stdin, stdout)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return runCall(cfg, opts.Command, stdout, stderr)
	case ActionText:
		cfg, err := loadConfig(os.Stdin, stdout)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		if err := translateAndPrint(cfg, opts.Text, stdout); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	case ActionFile:
		cfg, err := loadConfig(os.Stdin, stdout)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		data, err := os.ReadFile(opts.File)
		if err != nil {
			fmt.Fprintf(stderr, "读取文件失败: %v\n", err)
			return 1
		}
		if err := translateAndPrint(cfg, string(data), stdout); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	default:
		printUsage(stdout, displayName(progName))
		return 0
	}
}

// displayName 在以 trans 别名调用时，仍用 shell-translator 展示帮助/错误信息，
// 因为 --help/--version/--setting 等其余动作只通过本名暴露。
func displayName(progName string) string {
	if strings.EqualFold(progName, aliasName) {
		return "shell-translator"
	}
	return progName
}

func runSetting(stdout, stderr io.Writer) int {
	path, err := config.DefaultPath()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if _, err := loadConfig(os.Stdin, stdout); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	editor := editorCommand()
	cmd := exec.Command(editor[0], append(editor[1:], path)...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

func editorCommand() []string {
	if e := os.Getenv("VISUAL"); e != "" {
		return strings.Fields(e)
	}
	if e := os.Getenv("EDITOR"); e != "" {
		return strings.Fields(e)
	}
	if runtime.GOOS == "windows" {
		return []string{"notepad"}
	}
	return []string{"vi"}
}
