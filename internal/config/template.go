package config

// schemaURL 指向仓库内的 JSON Schema，供支持 yaml-language-server 的编辑器做校验/补全。
const schemaURL = "https://raw.githubusercontent.com/Vincy1230/shell-translator/main/schema/config.schema.json"

// template 是首次运行时写入的默认配置文件内容。
//
// 交互式配置向导（首次运行时引导用户逐项确认）留待核心功能实现阶段落地，
// 当前版本先以带完整注释的默认值文件占位，用户可用 --setting/-s 直接编辑。
const template = `# yaml-language-server: $schema=` + schemaURL + `

# shell-translator 配置文件
# 可通过 shell-translator --setting / -s 用默认编辑器打开本文件

# 翻译引擎：google（默认，免费接口） / deepseek（推荐） / openai / deepl
engine: google

# 各翻译引擎的 API Key（可选）
# - google 留空则使用免费接口；填写后自动切换到 Google Cloud Translation 官方 API
# - deepseek / openai / deepl 需要自行填写对应 API Key 才能使用
apiKeys:
  google: ""
  deepseek: ""
  openai: ""
  deepl: ""

# 源语言，默认英语；填 auto 可改为自动识别
sourceLang: en

# 目标语言，简体中文
targetLang: zh-CN

# 目标语言本身的内容是否也参与翻译
translateTargetLang: false

# 翻译模式：segment（逐段，按连续空行分段，默认） / whole（整体） / line（逐行）
translationMode: segment

# 显示模式：bilingual（双语对照，默认） / translationOnly（仅译文）
displayMode: bilingual

# Shell 集成模式：inherit（继承当前 shell 环境，还原别名/函数，默认） / forward（简单转发）
shellIntegration: inherit

# 限制类参数（默认值较宽松，贴合当下主流翻译 API/大模型的实际承载能力）
limits:
  # 单次翻译调用允许的最大片段长度（字符数）
  maxSegmentLength: 20000
  # 单次命令/文本翻译允许的最大总长度（字符数）
  maxTotalLength: 300000
  # 最大并发翻译请求数
  maxConcurrentRequests: 8
`
