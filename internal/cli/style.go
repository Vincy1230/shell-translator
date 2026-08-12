package cli

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// translationStyle 用来把译文和原文在视觉上区分开：终端支持颜色时译文
// 会带上这个颜色，输出不是终端（重定向到文件/管道）时 lipgloss 会自动
// 退化成不带任何转义序列的纯文本，不影响管道消费方解析内容。
var translationStyle = lipgloss.NewStyle().
	Foreground(lipgloss.AdaptiveColor{Light: "30", Dark: "86"})

// renderTranslation 给 s 上色。逐行单独 Render 而不是把整段多行文本一次
// 性丢给 lipgloss：Style.Render 对多行输入会把每一行按最长行的宽度补齐
// 空格（当成一个矩形区块处理），逐行单独渲染可以避免每行被垫上多余的
// 尾随空格。
func renderTranslation(s string) string {
	if !strings.Contains(s, "\n") {
		return translationStyle.Render(s)
	}
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		lines[i] = translationStyle.Render(line)
	}
	return strings.Join(lines, "\n")
}
