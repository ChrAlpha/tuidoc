package vt

import (
	"bufio"
	"compress/gzip"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
)

// texts returns the text of each line.
func texts(list []Line) (out []string) {
	for _, l := range list {
		out = append(out, l.Text())
	}
	return out
}

// sealing returns a terminal that records the batches it seals and how often
// it erases the scrollback.
func sealing(t *testing.T, cols, rows int) (tm *Terminal, sealed *[][]string, erased *int) {
	t.Helper()
	sealed, erased = new([][]string), new(int)
	tm = openWith(t, cols, rows, Events{
		Sealed:          func(l []Line) { *sealed = append(*sealed, texts(l)) },
		EraseScrollback: func() { *erased++ },
	})
	return tm, sealed, erased
}

func TestLines(t *testing.T) {
	tm := open(t, 10, 6)
	write(t, tm,
		"\x1b[1;31mab\x1b[mc 中e\u0301  \r\n",
		"\x1b[44m\x1b[K\x1b[m\r\n",
		"abcdefg   x\r\n",
		"abcdefghi中",
	)
	red := Style{Fg: Color{Kind: ColorPalette, Index: 1}, Bold: true}
	blue := Style{Bg: Color{Kind: ColorPalette, Index: 4}}
	eq(t, tm.Lines(), []Line{
		// Spaces at the end are left out, a wide character's spacer adds
		// nothing, and a cluster keeps its combining marks.
		{Spans: []Span{{Text: "ab", Style: red}, {Text: "c 中e\u0301"}}},
		// A cell with only a background is a space in it.
		{Spans: []Span{{Text: strings.Repeat(" ", 10), Style: blue}}},
		// A wrapped row keeps its spaces.
		{Spans: []Span{{Text: "abcdefg   "}}, Wrap: true},
		{Spans: []Span{{Text: "x"}}},
		// A wide character that does not fit leaves a spacer at the end.
		{Spans: []Span{{Text: "abcdefghi"}}, Wrap: true},
		{Spans: []Span{{Text: "中"}}},
	})

	// The alternate screen has its own rows.
	write(t, tm, "\x1b[?1049h\x1b[3;2Hx")
	eq(t, texts(tm.Lines()), []string{"", "", " x", "", "", ""})
}

func TestSealed(t *testing.T) {
	tm, sealed, erased := sealing(t, 10, 3)
	write(t, tm, "1\r\n2\r\n3\r\n4\r\n5")
	eq(t, *sealed, [][]string{{"1"}, {"2"}})
	eq(t, texts(tm.Lines()), []string{"3", "4", "5"})
	// CSI S seals oldest first, at most the rows of the region.
	write(t, tm, "\x1b[2S")
	eq(t, (*sealed)[2:], [][]string{{"3", "4"}})
	write(t, tm, "\x1b[H6\r\n7\r\n8\x1b[9S")
	eq(t, (*sealed)[3:], [][]string{{"6", "7", "8"}})

	// A region at the top keeps the rows below it.
	*sealed = nil
	write(t, tm, "\x1b[Ha\r\nb\r\nc\x1b[1;2r\x1b[2;1H\nd\x1bD\re\x1b[S")
	eq(t, *sealed, [][]string{{"a"}, {"b"}, {"d"}})
	eq(t, texts(tm.Lines()), []string{"e", "", "c"})

	// Nothing else seals rows: a region below the top or without all columns,
	// erasing, deleting and the alternate screen.
	*sealed = nil
	write(t, tm, "\x1b[2;3r\x1b[3;1H\n\n\x1b[2S\x1b[r")
	write(t, tm, "\x1b[?69h\x1b[1;5s\x1b[3;1H\n\x1b[S\x1b[?69l")
	write(t, tm, "\x1b[H\x1b[2M\x1b[K\x1b[2J\x1b[3;1H\x1b[1J")
	write(t, tm, "\x1b[?1049h\x1b[3;1H\n\n\x1b[2S\x1b[3J\x1b[?1049l")
	eq(t, len(*sealed), 0)
	eq(t, *erased, 1)
}

func TestEraseScrollback(t *testing.T) {
	tm, sealed, erased := sealing(t, 10, 3)
	write(t, tm, "\x1b[2J\x1b[J\x1b[1J")
	eq(t, *erased, 0)
	write(t, tm, "\x1b[3J")
	eq(t, *erased, 1)
	eq(t, len(*sealed), 0)
}

func TestSynchronized(t *testing.T) {
	tm := open(t, 10, 3)
	eq(t, tm.Synchronized(), false)
	write(t, tm, "\x1b[?2026h")
	eq(t, tm.Synchronized(), true)
	write(t, tm, "\x1b[?2026l")
	eq(t, tm.Synchronized(), false)
	write(t, tm, "\x1b[?2026h\x1bc")
	eq(t, tm.Synchronized(), false)
}

// replay writes a recorded PTY trace (a gzip stream of the magic
// and records: a kind, microseconds since the record before, and an output,
// a size or a phase) to a terminal, up to the start of a phase.
func replay(t *testing.T, path string, tm *Terminal, phase string) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	r := bufio.NewReader(gz)
	magic := make([]byte, 8)
	if _, err := io.ReadFull(r, magic); err != nil || string(magic) != "BMTRACE\x01" {
		t.Fatalf("%s: no trace header", path)
	}
	read := func() uint64 {
		n, err := binary.ReadUvarint(r)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		return n
	}
	bytes := func() []byte {
		b := make([]byte, read())
		if _, err := io.ReadFull(r, b); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		return b
	}
	for {
		kind, err := r.ReadByte()
		if err != nil {
			t.Fatalf("%s: no phase %q: %v", path, phase, err)
		}
		read() // the time
		switch kind {
		case 1:
			write(t, tm, string(bytes()))
		case 2:
			cols := read()
			resize(t, tm, int(cols), int(read()))
		case 3:
			if string(bytes()) == phase {
				return
			}
		default:
			t.Fatalf("%s: record kind %d", path, kind)
		}
	}
}

// TestSealedInlineTraces replays the agents' inline traces: each row of
// their answer is sealed once, or is still on the screen.
func TestSealedInlineTraces(t *testing.T) {
	for _, name := range []string{"claude-code-2.1.340-inline", "codex-0.175.0-inline"} {
		t.Run(name, func(t *testing.T) {
			var sealed []Line
			tm := openWith(t, 120, 40, Events{Sealed: func(l []Line) { sealed = append(sealed, l...) }})
			replay(t, "../../testdata/traces/"+name+".trace.gz", tm, "redraw")

			var all strings.Builder
			for _, l := range append(sealed, tm.Lines()...) {
				all.WriteString(l.Text())
				if !l.Wrap {
					all.WriteByte('\n')
				}
			}
			once := []string{
				// Codex's footer shows the start of the prompt as the title
				// of the thread, so this is the whole prompt.
				"Print the numbered lines, then walk me through the result in detail",
				"All parts check out",
			}
			for i := 1; i <= 60; i++ {
				once = append(once, fmt.Sprintf("Part %02d: lines", i))
			}
			for _, s := range once {
				if n := strings.Count(all.String(), s); n != 1 {
					t.Errorf("%q %d times", s, n)
				}
			}
		})
	}
}
