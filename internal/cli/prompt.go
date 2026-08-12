package cli

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// promptMark 是每道题前缀的着色 "?"，终端不支持颜色时 lipgloss 自动退化
// 成纯文本，不影响管道/重定向场景。
var promptMark = lipgloss.NewStyle().
	Foreground(lipgloss.AdaptiveColor{Light: "32", Dark: "78"}).
	Bold(true).
	Render("?")

// asker 是顺序问答的最小实现：每题打印一行 "? 问题 » "，读到回车即提交，
// 答案原样留在滚动记录里——参照 yarn init 的效果，不清屏、不整屏重绘、
// 没有边框。真实终端和被重定向/管道接管的场景（包括测试用的
// strings.Reader）走同一套逐行读取逻辑，不需要像 huh 的 accessible 降级
// 模式那样单独维护一套协议，也就不会有"多字段互相吃掉输入"那类问题——
// 底层只有一个贯穿整个向导生命周期的 *bufio.Reader。
type asker struct {
	r        *bufio.Reader
	w        io.Writer
	realTerm bool
}

func newAsker(r io.Reader, w io.Writer) *asker {
	return &asker{r: bufio.NewReader(r), w: w, realTerm: readerIsTerminal(r)}
}

// readerIsTerminal 判断 r 是不是一个连着真实终端（键盘）的 *os.File。
func readerIsTerminal(r io.Reader) bool {
	f, ok := r.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}

// readLine 读一整行（不含换行符）；ok 为 false 表示输入已耗尽（EOF 且
// 没有更多内容），调用方应停止追问、直接使用默认值，避免死循环。
//
// 非真实终端（被重定向/管道接管，比如脚本化调用或测试）时，读到的内容
// 不会被终端自己回显，我们手动把它写回 a.w，让输出仍然是一份完整、可读
// 的问答记录；真实终端下操作系统自己就会回显按键，这里不用再重复一遍。
func (a *asker) readLine() (line string, ok bool) {
	s, err := a.r.ReadString('\n')
	s = strings.TrimSpace(s)
	if err != nil && s == "" {
		return "", false
	}
	if !a.realTerm {
		fmt.Fprintln(a.w, s)
	}
	return s, true
}

// text 问一道自由文本题，留空回车时用 def。
func (a *asker) text(label, def string) string {
	if def != "" {
		fmt.Fprintf(a.w, "%s %s (%s) » ", promptMark, label, def)
	} else {
		fmt.Fprintf(a.w, "%s %s » ", promptMark, label)
	}
	if line, ok := a.readLine(); ok && line != "" {
		return line
	}
	return def
}

// required 反复追问直到拿到非空答案，用于必填的 API Key 一类字段；输入
// 已耗尽时放弃重试、直接返回空字符串，不会死循环。
func (a *asker) required(label string) string {
	for {
		fmt.Fprintf(a.w, "%s %s » ", promptMark, label)
		line, ok := a.readLine()
		if line != "" {
			return line
		}
		if !ok {
			return ""
		}
		fmt.Fprintf(a.w, "  %s 不能为空，请重新输入。\n", label)
	}
}

// confirm 问一道是/否题。
func (a *asker) confirm(label string, def bool) bool {
	hint := "y/N"
	if def {
		hint = "Y/n"
	}
	fmt.Fprintf(a.w, "%s %s (%s) » ", promptMark, label, hint)
	line, ok := a.readLine()
	if !ok || line == "" {
		return def
	}
	switch strings.ToLower(line) {
	case "y", "yes":
		return true
	case "n", "no":
		return false
	default:
		return def
	}
}

// option 是 selectOpt 的一个候选项：value 是实际写入配置的值，description
// 是给人看的说明。
type option struct {
	value       string
	description string
}

// selectOpt 问一道单选题：先列出全部候选项（标出默认值），再单独一行等
// 待输入 value；不认识的输入按默认值处理并提示一次。
func (a *asker) selectOpt(label string, opts []option, def string) string {
	fmt.Fprintf(a.w, "%s %s\n", promptMark, label)
	for _, o := range opts {
		suffix := ""
		if o.value == def {
			suffix = "（默认）"
		}
		fmt.Fprintf(a.w, "    %-10s %s%s\n", o.value, o.description, suffix)
	}
	fmt.Fprintf(a.w, "  直接回车使用默认值 » ")
	line, ok := a.readLine()
	if !ok || line == "" {
		return def
	}
	for _, o := range opts {
		if o.value == line {
			return line
		}
	}
	fmt.Fprintf(a.w, "  未识别的选项 %q，已使用默认值 %s。\n", line, def)
	return def
}
