package termlog

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/ChrAlpha/tuidoc/internal/vt"
)

// Bits of [Span.A].
const (
	attrBold uint16 = 1 << iota
	attrFaint
	attrItalic
	attrUnderline
	attrBlink
	attrInverse
	attrInvisible
	attrStrikethrough
)

// rowOf converts a terminal row to its wire form, without an ID. Overline
// and the underline's color and kind are not on the wire, so adjacent spans
// that differ only in those join.
func rowOf(line vt.Line) Row {
	r := Row{Wrap: line.Wrap}
	for _, s := range line.Spans {
		sp := Span{T: s.Text, Fg: colorOf(s.Style.Fg), Bg: colorOf(s.Style.Bg), A: attrsOf(s.Style)}
		if n := len(r.Spans); n > 0 && r.Spans[n-1].Fg == sp.Fg && r.Spans[n-1].Bg == sp.Bg && r.Spans[n-1].A == sp.A {
			r.Spans[n-1].T += sp.T
			continue
		}
		r.Spans = append(r.Spans, sp)
	}
	return r
}

func colorOf(c vt.Color) string {
	switch c.Kind {
	case vt.ColorPalette:
		return "p" + strconv.Itoa(int(c.Index))
	case vt.ColorRGB:
		return fmt.Sprintf("#%02x%02x%02x", c.RGB.R, c.RGB.G, c.RGB.B)
	}
	return ""
}

func attrsOf(s vt.Style) uint16 {
	var a uint16
	set := func(on bool, bit uint16) {
		if on {
			a |= bit
		}
	}
	set(s.Bold, attrBold)
	set(s.Faint, attrFaint)
	set(s.Italic, attrItalic)
	set(s.Underline != vt.UnderlineNone, attrUnderline)
	set(s.Blink, attrBlink)
	set(s.Inverse, attrInverse)
	set(s.Invisible, attrInvisible)
	set(s.Strikethrough, attrStrikethrough)
	return a
}

// same reports whether two rows hold the same spans, text and style, and the
// same Wrap, whatever their IDs.
func (r Row) same(o Row) bool {
	return r.Wrap == o.Wrap && slices.Equal(r.Spans, o.Spans)
}

func (r Row) text() string {
	var b strings.Builder
	for _, s := range r.Spans {
		b.WriteString(s.T)
	}
	return b.String()
}

func (r Row) blank() bool { return strings.TrimSpace(r.text()) == "" }

// key is what a reprinted row is matched by: its text, since a reprint can
// style parts of a row apart, as Claude Code's does with the spaces between
// bold words, without trailing spaces, so that a row of spaces in a background
// color, as Codex draws around a prompt, is blank: "".
func (r Row) key() string { return strings.TrimRight(r.text(), " ") }
