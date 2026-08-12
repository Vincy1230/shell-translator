// Package config 定义 shell-translator 的持久化配置结构与加载/保存逻辑。
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// ShellIntegrationMode 对应"Shell 集成模式"配置项。
type ShellIntegrationMode string

const (
	ShellIntegrationInherit ShellIntegrationMode = "inherit"
	ShellIntegrationForward ShellIntegrationMode = "forward"
)

// TranslationMode 对应"翻译模式"配置项。
type TranslationMode string

const (
	TranslationModeSegment TranslationMode = "segment"
	TranslationModeWhole   TranslationMode = "whole"
	TranslationModeLine    TranslationMode = "line"
)

// DisplayMode 对应"显示模式"配置项。
type DisplayMode string

const (
	DisplayModeBilingual       DisplayMode = "bilingual"
	DisplayModeTranslationOnly DisplayMode = "translationOnly"
)

// Limits 收纳次要的限制类配置项。
type Limits struct {
	MaxSegmentLength      int `yaml:"maxSegmentLength"`
	MaxTotalLength        int `yaml:"maxTotalLength"`
	MaxConcurrentRequests int `yaml:"maxConcurrentRequests"`
}

// Config 是 shell-translator 的完整配置结构，与 template.go 中的 YAML 模板一一对应。
type Config struct {
	Engine              string               `yaml:"engine"`
	APIKeys             map[string]string    `yaml:"apiKeys"`
	SourceLang          string               `yaml:"sourceLang"`
	TargetLang          string               `yaml:"targetLang"`
	TranslateTargetLang bool                 `yaml:"translateTargetLang"`
	TranslationMode     TranslationMode      `yaml:"translationMode"`
	DisplayMode         DisplayMode          `yaml:"displayMode"`
	ShellIntegration    ShellIntegrationMode `yaml:"shellIntegration"`
	Limits              Limits               `yaml:"limits"`
}

// Default 返回架构方案中约定的默认配置。
func Default() Config {
	return Config{
		Engine: "google",
		APIKeys: map[string]string{
			"google":   "",
			"deepseek": "",
			"openai":   "",
			"deepl":    "",
		},
		SourceLang:          "en",
		TargetLang:          "zh-CN",
		TranslateTargetLang: false,
		TranslationMode:     TranslationModeSegment,
		DisplayMode:         DisplayModeBilingual,
		ShellIntegration:    ShellIntegrationInherit,
		Limits: Limits{
			MaxSegmentLength:      20000,
			MaxTotalLength:        300000,
			MaxConcurrentRequests: 8,
		},
	}
}

// Load 从默认配置路径加载配置；若配置文件不存在，则先写入默认模板。
func Load() (Config, error) {
	path, err := DefaultPath()
	if err != nil {
		return Config{}, err
	}
	return LoadFrom(path)
}

// LoadFrom 从指定路径加载配置，行为同 Load。
func LoadFrom(path string) (Config, error) {
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		if err := writeDefault(path); err != nil {
			return Config{}, fmt.Errorf("写入默认配置文件失败: %w", err)
		}
	} else if err != nil {
		return Config{}, fmt.Errorf("读取配置文件状态失败: %w", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("读取配置文件失败: %w", err)
	}

	cfg := Default()
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("解析配置文件失败: %w", err)
	}
	return cfg, nil
}

func writeDefault(path string) error {
	return WriteFile(path, Default())
}

// WriteFile 把 cfg 渲染成带注释的 YAML 后写入 path，供首次运行的交互式
// 向导（收集到用户实际选择后）以及 Load 的默认兜底路径共用。
func WriteFile(path string, cfg Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	content, err := Render(cfg)
	if err != nil {
		return err
	}
	return os.WriteFile(path, []byte(content), 0o644)
}
