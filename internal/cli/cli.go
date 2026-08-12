// Package cli 实现 shell-translator 的命令行入口：参数解析与动作分发。
package cli

import (
	"errors"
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

	opts, err := parse(progName, argv[1:])
	if err != nil {
		fmt.Fprintln(stderr, err)
		fmt.Fprintln(stderr)
		printUsage(stderr, progName)
		return 2
	}

	switch opts.Action {
	case ActionHelp:
		printUsage(stdout, progName)
		return 0
	case ActionVersion:
		fmt.Fprintln(stdout, version.String())
		return 0
	case ActionConfig:
		return runConfig(stdout, stderr)
	case ActionInstall:
		return runInstall(os.Stdin, stdout, stderr)
	case ActionText:
		// 逻辑上等价于 `trans echo <text>`：把文本包成一个 Reader 喂给
		// 和 stdin 默认路径完全同一套翻译工作流，见 reader.go。
		cfg, err := loadConfig(os.Stdin, stdout)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return translateReader(cfg, strings.NewReader(opts.Text), stdout, stderr)
	case ActionFile:
		// 逻辑上等价于 `trans cat <path>`：直接把文件句柄喂给同一套工作流，
		// 逐段/逐行模式下边读边译，不需要预先整个读进内存。
		cfg, err := loadConfig(os.Stdin, stdout)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		f, err := os.Open(opts.File)
		if err != nil {
			fmt.Fprintf(stderr, "打开文件失败: %v\n", err)
			return 1
		}
		defer f.Close()
		return translateReader(cfg, f, stdout, stderr)
	case ActionStdin:
		if isInteractiveStdin() {
			// stdin 接的是键盘、没有人通过管道喂数据进来：多半是用户裸敲了
			// 一下 shell-translator，而不是通过 hook 调用；直接读 stdin 会
			// 卡住等键盘输入，体验很差，不如直接展示用法。
			printUsage(stdout, progName)
			return 0
		}
		return runStdinAction(stdout, stderr)
	default:
		printUsage(stdout, progName)
		return 0
	}
}

// runStdinAction 处理不带任何动作 flag 的默认调用：从标准输入读取文本翻译。
//
// 不能用 loadConfig（会在配置缺失时跑交互式向导读 stdin）：这条路径的
// stdin 本身就是待翻译的正文（通常是 shell hook 通过管道喂过来的命令
// 输出），首次运行时只能静默写入默认配置，不能占用 stdin 去问问题。
func runStdinAction(stdout, stderr io.Writer) int {
	path, err := config.DefaultPath()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	firstRun := false
	if _, statErr := os.Stat(path); errors.Is(statErr, os.ErrNotExist) {
		firstRun = true
	}

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if firstRun {
		fmt.Fprintln(stderr, "首次运行，已写入默认配置；可用 --config 自定义、--install 完成 shell 集成（一次性把 trans 函数写入你的 shell 配置）。")
	}

	return translateReader(cfg, os.Stdin, stdout, stderr)
}

func runConfig(stdout, stderr io.Writer) int {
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

// isInteractiveStdin 判断 os.Stdin 是否连着一个真实终端（键盘），而不是
// 被重定向/管道接了别的数据源。用于默认动作（stdin 翻译）在没有人通过
// 管道喂数据时，自动回退到显示用法而不是卡住等键盘输入。
func isInteractiveStdin() bool {
	fi, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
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
