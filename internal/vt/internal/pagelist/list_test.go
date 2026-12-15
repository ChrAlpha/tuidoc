// Ported from Ghostty src/terminal/PageList.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package pagelist

import (
	"math"
	"testing"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/page"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/point"
)

// zig: terminal/PageList.zig: PageList
func TestPageList(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})
	expect(t, s.viewport == ViewportActive)
	expect(t, s.pages.first != nil)
	expectEq(t, s.countRows(), s.rows)

	// Initial total rows should be our row count
	expectEq(t, s.totalRows, s.rows)

	// Our viewport pin must be defined. It isn't used until the
	// viewport is a pin but it prevents undefined access on clone.
	expect(t, s.viewportPin.Node == s.pages.first)

	// Active area should be the top
	expectEq(t, s.TopLeft(point.Active), Pin{Node: s.pages.first, Y: 0, X: 0})

	// Scrollbar should be where we expect it
	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.rows, Offset: 0, Len: s.rows})
}

// zig: terminal/PageList.zig: PageList init rows across two pages
func TestInitRowsAcrossTwoPages(t *testing.T) {
	// Find a cap that makes it so that rows don't fit on one page.
	rows := 100
	c := must(page.StdCapacity.AdjustCols(50))
	for int(c.Rows) >= rows {
		c = must(page.StdCapacity.AdjustCols(c.Cols + 50))
	}

	// Init
	s := newList(t, Options{Cols: int(c.Cols), Rows: rows})
	expect(t, s.viewport == ViewportActive)
	expect(t, s.pages.first != nil)
	expectEq(t, s.countRows(), s.rows)

	// Initial total rows should be our row count
	expectEq(t, s.totalRows, s.rows)

	// Scrollbar should be where we expect it
	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.rows, Offset: 0, Len: s.rows})
}

// zig: terminal/PageList.zig: PageList init more than max cols
func TestInitMoreThanMaxCols(t *testing.T) {
	// Initialize with more columns than we can fit in our standard
	// capacity. This is going to force us to go to a non-standard page
	// immediately.
	s := newList(t, Options{Cols: int(must(page.StdCapacity.MaxCols())) + 1, Rows: 80})
	expect(t, s.viewport == ViewportActive)
	expectEq(t, s.countRows(), s.rows)

	// We expect a single, non-standard page
	expect(t, s.pages.first != nil)
	expect(t, s.pages.first.Page().TotalSize() > stdSize)

	// Initial total rows should be our row count
	expectEq(t, s.totalRows, s.rows)

	// Scrollbar should be where we expect it
	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.rows, Offset: 0, Len: s.rows})
}

// zig: terminal/PageList.zig: PageList pointFromPin active no history
func TestPointFromPinActiveNoHistory(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})

	{
		expectEq(t, must(s.PointFromPin(point.Active, Pin{Node: s.pages.first, Y: 0, X: 0})), point.Active.At(0, 0))
	}
	{
		expectEq(t, must(s.PointFromPin(point.Active, Pin{Node: s.pages.first, Y: 2, X: 4})), point.Active.At(4, 2))
	}
}

// zig: terminal/PageList.zig: PageList pointFromPin active with history
func TestPointFromPinActiveWithHistory(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})
	s.growRows(30)

	{
		expectEq(t, must(s.PointFromPin(point.Active, Pin{Node: s.pages.first, Y: 30, X: 2})), point.Active.At(2, 0))
	}

	// In history, invalid
	{
		expect(t, !okOf(s.PointFromPin(point.Active, Pin{Node: s.pages.first, Y: 21, X: 2})))
	}
}

