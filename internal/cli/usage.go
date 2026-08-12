package cli

import (
	"fmt"
	"io"
)

func printUsage(w io.Writer, progName string) {
	fmt.Fprintf(w, `shell-translator - 实时翻译命令行输出

用法:
  %[1]s                 从标准输入读取文本翻译（配合 shell hook 使用，见 --install）
  %[1]s --text <text>   直接翻译一段文本
  %[1]s --file <path>   翻译指定文件的文本内容
  %[1]s --config        用默认编辑器打开配置文件
  %[1]s --install       把 trans 函数写入当前 shell 的配置文件（一次性初始化）
  %[1]s --help          显示本帮助信息
  %[1]s --version       显示版本信息

短选项/别名:
  -t          等价于 --text
  -f          等价于 --file
  -c          等价于 --config
  --init      等价于 --install
  -h          等价于 --help
  -v          等价于 --version
`, progName)
}
