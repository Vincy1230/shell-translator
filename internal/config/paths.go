package config

import (
	"os"
	"path/filepath"
)

const (
	dirName  = "shell-translator"
	fileName = "config.yaml"
)

// DefaultPath 返回配置文件的默认路径：系统用户配置目录下的
// shell-translator/config.yaml（Linux 遵循 XDG_CONFIG_HOME，macOS 为
// ~/Library/Application Support，Windows 为 %AppData%）。
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, dirName, fileName), nil
}
