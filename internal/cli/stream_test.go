package cli

import (
	"context"
	"io"
	"os/exec"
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
	translator.Register("fake-test-provider", func(string) (translator.Translator, error) {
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

func TestRunCallStreamingKillsRunawayFullScreenProcess(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("本机没有 node，跳过")
	}

	cfg := config.Default()
	cfg.TranslationMode = config.TranslationModeLine
	cfg.Engine = "fake-test-provider"

	script := "console.log('normal line'); process.stdout.write('\\x1b[?1049h'); setInterval(()=>process.stdout.write('spin\\r'), 50);"
	cmd := exec.Command("node", "-e", script)

	done := make(chan int, 1)
	go func() {
		done <- runCallStreaming(cfg, cmd, io.Discard, io.Discard)
	}()

	select {
	case code := <-done:
		t.Logf("runCallStreaming 正常返回，exit code=%d", code)
	case <-time.After(10 * time.Second):
		t.Fatal("runCallStreaming 在 10 秒内没有返回，怀疑挂死（子进程可能没被正确杀掉）")
	}
}

func TestRunCallStreamingThroughShellWrapperKillsRunawayProcess(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("本机没有 node，跳过")
	}

	cfg := config.Default()
	cfg.TranslationMode = config.TranslationModeLine
	cfg.Engine = "fake-test-provider"

	script := "console.log('normal line'); process.stdout.write('\\x1b[?1049h'); setInterval(()=>process.stdout.write('spin\\r'), 50);"
	cmd, err := inheritCommand([]string{"node", "-e", script})
	if err != nil {
		t.Fatalf("inheritCommand: %v", err)
	}
	prepareProcessGroup(cmd)
	t.Logf("构造出的命令: %v %v", cmd.Path, cmd.Args)

	done := make(chan int, 1)
	go func() {
		done <- runCallStreaming(cfg, cmd, io.Discard, io.Discard)
	}()

	select {
	case code := <-done:
		t.Logf("runCallStreaming 正常返回，exit code=%d", code)
	case <-time.After(10 * time.Second):
		t.Fatal("runCallStreaming 在 10 秒内没有返回，怀疑挂死（子进程可能没被正确杀掉）")
	}
}

func TestSplitSegmentsStillWorks(t *testing.T) {
	got := splitSegments("a\nb\n\nc\n", config.TranslationModeSegment)
	want := []string{"a\nb", "c"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestCheckLimitsTotalLength(t *testing.T) {
	cfg := config.Default()
	cfg.Limits.MaxTotalLength = 5
	if err := checkLimits(cfg, "123456", []string{"123456"}); err == nil {
		t.Fatal("期望超出 maxTotalLength 报错，实际没有")
	}
	if err := checkLimits(cfg, "1234", []string{"1234"}); err != nil {
		t.Fatalf("未超限却报错: %v", err)
	}
}

func TestCheckLimitsSegmentLength(t *testing.T) {
	cfg := config.Default()
	cfg.Limits.MaxTotalLength = 1000
	cfg.Limits.MaxSegmentLength = 3
	if err := checkLimits(cfg, "a\n\nbcde", []string{"a", "bcde"}); err == nil {
		t.Fatal("期望单片段超出 maxSegmentLength 报错，实际没有")
	}
}

func TestCheckLimitsCountsRunesNotBytes(t *testing.T) {
	cfg := config.Default()
	cfg.Limits.MaxTotalLength = 3
	cfg.Limits.MaxSegmentLength = 3
	// "你好呀" 是 3 个字符、9 个字节；应按字符数通过，不应按字节数报错。
	if err := checkLimits(cfg, "你好呀", []string{"你好呀"}); err != nil {
		t.Fatalf("应按字符数计算而非字节数，却报错: %v", err)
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
