//go:build windows

package cli

import (
	"os/exec"
	"strconv"
)

// prepareProcessGroup 在 Windows 下无需特殊处理：killTree 通过 taskkill /T
// 按进程树终止，不依赖进程组机制。
func prepareProcessGroup(cmd *exec.Cmd) {}

// killTree 终止 cmd 对应的整个进程树。
//
// inherit/forward 模式下实际执行结构是「外层 shell（pwsh/cmd）包装内层
// 真实命令」，只杀 cmd.Process（外层 shell）在 Windows 下不会级联杀死其
// 子进程——被孤立的子进程会继续占着输出管道的写端不放，导致等待 EOF 的
// 一方永远卡住。taskkill /T 按进程树终止，覆盖这种场景。
func killTree(cmd *exec.Cmd) {
	if cmd.Process == nil {
		return
	}
	_ = exec.Command("taskkill", "/PID", strconv.Itoa(cmd.Process.Pid), "/T", "/F").Run()
}

// forwardInterrupt 在 Windows 下暂不做显式转发：子进程与本进程默认同属
// 同一控制台，Ctrl+C 通常会被控制台一并送达。基于 GenerateConsoleCtrlEvent
// 的显式转发留作后续细化（需要更细致地处理控制台进程组归属）。
func forwardInterrupt(cmd *exec.Cmd) {}
