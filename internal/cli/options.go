package cli

// Action 标识用户请求执行的动作，各动作互斥。
type Action int

const (
	ActionHelp Action = iota
	ActionVersion
	ActionSetting
	ActionCall
	ActionText
	ActionFile
)

// Options 是解析命令行参数后得到的结构化结果。
type Options struct {
	Action Action

	// Command 仅在 Action == ActionCall 时有效：要执行并翻译输出的命令及其参数。
	Command []string

	// Text 仅在 Action == ActionText 时有效：要直接翻译的文本。
	Text string

	// File 仅在 Action == ActionFile 时有效：要翻译内容的文件路径。
	File string
}
