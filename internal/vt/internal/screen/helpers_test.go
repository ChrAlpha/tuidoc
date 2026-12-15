package screen

import (
	"errors"
	"reflect"
	"slices"
	"testing"
	"unicode/utf8"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/color"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/page"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/pagelist"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/point"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/unicode"
)

func init() {
	page.SlowChecks = true
}

func expect(t *testing.T, v bool) {
	t.Helper()
	if !v {
		t.Fatal("condition is false")
	}
}

// expectEq compares values. Integers of different types are compared by value.
// Values that can not be compared are not allowed.
func expectEq(t *testing.T, got, want any) {
	t.Helper()
	g, gok := integer(got)
	w, wok := integer(want)
	if gok && wok {
		if g != w {
			t.Fatalf("got %d, want %d", g, w)
		}
	} else if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func integer(v any) (int64, bool) {
	r := reflect.ValueOf(v)
	switch {
	case !r.IsValid():
		return 0, false
	case r.CanInt():
		return r.Int(), true
	case r.CanUint():
		return int64(r.Uint()), true
	}
	return 0, false
}

func expectSlice[T comparable](t *testing.T, got, want []T) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func expectErr(t *testing.T, got, want error) {
	t.Helper()
	if !errors.Is(got, want) {
		t.Fatalf("got error %v, want %v", got, want)
	}
}

func noErr(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func okOf[T any](_ T, ok bool) bool { return ok }

func ptr[T any](v T) *T { return &v }

// newScreen returns a screen that is checked at the end of the test. The
// scrollback is unlimited if bytes is negative.
func newScreen(t *testing.T, cols, rows, bytes int) *Screen {
	o := Options{Cols: cols, Rows: rows, MaxScrollbackBytes: &bytes}
	if bytes < 0 {
		o.MaxScrollbackBytes = nil
	}
	return newScreenOpts(t, o)
}

func newScreenOpts(t *testing.T, o Options) *Screen {
	s := New(o)
	t.Cleanup(func() {
		if t.Failed() {
			return
		}
		s.Pages.AssertIntegrity()
		for n := s.Pages.First(); n != nil; n = n.Next() {
			n.Page().AssertIntegrity()
		}
	})
	return s
}

func (s *Screen) cursorDownOrScroll() {
	if s.Cursor.Y+1 < s.Pages.Rows() {
		s.CursorDown(1)
	} else {
		s.CursorDownScroll()
	}
}

// write is testWriteString of the source: a simple version of what a terminal
// does to print text.
func (s *Screen) write(text string) {
	if !utf8.ValidString(text) {
		panic("invalid UTF-8")
	}
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	c := &s.Cursor
	for _, r := range text {
		if r == '\n' {
			s.cursorDownOrScroll()
			s.CursorHorizontalAbsolute(0)
			c.PendingWrap = false
			if c.SemanticContentClearEOL {
				s.CursorSetOutput()
			} else if c.SemanticContent != page.SemanticOutput {
				c.Row().SetSemanticPrompt(page.PromptContinuation)
			}
			continue
		}

		cp := uint32(r)
		width := uint8(1)
		if cp > 0xFF {
			width = unicode.Width(cp)
		}
		if width == 0 {
			x := c.X - 1
			switch s.CursorCellLeft(1).Wide() {
			case page.SpacerHead:
				panic("spacer head")
			case page.SpacerTail:
				x--
			}
			must(s.appendGrapheme(x, cp))
			continue
		}

		if c.PendingWrap {
			assert(c.X == s.Pages.Cols()-1)
			s.wrap()
			if c.SemanticContent != page.SemanticOutput {
				c.Row().SetSemanticPrompt(page.PromptContinuation)
			}
		}

		c.Row().SetBlank(false)
		put := func(cp uint32, w page.Wide, styled bool) {
			cell := page.NewCell(cp)
			cell.SetWide(w)
			cell.SetProtected(c.Protected)
			cell.SetSemanticContent(c.SemanticContent)
			if styled {
				cell.SetStyleID(c.StyleID)
			}
			*c.Cell() = cell
		}
		link := func() {
			if c.HyperlinkID > 0 {
				must(s.CursorSetHyperlink())
			}
		}
		style := func(n int) {
			if c.StyleID != 0 {
				for range n {
					c.Page().Styles.Use(c.StyleID)
				}
				c.Row().SetStyled(true)
			}
		}
		switch width {
		case 1:
			put(cp, page.Narrow, true)
			style(1)
			link()
		case 2:
			if c.X == s.Pages.Cols()-1 {
				put(0, page.SpacerHead, false)
				link()
				s.wrap()
				c.Row().SetBlank(false)
			}
			put(cp, page.WideChar, true)
			link()
			s.CursorRight(1)
			put(0, page.SpacerTail, false)
			link()
			// The source uses the style twice although only one cell has it.
			style(2)
		default:
			panic("width")
		}

		if c.X+1 < s.Pages.Cols() {
			s.CursorRight(1)
		} else {
			c.PendingWrap = true
		}
	}
}

func (s *Screen) wrap() {
	s.Cursor.PendingWrap = false
	s.Cursor.Row().SetWrap(true)
	s.cursorDownOrScroll()
	s.CursorHorizontalAbsolute(0)
	s.Cursor.Row().SetWrapContinuation(true)
}

func (s *Screen) dump(tag point.Tag) string { return s.dumpOpts(tag, false) }

func (s *Screen) dumpUnwrapped(tag point.Tag) string { return s.dumpOpts(tag, true) }

func (s *Screen) dumpOpts(tag point.Tag, unwrap bool) string {
	return s.DumpString(s.Pages.TopLeft(tag), must(s.Pages.BottomRight(tag)), unwrap)
}

// rac is a row and a cell of it.
type rac struct {
	Row  *page.Row
	Cell *page.Cell
}

func rowAndCell(p pagelist.Pin) rac {
	row, cell := p.RowAndCell()
	return rac{row, cell}
}

func isDirty(l *pagelist.List, pt point.Point) bool { return must(l.GetCell(pt)).Dirty() }

func countPages(l *pagelist.List) int {
	n := 0
	for p := l.First(); p != nil; p = p.Next() {
		n++
	}
	return n
}

// fillStyles adds styles to a page until it has no room.
func fillStyles(pg *page.Page) {
	pg.PauseIntegrityChecks(true)
	for n := 1; ; n++ {
		c := color.RGB{R: uint8(n), G: uint8(n >> 8), B: uint8(n >> 16)}
		if _, err := pg.Styles.Add(page.Style{Bg: page.RGBColor(c)}); err != nil {
			break
		}
	}
	pg.PauseIntegrityChecks(false)
	pg.AssertIntegrity()
}

// fillLinks adds links to the page of the cursor until it has no room, also
// with the highest capacity.
func fillLinks(s *Screen) {
	for i := 0; ; {
		_, err := s.Cursor.Page().InsertHyperlink(page.Hyperlink{Implicit: uint32(i), URI: "http://example.com"})
		d := pagelist.HyperlinkBytes
		switch err {
		case nil:
			i++
			continue
		case page.ErrStringAllocOutOfMemory:
			d = pagelist.StringBytes
		}

		if _, err := s.IncreaseCapacity(s.Cursor.Pin.Node, d); err != nil {
			return
		}
		i = 0
	}
}

func rgbOf(c *page.Cell) color.RGB {
	r, g, b := c.BgRGB()
	return color.RGB{R: r, G: g, B: b}
}
