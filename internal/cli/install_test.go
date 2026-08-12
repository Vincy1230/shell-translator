package cli

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDetectShellWith(t *testing.T) {
	noFiles := func(string) bool { return false }

	cases := []struct {
		name      string
		goos      string
		shellEnv  string
		fileExist func(string) bool
		want      shellKind
	}{
		{"windows 恒定 PowerShell，忽略 SHELL", "windows", "/bin/bash", noFiles, shellPowerShell},
		{"SHELL=bash", "linux", "/bin/bash", noFiles, shellBash},
		{"SHELL=zsh", "linux", "/usr/bin/zsh", noFiles, shellZsh},
		{"SHELL=fish", "linux", "/usr/local/bin/fish", noFiles, shellFish},
		{"SHELL 为空，凭 .zshrc 存在退回 zsh", "darwin", "", func(p string) bool { return p == ".zshrc" }, shellZsh},
		{"SHELL 为空，凭 fish 配置存在退回 fish", "linux", "", func(p string) bool {
			return p == filepath.Join(".config", "fish", "config.fish")
		}, shellFish},
		{"什么信号都没有，兜底 bash", "linux", "", noFiles, shellBash},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := detectShellWith(c.goos, c.shellEnv, c.fileExist); got != c.want {
				t.Errorf("detectShellWith(%q, %q) = %q, want %q", c.goos, c.shellEnv, got, c.want)
			}
		})
	}
}

func TestPosixHookUsesCorrectStatusVar(t *testing.T) {
	if !strings.Contains(posixHook(shellBash), "PIPESTATUS[0]") {
		t.Error("bash hook 应使用 PIPESTATUS[0]")
	}
	if !strings.Contains(posixHook(shellZsh), "pipestatus[1]") {
		t.Error("zsh hook 应使用 pipestatus[1]")
	}
}

func TestFishHookUsesPipestatus(t *testing.T) {
	if !strings.Contains(fishHook(), "$pipestatus[1]") {
		t.Error("fish hook 应使用 $pipestatus[1]")
	}
}

func TestPowerShellHookCapturesExitCodeBeforePipingToShellTranslator(t *testing.T) {
	hook := powerShellHook()
	// 必须在把输出交给 shell-translator 之前就把 $LASTEXITCODE 存进变量，
	// 否则 shell-translator 自己（管道最后一环的原生 exe）会覆盖它。
	captureIdx := strings.Index(hook, "$code = $LASTEXITCODE")
	pipeIdx := strings.Index(hook, "| shell-translator")
	if captureIdx < 0 || pipeIdx < 0 || captureIdx > pipeIdx {
		t.Errorf("捕获 $LASTEXITCODE 必须在 pipe 给 shell-translator 之前，hook:\n%s", hook)
	}
	if strings.Contains(hook, "\n    exit ") || strings.HasSuffix(strings.TrimSpace(hook), "exit $code") {
		t.Error("hook 内不应使用 exit（会终止整个 PowerShell 会话），应赋值 $global:LASTEXITCODE")
	}
	if !strings.Contains(hook, "$global:LASTEXITCODE = $code") {
		t.Error("hook 应该把捕获到的退出码写回 $global:LASTEXITCODE")
	}
}

func TestInstallMarkedBlockAppendsWhenAbsent(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "rc")
	if err := os.WriteFile(path, []byte("existing content\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	block := hookMarkerBegin + "\ntrans() { :; }\n" + hookMarkerEnd + "\n"
	code := installMarkedBlock(strings.NewReader(""), io.Discard, io.Discard, path, block, "bash")
	if code != 0 {
		t.Fatalf("installMarkedBlock 返回 %d, want 0", code)
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "existing content") {
		t.Error("原有内容不应被覆盖丢失")
	}
	if !strings.Contains(string(got), hookMarkerBegin) {
		t.Error("应该追加进了 hook 标记块")
	}
}

func TestInstallMarkedBlockPromptsAndReplacesOnConfirm(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "rc")
	oldBlock := hookMarkerBegin + "\nOLD_CONTENT\n" + hookMarkerEnd + "\n"
	if err := os.WriteFile(path, []byte("before\n"+oldBlock+"after\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	newBlock := hookMarkerBegin + "\nNEW_CONTENT\n" + hookMarkerEnd + "\n"
	code := installMarkedBlock(strings.NewReader("y\n"), io.Discard, io.Discard, path, newBlock, "bash")
	if code != 0 {
		t.Fatalf("返回 %d, want 0", code)
	}

	got, _ := os.ReadFile(path)
	s := string(got)
	if strings.Contains(s, "OLD_CONTENT") {
		t.Error("确认覆盖后旧内容不应该还在")
	}
	if !strings.Contains(s, "NEW_CONTENT") {
		t.Error("应该写入了新内容")
	}
	if !strings.Contains(s, "before") || !strings.Contains(s, "after") {
		t.Error("标记块以外的原有内容不应受影响")
	}
	if strings.Count(s, hookMarkerBegin) != 1 {
		t.Errorf("标记块应该只有一份（原地替换，不是重复追加），实际内容:\n%s", s)
	}
}

func TestInstallMarkedBlockSkipsOnDecline(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "rc")
	oldBlock := hookMarkerBegin + "\nOLD_CONTENT\n" + hookMarkerEnd + "\n"
	if err := os.WriteFile(path, []byte(oldBlock), 0o644); err != nil {
		t.Fatal(err)
	}

	newBlock := hookMarkerBegin + "\nNEW_CONTENT\n" + hookMarkerEnd + "\n"
	code := installMarkedBlock(strings.NewReader("n\n"), io.Discard, io.Discard, path, newBlock, "bash")
	if code != 0 {
		t.Fatalf("返回 %d, want 0", code)
	}

	got, _ := os.ReadFile(path)
	if !strings.Contains(string(got), "OLD_CONTENT") {
		t.Error("拒绝覆盖时旧内容应该保留")
	}
}

func TestInstallWholeFilePromptsBeforeOverwrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "trans.fish")
	if err := os.WriteFile(path, []byte("old fish content"), 0o644); err != nil {
		t.Fatal(err)
	}

	code := installWholeFile(strings.NewReader("n\n"), io.Discard, io.Discard, path, "new fish content", "fish")
	if code != 0 {
		t.Fatal(code)
	}
	got, _ := os.ReadFile(path)
	if string(got) != "old fish content" {
		t.Error("拒绝覆盖时文件不应被修改")
	}

	code = installWholeFile(strings.NewReader("y\n"), io.Discard, io.Discard, path, "new fish content", "fish")
	if code != 0 {
		t.Fatal(code)
	}
	got, _ = os.ReadFile(path)
	if string(got) != "new fish content" {
		t.Error("确认覆盖后应该写入新内容")
	}
}
