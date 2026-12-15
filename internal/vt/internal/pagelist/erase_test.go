// Ported from Ghostty src/terminal/PageList.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package pagelist

import (
	"fmt"
	"testing"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/page"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/point"
)

// zig: terminal/PageList.zig: PageList erase
func TestErase(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})
	expectEq(t, s.countPages(), 1)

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
	expectEq(t, s.countPages(), 6)

	// Our total rows should be large
	expect(t, s.totalRows > s.rows)

	// Erase the entire history, we should be back to just our active set.
	s.EraseHistory(nil)
	expectEq(t, s.totalRows, s.rows)

	// We should be back to just one page
	expectEq(t, s.countPages(), 1)
	expect(t, s.pages.first == s.pages.last)
}

// zig: terminal/PageList.zig: PageList erase reaccounts page size
func TestEraseReaccountsPageSize(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})
	startSize := s.pageSize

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
	expect(t, s.pageSize > startSize)

	// Erase the entire history, we should be back to just our active set.
	s.EraseHistory(nil)
	expectEq(t, s.pageSize, startSize)
}

// zig: terminal/PageList.zig: PageList erase row with tracked pin resets to top-left
func TestEraseRowWithTrackedPinResetsToTopLeft(t *testing.T) {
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

	// Our total rows should be large
	expect(t, s.totalRows > s.rows)

	// Put a tracked pin in the history
	p := s.TrackPin(must(s.Pin(point.History.At(0, 0))))
	defer s.UntrackPin(p)

	// Erase the entire history, we should be back to just our active set.
	s.EraseHistory(nil)
	expectEq(t, s.totalRows, s.rows)

	// Our pin should move to the first page
	expectEq(t, p.Node, s.pages.first)
	expectEq(t, p.Y, 0)
	expectEq(t, p.X, 0)

	// Its row was erased, so it should be garbage
	expect(t, p.Garbage)
}

// zig: terminal/PageList.zig: PageList eraseHistory marks pins in erased rows as garbage
func TestEraseHistoryMarksPinsInErasedRowsAsGarbage(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})

	// A few rows of history on the same page as the active area.
	for range 10 {
		s.Grow()
	}
	expectEq(t, s.totalRows, 34)

	history := s.TrackPin(must(s.Pin(point.History.At(0, 5))))
	defer s.UntrackPin(history)
	active := s.TrackPin(must(s.Pin(point.Active.At(0, 2))))
	defer s.UntrackPin(active)

	s.EraseHistory(nil)
	expectEq(t, s.totalRows, s.rows)

	// The history row is gone, the active row just moved up.
	expect(t, history.Garbage)
	expect(t, !active.Garbage)
	expectEq(t, must(s.PointFromPin(point.Screen, *active)), point.Screen.At(0, 2))
}

// zig: terminal/PageList.zig: PageList erase row with tracked pin shifts
func TestEraseRowWithTrackedPinShifts(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})

	// Put a tracked pin in the history
	p := s.TrackPin(must(s.Pin(point.Active.At(2, 4))))
	defer s.UntrackPin(p)

	// Erase only a few rows in our active
	s.EraseActive(3)
	expectEq(t, s.totalRows, s.rows)

	// Our pin should move to the first page
	expectEq(t, p.Node, s.pages.first)
	expectEq(t, p.Y, 0)
	expectEq(t, p.X, 2)
}

// zig: terminal/PageList.zig: PageList erase row with tracked pin is erased
func TestEraseRowWithTrackedPinIsErased(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})

	// Put a tracked pin in the history
	p := s.TrackPin(must(s.Pin(point.Active.At(2, 2))))
	defer s.UntrackPin(p)

	// Erase the entire history, we should be back to just our active set.
	s.EraseActive(3)
	expectEq(t, s.totalRows, s.rows)

	// Our pin should move to the first page
	expectEq(t, p.Node, s.pages.first)
	expectEq(t, p.Y, 0)
	expectEq(t, p.X, 0)
}

// zig: terminal/PageList.zig: PageList erase resets viewport to active if moves within active
func TestEraseResetsViewportToActiveIfMovesWithinActive(t *testing.T) {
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

	// Move our viewport to the top
	s.ScrollDeltaRow(-s.totalRows)
	expect(t, s.viewport == ViewportTop)

	// Erase the entire history, we should be back to just our active set.
	s.EraseHistory(nil)
	expect(t, s.viewport == ViewportActive)
}

