//go:build !windows

package cli

import (
	"os/exec"
	"syscall"
)

// prepareProcessGroup 让子进程成为独立进程组的组长，便于后续按组统一转发
// 信号 / 终止其整个子孙进程树（shell 包装器 fork 出来的实际命令）。
func prepareProcessGroup(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setpgid = true
}

// killTree 终止 cmd 所在的整个进程组。
//
// inherit/forward 模式下实际执行结构是「外层 shell（bash/zsh）包装内层
// 真实命令」，只杀 cmd.Process（外层 shell）不会级联杀死其子进程——被
// 孤立的子进程会继续占着输出管道的写端不放，导致等待 EOF 的一方永远
// 卡住。按进程组（负 PID）发送信号会终止组内全部进程，覆盖这种场景。
func killTree(cmd *exec.Cmd) {
	if cmd.Process == nil {
		return
	}
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
}

// forwardInterrupt 把中断信号显式转发给子进程所在的整个进程组，而不是
// 依赖终端把前台进程组的信号自动同时送达——因为 prepareProcessGroup 已经
// 把子进程放进了独立进程组，不再自动共享本进程的前台进程组。
func forwardInterrupt(cmd *exec.Cmd) {
	if cmd.Process == nil {
		return
	}
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGINT)
}
