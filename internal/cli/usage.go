package cli

import (
	"fmt"
	"io"
)

func printUsage(w io.Writer, progName string) {
	fmt.Fprintf(w, `shell-translator - 实时翻译命令行输出

用法:
  %[1]s --call <command...>   执行命令，实时翻译其打印内容（别名: trans <command...>）
  %[1]s --text <text>         直接翻译一段文本
  %[1]s --file <path>         翻译指定文件的文本内容
  %[1]s --setting             用默认编辑器打开配置文件
  %[1]s --help                显示本帮助信息
  %[1]s --version             显示版本信息

短选项:
  -c  等价于 --call
  -t  等价于 --text
  -f  等价于 --file
  -s  等价于 --setting
  -h  等价于 --help
  -v  等价于 --version
`, progName)
}