// zig: terminal/PageList.zig: PageList erase resets viewport if inside erased page but not active
func TestEraseResetsViewportIfInsideErasedPageButNotActive(t *testing.T) {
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

	// Move our viewport to the top
	s.ScrollDeltaRow(-s.totalRows)
	expect(t, s.viewport == ViewportTop)

	// Erase the entire history, we should be back to just our active set.
	s.EraseHistory(new(point.History.At(0, 2)))
	expect(t, s.viewport == ViewportTop)
}

// zig: terminal/PageList.zig: PageList erase resets viewport to active if top is inside active
func TestEraseResetsViewportToActiveIfTopIsInsideActive(t *testing.T) {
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

	// Move our viewport to the top
	s.ScrollTop()

	// Erase the entire history, we should be back to just our active set.
	s.EraseHistory(nil)
	expect(t, s.viewport == ViewportActive)
}

// zig: terminal/PageList.zig: PageList erase active regrows automatically
func TestEraseActiveRegrowsAutomatically(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})
	expect(t, s.countRows() == s.rows)
	s.EraseActive(10)
	expect(t, s.countRows() == s.rows)
}

// zig: terminal/PageList.zig: PageList erase a one-row active
func TestEraseAOneRowActive(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 1})
	expectEq(t, s.countPages(), 1)

	// Write our letter
	pg := s.pages.first.Page()
	for y := range s.rows {
		rac := rowAndCell(pg, 0, y)
		*rac.cell = page.NewCell('A')
	}

	s.EraseActive(0)
	expectEq(t, s.totalRows, s.rows)

	// The row should be empty
	{
		get := must(s.GetCell(point.Active.At(0, 0)))
		expectEq(t, get.Cell.Codepoint(), 0)
	}
}

// zig: terminal/PageList.zig: PageList eraseRowBounded less than full row
func TestEraseRowBoundedLessThanFullRow(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 10})

	// Pins
	pTop := s.TrackPin(must(s.Pin(point.Active.At(0, 5))))
	defer s.UntrackPin(pTop)
	pBot := s.TrackPin(must(s.Pin(point.Active.At(0, 8))))
	defer s.UntrackPin(pBot)
	pOut := s.TrackPin(must(s.Pin(point.Active.At(0, 9))))
	defer s.UntrackPin(pOut)

	// Erase only a few rows in our active
	s.EraseRowBounded(point.Active.At(0, 5), 3)
	expectEq(t, s.countRows(), s.rows)

	// The erased rows should be dirty
	expect(t, isDirty(s, point.Active.At(0, 5)))
	expect(t, isDirty(s, point.Active.At(0, 6)))
	expect(t, isDirty(s, point.Active.At(0, 7)))

	expectEq(t, pTop.Node, s.pages.first)
	expectEq(t, pTop.Y, 4)
	expectEq(t, pTop.X, 0)

	expectEq(t, pBot.Node, s.pages.first)
	expectEq(t, pBot.Y, 7)
	expectEq(t, pBot.X, 0)

	expectEq(t, pOut.Node, s.pages.first)
	expectEq(t, pOut.Y, 9)
	expectEq(t, pOut.X, 0)
}

// zig: terminal/PageList.zig: PageList eraseRowBounded with pin at top
func TestEraseRowBoundedWithPinAtTop(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 10})

	// Pins
	pTop := s.TrackPin(must(s.Pin(point.Active.At(5, 0))))
	defer s.UntrackPin(pTop)

	// Erase only a few rows in our active
	s.EraseRowBounded(point.Active.At(0, 0), 3)
	expectEq(t, s.countRows(), s.rows)

	// The erased rows should be dirty
	expect(t, isDirty(s, point.Active.At(0, 0)))
	expect(t, isDirty(s, point.Active.At(0, 1)))
	expect(t, isDirty(s, point.Active.At(0, 2)))

	expectEq(t, pTop.Node, s.pages.first)
	expectEq(t, pTop.Y, 0)
	expectEq(t, pTop.X, 0)
}

