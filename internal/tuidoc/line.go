package tuidoc

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ChrAlpha/tuidoc/internal/termlog"
)

// Bits of [termlog.Span.A].
const (
	attrBold      uint16 = 1
	attrFaint     uint16 = 2
	attrItalic    uint16 = 4
	attrUnderline uint16 = 8
	attrInverse   uint16 = 32
	attrStrike    uint16 = 128
)

// line is a row with what the parser reads of it, measured in display
// columns: a wide character takes two.
type line struct {
	row    termlog.Row
	screen bool   // the row is on the screen, not sealed
	text   string // the row's text, trailing blanks dropped
	width  int    // the display width of text
	extent int    // the display width of the row, trailing blanks included
	indent int    // the column of the first non-blank character; width when blank
	blank  bool
	widths []int // the display width of each span
	bg     string
}

func newLine(r termlog.Row, screen bool) line {
	var b strings.Builder
	l := line{row: r, screen: screen, widths: make([]int, len(r.Spans))}
	for i, s := range r.Spans {
		b.WriteString(s.T)
		l.widths[i] = width(s.T)
		l.extent += l.widths[i]
	}
	full := b.String()
	l.text = strings.TrimRightFunc(full, unicode.IsSpace)
	l.width = l.extent - width(full[len(l.text):])
	trimmed := strings.TrimLeftFunc(l.text, isSpace)
	l.indent = l.width - width(trimmed)
	l.blank = trimmed == ""
	l.bg = dominantBg(r.Spans, l.widths, l.extent, l.blank, "")
	return l
}

func isSpace(r rune) bool { return r == ' ' || r == '\t' || r == '\u00a0' }

// dominantBg returns the non-empty background color that covers most of a
// row (excluding canvasBg), or "" when no single elevated background dominates.
func dominantBg(spans []termlog.Span, widths []int, extent int, blank bool, canvasBg string) string {
	if extent == 0 {
		return ""
	}
	if blank {
		if extent < 12 {
			return ""
		}
		counts := map[string]int{}
		bestBg, bestN := "", 0
		for i, s := range spans {
			if s.Bg == "" || s.Bg == canvasBg {
				continue
			}
			counts[s.Bg] += widths[i]
			if counts[s.Bg] > bestN {
				bestBg, bestN = s.Bg, counts[s.Bg]
			}
		}
		if bestBg != "" && bestN*10 >= extent*5 {
			return bestBg
		}
		return ""
	}
	counts := map[string]int{}
	bestBg, bestN := "", 0
	for i, s := range spans {
		if s.Bg == "" || s.Bg == canvasBg {
			continue
		}
		counts[s.Bg] += widths[i]
		if counts[s.Bg] > bestN {
			bestBg, bestN = s.Bg, counts[s.Bg]
		}
	}
	if bestBg != "" && bestN*10 >= extent*5 {
		return bestBg
	}
	return ""
}

// applyCanvasBg recomputes l.bg relative to a full-screen canvas background so
// canvas-painted rows become transparent ("") and inset elevated cards stand out.
func (l *line) applyCanvasBg(canvasBg string) {
	if canvasBg == "" {
		return
	}
	l.bg = dominantBg(l.row.Spans, l.widths, l.extent, l.blank, canvasBg)
}

// first returns the row's first span, or a zero one.
func (l *line) first() termlog.Span {
	if len(l.row.Spans) == 0 {
		return termlog.Span{}
	}
	return l.row.Spans[0]
}

// firstNonSpaceSpan returns the span at the first non-blank character.
func (l *line) firstNonSpaceSpan() (termlog.Span, bool) {
	if l.blank {
		return termlog.Span{}, false
	}
	return l.spanAt(l.indent)
}

// from returns the text from column col on, trailing blanks dropped. A wide
// character that column col splits is left out.
func (l *line) from(col int) string {
	if col <= 0 {
		return l.text
	}
	c := 0
	for i, r := range l.text {
		if c >= col && runeWidth(r) > 0 {
			return l.text[i:]
		}
		c += runeWidth(r)
	}
	return ""
}

