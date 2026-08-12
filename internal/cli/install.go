package cli

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// hookMarkerBegin/hookMarkerEnd 界定 rc 文件里 shell-translator 自动生成
// 那一块的边界，方便重复执行 --install 时定位、替换（而不是无限追加）。
const (
	hookMarkerBegin = "# >>> shell-translator hook >>>"
	hookMarkerEnd   = "# <<< shell-translator hook <<<"
)

type shellKind string

const (
	shellBash       shellKind = "bash"
	shellZsh        shellKind = "zsh"
	shellFish       shellKind = "fish"
	shellPowerShell shellKind = "PowerShell"
)

// runInstall 检测当前 shell，把 trans 钩子函数写入对应的 rc 文件（bash/
// zsh 写 ~/.bashrc / ~/.zshrc，fish 写 ~/.config/fish/functions/trans.fish，
// PowerShell 写 $PROFILE）。已经装过一次时会询问是否覆盖，不会静默重复
// 追加或跳过。
func runInstall(stdin io.Reader, stdout, stderr io.Writer) int {
	kind := detectShell()

	switch kind {
	case shellBash, shellZsh:
		path, err := posixRCFilePath(kind)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		block := hookMarkerBegin + "\n" + posixHook(kind) + "\n" + hookMarkerEnd + "\n"
		return installMarkedBlock(stdin, stdout, stderr, path, block, string(kind))

	case shellFish:
		path, err := fishFunctionPath()
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return installWholeFile(stdin, stdout, stderr, path, fishHook(), "fish")

	case shellPowerShell:
		path, err := powerShellProfilePath()
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		block := hookMarkerBegin + "\n" + powerShellHook() + "\n" + hookMarkerEnd + "\n"
		return installMarkedBlock(stdin, stdout, stderr, path, block, "PowerShell")

	default:
		fmt.Fprintln(stderr, "未能识别当前 shell，暂不支持自动安装；可参考 README 手动添加 trans 函数。")
		return 1
	}
}

// detectShell 识别当前 shell。Windows 下直接认定为 PowerShell（cmd.exe
// 没有等价的函数机制，不作为安装目标）；Unix 下优先看 $SHELL 环境变量，
// 识别不出时退而参考常见 rc 文件是否已经存在，最终默认 bash。
func detectShell() shellKind {
	return detectShellWith(runtime.GOOS, os.Getenv("SHELL"), rcFileExists)
}

// rcFileExists 检查用户主目录下 relPath 指向的文件是否存在，供
// detectShellWith 在 $SHELL 识别不出时作为退而求其次的信号。
func rcFileExists(relPath string) bool {
	home, err := os.UserHomeDir()
	if err != nil {
		return false
	}
	_, err = os.Stat(filepath.Join(home, relPath))
	return err == nil
}

// detectShellWith 是 detectShell 的纯函数核心：把 GOOS/$SHELL/文件存在性
// 探测都作为参数注入，方便不依赖真实操作系统环境、不触碰真实文件系统
// 就能单元测试各个分支（尤其是 Windows 机器上原生跑不到 Unix 分支）。
func detectShellWith(goos, shellEnv string, fileExists func(relPath string) bool) shellKind {
	if goos == "windows" {
		return shellPowerShell
	}

	switch filepath.Base(shellEnv) {
	case "zsh":
		return shellZsh
	case "fish":
		return shellFish
	case "bash":
		return shellBash
	}

	if fileExists(".zshrc") {
		return shellZsh
	}
	if fileExists(filepath.Join(".config", "fish", "config.fish")) {
		return shellFish
	}
	return shellBash
}

func posixRCFilePath(kind shellKind) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	if kind == shellZsh {
		return filepath.Join(home, ".zshrc"), nil
	}
	return filepath.Join(home, ".bashrc"), nil
}

func fishFunctionPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "fish", "functions", "trans.fish"), nil
}

// powerShellProfilePath 实际调用 pwsh/powershell 查询 $PROFILE，而不是
// 自己猜测路径——不同 PowerShell 版本/平台的默认 profile 路径不一样。
func powerShellProfilePath() (string, error) {
	for _, exe := range []string{"pwsh", "powershell"} {
		path, err := exec.LookPath(exe)
		if err != nil {
			continue
		}
		out, err := exec.Command(path, "-NoLogo", "-NoProfile", "-Command", "$PROFILE").Output()
		if err != nil {
			continue
		}
		if p := strings.TrimSpace(string(out)); p != "" {
			return p, nil
		}
	}
	return "", fmt.Errorf("未找到 pwsh/powershell，无法确定 $PROFILE 路径")
}

// posixHook 生成 bash/zsh 的 trans 钩子函数：eval 执行命令（在当前 shell
// 里，别名/函数天然可用，不需要 shell-translator 自己再拉起子 shell），
// 输出通过管道交给 shell-translator 翻译；用 PIPESTATUS/pipestatus 找回
// 原始命令的真实退出码（管道默认拿到的是最后一段 shell-translator 自己
// 的退出码），做到退出码原样透传。
func posixHook(kind shellKind) string {
	statusVar := "${PIPESTATUS[0]}"
	if kind == shellZsh {
		statusVar = "${pipestatus[1]}"
	}
	return fmt.Sprintf(
		"trans() {\n  eval \"$@\" 2>&1 | shell-translator\n  local status=\"%s\"\n  return \"$status\"\n}",
		statusVar)
}

