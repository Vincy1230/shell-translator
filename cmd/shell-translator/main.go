// Command shell-translator 是本项目的可执行入口。
package main

import (
	"os"

	"github.com/Vincy1230/shell-translator/internal/cli"
	_ "github.com/Vincy1230/shell-translator/internal/translator/deepl"
	_ "github.com/Vincy1230/shell-translator/internal/translator/deepseek"
	_ "github.com/Vincy1230/shell-translator/internal/translator/google"
	_ "github.com/Vincy1230/shell-translator/internal/translator/openai"
)

func main() {
	os.Exit(cli.Run(os.Args, os.Stdout, os.Stderr))
}