// zig: terminal/PageList.zig: PageList pointFromPin active from prior page
func TestPointFromPinActiveFromPriorPage(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})
	// Grow so we take up at least 5 pages.
	pg := s.pages.last.Page()
	curPage := s.pages.last
	curPage.Page().PauseIntegrityChecks(true)
	for range int(pg.Capacity().Rows) * 5 {
		if newPage := s.Grow(); newPage != nil {
			curPage.Page().PauseIntegrityChecks(false)
			curPage = newPage
			curPage.Page().PauseIntegrityChecks(true)
		}
	}
	curPage.Page().PauseIntegrityChecks(false)

	{
		expectEq(t, must(s.PointFromPin(point.Active, Pin{Node: s.pages.last, Y: 0, X: 2})), point.Active.At(2, 0))
	}

	// Prior page
	{
		expect(t, !okOf(s.PointFromPin(point.Active, Pin{Node: s.pages.first, Y: 0, X: 0})))
	}
}

// zig: terminal/PageList.zig: PageList pointFromPin traverse pages
func TestPointFromPinTraversePages(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})

	// Grow so we take up at least 2 pages.
	pg := s.pages.last.Page()
	curPage := s.pages.last
	curPage.Page().PauseIntegrityChecks(true)
	for range int(pg.Capacity().Rows) * 2 {
		if newPage := s.Grow(); newPage != nil {
			curPage.Page().PauseIntegrityChecks(false)
			curPage = newPage
			curPage.Page().PauseIntegrityChecks(true)
		}
	}
	curPage.Page().PauseIntegrityChecks(false)

	{
		pages := s.countPages()
		pageCap := int(pg.Capacity().Rows)
		expectedY := pageCap*(pages-2) + 5

		expectEq(t, must(s.PointFromPin(point.Screen, Pin{Node: s.pages.last.prev, Y: 5, X: 2})), point.Screen.At(2, expectedY))
	}

	// Prior page
	{
		expect(t, !okOf(s.PointFromPin(point.Active, Pin{Node: s.pages.first, Y: 0, X: 0})))
	}
}

// zig: terminal/PageList.zig: PageList pointFromPin rejects overflowing screen coordinate
func TestPointFromPinRejectsOverflowingScreenCoordinate(t *testing.T) {
	// Use maximum-height metadata-only pages to model a valid scrollback just
	// beyond the u32 coordinate range without allocating their backing cells.
	pageCount := 65539
	rowsPerPage := math.MaxUint16
	nodes := make([]Node, pageCount)
	pg := &page.Page{Size: page.Size{Cols: 1, Rows: uint16(rowsPerPage)}}
	var s List
	for i := range nodes {
		nodes[i].page = pg
		s.pages.append(&nodes[i])
	}

	expect(t, !okOf(s.PointFromPin(point.Screen, Pin{Node: &nodes[len(nodes)-1], Y: 0, X: 0})))
}

// zig: terminal/PageList.zig: PageList active after grow
func TestActiveAfterGrow(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})
	expectEq(t, s.countRows(), s.rows)

	s.growRows(10)
	expectEq(t, s.countRows(), s.rows+10)

	// Make sure all points make sense
	{
		pt := must(s.GetCell(point.Viewport.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 10))
	}
	{
		pt := must(s.GetCell(point.Screen.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 0))
	}
	{
		pt := must(s.GetCell(point.Active.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 10))
	}

	// Scrollbar should be in the active area
	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.countRows(), Offset: 10, Len: s.rows})
}

// zig: terminal/PageList.zig: PageList grow allows exceeding max size for active area
func TestGrowAllowsExceedingMaxSizeForActiveArea(t *testing.T) {
	// Setup our initial page so that we fully take up one page.
	c := must(page.StdCapacity.AdjustCols(uint16(5)))
	s := newList(t, Options{Cols: 5, Rows: int(c.Rows), MaxSize: new(0)})
	expectEq(t, s.countRows(), s.rows)

	// Grow once because we guarantee at least two pages of
	// capacity so we want to get to that.
	s.Grow()
	startPages := s.countPages()
	expect(t, startPages >= 2)

	// Surgically modify our pages so that they have a smaller size.
	{
		// The capacity of a page can not be changed, so they get new ones.
		c.Rows = 1
		for n := s.pages.first; n != nil; n = n.next {
			n.page = page.New(c)
		}
		s.totalRows = s.countRows()
	}

	// Grow our row and ensure we don't prune pages because we need
	// enough for the active area.
	s.Grow()
	expectEq(t, s.countPages(), startPages+1)
}

