package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/Vincy1230/shell-translator/internal/config"
)

// ansiRegexp 覆盖常见的 CSI/OSC/字符集选择等转义序列，用于翻译前剥离颜色等
// 控制字符；不追求 100% 覆盖 ECMA-48 全部边角情形。
var ansiRegexp = regexp.MustCompile(`\x1b\[[0-9;?]*[a-zA-Z]|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)|\x1b[()][A-Za-z0-9]|\x1b[=>]`)

func stripANSI(s string) string {
	return ansiRegexp.ReplaceAllString(s, "")
}

// runCall 执行 command，捕获其输出并按配置翻译展示，返回子进程的退出码
// （原样透传，不是 shell-translator 自身的状态码）。
func runCall(cfg config.Config, command []string, stdout, stderr io.Writer) int {
	cmd, err := buildCommand(cfg, command)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	var captured bytes.Buffer
	cmd.Stdout = &captured
	cmd.Stderr = &captured
	cmd.Stdin = os.Stdin

	// 子进程与本进程同属同一前台进程组/控制台，Ctrl+C 会被两者同时收到。
	// 这里只 Notify 而不对信号做任何动作，目的是防止 Go 运行时对未处理的
	// os.Interrupt 采取默认行为（直接终止本进程），从而能等到子进程自己
	// 响应中断、退出后再统一收尾、透传退出码。
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt)
	defer signal.Stop(sigCh)

	if err := cmd.Start(); err != nil {
		fmt.Fprintf(stderr, "命令启动失败: %v\n", err)
		return 1
	}
	waitErr := cmd.Wait()

	output := captured.String()
	switch cfg.TranslationMode {
	case config.TranslationModeWhole:
		printWholeTranslation(cfg, output, stdout, stderr)
	default:
		fmt.Fprintln(stderr, "尚未实现：--call 在逐段/逐行翻译模式下的流式保序缓冲翻译，"+
			"请在配置里将 translationMode 临时改为 whole（见项目路线图）")
		fmt.Fprint(stdout, output)
	}

	return exitCodeFromError(waitErr)
}

func printWholeTranslation(cfg config.Config, output string, stdout, stderr io.Writer) {
	stripped := stripANSI(output)
	tr, err := buildTranslator(cfg)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return
	}
	translated, err := tr.Translate(context.Background(), stripped, cfg.SourceLang, cfg.TargetLang)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return
	}

	if cfg.DisplayMode != config.DisplayModeTranslationOnly {
		fmt.Fprint(stdout, output) // 原文保留原始颜色透传
		if !strings.HasSuffix(output, "\n") {
			fmt.Fprintln(stdout)
		}
	}
	fmt.Fprintln(stdout, translated)
}

func exitCodeFromError(err error) int {
	if err == nil {
		return 0
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode()
	}
	return 1
}

// buildCommand 按 shellIntegration 配置构造要执行的命令。
func buildCommand(cfg config.Config, command []string) (*exec.Cmd, error) {
	if len(command) == 0 {
		return nil, errors.New("缺少要执行的命令")
	}
	if cfg.ShellIntegration == config.ShellIntegrationForward {
		return forwardCommand(command)
	}
	return inheritCommand(command)
}

// forwardCommand 实现「简单转发」：交给系统默认 shell 做常规解释执行，
// 不尝试还原别名/函数环境。
func forwardCommand(command []string) (*exec.Cmd, error) {
	if runtime.GOOS == "windows" {
		if path, err := exec.LookPath("pwsh"); err == nil {
			return exec.Command(path, "-NoLogo", "-Command", joinPowerShell(command)), nil
		}
		if path, err := exec.LookPath("powershell"); err == nil {
			return exec.Command(path, "-NoLogo", "-Command", joinPowerShell(command)), nil
		}
		return exec.Command("cmd", "/C", joinCmd(command)), nil
	}
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/sh"
	}
	return exec.Command(shell, "-c", joinPOSIX(command)), nil
}

// inheritCommand 实现「继承当前 shell 环境」：source 用户 rc 文件后再执行，
// 让别名、函数生效。
//
// 当前用 $SHELL 环境变量代替真正的父进程 shell 检测（读取父 PID 对应的
// 可执行文件需要平台相关的进程树遍历，留作后续细化），Windows 下优先用
// pwsh/powershell（会自动加载 profile），找不到则退回 cmd。
func inheritCommand(command []string) (*exec.Cmd, error) {
	if runtime.GOOS == "windows" {
		if path, err := exec.LookPath("pwsh"); err == nil {
			return exec.Command(path, "-NoLogo", "-Command", joinPowerShell(command)), nil
		}
		if path, err := exec.LookPath("powershell"); err == nil {
			return exec.Command(path, "-NoLogo", "-Command", joinPowerShell(command)), nil
		}
		return exec.Command("cmd", "/C", joinCmd(command)), nil
	}

	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/sh"
	}
	line := joinPOSIX(command)
	script := line
	if rc := shellRCFile(shell); rc != "" {
		script = fmt.Sprintf("[ -f %q ] && . %q; %s", rc, rc, line)
	}
	return exec.Command(shell, "-c", script), nil
}

// joinPOSIX 把参数列表拼接成一行 POSIX shell（bash/zsh/sh）能正确按原始
// 参数边界解释的命令行：每个参数用单引号包裹，内部单引号转义为 '\”。
func joinPOSIX(command []string) string {
	quoted := make([]string, len(command))
	for i, c := range command {
		quoted[i] = "'" + strings.ReplaceAll(c, "'", `'\''`) + "'"
	}
	return strings.Join(quoted, " ")
}

// joinPowerShell 把参数列表拼接成一行 PowerShell 能正确按原始参数边界
// 解释的命令行：每个参数用单引号包裹（内部单引号转义为两个单引号），并以
// 调用运算符 & 开头——否则 PowerShell 会把被引号包裹的命令名当成字符串
// 表达式而非命令调用，导致解析错误。末尾追加 exit $LASTEXITCODE，因为
// PowerShell 不会自动把外部命令的退出码当作自己（pwsh 进程）的退出码。
func joinPowerShell(command []string) string {
	quoted := make([]string, len(command))
	for i, c := range command {
		quoted[i] = "'" + strings.ReplaceAll(c, "'", "''") + "'"
	}
	return "& " + strings.Join(quoted, " ") + "; exit $LASTEXITCODE"
}

// joinCmd 把参数列表拼接成一行供 cmd.exe /C 执行的命令行。cmd.exe 的引用
// 规则本身就复杂且不完全可靠，这里只做基本的双引号包裹与转义，遇到 %、^、
// & 等特殊字符不保证正确，属于已知限制。
func joinCmd(command []string) string {
	quoted := make([]string, len(command))
	for i, c := range command {
		quoted[i] = `"` + strings.ReplaceAll(c, `"`, `\"`) + `"`
	}
	return strings.Join(quoted, " ")
}

func shellRCFile(shell string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	switch filepath.Base(shell) {
	case "bash":
		return filepath.Join(home, ".bashrc")
	case "zsh":
		return filepath.Join(home, ".zshrc")
	default:
		return ""
	}
}
