package cli

// Action 标识用户请求执行的动作，各动作互斥。
type Action int

const (
	// ActionStdin 是不带任何动作 flag 时的默认行为：从标准输入读取文本翻译。
	ActionStdin Action = iota
	ActionHelp
	ActionVersion
	ActionConfig
	ActionInstall
	ActionText
	ActionFile
)

// Options 是解析命令行参数后得到的结构化结果。
type Options struct {
	Action Action

	// Text 仅在 Action == ActionText 时有效：要直接翻译的文本。
	Text string

	// File 仅在 Action == ActionFile 时有效：要翻译内容的文件路径。
	File string
}