// zig: terminal/PageList.zig: PageList grow prune required with a single page
func TestGrowPruneRequiredWithASinglePage(t *testing.T) {
	// Need scrollback > 0 to have a scrollbar to test
	s := newList(t, Options{Cols: 80, Rows: 24})

	// This block is all test setup. There is nothing required about this
	// behavior during a refactor. This is setting up a scenario that is
	// possible to trigger a bug (#2280).
	{
		// Increase our capacity until our page is larger than the standard size.
		// This is important because it triggers a scenario where our calculated
		// minSize() which is supposed to accommodate 2 pages is no longer true.
		for {
			layout := page.NewLayout(s.pages.first.Capacity())
			if layout.TotalSize > stdSize {
				break
			}
			noErr2(s.IncreaseCapacity(s.pages.first, GraphemeBytes))
		}
		expect(t, s.pages.first != nil)
		expect(t, s.pages.first == s.pages.last)
	}

	// Figure out the remaining number of rows. This is the amount that
	// can be added to the current page before we need to allocate a new
	// page.
	rem := s.pages.first.rowsCap() - s.pages.first.Rows()
	for range rem {
		expect(t, s.Grow() == nil)
	}

	// The next one we add will trigger a new page.
	fresh := s.Grow()
	expect(t, fresh != nil)
	expect(t, fresh != s.pages.first)

	// Scrollbar should be in the active area
	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.countRows(), Offset: s.totalRows - s.rows, Len: s.rows})
}

// zig: terminal/PageList.zig: PageList scrollbar with max_size 0 after grow
func TestScrollbarWithMaxSize0AfterGrow(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24, MaxSize: new(0)})

	// Grow some rows (simulates normal terminal output)
	s.growRows(10)

	sb := s.Scrollbar()

	// With no scrollback (max_size = 0), total should equal rows
	expectEq(t, sb.Total, s.rows)

	// With no scrollback, offset should be 0 (nowhere to scroll back to)
	expectEq(t, sb.Offset, 0)
}

// zig: terminal/PageList.zig: PageList scroll with max_size 0 no history
func TestScrollWithMaxSize0NoHistory(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24, MaxSize: new(0)})

	s.growRows(10)

	// Remember initial viewport position
	ptBefore := must(s.GetCell(point.Viewport.At(0, 0))).ScreenPoint()

	// Try to scroll backwards into "history" - should be no-op
	s.ScrollDeltaRow(-5)
	expect(t, s.viewport == ViewportActive)

	// Scroll to top - should also be no-op with no scrollback
	s.ScrollTop()
	ptAfter := must(s.GetCell(point.Viewport.At(0, 0))).ScreenPoint()
	expectEq(t, ptAfter, ptBefore)
}

// zig: terminal/PageList.zig: PageList scroll top
func TestScrollTop(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})
	s.growRows(10)

	{
		pt := must(s.GetCell(point.Viewport.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 10))
	}

	s.ScrollTop()

	{
		pt := must(s.GetCell(point.Viewport.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 0))
	}

	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.countRows(), Offset: 0, Len: s.rows})

	s.growRows(10)
	{
		pt := must(s.GetCell(point.Viewport.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 0))
	}

	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.countRows(), Offset: 0, Len: s.rows})

	s.ScrollActive()
	{
		pt := must(s.GetCell(point.Viewport.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 20))
	}

	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.countRows(), Offset: s.totalRows - s.rows, Len: s.rows})
}

// zig: terminal/PageList.zig: PageList scroll delta row back
func TestScrollDeltaRowBack(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})
	s.growRows(10)

	{
		pt := must(s.GetCell(point.Viewport.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 10))
	}

	s.ScrollDeltaRow(-1)

	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.countRows(), Offset: s.totalRows - s.rows - 1, Len: s.rows})

	{
		pt := must(s.GetCell(point.Viewport.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 9))
	}

	s.growRows(10)
	{
		pt := must(s.GetCell(point.Viewport.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 9))
	}

	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.countRows(), Offset: s.totalRows - s.rows - 11, Len: s.rows})

	s.ScrollDeltaRow(-1)

	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.countRows(), Offset: s.totalRows - s.rows - 12, Len: s.rows})
}

