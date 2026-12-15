package screen

import (
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/charset"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/formatter"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/kitty"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/page"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/point"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/sgr"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/unicode"
)

// newTerm returns a screen that is fed with control sequences. The tests of the
// formatters use a terminal for it, which is not ported yet.
func newTerm(t *testing.T, cols, rows, bytes int) *Screen { return newScreen(t, cols, rows, bytes) }

func runPage(f formatter.PageFormatter) (string, formatter.TrailingState) {
	b, state := f.Append(nil)
	return string(b), state
}

// feed handles the few control sequences that the tests use, and panics for
// others.
func (s *Screen) feed(text string) {
	c := &s.Cursor
	for len(text) > 0 {
		switch {
		case text[0] == '\r':
			s.CursorHorizontalAbsolute(0)
			c.PendingWrap = false
			text = text[1:]
		case text[0] == '\n':
			c.PendingWrap = false
			s.cursorDownOrScroll()
			text = text[1:]
		case strings.HasPrefix(text, "\x1b]8;"):
			var body string
			var ok bool
			body, text, ok = strings.Cut(text[len("\x1b]8;"):], "\x1b\\")
			assert(ok)
			opts, uri, _ := strings.Cut(body, ";")
			id, explicit := strings.CutPrefix(opts, "id=")
			if uri == "" {
				s.EndHyperlink()
			} else if err := s.StartHyperlink(uri, id, explicit); err != nil {
				panic(err)
			}
		case strings.HasPrefix(text, "\x1b["):
			n := strings.IndexFunc(text[2:], func(r rune) bool { return r >= '@' }) + 2
			s.csi(text[2:n], text[n])
			text = text[n+1:]
		case text[0] == 0x0e:
			s.Charset.GL = charset.G1
			text = text[1:]
		case text[0] == 0x1b && strings.IndexByte("()*+", text[1]) >= 0:
			s.Charset.Charsets[strings.IndexByte("()*+", text[1])] = map[byte]charset.Charset{
				'A': charset.British, 'B': charset.ASCII, '0': charset.DECSpecial,
			}[text[2]]
			text = text[3:]
		case text[0] == 0x1b:
			panic("unknown sequence " + strconv.Quote(text))
		default:
			r, n := utf8.DecodeRuneInString(text)
			s.print(uint32(r))
			text = text[n:]
		}
	}
}

func (s *Screen) csi(params string, final byte) {
	c := &s.Cursor
	if final == 'u' {
		n, _ := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(params, "="), ";1"))
		s.KittyKeyboard.Set(kitty.Set, kitty.Flags(n))
		return
	}
	if final == 'q' {
		c.Protected = params == "1\""
		return
	}
	var p []uint16
	for _, v := range strings.Split(params, ";") {
		n, _ := strconv.Atoi(v)
		p = append(p, uint16(n))
	}
	arg := func(i int) int {
		if i < len(p) {
			return max(int(p[i]), 1)
		}
		return 1
	}
	c.PendingWrap = c.PendingWrap && final == 'm'
	switch final {
	case 'm':
		if params == "" {
			p = nil
		}
		if err := s.SetAttributes(sgr.Parser{Params: p}); err != nil {
			panic(err)
		}
	case 'C':
		s.CursorRight(min(arg(0), s.Pages.Cols()-1-c.X))
	case 'G':
		s.CursorHorizontalAbsolute(arg(0) - 1)
	case 'H':
		s.CursorAbsolute(arg(1)-1, arg(0)-1)
	case 'X':
		s.ClearCells(c.Page(), c.Row(), c.X, min(c.X+arg(0), s.Pages.Cols()))
	case 'K':
		left := c.X
		if p[0] == 2 {
			left = 0
		}
		s.ClearCells(c.Page(), c.Row(), left, s.Pages.Cols())
	case 'J':
		y := c.Y
		if p[0] == 2 {
			y = 0
		}
		s.ClearRows(point.Active.At(0, y), nil, false)
	default:
		panic("unknown sequence " + params + string(final))
	}
}

// print prints a character like a terminal without grapheme clustering.
func (s *Screen) print(cp uint32) {
	c := &s.Cursor
	width := int(unicode.Width(cp))
	if cp <= 0xFF {
		width = 1
	}
	if width == 0 {
		x := c.X - 1
		if c.PendingWrap {
			x = c.X
		}
		if s.cursorCell(x).Wide() == page.SpacerTail {
			x--
		}
		if err := s.AppendGrapheme(x, cp); err != nil {
			panic(err)
		}
		return
	}
	if c.PendingWrap {
		s.wrap()
	}
	if width == 2 && c.X == s.Pages.Cols()-1 {
		c.Row().SetWrap(true)
		s.put(0, page.SpacerHead)
		s.wrap()
	}
	if width == 1 {
		s.put(cp, page.Narrow)
	} else {
		s.put(cp, page.WideChar)
		s.CursorRight(1)
		s.put(0, page.SpacerTail)
	}
	if c.X+1 < s.Pages.Cols() {
		s.CursorRight(1)
	} else {
		c.PendingWrap = true
	}
}

func (s *Screen) put(cp uint32, w page.Wide) {
	c := &s.Cursor
	s.ClearCells(c.Page(), c.Row(), c.X, c.X+1)
	cell := page.NewCell(cp)
	cell.SetWide(w)
	cell.SetProtected(c.Protected)
	if w == page.Narrow || w == page.WideChar {
		cell.SetStyleID(c.StyleID)
		if c.StyleID != 0 {
			c.Page().Styles.Use(c.StyleID)
			c.Row().SetStyled(true)
		}
	}
	*c.Cell() = cell
	c.Row().MarkWritten()
	if c.HyperlinkID != 0 {
		if err := s.CursorSetHyperlink(); err != nil {
			panic(err)
		}
	}
}
