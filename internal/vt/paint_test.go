package vt_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/ChrAlpha/tuidoc/internal/vt"
)

// paintedPair returns a terminal fed with input, and a new terminal of the same
// size fed with what the first one paints.
func paintedPair(t *testing.T, cols, rows int, input string) (src, dst *vt.Terminal) {
	t.Helper()
	newTerm := func() *vt.Terminal {
		tm, err := vt.New(vt.Options{Size: vt.Size{Cols: cols, Rows: rows}})
		if err != nil {
			t.Fatal(err)
		}
		return tm
	}
	src, dst = newTerm(), newTerm()
	_, _ = src.Write([]byte(input))
	_, _ = dst.Write(src.PaintANSI())
	return src, dst
}

// samePaint checks that dst shows what src shows: the active area cell by cell
// with its soft wraps, the cursor, the screen, the modes, and the colors.
func samePaint(t *testing.T, src, dst *vt.Terminal) {
	t.Helper()
	if got, want := dst.Text(vt.Active), src.Text(vt.Active); got != want {
		t.Fatalf("text = %q, want %q", got, want)
	}
	if got, want := screenDump(dst), screenDump(src); got != want {
		t.Fatalf("cells:\n%s\nwant:\n%s", got, want)
	}
	if got, want := dst.Cursor(), src.Cursor(); got != want {
		t.Fatalf("cursor = %+v, want %+v", got, want)
	}
	if dst.AltScreen() != src.AltScreen() {
		t.Fatalf("alt screen = %v, want %v", dst.AltScreen(), src.AltScreen())
	}
	for _, ansi := range []bool{false, true} {
		for n := range 2100 {
			// SaveCursor acts once, and synchronized output would hold
			// the display: neither is painted.
			if n == 1048 || n == 2026 {
				continue
			}
			got, _ := dst.Mode(n, ansi)
			want, _ := src.Mode(n, ansi)
			if got != want {
				t.Fatalf("mode %d (ansi %v) = %v, want %v", n, ansi, got, want)
			}
		}
	}
	if dst.Palette() != src.Palette() {
		t.Fatal("palette differs")
	}
	for _, f := range []func(*vt.Terminal) (vt.RGB, bool){(*vt.Terminal).Foreground, (*vt.Terminal).Background, (*vt.Terminal).CursorColor} {
		gc, gok := f(dst)
		wc, wok := f(src)
		if gc != wc || gok != wok {
			t.Fatalf("dynamic color = %v %v, want %v %v", gc, gok, wc, wok)
		}
	}
}

func screenDump(tm *vt.Terminal) string {
	var s string
	for y, row := range tm.Rows(vt.Active) {
		s += fmt.Sprintf("%d wrapped=%v:", y, row.Wrapped())
		for _, c := range row.Cells() {
			s += fmt.Sprintf(" %+v", c)
		}
		s += "\n"
	}
	return s
}

// continues feeds both terminals the same output and checks that they still
// show the same.
func continues(t *testing.T, src, dst *vt.Terminal, output string) {
	t.Helper()
	_, _ = src.Write([]byte(output))
	_, _ = dst.Write([]byte(output))
	samePaint(t, src, dst)
}

func TestPaintANSI(t *testing.T) {
	for name, input := range map[string]string{
		"empty":           "",
		"text and cursor": "hello\r\nworld\x1b[2;3H",
		"styles": "\x1b[1;31mred\x1b[0m \x1b[4:3;38;2;1;2;3;48;5;200mcurly\x1b[0m\x1b[7;9m rev\x1b[0m\r\n" +
			"\x1b[44m\x1b[K\x1b[0m\r\n\x1b[3;2;53mitalic\x1b[0m",
		"wide and combining": "漢字 e\u0301 \U0001F600!\r\nab\U0001F600",
		"soft wrap":          "0123456789abcdefghijklmnopqrstuvwxyz\r\nnext",
		"wide soft wrap":     "012345678漢字",
		"pending wrap":       "\x1b[5;1H0123456789",
		"scrolled":           "1\r\n2\r\n3\r\n4\r\n5\r\n6\r\n7\r\n8\r\n9\x1b[2;4H",
		"hidden cursor":      "abc\x1b[?25l\x1b[1;2H",
		"cursor shape":       "\x1b[6 qbar",
		"link":               "\x1b]8;id=a;https://example.com\x1b\\link\x1b]8;;\x1b\\ \x1b]8;;https://x.y\x1b\\open",
		"modes": "\x1b[?1h\x1b=\x1b[?2004h\x1b[?1000h\x1b[?1006h\x1b[?1004h\x1b[?7l\x1b[4h\x1b[20h\x1b[?2026h" +
			"0123456789abc",
		"region and origin": "\x1b[2;4r\x1b[?6h\x1b[2;3Hx",
		"margins":           "\x1b[?69h\x1b[3;6s\x1b[1;5H\U0001F600",
		"tab stops":         "\x1b[3g\x1b[3G\x1bH\x1b[7G\x1bH\x1b[H",
		"charsets":          "\x1b(0lqk\x1b)B\x0e",
		"colors":            "\x1b]4;1;rgb:12/34/56\x1b\\\x1b]10;rgb:aa/bb/cc\x1b\\\x1b]11;#102030\x1b\\\x1b]12;rgb:01/02/03\x1b\\\x1b[31mx",
		"pen":               "a\x1b[1;32;4m",
		"alt 1049":          "primary\r\nshell$ \x1b[?1049h\x1b[2Jalt\r\n\x1b[7mscreen\x1b[0m\x1b[3;2H",
		"alt 1047":          "primary\x1b[?1047halt",
		"alt 47":            "primary\x1b[?47halt",
		"alt wrapped":       "ab\x1b[?1049h0123456789abcdefghij",
	} {
		t.Run(name, func(t *testing.T) {
			src, dst := paintedPair(t, 10, 5, input)
			samePaint(t, src, dst)
			if got := dst.Text(vt.Scrollback); got != "" {
				t.Fatalf("painted scrollback %q", got)
			}
			// The output of the program continues on both.
			continues(t, src, dst, "XY\x1b[1;1HZ\r\n\x1b[3m\U0001F600tail\x1b[?1049l\x1b[?1047l\x1b[?47lback")
		})
	}
}

