package cli

import (
	"context"
	"fmt"
	"io"

	"github.com/Vincy1230/shell-translator/internal/config"
)

// translateReader 是统一的翻译工作流入口：--text/--file/不带参数的默认
// stdin 翻译，本质上都是"把一个 io.Reader 喂给同一套翻译流水线"——
// `shell-translator --text xxx` 逻辑上等价于 `trans echo xxx`，
// `shell-translator --file a.txt` 等价于 `trans cat a.txt`，没有必要
// 各自维护一套切分/展示逻辑。
//
// 按配置的翻译模式选择处理方式：
//   - whole（整体）：天然需要等全部内容读完才能翻译，用 translateWhole
//     一次性处理。
//   - segment/line（逐段/逐行）：复用 runStreaming 做增量捕获、并发翻译、
//     保序展示——这条路径最典型的场景是 shell hook 通过管道把一个正在
//     运行的命令的实时输出喂过来，能一边产出一边翻译展示，不必等命令
//     完全结束；--file 传入大文件时也是边读边译，不必等整个文件读完。
func translateReader(cfg config.Config, r io.Reader, stdout, stderr io.Writer) int {
	if cfg.TranslationMode == config.TranslationModeWhole {
		data, err := io.ReadAll(r)
		if err != nil {
			fmt.Fprintf(stderr, "读取输入失败: %v\n", err)
			return 1
		}
		if err := translateWhole(cfg, string(data), stdout); err != nil {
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