// zig: terminal/PageList.zig: PageList eraseRowBounded full rows single page
func TestEraseRowBoundedFullRowsSinglePage(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 10})

	// Pins
	pIn := s.TrackPin(must(s.Pin(point.Active.At(0, 7))))
	defer s.UntrackPin(pIn)
	pOut := s.TrackPin(must(s.Pin(point.Active.At(0, 9))))
	defer s.UntrackPin(pOut)

	// Erase only a few rows in our active
	s.EraseRowBounded(point.Active.At(0, 5), 10)
	expectEq(t, s.countRows(), s.rows)

	// The erased rows should be dirty
	for y := 5; y < 10; y++ {
		expect(t, isDirty(s, point.Active.At(0, y)))
	}

	// Our pin should move to the first page
	expectEq(t, pIn.Node, s.pages.first)
	expectEq(t, pIn.Y, 6)
	expectEq(t, pIn.X, 0)

	expectEq(t, pOut.Node, s.pages.first)
	expectEq(t, pOut.Y, 8)
	expectEq(t, pOut.X, 0)
}

// zig: terminal/PageList.zig: PageList eraseRowBounded full rows two pages
func TestEraseRowBoundedFullRowsTwoPages(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 10})

	// Grow to two pages so our active area straddles
	{
		pg := s.pages.last.Page()
		pg.PauseIntegrityChecks(true)
		for range int(pg.Capacity().Rows) - int(pg.Size.Rows) {
			s.Grow()
		}
		pg.PauseIntegrityChecks(false)
		s.growRows(5)
		expectEq(t, s.countPages(), 2)
		expectEq(t, s.pages.last.Rows(), 5)
	}

	// Pins
	pFirst := s.TrackPin(must(s.Pin(point.Active.At(0, 4))))
	defer s.UntrackPin(pFirst)
	pFirstOut := s.TrackPin(must(s.Pin(point.Active.At(0, 3))))
	defer s.UntrackPin(pFirstOut)
	pIn := s.TrackPin(must(s.Pin(point.Active.At(0, 8))))
	defer s.UntrackPin(pIn)
	pOut := s.TrackPin(must(s.Pin(point.Active.At(0, 9))))
	defer s.UntrackPin(pOut)

	{
		expectEq(t, pFirst.Node, s.pages.last.prev)
		expectEq(t, pFirst.Y, pFirst.Node.Rows()-1)
		expectEq(t, pFirst.X, 0)

		expectEq(t, pFirstOut.Node, s.pages.last.prev)
		expectEq(t, pFirstOut.Y, pFirstOut.Node.Rows()-2)
		expectEq(t, pFirstOut.X, 0)

		expectEq(t, pIn.Node, s.pages.last)
		expectEq(t, pIn.Y, 3)
		expectEq(t, pIn.X, 0)

		expectEq(t, pOut.Node, s.pages.last)
		expectEq(t, pOut.Y, 4)
		expectEq(t, pOut.X, 0)
	}

	// Erase only a few rows in our active
	s.EraseRowBounded(point.Active.At(0, 4), 4)

	// The erased rows should be dirty
	for y := 4; y < 8; y++ {
		expect(t, isDirty(s, point.Active.At(0, y)))
	}

	// In page in first page is shifted
	expectEq(t, pFirst.Node, s.pages.last.prev)
	expectEq(t, pFirst.Y, pFirst.Node.Rows()-2)
	expectEq(t, pFirst.X, 0)

	// Out page in first page should not be shifted
	expectEq(t, pFirstOut.Node, s.pages.last.prev)
	expectEq(t, pFirstOut.Y, pFirstOut.Node.Rows()-2)
	expectEq(t, pFirstOut.X, 0)

	// In page is shifted
	expectEq(t, pIn.Node, s.pages.last)
	expectEq(t, pIn.Y, 2)
	expectEq(t, pIn.X, 0)

	// Out page is not shifted
	expectEq(t, pOut.Node, s.pages.last)
	expectEq(t, pOut.Y, 4)
	expectEq(t, pOut.X, 0)
}

