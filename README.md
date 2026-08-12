# shell-translator

一个跨平台命令行工具：在你当前的 shell 里装一个轻量的 `trans` 钩子函数，用它执行命令时，命令本身仍然在你自己的 shell 会话里正常运行（别名、函数、环境变量天然可用），只是把命令的**打印内容**实时翻译后展示。原则上只翻译输出内容，不改变命令本身的行为，原始退出码原样透传。

> 当前处于**核心功能实现阶段**：`--text`/`--file`/不带参数的默认动作（从 stdin 翻译）都走同一套翻译工作流，支持逐段/整体/逐行三种翻译模式与并发保序展示；`--install` 一键把 `trans` 钩子函数写入 bash/zsh/fish/PowerShell 的配置文件；Google（含免费接口与官方 Cloud Translation API 自动切换）/DeepSeek/OpenAI/DeepL 四个翻译引擎均已实现，首次运行交互式配置向导走 yarn init 那种顺序问答风格，选定引擎后立即追问该引擎专属的设置，欢迎在 Issue / PR 中讨论方案细节。

## 工作原理

shell-translator 本身只做一件事：把从标准输入读到的文本翻译后打印出来。真正"执行命令"这件事交还给你当前的 shell 自己完成——`--install` 生成的 `trans` 函数用 `eval`/`Invoke-Expression` 在当前 shell 会话里原样跑命令，把输出通过管道喂给 shell-translator，再用 `PIPESTATUS`/`pipestatus`/`$LASTEXITCODE` 之类的机制把原始命令的真实退出码找回来、原样透传给你。

好处是不需要 shell-translator 自己拉起子 shell、猜测父进程环境、处理跨平台的信号转发——这些天然就是你当前 shell 自己的职责。

## 特性一览