func fishHook() string {
	return "function trans\n    eval $argv 2>&1 | shell-translator\n    return $pipestatus[1]\nend\n"
}

// powerShellHook 生成 PowerShell 的 trans 钩子函数。PowerShell 没有
// PIPESTATUS/pipestatus 那样的机制，且 $LASTEXITCODE 在管道场景下反映的
// 是管道最后一个原生命令（这里就是 shell-translator 自己）的退出码；
// 经实测验证的正确做法是在把输出交给 shell-translator 之前，先把
// $LASTEXITCODE 存进变量，翻译完再赋回 $global:LASTEXITCODE（不能用
// exit，那会直接终止整个 PowerShell 会话）。
//
// PowerShell 把原生命令的输出捕获成 .NET 字符串时要用 [Console]::
// OutputEncoding 解码、再用 $OutputEncoding 编码后送进下一个原生命令，
// 这一步依赖当前会话的活动代码页；如果它不是 UTF-8（旧版 Windows
// PowerShell 5.1、或系统区域设置没开启"使用 Unicode UTF-8"时的常见默认
// 值就是 GBK/936），非 ASCII 字符会在这次编解码往返里损坏成乱码。
// 所以这里在捕获前把这两个值临时锁定成 UTF-8，函数退出前用 finally 还原，
// 不影响会话里其他命令的行为。
func powerShellHook() string {
	return "function trans {\n" +
		"    $cmdline = $args -join ' '\n" +
		"    $prevConsoleEncoding = [Console]::OutputEncoding\n" +
		"    $prevOutputEncoding = $OutputEncoding\n" +
		"    try {\n" +
		"        [Console]::OutputEncoding = [System.Text.Encoding]::UTF8\n" +
		"        $OutputEncoding = [System.Text.Encoding]::UTF8\n" +
		"        $output = Invoke-Expression $cmdline 2>&1\n" +
		"        $code = $LASTEXITCODE\n" +
		"        $output | shell-translator\n" +
		"    } finally {\n" +
		"        [Console]::OutputEncoding = $prevConsoleEncoding\n" +
		"        $OutputEncoding = $prevOutputEncoding\n" +
		"    }\n" +
		"    $global:LASTEXITCODE = $code\n" +
		"}"
}

// installMarkedBlock 把 block 写入 path：已存在同样的标记块时询问是否
// 覆盖（原地替换，不是再追加一份），否则追加到文件末尾。
func installMarkedBlock(stdin io.Reader, stdout, stderr io.Writer, path, block, label string) int {
	existing, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		fmt.Fprintf(stderr, "读取 %s 失败: %v\n", path, err)
		return 1
	}
	content := string(existing)

	begin := strings.Index(content, hookMarkerBegin)
	end := strings.Index(content, hookMarkerEnd)
	if begin >= 0 && end >= 0 && end > begin {
		if !confirm(stdin, stdout, fmt.Sprintf("检测到 %s 中已经安装过 shell-translator 的 hook（%s），是否覆盖？", path, label)) {
			fmt.Fprintln(stdout, "已跳过。")
			return 0
		}
		content = content[:begin] + strings.TrimRight(block, "\n") + "\n" + content[end+len(hookMarkerEnd):]
	} else {
		if len(content) > 0 && !strings.HasSuffix(content, "\n") {
			content += "\n"
		}
		content += "\n" + block
	}

	if err := writeFile(path, content); err != nil {
		fmt.Fprintf(stderr, "写入 %s 失败: %v\n", path, err)
		return 1
	}
	fmt.Fprintf(stdout, "已把 trans 函数写入 %s（%s）。新开一个 shell 会话即可生效，"+
		"或立即执行 source %q（PowerShell 用 . %q）。\n", path, label, path, path)
	return 0
}

// installWholeFile 用 content 整份覆盖/新建 path（fish 用独立函数文件承
// 载，不需要标记块）。文件已存在时询问是否覆盖。
func installWholeFile(stdin io.Reader, stdout, stderr io.Writer, path, content, label string) int {
	if _, err := os.Stat(path); err == nil {
		if !confirm(stdin, stdout, fmt.Sprintf("检测到 %s 已存在，是否覆盖？", path)) {
			fmt.Fprintln(stdout, "已跳过。")
			return 0
		}
	} else if !os.IsNotExist(err) {
		fmt.Fprintf(stderr, "读取 %s 状态失败: %v\n", path, err)
		return 1
	}

	if err := writeFile(path, content); err != nil {
		fmt.Fprintf(stderr, "写入 %s 失败: %v\n", path, err)
		return 1
	}
	fmt.Fprintf(stdout, "已把 trans 函数写入 %s（%s）。新开一个 fish 会话即可生效。\n", path, label)
	return 0
}

func writeFile(path, content string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(content), 0o644)
}

func confirm(stdin io.Reader, stdout io.Writer, prompt string) bool {
	fmt.Fprintf(stdout, "%s [y/N]: ", prompt)
	line, _ := bufio.NewReader(stdin).ReadString('\n')
	line = strings.ToLower(strings.TrimSpace(line))
	return line == "y" || line == "yes"
}