// zig: terminal/PageList.zig: PageList scroll delta row back overflow
func TestScrollDeltaRowBackOverflow(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})
	s.growRows(10)

	{
		pt := must(s.GetCell(point.Viewport.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 10))
	}

	s.ScrollDeltaRow(-100)

	{
		pt := must(s.GetCell(point.Viewport.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 0))
	}

	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.countRows(), Offset: 0, Len: s.rows})

	s.growRows(10)
	{
		pt := must(s.GetCell(point.Viewport.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 0))
	}

	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.countRows(), Offset: 0, Len: s.rows})
}

// zig: terminal/PageList.zig: PageList scroll minimum row delta
func TestScrollMinimumRowDelta(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 3})

	// Create one row of history so scrolling all the way back has an
	// observable result.
	s.growRows(1)
	s.ScrollDeltaRow(math.MinInt)

	expectEq(t, s.viewport, ViewportTop)
}

// zig: terminal/PageList.zig: PageList scroll delta row forward
func TestScrollDeltaRowForward(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})
	s.growRows(10)

	{
		pt := must(s.GetCell(point.Viewport.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 10))
	}

	s.ScrollTop()
	s.ScrollDeltaRow(2)

	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.countRows(), Offset: 2, Len: s.rows})

	{
		pt := must(s.GetCell(point.Viewport.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 2))
	}

	s.growRows(10)
	{
		pt := must(s.GetCell(point.Viewport.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 2))
	}

	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.countRows(), Offset: 2, Len: s.rows})
}

// zig: terminal/PageList.zig: PageList scroll delta row forward into active
func TestScrollDeltaRowForwardIntoActive(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})

	s.ScrollDeltaRow(2)

	{
		pt := must(s.GetCell(point.Viewport.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 0))
	}

	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.countRows(), Offset: s.totalRows - s.rows, Len: s.rows})
}

// zig: terminal/PageList.zig: PageList scroll delta row back without space preserves active
func TestScrollDeltaRowBackWithoutSpacePreservesActive(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})
	s.ScrollDeltaRow(-1)

	{
		pt := must(s.GetCell(point.Viewport.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 0))
	}

	expect(t, s.viewport == ViewportActive)

	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.countRows(), Offset: s.totalRows - s.rows, Len: s.rows})
}

// zig: terminal/PageList.zig: PageList scroll to pin
func TestScrollToPin(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})
	s.growRows(10)

	s.ScrollPin(must(s.Pin(point.Screen.At(2, 4))))

	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.countRows(), Offset: 4, Len: s.rows})

	{
		pt := must(s.GetCell(point.Viewport.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 4))
	}

	s.ScrollPin(must(s.Pin(point.Screen.At(2, 5))))

	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.countRows(), Offset: 5, Len: s.rows})

	{
		pt := must(s.GetCell(point.Viewport.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 5))
	}
}

// zig: terminal/PageList.zig: PageList scroll to pin in active
func TestScrollToPinInActive(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})
	s.growRows(10)

	s.ScrollPin(must(s.Pin(point.Screen.At(2, 30))))

	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.countRows(), Offset: s.totalRows - s.rows, Len: s.rows})

	{
		pt := must(s.GetCell(point.Viewport.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 10))
	}
}

// zig: terminal/PageList.zig: PageList scroll to pin at top
func TestScrollToPinAtTop(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})
	s.growRows(10)

	s.ScrollPin(must(s.Pin(point.Screen.At(2, 0))))

	expect(t, s.viewport == ViewportTop)

	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.countRows(), Offset: 0, Len: s.rows})

	{
		pt := must(s.GetCell(point.Viewport.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 0))
	}
}