// spans returns the row's spans cut to columns [c0, c1), or to its end when
// c1 is negative. A wide character that the cut splits goes with the side it
// starts on.
func (l *line) spans(c0, c1 int) []termlog.Span {
	var out []termlog.Span
	col := 0
	for i, s := range l.row.Spans {
		if c1 >= 0 && col >= c1 {
			break
		}
		sw := l.widths[i]
		if col+sw <= c0 {
			col += sw
			continue
		}
		if col >= c0 && (c1 < 0 || col+sw <= c1) {
			out = append(out, s)
			col += sw
			continue
		}
		var b strings.Builder
		for _, r := range s.T {
			w := runeWidth(r)
			if col >= c0 && (c1 < 0 || col < c1) {
				b.WriteRune(r)
			} else if w == 0 && b.Len() > 0 {
				b.WriteRune(r)
			}
			col += w
		}
		if b.Len() > 0 {
			t := s
			t.T = b.String()
			out = append(out, t)
		}
	}
	return out
}

// sliceRow returns a copy of l's row sliced to display columns [c0, c1).
func (l *line) sliceRow(c0, c1 int) termlog.Row {
	r := l.row
	r.Spans = l.spans(c0, c1)
	return r
}

// startsWith reports whether the text from column col starts with prefix.
func (l *line) startsWith(col int, prefix string) bool {
	return l.indent >= col && strings.HasPrefix(l.from(col), prefix)
}

// spansText joins the spans' texts.
func spansText(spans []termlog.Span) string {
	var b strings.Builder
	for _, s := range spans {
		b.WriteString(s.T)
	}
	return b.String()
}

// trimSpans drops the trailing blanks of spans, and their spans.
func trimSpans(spans []termlog.Span) []termlog.Span {
	for len(spans) > 0 {
		last := &spans[len(spans)-1]
		t := strings.TrimRightFunc(last.T, unicode.IsSpace)
		if t != "" {
			out := append([]termlog.Span(nil), spans...)
			out[len(out)-1].T = t
			return out
		}
		spans = spans[:len(spans)-1]
	}
	return []termlog.Span{}
}

// spanAt returns the span that covers column col, and false past the text.
func (l *line) spanAt(col int) (termlog.Span, bool) {
	c := 0
	for i, s := range l.row.Spans {
		w := l.widths[i]
		if col < c+w {
			return s, true
		}
		c += w
	}
	return termlog.Span{}, false
}

// runeAt returns the rune at display column col, or 0 if past the text.
func (l *line) runeAt(col int) rune {
	c := 0
	for _, r := range l.text {
		w := runeWidth(r)
		if col >= c && col < c+w {
			return r
		}
		c += w
	}
	return 0
}

// width is the display width of s.
func width(s string) int {
	n := 0
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			n = 0
			for _, r := range s {
				n += runeWidth(r)
			}
			return n
		}
	}
	return len(s)
}

// runeWidth is the columns a rune takes: 0 for a combining mark or a
// variation selector, 2 for an East Asian wide or full-width character or an
// emoji, else 1.
func runeWidth(r rune) int {
	switch {
	case r < 0x300:
		return 1
	case r >= 0x2000 && r < 0x2e80: // punctuation, symbols, arrows, box drawing
		if (r >= 0x200b && r <= 0x200f) || r == 0x2060 || (r >= 0x20d0 && r <= 0x20ff) {
			return 0
		}
		return 1
	case (r >= 0xfe00 && r <= 0xfe0f) || unicode.In(r, unicode.Mn, unicode.Me):
		return 0
	case r >= 0x1100 && r <= 0x115f, r >= 0x2e80 && r <= 0x303e, r >= 0x3041 && r <= 0x33ff,
		r >= 0x3400 && r <= 0x4dbf, r >= 0x4e00 && r <= 0x9fff, r >= 0xa000 && r <= 0xa4cf,
		r >= 0xac00 && r <= 0xd7a3, r >= 0xf900 && r <= 0xfaff, r >= 0xfe30 && r <= 0xfe4f,
		r >= 0xff00 && r <= 0xff60, r >= 0xffe0 && r <= 0xffe6, r >= 0x1f300 && r <= 0x1f64f,
		r >= 0x1f900 && r <= 0x1f9ff, r >= 0x20000 && r <= 0x3fffd:
		return 2
	}
	return 1
}

