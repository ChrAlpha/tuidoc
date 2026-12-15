package vt

import (
	"iter"
	"strings"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/color"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/mode"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/page"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/pagelist"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/point"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/screen"
)

// This file lets the tests read what a terminal shows, which the runtime does
// not need: it only paints it.

// Area is a part of the rows of the active screen.
type Area uint8

const (
	// Active are the rows that programs write to.
	Active Area = iota
	// All are all rows, with what is left above the active ones.
	All
	// Scrollback are the rows above the active ones.
	Scrollback
)

var areas = [...]point.Tag{
	Active:     point.Active,
	All:        point.Screen,
	Scrollback: point.History,
}

// Rows yields the rows of an area with their numbers, from 0. The terminal must
// not change meanwhile.
func (t *Terminal) Rows(a Area) iter.Seq2[int, Row] {
	return func(yield func(int, Row) bool) {
		l := t.terminal.Screen().Pages
		it := l.RowIterator(pagelist.RightDown, areas[a].At(0, 0), nil)
		for y := 0; ; y++ {
			p, ok := it.Next()
			if !ok || !yield(y, Row{p}) {
				return
			}
		}
	}
}

// Text returns the text of an area. Rows end with a newline, unless they are
// wrapped. Blank cells at their ends, and blank rows at the end, are left out.
func (t *Terminal) Text(a Area) string {
	var s strings.Builder
	newlines := 0
	for _, r := range t.Rows(a) {
		text := r.Text()
		if text != "" {
			for range newlines {
				s.WriteByte('\n')
			}
			newlines = 0
			s.WriteString(text)
		}
		if !r.Wrapped() {
			newlines++
		}
	}
	return s.String()
}

// Row is a row. It is only valid until the terminal changes.
type Row struct{ pin pagelist.Pin }

// Wrapped reports whether the next row continues this one.
func (r Row) Wrapped() bool { return r.pin.ReadRow().Wrap() }

// Cells yields the cells with their columns, from 0. Cells after a wide
// character and before a wrapped one are included, with a width of 0.
func (r Row) Cells() iter.Seq2[int, Cell] {
	return func(yield func(int, Cell) bool) {
		n := r.pin.Node
		pg := n.Page()
		for x := range n.Cols() {
			row := pg.Row(r.pin.Y)
			if !yield(x, newCell(pg, row, x, pg.Cells(row)[x])) {
				return
			}
		}
	}
}

// Text returns the text of the row. Blank cells at its end are left out, unless
// it is wrapped.
func (r Row) Text() string {
	var b []byte
	end := 0
	for _, c := range r.Cells() {
		if c.Width == 0 {
			continue
		}
		if c.Text == "" {
			b = append(b, ' ')
		} else {
			b = append(b, c.Text...)
			end = len(b)
		}
	}
	if r.Wrapped() {
		end = len(b)
	}
	return string(b[:end])
}

// Cell is a cell.
type Cell struct {
	// Text is a character with what is combined with it. It is empty if there
	// is none.
	Text string

	// Width is the number of columns. It is 0 for cells that a wide character
	// uses, and 1 for empty ones.
	Width int

	Style Style

	// Link is the URI of a link, and LinkID its ID, if it has one. Cells of one
	// link can be in many rows.
	Link, LinkID string
}

func newCell(pg *page.Page, row *page.Row, x int, c page.Cell) (out Cell) {
	switch c.Wide() {
	case page.Narrow:
		out.Width = 1
	case page.WideChar:
		out.Width = 2
	}
	if cp := c.Codepoint(); cp != 0 {
		out.Text = string(rune(cp))
		if c.HasGrapheme() {
			for _, cp := range pg.LookupGrapheme(row, x) {
				out.Text += string(rune(cp))
			}
		}
	}

	out.Style = cellStyle(pg, c)
	if c.Hyperlink() {
		if id, ok := pg.LookupHyperlink(row, x); ok {
			l := pg.Hyperlink(id)
			out.Link, out.LinkID = l.URI, l.ID
		}
	}
	return out
}

// CursorShape is the shape of a cursor.
type CursorShape uint8

// Shapes.
const (
	CursorBlock CursorShape = iota
	CursorBar
	CursorUnderline
)

// Cursor is the state of the cursor.
type Cursor struct {
	// X and Y are the position in the active area.
	X, Y int

	// PendingWrap is set after the last column was written. The next character
	// is in the next row.
	PendingWrap bool

	Visible, Blinking bool
	Shape             CursorShape

	// Style is the style of the next character.
	Style Style
}

// Cursor returns the cursor of the active screen.
func (t *Terminal) Cursor() Cursor {
	c := &t.terminal.Screen().Cursor
	shape := CursorBlock
	switch c.Shape {
	case screen.CursorBar:
		shape = CursorBar
	case screen.CursorUnderline:
		shape = CursorUnderline
	}
	return Cursor{
		X:           c.X,
		Y:           c.Y,
		PendingWrap: c.PendingWrap,
		Visible:     t.terminal.Modes.Get(mode.CursorVisible),
		Blinking:    t.terminal.Modes.Get(mode.CursorBlinking),
		Shape:       shape,
		Style:       styleOf(c.Style),
	}
}

// Title returns the title that the program set.
func (t *Terminal) Title() string { return t.terminal.Title }

// Mode reports whether a mode is set. ansi is true for modes without a question
// mark. ok is false if the mode is not known.
func (t *Terminal) Mode(number int, ansi bool) (set, ok bool) {
	if number < 0 || number > 0xFFFF {
		return false, false
	}
	m, ok := mode.FromInt(uint16(number), ansi)
	return ok && t.terminal.Modes.Get(m), ok
}

// Palette returns the palette.
func (t *Terminal) Palette() (p [256]RGB) {
	for i, c := range t.terminal.Colors.Palette.Current {
		p[i] = RGB(c)
	}
	return p
}

// Foreground, Background, and CursorColor return a color that the program set.
// ok is false if there is none.
func (t *Terminal) Foreground() (_ RGB, ok bool) { return dynamic(&t.terminal.Colors.Foreground) }

// Background is like [Terminal.Foreground].
func (t *Terminal) Background() (_ RGB, ok bool) { return dynamic(&t.terminal.Colors.Background) }

// CursorColor is like [Terminal.Foreground].
func (t *Terminal) CursorColor() (_ RGB, ok bool) { return dynamic(&t.terminal.Colors.Cursor) }

func dynamic(d *color.DynamicRGB) (RGB, bool) {
	c, ok := d.Get()
	return RGB(c), ok
}
