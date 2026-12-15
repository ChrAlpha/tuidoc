package vt

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/page"
)

// disableSlowChecks restores production behavior (SlowChecks=false) during
// benchmarks while leaving SlowChecks=true enabled for unit tests.
func disableSlowChecks(b *testing.B) {
	b.Helper()
	prev := page.SlowChecks
	page.SlowChecks = false
	b.Cleanup(func() { page.SlowChecks = prev })
}

// benchTerminal returns a terminal with the options of the runtime.
func benchTerminal(b *testing.B, cols, rows int) *Terminal {
	b.Helper()
	tm, err := New(Options{Size: Size{Cols: cols, Rows: rows}, Events: Events{Reply: func([]byte) {}}})
	if err != nil {
		b.Fatal(err)
	}
	return tm
}

func BenchmarkWriteASCII(b *testing.B) {
	disableSlowChecks(b)
	tm := benchTerminal(b, 80, 24)
	chunk := []byte(strings.Repeat("The quick brown fox jumps over the lazy dog 0123456789.\r\n", 64))
	b.SetBytes(int64(len(chunk)))
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		_, _ = tm.Write(chunk)
	}
}

func BenchmarkWriteUTF8Wide(b *testing.B) {
	disableSlowChecks(b)
	tm := benchTerminal(b, 80, 24)
	chunk := []byte(strings.Repeat("中文宽字符测试 Hello 世界 🚀 日本語テキスト\r\n", 64))
	b.SetBytes(int64(len(chunk)))
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		_, _ = tm.Write(chunk)
	}
}

func BenchmarkWriteSGRHeavy(b *testing.B) {
	disableSlowChecks(b)
	tm := benchTerminal(b, 80, 24)
	chunk := []byte(strings.Repeat("\x1b[1;38;2;120;200;255;48;5;236mTOKEN\x1b[0m \x1b[3;31mERR\x1b[0m ", 64) + "\r\n")
	b.SetBytes(int64(len(chunk)))
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		_, _ = tm.Write(chunk)
	}
}

// seqOutput is the output of `seq` from start through a PTY (ONLCR): about n
// bytes of numbers, one a line.
func seqOutput(start, n int) []byte {
	out := make([]byte, 0, n+16)
	for i := start; len(out) < n; i++ {
		out = strconv.AppendInt(out, int64(i), 10)
		out = append(out, '\r', '\n')
	}
	return out
}

// logOutput is about n bytes of colored log lines of varied lengths, as a
// build or a server prints.
func logOutput(n int) []byte {
	words := []string{"request", "GET", "/api/v1/sessions", "200", "latency", "12ms", "user=alice", "trace_id=4f9c2a", "cache", "miss", "compiling", "vtcore", "internal/page", "ok"}
	out := make([]byte, 0, n+256)
	for i := 0; len(out) < n; i++ {
		out = fmt.Appendf(out, "\x1b[2m2026-12-06T10:%02d:%02d\x1b[0m \x1b[32mINFO\x1b[0m ", i/60%60, i%60)
		for j := range 3 + i%9 {
			out = append(out, words[(i*7+j*3)%len(words)]...)
			out = append(out, ' ')
		}
		out = append(out, '\r', '\n')
	}
	return out
}

// writeChunks writes out in pieces of n bytes.
func writeChunks(tm *Terminal, out []byte, n int) {
	for len(out) > 0 {
		k := min(n, len(out))
		_, _ = tm.Write(out[:k])
		out = out[k:]
	}
}

// BenchmarkWriteSmallChunks writes `seq` output in the pieces a macOS PTY gives
// to a fast reader (about 15 bytes), and in 4 KiB pieces.
func BenchmarkWriteSmallChunks(b *testing.B) {
	disableSlowChecks(b)
	for _, n := range []int{15, 4096} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			tm := benchTerminal(b, 80, 24)
			out := seqOutput(1_000_000, 1<<20)
			b.SetBytes(int64(len(out)))
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				writeChunks(tm, out, n)
			}
			b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N)/float64((len(out)+n-1)/n), "ns/write")
		})
	}
}

// BenchmarkWriteLogLines writes colored log lines in 4 KiB pieces.
func BenchmarkWriteLogLines(b *testing.B) {
	disableSlowChecks(b)
	tm := benchTerminal(b, 120, 40)
	out := logOutput(1 << 20)
	b.SetBytes(int64(len(out)))
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		writeChunks(tm, out, 4096)
	}
}

// tuiFrames are full-screen redraws of a cols x rows alternate screen, as htop,
// vim, or an agent's TUI draw: each row positioned, colored runs, CJK text.
func tuiFrames(cols, rows, frames int) [][]byte {
	text := []string{"PID", "USER", "终端", "37.5%", "src/main.go", "│", "✓ done", "読み込み中", "func (t *Terminal) Write", "██▌", "error:", "⏺ Reading"}
	out := make([][]byte, frames)
	for f := range frames {
		var buf []byte
		buf = append(buf, "\x1b[?2026h\x1b[H"...)
		for y := range rows {
			buf = fmt.Appendf(buf, "\x1b[%d;1H", y+1)
			w := 0
			for k := 0; w < cols-12; k++ {
				i := (f + y*5 + k*3) % len(text)
				switch k % 4 {
				case 0:
					buf = fmt.Appendf(buf, "\x1b[38;5;%dm", (y*11+k+f)%256)
				case 1:
					buf = fmt.Appendf(buf, "\x1b[1;38;2;%d;%d;%dm", (y*40+f)%256, (k*30)%256, 200)
				case 2:
					buf = fmt.Appendf(buf, "\x1b[48;5;%dm", 234+(y+k)%6)
				case 3:
					buf = append(buf, "\x1b[0m"...)
				}
				buf = append(buf, text[i]...)
				buf = append(buf, ' ')
				w += uniseg(text[i]) + 1
			}
			buf = append(buf, "\x1b[0m\x1b[K"...)
		}
		buf = append(buf, "\x1b[?2026l"...)
		out[f] = buf
	}
	return out
}

// uniseg is the width of s for tuiFrames: 2 a CJK rune, 1 the others.
func uniseg(s string) int {
	w := 0
	for _, r := range s {
		if r >= 0x3000 && r < 0xA000 {
			w += 2
		} else {
			w++
		}
	}
	return w
}

// BenchmarkWriteTUIRedraw writes full-screen redraws on the alternate screen,
// whole, and in the 15-byte pieces of a macOS PTY.
func BenchmarkWriteTUIRedraw(b *testing.B) {
	disableSlowChecks(b)
	frames := tuiFrames(120, 40, 8)
	size := 0
	for _, f := range frames {
		size += len(f)
	}
	for _, n := range []int{1 << 20, 15} {
		name := "Whole"
		if n == 15 {
			name = "15"
		}
		b.Run(name, func(b *testing.B) {
			tm := benchTerminal(b, 120, 40)
			_, _ = tm.Write([]byte("\x1b[?1049h"))
			b.SetBytes(int64(size))
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				for _, f := range frames {
					writeChunks(tm, f, n)
				}
			}
		})
	}
}