// wide reports whether r takes two columns.
func wide(r rune) bool { return runeWidth(r) == 2 }

// --- Universal ANSI/RGB color classification ---

var ansi16RGB = [16][3]uint8{
	{0, 0, 0},       // 0 black
	{205, 49, 49},   // 1 red
	{13, 188, 121},  // 2 green
	{229, 229, 16},  // 3 yellow
	{36, 114, 200},  // 4 blue
	{188, 63, 188},  // 5 magenta
	{17, 168, 205},  // 6 cyan
	{229, 229, 229}, // 7 white
	{102, 102, 102}, // 8 bright black
	{241, 76, 76},   // 9 bright red
	{35, 209, 139},  // 10 bright green
	{245, 245, 67},  // 11 bright yellow
	{59, 142, 234},  // 12 bright blue
	{214, 112, 214}, // 13 bright magenta
	{41, 184, 219},  // 14 bright cyan
	{255, 255, 255}, // 15 bright white
}

var cubeLevels = [6]uint8{0, 95, 135, 175, 215, 255}

// colorRGB converts a termlog color ("p0".."p255" or "#rrggbb") into RGB.
func colorRGB(c string) (r, g, b uint8, ok bool) {
	if len(c) == 7 && c[0] == '#' {
		v, err := strconv.ParseUint(c[1:], 16, 32)
		if err != nil {
			return 0, 0, 0, false
		}
		return uint8(v >> 16), uint8(v >> 8), uint8(v), true
	}
	if len(c) >= 2 && c[0] == 'p' {
		n, err := strconv.Atoi(c[1:])
		if err != nil || n < 0 || n > 255 {
			return 0, 0, 0, false
		}
		if n < 16 {
			rgb := ansi16RGB[n]
			return rgb[0], rgb[1], rgb[2], true
		}
		if n < 232 {
			v := n - 16
			return cubeLevels[v/36], cubeLevels[(v/6)%6], cubeLevels[v%6], true
		}
		g := uint8(8 + 10*(n-232))
		return g, g, g, true
	}
	return 0, 0, 0, false
}

// isRed reports whether c is a red or salmon/pink error/removal color in any
// 16-color, 256-color or 24-bit RGB palette.
func isRed(c string) bool {
	r, g, b, ok := colorRGB(c)
	if !ok {
		return false
	}
	return int(r) > int(g)+20 && int(r) > int(b)+15 && r >= 45
}

// isGreen reports whether c is a green success/addition color.
func isGreen(c string) bool {
	r, g, b, ok := colorRGB(c)
	if !ok {
		return false
	}
	return int(g) > int(r)+18 && int(g) > int(b)+8 && g >= 40
}

// isGray reports whether c is empty or an achromatic/near-neutral gray.
func isGray(c string) bool {
	if c == "" {
		return true
	}
	r, g, b, ok := colorRGB(c)
	if !ok {
		return true
	}
	hi := max(r, max(g, b))
	lo := min(r, min(g, b))
	return int(hi)-int(lo) <= 22
}

// isMuted reports whether a span is visually dim/subdued (faint attribute or
// medium/dark neutral gray foreground).
func isMuted(s termlog.Span) bool {
	if s.A&attrFaint != 0 {
		return true
	}
	if s.Fg == "" {
		return false
	}
	r, g, b, ok := colorRGB(s.Fg)
	if !ok {
		return false
	}
	hi := max(r, max(g, b))
	lo := min(r, min(g, b))
	return int(hi)-int(lo) <= 22 && hi < 200
}