- **不 fork 子 shell，直接用你当前的 shell 环境**：命令通过 `trans` 钩子函数在当前会话里执行，别名、函数、环境变量天然生效，退出码原样透传。
- **统一的翻译工作流**：`--text`/`--file`/默认 stdin 翻译本质上都是"把一个 `io.Reader` 喂给同一套流水线"——`--text xxx` 逻辑上等价于 `trans echo xxx`，`--file a.txt` 等价于 `trans cat a.txt`，没有各自维护一套切分/展示逻辑。
- **流式翻译，输出顺序有保障**（逐段/逐行模式）：边捕获输出边翻译（翻译请求并发发起，受可配置的并发上限约束），但展示顺序严格遵循原始捕获顺序——轮到某片段展示时若前面都已展示完，原文零延迟立即打印，翻译并发进行；仍在排队等待展示的片段则原文与译文一起延后展示，不会因为翻译得快而插队打乱阅读顺序。段落之间的空行按原文实际数量原样保留（不会被归一化成 1 个）；逐行模式下空行只原样输出一次，不会被翻译成"空行原文 + 空行译文"两行。
- **多种翻译引擎，可插拔**：内置 Google 翻译（默认，免费接口开箱即用，可选升级到官方 Cloud Translation API）、DeepSeek（推荐 / 次默认）、OpenAI、DeepL，各引擎的设置（API Key、模型、自定义接口地址）分开存放，不是杂糅的 key-value 表；并预留接口方便未来接入更多 AI / 非 AI 翻译服务。
- **yarn init 风格的顺序问答向导**：基于 [survey](https://github.com/AlecAivazis/survey) 构建，方向键选择、实时高亮、密码字段真掩码，答完一题就折叠成一行留在滚动记录里，不清屏、不整屏重绘。先问翻译引擎，选定后立即追问该引擎专属设置——DeepSeek/OpenAI 会引导填写 API Key、模型名称、自定义接口地址（用于 Azure OpenAI、代理等兼容端点），不是随便留个空的 apiKey 字段就算完事，之后才问语言/翻译模式等通用项。配置以带注释、带 JSON Schema 校验的 YAML 文件持久化保存。
- **译文用颜色和原文区分**：`lipgloss` 给译文加了终端颜色样式，重定向到文件/管道时自动退化成纯文本，不影响下游解析。
- **灵活的分段与展示策略**：支持逐段（按连续空行识别段落，默认）、整体、逐行三种翻译粒度；支持双语对照（默认）或仅显示译文。
- **一键安装 shell 集成**：`shell-translator --install` 自动识别当前 shell（bash/zsh/fish/PowerShell），把语法正确的 `trans` 函数写入对应配置文件。
- **多渠道安装**：计划支持 apt、yum、winget、Homebrew、Nix 等主流包管理器，以及 Windows 下的 MSI 安装包。

## 命令行用法（设计中）

```text
shell-translator                       # 从标准输入读取文本翻译，配合 trans 钩子使用
shell-translator --text <text>         # -t，直接翻译一段文本
shell-translator --file <path>         # -f，翻译文件内容
shell-translator --config              # -c，用当前 shell 的默认编辑器打开配置文件
shell-translator --install             # 别名 --init，把 trans 函数装进当前 shell 的配置文件
shell-translator --help                # -h
shell-translator --version             # -v
```

- **不带任何参数**：从标准输入读取文本并翻译，打印到标准输出。这是 `trans` 钩子函数实际调用 shell-translator 的方式；如果 stdin 接的是键盘而不是管道（说明是裸敲了一下 `shell-translator`，不是通过钩子调用），会自动回退成显示 `--help`，不会卡住等键盘输入。
- `--text` / `-t`：直接翻译一段文本，不涉及命令执行。
- `--file` / `-f`：翻译指定文件的文本内容，和默认 stdin 翻译走同一套工作流（逻辑上等价于 `trans cat <path>`）；逐段/逐行模式下边读边译，不需要先把整个文件读进内存。翻译结果默认打印到标准输出，不直接改写原文件，需要保存时由用户自行用 shell 重定向。
- `--config` / `-c`：用 `$EDITOR` / `$VISUAL`（或系统关联程序）打开持久化配置文件。
- `--install`（别名 `--init`）：检测当前 shell，把 `trans` 钩子函数写入对应配置文件（bash/zsh 写 `~/.bashrc`/`~/.zshrc`，fish 写 `~/.config/fish/functions/trans.fish`，PowerShell 写 `$PROFILE`）。已经装过一次时会询问是否覆盖，不会静默重复追加。这是一次性初始化操作，装好之后在 shell 里用 `trans <命令>` 即可翻译该命令的输出。

首次运行（配置文件不存在）触发交互式配置向导时，向导结束后也会提示执行一次 `shell-translator --install` 完成 shell 集成，但不会未经确认就自动写用户的 shell 配置文件。

## 配置项（设计中）

首次运行时会引导用户交互式完成以下配置，并写入带注释、带 Schema 的 YAML 配置文件，后续可随时用 `shell-translator --config` 修改：

| 配置项 | 说明 | 默认值 |
| --- | --- | --- |
| 翻译引擎 | Google 翻译 / DeepSeek / OpenAI / DeepL / ...（可扩展） | Google 翻译 |
| 源语言 | 翻译的原始语言 | English（可改为 auto 自动识别） |
| 目标语言 | 翻译的目标语言 | 简体中文（Simplified Chinese） |
| 是否翻译目标语言 | 目标语言本身是否也参与翻译 | 否 |
| 翻译模式 | 逐段翻译（按连续空行分段）/ 整体翻译 / 逐行翻译 | 逐段翻译 |
| 显示模式 | 双语对照 / 仅译文 | 双语对照 |

每个翻译引擎的设置分开存放（`google`/`deepseek`/`openai`/`deepl` 各自一块，而不是杂糅的 key-value 表），向导会按选定的引擎追问对应设置：

| 引擎 | 设置项 |
| --- | --- |
| Google 翻译 | `apiKey`（可选，留空用免费接口，填写后切到官方 Cloud Translation API） |
| DeepSeek | `apiKey`（必填）、`model`（默认 `deepseek-chat`）、`baseUrl`（可选，自建代理/兼容端点） |
| OpenAI | `apiKey`（必填）、`model`（默认 `gpt-4o-mini`）、`baseUrl`（可选，Azure OpenAI/代理等兼容端点） |
| DeepL | `apiKey`（必填，免费版 Key 以 `:fx` 结尾会自动用免费版接口地址） |

此外还提供一些次要配置项，例如：单次翻译调用的最大片段长度、翻译内容的最大总长度、最大并发翻译请求数等限制类参数，默认值较宽松，贴合当下主流翻译 API/大模型的实际承载能力。

## 架构要点

- **命令执行交还给当前 shell**：`trans` 钩子函数用 `eval`（bash/zsh/fish）或 `Invoke-Expression`（PowerShell）在当前 shell 会话里原样执行命令，输出通过管道交给 shell-translator 翻译。原始命令的真实退出码通过 `PIPESTATUS`/`pipestatus`/（PowerShell 下手动捕获）`$LASTEXITCODE` 找回并原样透传，不会被管道里 shell-translator 自身的退出码覆盖。
- **统一翻译工作流**：`--text`/`--file`/默认 stdin 翻译都收敛到同一个入口（`translateReader`）：`translationMode=whole` 时天然要等全部输入读完，一次性整体翻译；`segment`/`line` 模式下复用同一套增量读取 + 并发翻译 + 保序展示的状态机，不管数据来自命令输出管道、`--text` 传入的字符串，还是 `--file` 打开的文件句柄。
- **翻译引擎抽象**：统一的 Translator 接口，各翻译服务作为可插拔 Provider 实现，便于未来扩展新的翻译服务。
- **保序缓冲机制（逐段/逐行模式）**：每个捕获到的片段按顺序分配序号，翻译请求捕获后即刻并发发起（受最大并发数限制）；维护一个"待展示头部"指针，只有排在最前面的片段才会立即打印原文并开始翻译，后面的片段即使翻译先完成也要缓冲等待，直到轮到自己成为头部才展示，从而保证最终呈现顺序与命令实际输出顺序一致。整体翻译模式不涉及此机制，直接等全部输入读完再一次性翻译。空行不当成待翻译内容处理：逐段模式下段落之间的连续空行按原文实际数量原样保留；逐行模式下一个空行只原样输出一次，不会产生"空行原文 + 空行译文"。
- **终端控制字符处理**：普通带颜色的行式输出（如 `ls --color`、`grep --color`）会被剥离 ANSI 转义序列后翻译纯文本，原文保留原始颜色透传，译文另起一行以统一样式展示。检测到全屏刷新型输出（如 `top`、`htop`、进度条、`vim` 等）时，处理方式取决于翻译模式：**逐段 / 逐行翻译**模式下会直接报错退出（避免刷新序列打乱增量分段逻辑）；**整体翻译**模式下不受此限制，正常执行翻译（因为是命令结束后一次性提交全部内容，不依赖增量分段）。这类交互式全屏场景的完整支持留给未来版本（PTY 方案）。
- **键盘中断/信号处理**：命令在当前 shell 会话里原生执行，Ctrl+C 等信号处理完全是 shell 自己的职责，shell-translator 不需要、也不会介入。

## 安装（规划中）

计划支持以下安装方式，具体渠道会随首个可用版本发布逐步补充：

- `apt` / `yum`（Linux 主流发行版包管理器）
- `winget` / MSI 安装包（Windows）
- Homebrew（macOS / Linux）
- Nix

装好 `shell-translator` 之后，执行一次 `shell-translator --install` 完成 shell 集成即可使用 `trans <命令>`。

## 开发状态与路线图

1. ✅ 方案讨论与仓库初始化
2. ✅ 搭建项目基础框架（CLI 骨架、配置模块、翻译引擎接口）
3. ⏳ 实现核心功能：默认 stdin 翻译 / `--text` / `--file` 统一走同一套工作流，含逐段/逐行流式并发保序翻译（真实空行数原样保留）、全屏/刷新型输出检测、ANSI 颜色保留、长度限制强制执行、译文用 `lipgloss` 加以样式区分；`--install` 一键写入 bash/zsh/fish/PowerShell 的 `trans` 钩子函数，退出码通过 PIPESTATUS/pipestatus/$LASTEXITCODE 原样透传；Google（含官方 API 自动切换）/DeepSeek/OpenAI/DeepL 四个翻译引擎（设置分开存放）与 yarn init 风格的顺序问答式配置向导（选定引擎后立即追问专属设置）均已实现
4. ⏳ 打包发布（各包管理器 / MSI）
5. 🔭 未来：交互式全屏程序的实时翻译支持

## 许可证

[MIT License](LICENSE)