// zig: terminal/PageList.zig: PageList eraseRow hyperlink-dense row crosses page boundary
func TestEraseRowHyperlinkDenseRowCrossesPageBoundary(t *testing.T) {
	// Regression test: when eraseRow shifts rows up across a page
	// boundary, the top row of the next page is cloned into the last
	// row of the previous page. If the previous page doesn't have
	// enough capacity for the managed memory of that row (hyperlinks,
	// styles, etc.) the error propagated out AFTER the previous page
	// had already been rotated and its tracked pins moved, leaving
	// the page list half-mutated.
	//
	// eraseRow must instead increase the destination page's capacity
	// and retry, the same way insertLines/deleteLines and
	// cursorScrollAbove handle their cross-page copies.
	s := newList(t, Options{Cols: 80, Rows: 10})

	// Grow to two pages so our active area straddles them: the first
	// page is exactly full and the second page holds the last 5 rows
	// of the active area.
	{
		pg := s.pages.last.Page()
		pg.PauseIntegrityChecks(true)
		for range int(pg.Capacity().Rows) - int(pg.Size.Rows) {
			s.Grow()
		}
		pg.PauseIntegrityChecks(false)
		s.growRows(5)
		expectEq(t, s.countPages(), 2)
		expectEq(t, s.pages.last.Rows(), 5)
	}

	// Mark each active row with a codepoint so we can verify the
	// shift afterwards. Row y gets codepoint '0' + y at x = 0.
	for y := range 10 {
		rowPin := must(s.Pin(point.Active.At(0, y)))
		*rowPin.rac().cell = page.NewCell(uint32('0' + y))
	}

	// Fill the top row of the second page (active y=5) with more
	// unique hyperlinks ('A' through 'J') than the first page's
	// default hyperlink capacity can hold. We must increase the
	// second page's capacity to even create such a row; the first
	// page keeps its default capacity.
	linkCount := 10
	for s.pages.last.Page().Hyperlinks.Cap() <= linkCount {
		noErr2(s.IncreaseCapacity(s.pages.last, HyperlinkBytes))
	}
	expect(t, s.pages.first.Page().Hyperlinks.Cap() < linkCount)
	{
		pg := s.pages.last.Page()
		for x := range linkCount {
			uri := fmt.Sprintf("http://example.com/%d", x)
			id := noErr2(pg.InsertHyperlink(page.Hyperlink{Implicit: uint32(x), URI: uri}))
			rac := rowAndCell(pg, x, 0)
			*rac.cell = page.NewCell(uint32('A' + x))
			noErr(t, pg.SetHyperlink(rac.row, rac.x, id))
			pg.Hyperlinks.Use(id)
		}
	}

	// Track a pin in the shifted region of the first page to verify
	// it survives the capacity change of its node.
	p := s.TrackPin(must(s.Pin(point.Active.At(3, 1))))
	defer s.UntrackPin(p)

	// Erase the first active row. The dense hyperlink row must cross
	// the page boundary into the first page, which requires growing
	// the first page's hyperlink capacity.
	s.EraseRow(point.Active.At(0, 0))

	// Every remaining row shifted up by one: the '0' marker row was
	// erased, the dense row moved up across the page boundary to
	// row 4, and the last row was cleared.
	expected := []uint32{'1', '2', '3', '4', 'A', '6', '7', '8', '9', 0}
	for y, cp := range expected {
		listCell := must(s.GetCell(point.Active.At(0, y)))
		expectEq(t, listCell.Cell.Codepoint(), cp)
	}

	// Every cell of the dense row must still resolve to a real
	// hyperlink entry with the correct URI. A half-applied erase
	// leaves cells whose hyperlink flag is set but that have no map
	// entry, which aborts in clearCells later.
	for x := range linkCount {
		listCell := must(s.GetCell(point.Active.At(x, 4)))
		expect(t, listCell.Cell.Hyperlink())
		pg := listCell.Node.Page()
		id := must(pg.LookupHyperlink(listCell.Row, listCell.X))
		uri := fmt.Sprintf("http://example.com/%d", x)
		expectEq(t, pg.Hyperlink(id).URI, uri)
	}

	// All pages must pass integrity checks.
	nodeIt := s.pages.first
	for node := nodeIt; node != nil; node = node.next {
		node.Page().AssertIntegrity()
	}
	expectEq(t, p.Node, s.pages.first)
	pPt := must(s.PointFromPin(point.Active, *p))
	expectEq(t, pPt.X, 3)
	expectEq(t, pPt.Y, 0)
}

