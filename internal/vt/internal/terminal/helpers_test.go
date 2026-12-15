package terminal

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/color"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/page"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/pagelist"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/point"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/screen"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/stream"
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

func ptr[T any](v T) *T { return &v }

func newTerm(t *testing.T, cols, rows int) *Terminal {
	t.Helper()
	return newTermOpts(t, DefaultOptions(cols, rows))
}

// newTermScrollback has a limit of the scrollback in bytes, or none if it is
// negative.
func newTermScrollback(t *testing.T, cols, rows, bytes int) *Terminal {
	t.Helper()
	o := DefaultOptions(cols, rows)
	o.MaxScrollbackBytes = &bytes
	if bytes < 0 {
		o.MaxScrollbackBytes = nil
	}
	return newTermOpts(t, o)
}

// newTermOpts returns a terminal that is checked at the end of the test.
func newTermOpts(t *testing.T, o Options) *Terminal {
	t.Helper()
	tm, err := New(o)
	noErr(t, err)
	t.Cleanup(func() {
		if !t.Failed() {
			checkTerm(tm)
		}
	})
	return tm
}

func checkTerm(tm *Terminal) {
	for _, k := range []screen.Key{screen.Primary, screen.Alternate} {
		s := tm.Screens.Get(k)
		if s == nil {
			continue
		}
		s.AssertIntegrity()
		s.Pages.AssertIntegrity()
		for n := s.Pages.First(); n != nil; n = n.Next() {
			n.Page().AssertIntegrity()
		}
	}
}

func panicErr(err error) {
	if err != nil {
		panic(err)
	}
}

// put prints codepoints.
func (t *Terminal) put(cps ...uint32) {
	for _, cp := range cps {
		panicErr(t.Print(cp))
	}
}

// each prints the characters of text one at a time.
func (t *Terminal) each(s string) {
	for _, r := range s {
		t.put(uint32(r))
	}
}

// str prints text with newlines.
func (t *Terminal) str(s string) { panicErr(t.PrintString(s)) }

func newStream(tm *Terminal) *stream.Stream { return stream.New(NewHandler(tm), stream.Options{}) }

// feed handles input in a new stream.
func feed(tm *Terminal, s string) { newStream(tm).NextSlice([]byte(s)) }

func isDirty(tm *Terminal, pt point.Point) bool {
	return must(tm.Screen().Pages.GetCell(pt)).Dirty()
}

func activeRow(tm *Terminal, y int) *page.Row {
	return must(tm.Screen().Pages.Pin(point.Active.At(0, y))).Row()
}

func cellAt(tm *Terminal, pt point.Point) pagelist.Cell { return must(tm.Screen().Pages.GetCell(pt)) }

func rgbOf(c *page.Cell) color.RGB {
	r, g, b := c.BgRGB()
	return color.RGB{R: r, G: g, B: b}
}

func dump(tm *Terminal, tag point.Tag, unwrap bool) string {
	s := tm.Screen()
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

// graphemeOf returns the codepoints after the first one of a cell.
func graphemeOf(c pagelist.Cell) []uint32 { return c.Node.Page().LookupGrapheme(c.Row, c.X) }

// linkOf returns the link of a cell, or 0.
func linkOf(c pagelist.Cell) page.HyperlinkID {
	id, ok := c.Node.Page().LookupHyperlink(c.Row, c.X)
	if !ok {
		return 0
	}
	return id
}
