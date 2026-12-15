package pagelist

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/color"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/page"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/point"
)

var stdSize int

func init() {
	page.SlowChecks = true
	// The source uses this in tests.
	page.StdCapacity.GraphemeBytes = 512
	stdSize = stdPageSize()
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
		t.Fatalf("got %v, want %v", got, want)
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

// noErr2 returns a result that must not have an error.
func noErr2[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func errOf[T any](_ T, err error) error { return err }

// must returns a result that must exist.
func must[T any](v T, ok bool) T {
	if !ok {
		panic("no result")
	}
	return v
}

func okOf[T any](_ T, ok bool) bool { return ok }

// newList returns a list that is checked at the end of the test.
func newList(t *testing.T, o Options) *List {
	l := New(o)
	t.Cleanup(l.AssertIntegrity)
	return l
}

func cloneList(t *testing.T, l *List, o CloneOptions) *List {
	c := l.Clone(o)
	t.Cleanup(c.AssertIntegrity)
	return c
}

// pagesOf returns a list with an active area of cols x rows on pages of the
// given capacities, whose rows are all in use.
func pagesOf(t *testing.T, cols, rows int, caps ...page.Capacity) *List {
	l := &List{cols: cols, rows: rows, limits: newLimits(cols, rows), viewportPinRowOffset: unknownOffset}
	for _, c := range caps {
		n := l.createPageExt(c, false)
		n.page.Size.Rows = c.Rows
		l.pages.append(n)
		l.totalRows += int(c.Rows)
	}
	l.trackViewport(l.TopLeft(point.Active))
	l.AssertIntegrity()
	t.Cleanup(l.AssertIntegrity)
	return l
}

func (l *List) growRows(n int) {
	for range n {
		l.Grow()
	}
}

func (l *List) countPages() int {
	pages := 0
	for n := l.pages.first; n != nil; n = n.next {
		pages++
	}
	return pages
}

// rac is a row and a cell of it.
type rac struct {
	row  *page.Row
	cell *page.Cell
	x    int
}

func rowAndCell(pg *page.Page, x, y int) rac {
	row, cell := pg.RowAndCell(x, y)
	return rac{row, cell, x}
}

func (p Pin) rac() rac { return rowAndCell(p.Node.Page(), p.X, p.Y) }

// cellOf are the parts of a cell.
type cellOf struct {
	cp       uint32
	wide     page.Wide
	style    page.StyleID
	semantic page.SemanticContent
}

func (o cellOf) cell() page.Cell {
	c := page.NewCell(o.cp)
	c.SetWide(o.wide)
	c.SetStyleID(o.style)
	c.SetSemanticContent(o.semantic)
	return c
}

func isDirty(l *List, pt point.Point) bool { return must(l.GetCell(pt)).Dirty() }

func markDirty(l *List, pt point.Point) { must(l.Pin(pt)).MarkDirty() }

func capWith(c page.Capacity, f func(*page.Capacity)) page.Capacity {
	f(&c)
	return c
}

// growColdPages adds rows until there are n pages of only history.
func growColdPages(l *List, n int) {
	for {
		active := l.TopLeft(point.Active).Node
		cold := 0
		for node := l.pages.first; node != active; node = node.next {
			cold++
		}
		if cold >= n {
			return
		}
		l.Grow()
	}
}

// fillLastPage adds rows until the last page is full.
func fillLastPage(l *List) {
	last := l.pages.last
	for last.Rows() < last.rowsCap() {
		l.Grow()
	}
}

func expectLiveSerialsValid(t *testing.T, l *List) {
	t.Helper()
	for n := l.pages.first; n != nil; n = n.next {
		expect(t, n.serial >= l.pageSerialEpoch)
		expect(t, n.serial < l.pageSerial)
		expect(t, l.NodeIsValid(n, n.serial))
	}
}

// fakeNodes returns linked nodes with a size and no memory.
func fakeNodes(n, cols, rows int) []*Node {
	pg := &page.Page{Size: page.Size{Cols: uint16(cols), Rows: uint16(rows)}}
	var l nodeList
	nodes := make([]*Node, n)
	for i := range nodes {
		nodes[i] = &Node{page: pg, serial: uint64(i)}
		l.append(nodes[i])
	}
	return nodes
}

// writeLink writes a hyperlink to the first n cells of a row. It returns what
// has to be increased, or ok if it was written.
func writeLink(pg *page.Page, y, i, n int) (_ Dimension, ok bool) {
	// Check the page once, not after every cell.
	pg.PauseIntegrityChecks(true)
	defer func() {
		pg.PauseIntegrityChecks(false)
		pg.AssertIntegrity()
	}()

	id, err := pg.InsertHyperlink(page.Hyperlink{
		Implicit: uint32(i),
		URI:      fmt.Sprintf("http://example.com/%d", i),
	})
	switch err {
	case nil:
	case page.ErrStringAllocOutOfMemory:
		return StringBytes, false
	case page.ErrHyperlinkSetOutOfMemory:
		return HyperlinkBytes, false
	default:
		panic(err)
	}

	// Each cell has a reference. The first comes from InsertHyperlink.
	for x := range n {
		rac := rowAndCell(pg, x, y)
		*rac.cell = page.NewCell('A')
		if x > 0 {
			pg.Hyperlinks.Use(id)
		}
		if pg.SetHyperlink(rac.row, x, id) != nil {
			pg.Hyperlinks.Release(id)
			return HyperlinkCells, false
		}
	}
	return 0, true
}

// colsForFewerRows returns a number of columns, from cols in steps of 50, for
// which a page has less than rows rows.
func colsForFewerRows(cols, rows int) int {
	for int(must(page.StdCapacity.AdjustCols(uint16(cols))).Rows) >= rows {
		cols += 50
	}
	return cols
}

// useStrings takes n bytes of the strings of a page, for which no hyperlink
// counts.
func useStrings(pg *page.Page, n int) {
	pg.Hyperlinks.Release(noErr2(pg.InsertHyperlink(page.Hyperlink{URI: strings.Repeat("x", n)})))
}

// useStyles adds n styles that no cell uses.
func useStyles(pg *page.Page, n int) {
	for i := range n {
		noErr2(pg.Styles.Add(page.Style{Bg: page.RGBColor(color.RGB{R: uint8(i), G: uint8(i >> 8)})}))
	}
}

// retiredRow returns a row that is not in use and its cells.
func retiredRow(pg *page.Page, y int) (page.Row, []page.Cell) {
	rows := pg.Size.Rows
	defer func() { pg.Size.Rows = rows }()
	pg.Size.Rows = pg.Capacity().Rows
	return *pg.Row(y), pg.Cells(pg.Row(y))
}

// mixedWidthList returns a list whose pages have 2, 4, and 3 columns and one
// row each. Only a reflow that is not complete would do that, so the checks are
// off.
func mixedWidthList(t *testing.T) *List {
	l := newList(t, Options{Cols: 2, Rows: 1})
	l.PauseIntegrityChecks(true)
	for _, cols := range []uint16{4, 3} {
		n := l.createPage(page.NewCapacity(cols, 1))
		n.Page().Size.Rows = 1
		l.pages.append(n)
		l.totalRows++
	}
	l.cols = 4
	return l
}
