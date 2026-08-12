// Package version 保存构建期通过 -ldflags 注入的版本信息。
package version

import "fmt"

var (
	Version = "dev"
	Commit  = "none"
	Date    = "unknown"
)

// String 返回 `--version` 展示用的完整版本字符串。
func String() string {
	return fmt.Sprintf("shell-translator %s (commit %s, built %s)", Version, Commit, Date)
}