// zig: terminal/PageList.zig: PageList eraseRowBounded hyperlink-dense row crosses page boundary
func TestEraseRowBoundedHyperlinkDenseRowCrossesPageBoundary(t *testing.T) {
	// Same as the eraseRow variant above but for eraseRowBounded,
	// which has the same rotate-then-clone structure and had the
	// same bug: a cross-page row clone failure propagated out after
	// the first page had already been rotated.
	s := newList(t, Options{Cols: 80, Rows: 10})

	// Grow to two pages so our active area straddles them: the first
	// page is exactly full and the second page holds the last 5 rows
	// of the active area.
	{
		pg := s.pages.last.Page()
		pg.PauseIntegrityChecks(true)
		for range int(pg.Capacity().Rows) - int(pg.Size.Rows) {
			s.Grow()
		}
		pg.PauseIntegrityChecks(false)
		s.growRows(5)
		expectEq(t, s.countPages(), 2)
		expectEq(t, s.pages.last.Rows(), 5)
	}

	// Mark each active row with a codepoint so we can verify the
	// shift afterwards. Row y gets codepoint '0' + y at x = 0.
	for y := range 10 {
		rowPin := must(s.Pin(point.Active.At(0, y)))
		*rowPin.rac().cell = page.NewCell(uint32('0' + y))
	}

	// Fill the top row of the second page (active y=5) with more
	// unique hyperlinks ('A' through 'J') than the first page's
	// default hyperlink capacity can hold. We must increase the
	// second page's capacity to even create such a row; the first
	// page keeps its default capacity.
	linkCount := 10
	for s.pages.last.Page().Hyperlinks.Cap() <= linkCount {
		noErr2(s.IncreaseCapacity(s.pages.last, HyperlinkBytes))
	}
	expect(t, s.pages.first.Page().Hyperlinks.Cap() < linkCount)
	{
		pg := s.pages.last.Page()
		for x := range linkCount {
			uri := fmt.Sprintf("http://example.com/%d", x)
			id := noErr2(pg.InsertHyperlink(page.Hyperlink{Implicit: uint32(x), URI: uri}))
			rac := rowAndCell(pg, x, 0)
			*rac.cell = page.NewCell(uint32('A' + x))
			noErr(t, pg.SetHyperlink(rac.row, rac.x, id))
			pg.Hyperlinks.Use(id)
		}
	}

	// Erase the first active row with a limit that extends into the
	// second page (5 rows remain in the first page, so a limit of 6
	// forces the cross-page path). The dense hyperlink row must cross
	// the page boundary into the first page.
	s.EraseRowBounded(point.Active.At(0, 0), 6)

	// Rows within the limit shifted up by one: the '0' marker row was
	// erased, the dense row moved up across the page boundary to
	// row 4, row 6 is the new blank row, and rows past the limit are
	// unchanged.
	expected := []uint32{'1', '2', '3', '4', 'A', '6', 0, '7', '8', '9'}
	for y, cp := range expected {
		listCell := must(s.GetCell(point.Active.At(0, y)))
		expectEq(t, listCell.Cell.Codepoint(), cp)
	}

	// Every cell of the dense row must still resolve to a real
	// hyperlink entry with the correct URI. A half-applied erase
	// leaves cells whose hyperlink flag is set but that have no map
	// entry, which aborts in clearCells later.
	for x := range linkCount {
		listCell := must(s.GetCell(point.Active.At(x, 4)))
		expect(t, listCell.Cell.Hyperlink())
		pg := listCell.Node.Page()
		id := must(pg.LookupHyperlink(listCell.Row, listCell.X))
		uri := fmt.Sprintf("http://example.com/%d", x)
		expectEq(t, pg.Hyperlink(id).URI, uri)
	}

	// All pages must pass integrity checks.
	nodeIt := s.pages.first
	for node := nodeIt; node != nil; node = node.next {
		node.Page().AssertIntegrity()
	}
}

// zig: terminal/PageList.zig: PageList clone
func TestClone(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})
	expectEq(t, s.countRows(), s.rows)

	s2 := cloneList(t, s, CloneOptions{Top: point.Screen.At(0, 0)})
	expectEq(t, s2.countRows(), s.rows)
}

// zig: terminal/PageList.zig: PageList clone partial trimmed right
func TestClonePartialTrimmedRight(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 20})
	expectEq(t, s.countRows(), s.rows)
	s.growRows(30)

	s2 := cloneList(t, s, CloneOptions{Top: point.Screen.At(0, 0), Bottom: new(point.Screen.At(0, 39))})
	expectEq(t, s2.countRows(), 40)
}

// zig: terminal/PageList.zig: PageList clone partial trimmed left
func TestClonePartialTrimmedLeft(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 20})
	expectEq(t, s.countRows(), s.rows)
	s.growRows(30)

	s2 := cloneList(t, s, CloneOptions{Top: point.Screen.At(0, 10)})
	expectEq(t, s2.countRows(), 40)
}

