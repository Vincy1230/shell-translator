package cli

import (
	"context"
	"fmt"
	"io"

	"github.com/Vincy1230/shell-translator/internal/config"
)

// runStdin 翻译从 r 读到的文本，按配置的翻译模式选择处理方式：
//   - whole（整体）：天然需要等全部内容读完才能翻译，直接复用
//     translateAndPrint（与 --text/--file 完全一致的流水线）。
//   - segment/line（逐段/逐行）：复用 runStreaming 做增量捕获、并发翻译、
//     保序展示——这条路径最典型的场景是 shell hook 通过管道把一个正在
//     运行的命令的实时输出喂过来，能一边产出一边翻译展示，不必等命令
//     完全结束。
func runStdin(cfg config.Config, r io.Reader, stdout, stderr io.Writer) int {
	if cfg.TranslationMode == config.TranslationModeWhole {
		data, err := io.ReadAll(r)
		if err != nil {
			fmt.Fprintf(stderr, "读取标准输入失败: %v\n", err)
			return 1
		}
		if err := translateAndPrint(cfg, string(data), stdout); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	}

	if err := runStreaming(context.Background(), cfg, r, stdout, stderr); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}
