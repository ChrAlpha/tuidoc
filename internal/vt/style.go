package vt

import (
	"strings"
	"unicode/utf8"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/mode"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/page"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/pagelist"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/point"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/screen"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/sgr"
)

// Line is one row of a screen as spans of styled text, a copy that stays
// valid when the terminal changes. [Terminal.Lines] reads the active rows, and
// [Events.Sealed] hands over the rows that leave the top of the primary
// screen.
type Line struct {
	Spans []Span
	// Wrap is set when the row is soft-wrapped: the next row continues it.
	Wrap bool
}

// Span is text in one style. A wide character's spacer cell adds nothing.
type Span struct {
	Text  string
	Style Style
}

// Text returns the line's text without its styles.
func (l Line) Text() string {
	var b strings.Builder
	for _, s := range l.Spans {
		b.WriteString(s.Text)
	}
	return b.String()
}

// Style is how a cell looks. The zero value is the default.
type Style struct {
	Fg, Bg         Color
	Underline      Underline
	UnderlineColor Color

	Bold, Faint, Italic, Blink, Inverse, Invisible, Strikethrough, Overline bool
}

// Underline is a kind of underline.
type Underline uint8

// Kinds of underline.
const (
	UnderlineNone Underline = iota
	UnderlineSingle
	UnderlineDouble
	UnderlineCurly
	UnderlineDotted
	UnderlineDashed
)

// ColorKind is the kind of a [Color].
type ColorKind uint8

const (
	// ColorDefault is the foreground or background of the terminal.
	ColorDefault ColorKind = iota
	// ColorPalette is a color of the palette.
	ColorPalette
	// ColorRGB is a color of its own.
	ColorRGB
)

// Color is a color of a cell.
type Color struct {
	Kind  ColorKind
	Index uint8 // for ColorPalette
	RGB   RGB   // for ColorRGB
}

// RGB is a color.
type RGB struct{ R, G, B uint8 }

func colorOf(c page.Color) Color {
	switch c.Kind() {
	case page.ColorPalette:
		return Color{Kind: ColorPalette, Index: c.Palette()}
	case page.ColorRGB:
		return Color{Kind: ColorRGB, RGB: RGB(c.RGB())}
	}
	return Color{}
}

var underlines = [...]Underline{
	sgr.UnderlineNone:   UnderlineNone,
	sgr.UnderlineSingle: UnderlineSingle,
	sgr.UnderlineDouble: UnderlineDouble,
	sgr.UnderlineCurly:  UnderlineCurly,
	sgr.UnderlineDotted: UnderlineDotted,
	sgr.UnderlineDashed: UnderlineDashed,
}

func styleOf(s page.Style) Style {
	has := func(f page.StyleFlags) bool { return s.Flags&f != 0 }
	return Style{
		Fg:             colorOf(s.Fg),
		Bg:             colorOf(s.Bg),
		Underline:      underlines[s.Flags.Underline()],
		UnderlineColor: colorOf(s.Underline),
		Bold:           has(page.Bold),
		Faint:          has(page.Faint),
		Italic:         has(page.Italic),
		Blink:          has(page.Blink),
		Inverse:        has(page.Inverse),
		Invisible:      has(page.Invisible),
		Strikethrough:  has(page.Strikethrough),
		Overline:       has(page.Overline),
	}
}

// cellStyle returns the style of a cell. A cell without text can have a
// background without a style.
func cellStyle(pg *page.Page, c page.Cell) Style {
	var s Style
	if id := c.StyleID(); id != 0 {
		s = styleOf(*pg.Styles.Get(id))
	}
	switch c.ContentTag() {
	case page.ContentBgPalette:
		s.Bg = Color{Kind: ColorPalette, Index: c.BgPalette()}
	case page.ContentBgRGB:
		r, g, b := c.BgRGB()
		s.Bg = Color{Kind: ColorRGB, RGB: RGB{r, g, b}}
	}
	return s
}

// AltScreen reports whether the alternate screen is active.
func (t *Terminal) AltScreen() bool { return t.terminal.Screens.ActiveKey() == screen.Alternate }

// Synchronized reports whether the program holds the screen back with
// synchronized output (mode 2026) because it is in the middle of a frame.
func (t *Terminal) Synchronized() bool { return t.terminal.Modes.Get(mode.SynchronizedOutput) }

// Lines returns the active rows of the active screen, top to bottom.
func (t *Terminal) Lines() []Line { return t.lines(t.terminal.Rows) }

// lines returns the top n active rows of the active screen.
func (t *Terminal) lines(n int) []Line {
	out := make([]Line, 0, n)
	bottom := point.Active.At(0, n-1)
	it := t.terminal.Screen().Pages.RowIterator(pagelist.RightDown, point.Active.At(0, 0), &bottom)
	for p, ok := it.Next(); ok; p, ok = it.Next() {
		out = append(out, lineOf(p))
	}
	return out
}

// lineOf reads a row. Cells at its end that are blank in the default style
// are left out, unless the row is wrapped. A cell without text is a space.
func lineOf(p pagelist.Pin) Line {
	pg, row := p.Node.Page(), p.Row()
	cells := pg.Cells(row)
	l := Line{Wrap: row.Wrap()}
	end := len(cells)
	for !l.Wrap && end > 0 && blank(pg, cells[end-1]) {
		end--
	}
	var text []byte
	var style Style
	for x, c := range cells[:end] {
		if w := c.Wide(); w == page.SpacerTail || w == page.SpacerHead {
			continue
		}
		if s := cellStyle(pg, c); s != style {
			if len(text) > 0 {
				l.Spans = append(l.Spans, Span{Text: string(text), Style: style})
				text = text[:0]
			}
			style = s
		}
		cp := c.Codepoint()
		if cp == 0 {
			text = append(text, ' ')
			continue
		}
		text = utf8.AppendRune(text, rune(cp))
		if c.HasGrapheme() {
			for _, cp := range pg.LookupGrapheme(row, x) {
				text = utf8.AppendRune(text, rune(cp))
			}
		}
	}
	if len(text) > 0 {
		l.Spans = append(l.Spans, Span{Text: string(text), Style: style})
	}
	return l
}

// blank reports whether a cell shows nothing: no text or a space, in the
// default style.
func blank(pg *page.Page, c page.Cell) bool {
	cp := c.Codepoint()
	return (cp == 0 || cp == ' ') && cellStyle(pg, c) == Style{}
}