// zig: terminal/PageList.zig: PageList scroll to row 0
func TestScrollToRow0(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})
	s.growRows(10)

	{
		pt := must(s.GetCell(point.Viewport.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 10))
	}

	s.ScrollRow(0)
	expect(t, s.viewport == ViewportTop)

	{
		pt := must(s.GetCell(point.Viewport.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 0))
	}

	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.totalRows, Offset: 0, Len: s.rows})

	s.growRows(10)
	{
		pt := must(s.GetCell(point.Viewport.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 0))
	}

	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.totalRows, Offset: 0, Len: s.rows})
}

// zig: terminal/PageList.zig: PageList scroll to row in scrollback
func TestScrollToRowInScrollback(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})
	s.growRows(20)

	{
		pt := must(s.GetCell(point.Viewport.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 20))
	}

	s.ScrollRow(5)
	expect(t, s.viewport == ViewportPin)
	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.totalRows, Offset: 5, Len: s.rows})

	{
		pt := must(s.GetCell(point.Viewport.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 5))
	}

	s.growRows(10)
	{
		pt := must(s.GetCell(point.Viewport.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 5))
	}

	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.totalRows, Offset: 5, Len: s.rows})
}

// zig: terminal/PageList.zig: PageList scroll to row in middle
func TestScrollToRowInMiddle(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})
	s.growRows(50)

	total := s.totalRows
	midpoint := total / 2
	s.ScrollRow(midpoint)

	expect(t, s.viewport == ViewportPin)
	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.totalRows, Offset: midpoint, Len: s.rows})

	{
		pt := must(s.GetCell(point.Viewport.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, midpoint))
	}

	s.growRows(10)
	{
		pt := must(s.GetCell(point.Viewport.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, midpoint))
	}

	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.totalRows, Offset: midpoint, Len: s.rows})
}

// zig: terminal/PageList.zig: PageList scroll to row at active boundary
func TestScrollToRowAtActiveBoundary(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})
	s.growRows(20)

	activeStart := s.totalRows - s.rows

	s.ScrollRow(activeStart)

	expect(t, s.viewport == ViewportActive)

	{
		pt := must(s.GetCell(point.Viewport.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, activeStart))
	}

	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.totalRows, Offset: s.totalRows - s.rows, Len: s.rows})

	s.growRows(10)

	expect(t, s.viewport == ViewportActive)

	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.totalRows, Offset: s.totalRows - s.rows, Len: s.rows})
}

// zig: terminal/PageList.zig: PageList scroll to row beyond active
func TestScrollToRowBeyondActive(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})
	s.growRows(10)

	s.ScrollRow(1000)

	expect(t, s.viewport == ViewportActive)

	{
		pt := must(s.GetCell(point.Viewport.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 10))
	}

	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.totalRows, Offset: s.totalRows - s.rows, Len: s.rows})
}

// zig: terminal/PageList.zig: PageList scroll to row without scrollback
func TestScrollToRowWithoutScrollback(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})

	s.ScrollRow(5)

	expect(t, s.viewport == ViewportActive)

	{
		pt := must(s.GetCell(point.Viewport.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 0))
	}

	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.totalRows, Offset: s.totalRows - s.rows, Len: s.rows})
}

// zig: terminal/PageList.zig: PageList scroll to row then delta
func TestScrollToRowThenDelta(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})
	s.growRows(30)

	s.ScrollRow(10)

	expect(t, s.viewport == ViewportPin)

	{
		pt := must(s.GetCell(point.Viewport.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 10))
	}

	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.totalRows, Offset: 10, Len: s.rows})

	s.ScrollDeltaRow(5)

	expect(t, s.viewport == ViewportPin)

	{
		pt := must(s.GetCell(point.Viewport.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 15))
	}

	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.totalRows, Offset: 15, Len: s.rows})

	s.ScrollDeltaRow(-3)

	expect(t, s.viewport == ViewportPin)

	{
		pt := must(s.GetCell(point.Viewport.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 12))
	}

	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.totalRows, Offset: 12, Len: s.rows})
}