// A paint never sets synchronized output, which the program may have set: the
// other terminal would show nothing until the program ends its frame.
func TestPaintANSISynchronizedOutput(t *testing.T) {
	for name, input := range map[string]string{
		"primary": "\x1b[?2026hframe",
		"alt":     "\x1b[?1049h\x1b[?2026hframe",
	} {
		t.Run(name, func(t *testing.T) {
			src, dst := paintedPair(t, 10, 5, input)
			if set, _ := src.Mode(2026, false); !set {
				t.Fatal("mode 2026 is not set")
			}
			if p := string(src.PaintANSI()); strings.Contains(p, "\x1b[?2026h") {
				t.Fatalf("paint %q sets mode 2026", p)
			}
			samePaint(t, src, dst)
		})
	}
}

// The output so far may end anywhere, also inside an escape sequence or a
// UTF-8 character that began in an earlier Write: the paint ends with what
// came of it, and the rest of the output goes on the same on both terminals.
func TestPaintANSISplit(t *testing.T) {
	output := "\x1b[1;31mred\x1b[0m 漢字 e\u0301 \U0001F600\r\n" +
		"\x1b]8;id=a;https://example.com\x1b\\link\x1b]8;;\x1b\\ \x1b]0;title\x07" +
		"\x1b]4;1;rgb:12/34/56\x1b\\\x1b[31mx\x1b(0lqk\x1b(B\x1bP$qm\x1b\\\x1b_Gq=1\x1b\\" +
		"\x1b[?2004h\x1b[2;5r\x1b[3;2H\x1b[4:3;38;2;1;2;3mcurly\x1b[0m" +
		"\x1b[?1049h\x1b[2Jalt\x1b[1;1H\U0001F600end"
	for i := range len(output) + 1 {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			src, dst := paintedPair(t, 20, 6, output[:i])
			continues(t, src, dst, output[i:])

			// The same output, one byte per Write.
			src, dst = paintedPair(t, 20, 6, "")
			for j := range i {
				_, _ = src.Write([]byte{output[j]})
			}
			_, _ = dst.Write(src.PaintANSI())
			continues(t, src, dst, output[i:])
		})
	}
}

// A paint carries at most 4 KiB of an unfinished sequence: the start puts the
// other terminal inside it.
func TestPaintANSILongSequence(t *testing.T) {
	src, dst := paintedPair(t, 20, 6, "ab\x1b]0;"+strings.Repeat("x", 10000))
	before, _ := paintedPair(t, 20, 6, "ab")
	if extra := len(src.PaintANSI()) - len(before.PaintANSI()); extra != 4<<10 {
		t.Fatalf("the paint carries %d bytes of the sequence, want 4096", extra)
	}
	continues(t, src, dst, "xx\x07cd\x1b[2;1Hef")
}

// The painted bytes do not depend on what the program wrote before the
// screen looked like this: a terminal that is painted paints the same.
func TestPaintANSIStable(t *testing.T) {
	src, dst := paintedPair(t, 20, 4, "\x1b[1mbold\x1b[0m\r\n\x1b[?2004h\x1b]4;3;rgb:01/02/03\x1b\\\x1b[?1049hfull")
	if got, want := string(dst.PaintANSI()), string(src.PaintANSI()); got != want {
		t.Fatalf("repaint = %q, want %q", got, want)
	}
}
