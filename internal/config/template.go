package config

import (
	"bytes"
	"text/template"
)

// schemaURL 指向仓库内的 JSON Schema，供支持 yaml-language-server 的编辑器做校验/补全。
const schemaURL = "https://raw.githubusercontent.com/Vincy1230/shell-translator/main/schema/config.schema.json"

// templateSource 是配置文件的带注释模板，用 Render 填入实际取值后写入磁盘：
// 首次运行且配置文件不存在时，若能交互式收集到用户的选择就用那份数据渲染，
// 否则用 Default() 渲染出纯默认值版本。
const templateSource = `# yaml-language-server: $schema=` + schemaURL + `

# shell-translator 配置文件
# 可通过 shell-translator --setting / -s 用默认编辑器打开本文件

# 翻译引擎：google（默认，免费接口） / deepseek（推荐） / openai / deepl
engine: {{.Engine}}

# 各翻译引擎的 API Key（可选）
# - google 留空则使用免费接口；填写后自动切换到 Google Cloud Translation 官方 API
# - deepseek / openai / deepl 需要自行填写对应 API Key 才能使用
apiKeys:
  google: "{{index .APIKeys "google"}}"
  deepseek: "{{index .APIKeys "deepseek"}}"
  openai: "{{index .APIKeys "openai"}}"
  deepl: "{{index .APIKeys "deepl"}}"

# 源语言，auto 表示自动识别
sourceLang: {{.SourceLang}}

# 目标语言
targetLang: {{.TargetLang}}

# 目标语言本身的内容是否也参与翻译
translateTargetLang: {{.TranslateTargetLang}}

# 翻译模式：segment（逐段，按连续空行分段，默认） / whole（整体） / line（逐行）
translationMode: {{.TranslationMode}}

# 显示模式：bilingual（双语对照，默认） / translationOnly（仅译文）
displayMode: {{.DisplayMode}}

# Shell 集成模式：inherit（继承当前 shell 环境，还原别名/函数，默认） / forward（简单转发）
shellIntegration: {{.ShellIntegration}}

# 限制类参数（默认值较宽松，贴合当下主流翻译 API/大模型的实际承载能力）
limits:
  # 单次翻译调用允许的最大片段长度（字符数）
  maxSegmentLength: {{.Limits.MaxSegmentLength}}
  # 单次命令/文本翻译允许的最大总长度（字符数）
  maxTotalLength: {{.Limits.MaxTotalLength}}
  # 最大并发翻译请求数
  maxConcurrentRequests: {{.Limits.MaxConcurrentRequests}}
`

var configTemplate = template.Must(template.New("config").Parse(templateSource))

// Render 把 cfg 渲染成带注释、带 Schema 关联的 YAML 配置文件内容。
func Render(cfg Config) (string, error) {
	var buf bytes.Buffer
	if err := configTemplate.Execute(&buf, cfg); err != nil {
		return "", err
	}
	return buf.String(), nil
}
