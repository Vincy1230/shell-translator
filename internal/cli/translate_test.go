package cli

import (
	"io"
	"strings"
	"testing"

	"github.com/Vincy1230/shell-translator/internal/config"
)

func TestTranslateWholeEnforcesTotalLength(t *testing.T) {
	cfg := config.Default()
	cfg.Engine = "fake-test-provider"
	cfg.Limits.MaxTotalLength = 5

	if err := translateWhole(cfg, "123456", io.Discard); err == nil {
		t.Fatal("期望超出 maxTotalLength 报错，实际没有")
	}
	if err := translateWhole(cfg, "1234", io.Discard); err != nil {
		t.Fatalf("未超限却报错: %v", err)
	}
}

func TestTranslateWholeEnforcesSegmentLength(t *testing.T) {
	cfg := config.Default()
	cfg.Engine = "fake-test-provider"
	cfg.Limits.MaxTotalLength = 1000
	cfg.Limits.MaxSegmentLength = 3

	if err := translateWhole(cfg, "abcdef", io.Discard); err == nil {
		t.Fatal("期望超出 maxSegmentLength 报错，实际没有")
	}
}

func TestTranslateWholeCountsRunesNotBytes(t *testing.T) {
	cfg := config.Default()
	cfg.Engine = "fake-test-provider"
	cfg.Limits.MaxTotalLength = 3
	cfg.Limits.MaxSegmentLength = 3

	// "你好呀" 是 3 个字符、9 个字节；应按字符数通过，不应按字节数报错。
	if err := translateWhole(cfg, "你好呀", io.Discard); err != nil {
		t.Fatalf("应按字符数计算而非字节数，却报错: %v", err)
	}
}

func TestTranslateWholePreservesInternalBlankLines(t *testing.T) {
	cfg := config.Default()
	cfg.Engine = "fake-test-provider"

	var buf strings.Builder
	text := "para1\n\n\npara2\n"
	if err := translateWhole(cfg, text, &buf); err != nil {
		t.Fatal(err)
	}
	// whole 模式整体不切分，原文内部的空行结构天然保持原样。
	want := text + "译:" + text + "\n"
	if buf.String() != want {
		t.Fatalf("got:\n%q\nwant:\n%q", buf.String(), want)
	}
}
