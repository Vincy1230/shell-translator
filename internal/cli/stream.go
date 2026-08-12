package cli

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/Vincy1230/shell-translator/internal/config"
)

// fullScreenRegexp 匹配进入/离开替代缓冲区、清屏等常见的全屏程序特征转义序列。
// 只在遇到能够完成匹配的结尾字符（h/l/J）时才会被触发检查，见下方读取循环。
var fullScreenRegexp = regexp.MustCompile(`\x1b\[\?1049[hl]|\x1b\[\?47[hl]|\x1b\[2J`)

// fullScreenCRThreshold 是一行内（未遇到 \n 之前）允许出现的 \r 次数上限。
// 进度条、top/htop 等全屏程序常年就地用 \r 反复重绘同一行、不会换行，
// 靠等待完整一行（如 bufio.Scanner 默认行为）永远等不到边界、会直接挂死，
// 所以必须按字节增量检测，不能等一整行读完。
const fullScreenCRThreshold = 3

// errFullScreenDetected 在逐段/逐行模式下检测到全屏刷新型输出时返回。
type errFullScreenDetected struct{}

func (errFullScreenDetected) Error() string {
	return "检测到全屏/替代缓冲区/高频 \\r 刷新型输出，逐段/逐行翻译模式不支持这类场景" +
		"（可在配置里把 translationMode 改为 whole 整体翻译，或不使用 shell-translator 运行该命令）"
}

// errSegmentTooLong 在单行（未遇到 \n）持续增长超过 maxSegmentLength 时返回，
// 防止异常输出（例如误当文本处理的二进制内容）无限占用内存。
type errSegmentTooLong struct{}

func (errSegmentTooLong) Error() string {
	return "单行内容超出 limits.maxSegmentLength，已中止（可能不是普通文本输出）"
}

// errTotalTooLong 在累计已捕获的内容超过 maxTotalLength 时返回。
type errTotalTooLong struct{}

func (errTotalTooLong) Error() string {
	return "累计捕获内容超出 limits.maxTotalLength，已中止（可放宽该限制，或改用整体翻译模式）"
}

type streamUnit struct {
	raw      string
	resultCh chan translateOutcome
}

type translateOutcome struct {
	text string
	err  error
}

// runStreaming 一边从 r 增量读取子进程输出一边按 translationMode（逐段/
// 逐行）切分、并发发起翻译，同时严格按捕获顺序展示结果：
//   - 片段捕获后立即发起翻译请求，受 maxConcurrentRequests 排队限制；
//   - 展示顺序维护一个"待展示头部"：轮到的片段零延迟打印原文（displayMode
//     为仅译文时跳过），随后等待其翻译完成才打印译文，再轮到下一个片段。
//
// 检测到全屏/替代缓冲区/高频 \r 刷新型输出时返回 errFullScreenDetected，
// 调用方应据此中止子进程并报错退出。
func runStreaming(ctx context.Context, cfg config.Config, r io.Reader, stdout, stderr io.Writer) error {
	tr, err := buildTranslator(cfg)
	if err != nil {
		return err
	}

	sem := make(chan struct{}, cfg.Limits.MaxConcurrentRequests)
	units := make(chan streamUnit)
	scanErr := make(chan error, 1)

	go func() {
		defer close(units)

		maxTotal := cfg.Limits.MaxTotalLength
		totalRunes := 0

		// emit 返回 false 表示已超出 maxTotalLength、应立即中止整个读取循环。
		emit := func(raw string) bool {
			if raw == "" {
				return true
			}
			totalRunes += utf8.RuneCountInString(raw)
			if maxTotal > 0 && totalRunes > maxTotal {
				scanErr <- errTotalTooLong{}
				return false
			}
			resultCh := make(chan translateOutcome, 1)
			go func(text string) {
				sem <- struct{}{}
				defer func() { <-sem }()
				translated, err := tr.Translate(ctx, stripANSI(text), cfg.SourceLang, cfg.TargetLang)
				resultCh <- translateOutcome{text: translated, err: err}
			}(raw)
			units <- streamUnit{raw: raw, resultCh: resultCh}
			return true
		}

		maxLineLen := cfg.Limits.MaxSegmentLength
		if maxLineLen <= 0 {
			maxLineLen = 20000
		}

		br := bufio.NewReaderSize(r, 64*1024)
		var lineBuf strings.Builder
		var segLines []string
		crCount := 0

		// flushLine 返回 false 表示应立即中止整个读取循环（见 emit）。
		flushLine := func() bool {
			line := lineBuf.String()
			lineBuf.Reset()
			crCount = 0
			if cfg.TranslationMode == config.TranslationModeLine {
				return emit(line)
			}
			if strings.TrimSpace(stripANSI(line)) == "" {
				ok := emit(strings.Join(segLines, "\n"))
				segLines = nil
				return ok
			}
			segLines = append(segLines, line)
			return true
		}

		for {
			b, err := br.ReadByte()
			if err != nil {
				break
			}
			switch b {
			case '\n':
				if !flushLine() {
					return
				}
			case '\r':
				lineBuf.WriteByte(b)
				crCount++
				if crCount > fullScreenCRThreshold {
					scanErr <- errFullScreenDetected{}
					return
				}
			default:
				lineBuf.WriteByte(b)
				if (b == 'h' || b == 'l' || b == 'J') && fullScreenRegexp.MatchString(lineBuf.String()) {
					scanErr <- errFullScreenDetected{}
					return
				}
				if lineBuf.Len() > maxLineLen {
					scanErr <- errSegmentTooLong{}
					return
				}
			}
		}

		if lineBuf.Len() > 0 {
			if !flushLine() {
				return
			}
		}
		if cfg.TranslationMode != config.TranslationModeLine && len(segLines) > 0 {
			emit(strings.Join(segLines, "\n"))
		}
	}()

	for u := range units {
		if cfg.DisplayMode != config.DisplayModeTranslationOnly {
			fmt.Fprintln(stdout, u.raw)
		}
		result := <-u.resultCh
		if result.err != nil {
			fmt.Fprintln(stderr, result.err)
			continue
		}
		fmt.Fprintln(stdout, renderTranslation(result.text))
	}

	select {
	case err := <-scanErr:
		return err
	default:
		return nil
	}
}