// zig: terminal/PageList.zig: PageList scroll to row with cache fast path down
func TestScrollToRowWithCacheFastPathDown(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})
	s.growRows(50)

	s.ScrollRow(10)

	expect(t, s.viewport == ViewportPin)
	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.totalRows, Offset: 10, Len: s.rows})

	{
		pt := must(s.GetCell(point.Viewport.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 10))
	}

	// Verify cache is populated
	expect(t, s.viewportPinRowOffset != unknownOffset)
	expectEq(t, s.viewportPinRowOffset, 10)

	// Now scroll to a different row - this should use the fast path
	s.ScrollRow(20)

	expect(t, s.viewport == ViewportPin)
	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.totalRows, Offset: 20, Len: s.rows})

	{
		pt := must(s.GetCell(point.Viewport.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 20))
	}

	s.growRows(10)
	{
		pt := must(s.GetCell(point.Viewport.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 20))
	}

	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.totalRows, Offset: 20, Len: s.rows})
}

// zig: terminal/PageList.zig: PageList scroll to row with cache fast path up
func TestScrollToRowWithCacheFastPathUp(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})
	s.growRows(50)

	s.ScrollRow(30)

	expect(t, s.viewport == ViewportPin)
	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.totalRows, Offset: 30, Len: s.rows})

	{
		pt := must(s.GetCell(point.Viewport.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 30))
	}

	// Verify cache is populated
	expect(t, s.viewportPinRowOffset != unknownOffset)
	expectEq(t, s.viewportPinRowOffset, 30)

	// Now scroll up to a different row - this should use the fast path
	s.ScrollRow(15)

	expect(t, s.viewport == ViewportPin)
	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.totalRows, Offset: 15, Len: s.rows})

	{
		pt := must(s.GetCell(point.Viewport.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 15))
	}

	s.growRows(10)
	{
		pt := must(s.GetCell(point.Viewport.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 15))
	}

	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.totalRows, Offset: 15, Len: s.rows})
}

// zig: terminal/PageList.zig: PageList scroll clear
func TestScrollClear(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})

	{
		cell := must(s.GetCell(point.Active.At(0, 0)))
		*cell.Cell = page.NewCell('A')
	}
	{
		cell := must(s.GetCell(point.Active.At(0, 1)))
		*cell.Cell = page.NewCell('A')
	}

	s.ScrollClear()

	{
		pt := must(s.GetCell(point.Viewport.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 2))
	}
}

// zig: terminal/PageList.zig: PageList: jump zero prompts
func TestJumpZeroPrompts(t *testing.T) {
	s := newList(t, Options{Cols: 5, Rows: 3})
	s.growRows(3)
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()
	{
		rac := rowAndCell(pg, 0, 1)
		rac.row.SetSemanticPrompt(page.PromptPrimary)
	}
	{
		rac := rowAndCell(pg, 0, 5)
		rac.row.SetSemanticPrompt(page.PromptPrimary)
	}

	s.ScrollDeltaPrompt(0)
	expect(t, s.viewport == ViewportActive)

	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.totalRows, Offset: s.totalRows - s.rows, Len: s.rows})
}

// zig: terminal/PageList.zig: PageList: jump minimum prompt delta
func TestJumpMinimumPromptDelta(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 3})

	s.ScrollDeltaPrompt(math.MinInt)
	expectEq(t, s.viewport, ViewportActive)
}

