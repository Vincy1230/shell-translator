package cli

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/Vincy1230/shell-translator/internal/config"
	"github.com/Vincy1230/shell-translator/internal/translator"
)

// fakeTranslator 是测试专用的翻译引擎：不发真实网络请求，立刻返回原文加个
// 前缀，只用于验证 runStreaming 自身的读取/检测/保序逻辑，不依赖网络。
type fakeTranslator struct{}

func (fakeTranslator) Translate(_ context.Context, text, _, _ string) (string, error) {
	return "译:" + text, nil
}

func init() {
	translator.Register("fake-test-provider", func(translator.Options) (translator.Translator, error) {
		return fakeTranslator{}, nil
	})
}

// pacedReader 模拟子进程持续输出但永不结束（比如全屏程序）：每次 Read
// 之间人为加一点延迟，逼近真实的“边写边读”场景，而不是一次性把所有字节
// 都塞给 bufio.Reader。
type pacedReader struct {
	chunks [][]byte
	i      int
}

func (p *pacedReader) Read(buf []byte) (int, error) {
	if p.i >= len(p.chunks) {
		time.Sleep(50 * time.Millisecond)
		return 0, io.ErrNoProgress // 不会真正返回给调用方当错误处理，仅用于阻塞模拟
	}
	c := p.chunks[p.i]
	p.i++
	n := copy(buf, c)
	return n, nil
}

func TestRunStreamingDetectsFullScreenWithoutHanging(t *testing.T) {
	cfg := config.Default()
	cfg.TranslationMode = config.TranslationModeLine
	cfg.Engine = "fake-test-provider"

	chunks := [][]byte{
		[]byte("normal line\n"),
		[]byte("\x1b[?1049h"),
	}
	for i := 0; i < 20; i++ {
		chunks = append(chunks, []byte("spin\r"))
	}
	r := &pacedReader{chunks: chunks}

	done := make(chan error, 1)
	go func() {
		done <- runStreaming(context.Background(), cfg, r, io.Discard, io.Discard)
	}()

	select {
	case err := <-done:
		if err == nil {
			t.Fatalf("期望检测到全屏输出并返回错误，实际返回 nil")
		}
		t.Logf("正确检测到: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("runStreaming 在 5 秒内没有返回，怀疑挂死")
	}
}

func TestRunStreamingPreservesExactBlankLineCountInSegmentMode(t *testing.T) {
	cfg := config.Default()
	cfg.TranslationMode = config.TranslationModeSegment
	cfg.Engine = "fake-test-provider"

	// para1 与 para2 之间有 3 个连续空行，应该原样保留，而不是被归一化成 1 个。
	r := strings.NewReader("para1 line1\npara1 line2\n\n\n\npara2\n")

	var buf strings.Builder
	done := make(chan error, 1)
	go func() {
		done <- runStreaming(context.Background(), cfg, r, &buf, io.Discard)
	}()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("runStreaming 返回错误: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("runStreaming 在 5 秒内没有返回，怀疑挂死")
	}

	want := "para1 line1\npara1 line2\n译:para1 line1\npara1 line2\n\n\n\npara2\n译:para2\n"
	if buf.String() != want {
		t.Fatalf("got:\n%q\nwant:\n%q", buf.String(), want)
	}
}

func TestRunStreamingLineModeDoesNotDoubleBlankLines(t *testing.T) {
	cfg := config.Default()
	cfg.TranslationMode = config.TranslationModeLine
	cfg.Engine = "fake-test-provider"

	r := strings.NewReader("line one\n\nline two\n")

	var buf strings.Builder
	done := make(chan error, 1)
	go func() {
		done <- runStreaming(context.Background(), cfg, r, &buf, io.Discard)
	}()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("runStreaming 返回错误: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("runStreaming 在 5 秒内没有返回，怀疑挂死")
	}

	// 空行只应该原样输出一次，不应该变成"空行原文+空行译文"两行。
	want := "line one\n译:line one\n\nline two\n译:line two\n"
	if buf.String() != want {
		t.Fatalf("got:\n%q\nwant:\n%q", buf.String(), want)
	}
}

func TestRunStreamingAbortsOnTotalLengthExceeded(t *testing.T) {
	cfg := config.Default()
	cfg.TranslationMode = config.TranslationModeLine
	cfg.Engine = "fake-test-provider"
	cfg.Limits.MaxTotalLength = 10

	r := strings.NewReader("short line one\nshort line two\nshort line three\n")

	done := make(chan error, 1)
	go func() {
		done <- runStreaming(context.Background(), cfg, r, io.Discard, io.Discard)
	}()

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("期望超出 maxTotalLength 报错，实际返回 nil")
		}
		t.Logf("正确检测到: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("runStreaming 在 5 秒内没有返回，怀疑挂死")
	}
}