// zig: terminal/PageList.zig: PageList clone partial trimmed left reclaims styles
func TestClonePartialTrimmedLeftReclaimsStyles(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 20})
	expectEq(t, s.countRows(), s.rows)
	s.growRows(30)

	// Style the rows we're trimming
	{
		expect(t, s.pages.first == s.pages.last)
		pg := s.pages.first.Page()

		style := page.Style{Flags: page.Bold}
		styleId := noErr2(pg.Styles.Add(style))

		it := s.RowIterator(LeftUp, point.Screen.At(0, 0), new(point.Screen.At(0, 9)))
		for p, ok := it.Next(); ok; p, ok = it.Next() {
			rac := p.rac()
			rac.row.SetStyled(true)
			*rac.cell = cellOf{cp: 'A', style: styleId}.cell()
			pg.Styles.Use(styleId)
		}
		pg.Styles.Release(styleId)

		// Expect to have one style
		expectEq(t, pg.Styles.Count(), 1)
	}

	s2 := cloneList(t, s, CloneOptions{Top: point.Screen.At(0, 10)})
	expectEq(t, s2.countRows(), 40)

	{
		expect(t, s2.pages.first == s2.pages.last)
		pg := s2.pages.first.Page()
		expectEq(t, pg.Styles.Count(), 0)
	}
}

// zig: terminal/PageList.zig: PageList clone partial trimmed both
func TestClonePartialTrimmedBoth(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 20})
	expectEq(t, s.countRows(), s.rows)
	s.growRows(30)

	s2 := cloneList(t, s, CloneOptions{Top: point.Screen.At(0, 10), Bottom: new(point.Screen.At(0, 35))})
	expectEq(t, s2.countRows(), 26)
}

// zig: terminal/PageList.zig: PageList clone less than active
func TestCloneLessThanActive(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})
	expectEq(t, s.countRows(), s.rows)

	s2 := cloneList(t, s, CloneOptions{Top: point.Active.At(0, 5)})
	expectEq(t, s2.countRows(), s.rows)
}

// zig: terminal/PageList.zig: PageList clone less than active on a narrower page
func TestCloneLessThanActiveOnANarrowerPage(t *testing.T) {
	// The list has 4 columns, but its page has only 2. When the
	// clone adds blank rows, it must clear only 2 columns per row.
	s := pagesOf(t, 4, 3, page.NewCapacity(2, 3))

	s2 := cloneList(t, s, CloneOptions{Top: point.Active.At(0, 2)})
	expectEq(t, s2.countRows(), s.rows)
}

// zig: terminal/PageList.zig: PageList clone remap tracked pin
func TestCloneRemapTrackedPin(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})
	expectEq(t, s.countRows(), s.rows)

	// Put a tracked pin in the screen
	p := s.TrackPin(must(s.Pin(point.Active.At(0, 6))))
	defer s.UntrackPin(p)

	pinRemap := map[*Pin]*Pin{}
	s2 := cloneList(t, s, CloneOptions{Top: point.Active.At(0, 5), TrackedPins: pinRemap})

	// We should be able to find our tracked pin
	p2 := pinRemap[p]
	expectEq(t, must(s2.PointFromPin(point.Active, *p2)), point.Active.At(0, 1))
}

// zig: terminal/PageList.zig: PageList clone remap tracked pin not in cloned area
func TestCloneRemapTrackedPinNotInClonedArea(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})
	expectEq(t, s.countRows(), s.rows)

	// Put a tracked pin in the screen
	p := s.TrackPin(must(s.Pin(point.Active.At(0, 3))))
	defer s.UntrackPin(p)

	pinRemap := map[*Pin]*Pin{}
	cloneList(t, s, CloneOptions{Top: point.Active.At(0, 5), TrackedPins: pinRemap})

	// We should be able to find our tracked pin
	expect(t, pinRemap[p] == nil)
}

// zig: terminal/PageList.zig: PageList clone full dirty
func TestCloneFullDirty(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})
	expectEq(t, s.countRows(), s.rows)

	// Mark a row as dirty
	markDirty(s, point.Active.At(0, 0))
	markDirty(s, point.Active.At(0, 12))
	markDirty(s, point.Active.At(0, 23))

	s2 := cloneList(t, s, CloneOptions{Top: point.Screen.At(0, 0)})
	expectEq(t, s2.countRows(), s.rows)

	// Should still be dirty
	expect(t, isDirty(s2, point.Active.At(0, 0)))
	expect(t, !isDirty(s2, point.Active.At(0, 1)))
	expect(t, isDirty(s2, point.Active.At(0, 12)))
	expect(t, !isDirty(s2, point.Active.At(0, 14)))
	expect(t, isDirty(s2, point.Active.At(0, 23)))
}