// zig: terminal/PageList.zig: Screen: jump back one prompt
func TestJumpBackOnePrompt(t *testing.T) {
	s := newList(t, Options{Cols: 5, Rows: 3})
	s.growRows(3)
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()
	{
		rac := rowAndCell(pg, 0, 1)
		rac.row.SetSemanticPrompt(page.PromptPrimary)
	}
	{
		rac := rowAndCell(pg, 0, 5)
		rac.row.SetSemanticPrompt(page.PromptPrimary)
	}

	// Jump back
	{
		s.ScrollDeltaPrompt(-1)
		expect(t, s.viewport == ViewportPin)
		expectEq(t, must(s.PointFromPin(point.Screen, must(s.Pin(point.Viewport.At(0, 0))))), point.Screen.At(0, 1))

		expectEq(t, s.Scrollbar(), Scrollbar{Total: s.totalRows, Offset: 1, Len: s.rows})
	}
	{
		s.ScrollDeltaPrompt(-1)
		expect(t, s.viewport == ViewportPin)
		expectEq(t, must(s.PointFromPin(point.Screen, must(s.Pin(point.Viewport.At(0, 0))))), point.Screen.At(0, 1))

		expectEq(t, s.Scrollbar(), Scrollbar{Total: s.totalRows, Offset: 1, Len: s.rows})
	}

	// Jump forward
	{
		s.ScrollDeltaPrompt(1)
		expect(t, s.viewport == ViewportActive)
		expectEq(t, s.Scrollbar(), Scrollbar{Total: s.totalRows, Offset: s.totalRows - s.rows, Len: s.rows})
	}
	{
		s.ScrollDeltaPrompt(1)
		expect(t, s.viewport == ViewportActive)
		expectEq(t, s.Scrollbar(), Scrollbar{Total: s.totalRows, Offset: s.totalRows - s.rows, Len: s.rows})
	}
}

// zig: terminal/PageList.zig: Screen: jump forward prompt skips multiline continuation
func TestJumpForwardPromptSkipsMultilineContinuation(t *testing.T) {
	s := newList(t, Options{Cols: 5, Rows: 3})
	s.growRows(7)

	// Multiline prompt on rows 1-3.
	{
		p := must(s.Pin(point.Screen.At(0, 1)))
		p.rac().row.SetSemanticPrompt(page.PromptPrimary)
	}
	{
		p := must(s.Pin(point.Screen.At(0, 2)))
		p.rac().row.SetSemanticPrompt(page.PromptContinuation)
	}
	{
		p := must(s.Pin(point.Screen.At(0, 3)))
		p.rac().row.SetSemanticPrompt(page.PromptContinuation)
	}

	// Next prompt after command output.
	{
		p := must(s.Pin(point.Screen.At(0, 6)))
		p.rac().row.SetSemanticPrompt(page.PromptPrimary)
	}

	// Starting at the first prompt line should jump to the next prompt,
	// not to continuation lines.
	s.ScrollRow(1)
	s.ScrollDeltaPrompt(1)
	expect(t, s.viewport == ViewportPin)
	expectEq(t, must(s.PointFromPin(point.Screen, must(s.Pin(point.Viewport.At(0, 0))))), point.Screen.At(0, 6))

	// Starting in the middle of continuation lines should also jump to
	// the next prompt.
	s.ScrollRow(2)
	s.ScrollDeltaPrompt(1)
	expect(t, s.viewport == ViewportPin)
	expectEq(t, must(s.PointFromPin(point.Screen, must(s.Pin(point.Viewport.At(0, 0))))), point.Screen.At(0, 6))
}

// zig: terminal/PageList.zig: PageList grow fit in capacity
func TestGrowFitInCapacity(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})

	// So we know we're using capacity to grow
	last := s.pages.last.Page()
	expect(t, int(last.Size.Rows) < int(last.Capacity().Rows))

	// Grow
	expect(t, s.Grow() == nil)
	{
		pt := must(s.GetCell(point.Active.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 1))
	}
}

// zig: terminal/PageList.zig: PageList grow allocate
func TestGrowAllocate(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})

	// Grow to capacity
	lastNode := s.pages.last
	last := s.pages.last.Page()
	for range int(last.Capacity().Rows) - int(last.Size.Rows) {
		expect(t, s.Grow() == nil)
	}

	// Grow, should allocate
	fresh := s.Grow()
	expect(t, s.pages.last == fresh)
	expect(t, lastNode.next == fresh)
	{
		cell := must(s.GetCell(point.Active.At(0, s.rows-1)))
		expect(t, cell.Node == fresh)
		expectEq(t, cell.ScreenPoint(), point.Screen.At(0, int(last.Capacity().Rows)))
	}
}
