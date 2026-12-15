// Ported from Ghostty src/terminal/PageList.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package pagelist

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/color"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/page"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/point"
)

// zig: terminal/PageList.zig: PageList resize reflow from max cols to narrow
func TestResizeReflowFromMaxColsToNarrow(t *testing.T) {
	// A max-width page is large enough that narrowing it to 2 columns
	// frees memory for more rows than a page can hold. The resize must
	// cap the row count instead of overflowing it.
	s := newList(t, Options{Cols: math.MaxUint16, Rows: 1, MaxSize: new(0)})

	s.Resize(Resize{Cols: 2})
	expectEq(t, s.cols, 2)
	s.AssertIntegrity()
}

// zig: terminal/PageList.zig: PageList resize reflow more cols no wrapped rows
func TestResizeReflowMoreColsNoWrappedRows(t *testing.T) {
	s := newList(t, Options{Cols: 5, Rows: 3, MaxSize: new(0)})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()
	for y := range s.rows {
		for x := range s.cols {
			rac := rowAndCell(pg, x, y)
			*rac.cell = page.NewCell('A')
		}
	}

	// Resize
	s.Resize(Resize{Cols: 10})
	expectEq(t, s.cols, 10)
	expectEq(t, s.countRows(), 3)

	it := s.RowIterator(RightDown, point.Screen.At(0, 0), nil)
	for offset, ok := it.Next(); ok; offset, ok = it.Next() {
		rac := offset.rac()
		cells := offset.Node.Page().Cells(rac.row)
		expectEq(t, len(cells), 10)
		expectEq(t, cells[0].Codepoint(), 'A')
	}
}

// zig: terminal/PageList.zig: PageList resize reflow more cols wrapped rows
func TestResizeReflowMoreColsWrappedRows(t *testing.T) {
	s := newList(t, Options{Cols: 2, Rows: 4, MaxSize: new(0)})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()
	for y := range s.rows {
		if y%2 == 0 {
			rac := rowAndCell(pg, 0, y)
			rac.row.SetWrap(true)
		} else {
			rac := rowAndCell(pg, 0, y)
			rac.row.SetWrapContinuation(true)
		}

		for x := range s.cols {
			rac := rowAndCell(pg, x, y)
			*rac.cell = page.NewCell('A')
		}
	}

	// Resize
	s.Resize(Resize{Cols: 4})
	expectEq(t, s.cols, 4)
	expectEq(t, s.countRows(), 4)

	// Active should still be on top
	{
		pt := must(s.GetCell(point.Active.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 0))
	}

	it := s.RowIterator(RightDown, point.Screen.At(0, 0), nil)
	{
		// First row should be unwrapped
		offset := must(it.Next())
		rac := offset.rac()
		cells := offset.Node.Page().Cells(rac.row)
		expect(t, !rac.row.Wrap())
		expectEq(t, len(cells), 4)
		expectEq(t, cells[0].Codepoint(), 'A')
		expectEq(t, cells[2].Codepoint(), 'A')
	}
}

// zig: terminal/PageList.zig: PageList resize reflow invalidates viewport offset cache
func TestResizeReflowInvalidatesViewportOffsetCache(t *testing.T) {
	s := newList(t, Options{Cols: 2, Rows: 4})
	s.growRows(20)

	pg := s.pages.last.Page()
	for y := range s.rows {
		if y%2 == 0 {
			rac := rowAndCell(pg, 0, y)
			rac.row.SetWrap(true)
		} else {
			rac := rowAndCell(pg, 0, y)
			rac.row.SetWrapContinuation(true)
		}

		for x := range s.cols {
			rac := rowAndCell(pg, x, y)
			*rac.cell = page.NewCell('A')
		}
	}

	// Scroll to a pinned viewport in history
	pinY := 10
	s.ScrollPin(must(s.Pin(point.Screen.At(0, pinY))))
	expect(t, s.viewport == ViewportPin)
	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.totalRows, Offset: pinY, Len: s.rows})

	// Resize with reflow - unwrapping rows changes total_rows
	s.Resize(Resize{Cols: 4})
	expectEq(t, s.cols, 4)

	// Verify scrollbar cache was invalidated during reflow
	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.totalRows, Offset: 5, Len: s.rows})
}

// zig: terminal/PageList.zig: PageList resize reflow more cols creates multiple pages
func TestResizeReflowMoreColsCreatesMultiplePages(t *testing.T) {
	// We want a wide viewport so our row limit is rather small. This will
	// force the reflow below to create multiple pages, which we assert.
	c := must(page.StdCapacity.AdjustCols(uint16(colsForFewerRows(100, 100))))

	s := newList(t, Options{Cols: int(c.Cols), Rows: int(c.Rows)})

	// Wrap every other row so every line is wrapped for reflow
	{
		expect(t, s.pages.first == s.pages.last)
		pg := s.pages.first.Page()
		for y := range s.rows {
			if y%2 == 0 {
				rac := rowAndCell(pg, 0, y)
				rac.row.SetWrap(true)
			} else {
				rac := rowAndCell(pg, 0, y)
				rac.row.SetWrapContinuation(true)
			}

			rac := rowAndCell(pg, 0, y)
			*rac.cell = page.NewCell('A')
		}
	}

	// Resize
	newcap := must(c.AdjustCols(uint16(int(c.Cols) + 100)))
	expect(t, int(newcap.Rows) < int(c.Rows))
	s.Resize(Resize{Cols: int(newcap.Cols)})
	expectEq(t, s.cols, int(newcap.Cols))
	expectEq(t, s.countRows(), int(c.Rows))

	{
		count := 0
		it := s.pages.first
		for pg := it; pg != nil; pg = pg.next {
			count++

			// All pages should have the new capacity
			expectEq(t, int(pg.Capacity().Cols), int(newcap.Cols))
			expectEq(t, int(pg.Capacity().Rows), int(newcap.Rows))
		}
		expect(t, count > 1)
	}
}

// zig: terminal/PageList.zig: PageList resize reflow more cols wrap across page boundary
func TestResizeReflowMoreColsWrapAcrossPageBoundary(t *testing.T) {
	s := newList(t, Options{Cols: 2, Rows: 10, MaxSize: new(0)})
	expectEq(t, s.countPages(), 1)

	// Grow to the capacity of the first page.
	{
		pg := s.pages.first.Page()
		pg.PauseIntegrityChecks(true)
		for range int(pg.Capacity().Rows) - (int(pg.Size.Rows)) {
			s.Grow()
		}
		pg.PauseIntegrityChecks(false)
		expectEq(t, s.countPages(), 1)
		s.growRows(1)
		expectEq(t, s.countPages(), 2)
	}

	// At this point, we have some rows on the first page, and some on the second.
	// We can now wrap across the boundary condition.
	{
		pg := s.pages.first.Page()
		y := int(pg.Size.Rows) - 1
		{
			rac := rowAndCell(pg, 0, y)
			rac.row.SetWrap(true)
		}
		for x := range s.cols {
			rac := rowAndCell(pg, x, y)
			*rac.cell = page.NewCell(uint32(x))
		}
	}
	{
		page2 := s.pages.last.Page()
		y := 0
		{
			rac := rowAndCell(page2, 0, y)
			rac.row.SetWrapContinuation(true)
		}
		for x := range s.cols {
			rac := rowAndCell(page2, x, y)
			*rac.cell = page.NewCell(uint32(x))
		}
	}

	// PageList.diagram ->
	//
	//       +--+ = PAGE 0
	//   ... :  :
	//      +-----+ ACTIVE
	// 15744 |  | | 0
	// 15745 |  | | 1
	// 15746 |  | | 2
	// 15747 |  | | 3
	// 15748 |  | | 4
	// 15749 |  | | 5
	// 15750 |  | | 6
	// 15751 |  | | 7
	// 15752 |01… | 8
	//       +--+ :
	//       +--+ : = PAGE 1
	//     0 …01| | 9
	//       +--+ :
	//      +-----+

	// We expect one fewer rows since we unwrapped a row.
	endRows := s.countRows() - 1

	// Resize
	s.Resize(Resize{Cols: 4})
	expectEq(t, s.cols, 4)
	expectEq(t, s.countRows(), endRows)

	// PageList.diagram ->
	//
	//	    +----+ = PAGE 0
	//	... :    :
	//	    +----+
	//	    +----+ = PAGE 1
	//	... :    :
	//	   +-------+ ACTIVE
	//
	// 6272 |    | | 0
	// 6273 |    | | 1
	// 6274 |    | | 2
	// 6275 |    | | 3
	// 6276 |    | | 4
	// 6277 |    | | 5
	// 6278 |    | | 6
	// 6279 |    | | 7
	// 6280 |    | | 8
	// 6281 |0101| | 9
	//
	//	 +----+ :
	//	+-------+
	{
		// PAGE 1 ROW 6280, ACTIVE 8
		p := must(s.Pin(point.Active.At(0, 8)))
		row := p.rac().row
		expect(t, !row.Wrap())
		expect(t, !row.WrapContinuation())

		cells := p.Cells()
		expect(t, !cells[0].HasText())
		expect(t, !cells[1].HasText())
		expect(t, !cells[2].HasText())
		expect(t, !cells[3].HasText())
	}
	{
		// PAGE 1 ROW 6281, ACTIVE 9
		p := must(s.Pin(point.Active.At(0, 9)))
		row := p.rac().row
		expect(t, !row.Wrap())
		expect(t, !row.WrapContinuation())

		cells := p.Cells()
		expectEq(t, cells[0].Codepoint(), 0)
		expectEq(t, cells[1].Codepoint(), 1)
		expectEq(t, cells[2].Codepoint(), 0)
		expectEq(t, cells[3].Codepoint(), 1)
	}
}

// zig: terminal/PageList.zig: PageList resize reflow more cols wrap across page boundary cursor in second page
func TestResizeReflowMoreColsWrapAcrossPageBoundaryCursorInSecondPage(t *testing.T) {
	s := newList(t, Options{Cols: 2, Rows: 10, MaxSize: new(0)})
	expectEq(t, s.countPages(), 1)

	// Grow to the capacity of the first page.
	{
		pg := s.pages.first.Page()
		pg.PauseIntegrityChecks(true)
		for range int(pg.Capacity().Rows) - (int(pg.Size.Rows)) {
			s.Grow()
		}
		pg.PauseIntegrityChecks(false)
		expectEq(t, s.countPages(), 1)
		s.growRows(1)
		expectEq(t, s.countPages(), 2)
	}

	// At this point, we have some rows on the first page, and some on the second.
	// We can now wrap across the boundary condition.
	{
		pg := s.pages.first.Page()
		y := int(pg.Size.Rows) - 1
		{
			rac := rowAndCell(pg, 0, y)
			rac.row.SetWrap(true)
		}
		for x := range s.cols {
			rac := rowAndCell(pg, x, y)
			*rac.cell = page.NewCell(uint32(x))
		}
	}
	{
		page2 := s.pages.last.Page()
		y := 0
		{
			rac := rowAndCell(page2, 0, y)
			rac.row.SetWrapContinuation(true)
		}
		for x := range s.cols {
			rac := rowAndCell(page2, x, y)
			*rac.cell = page.NewCell(uint32(x))
		}
	}

	// Put a tracked pin in wrapped row on the last page
	p := s.TrackPin(must(s.Pin(point.Active.At(1, 9))))
	defer s.UntrackPin(p)
	expect(t, p.Node == s.pages.last)

	// We expect one fewer rows since we unwrapped a row.
	endRows := s.countRows() - 1

	// Resize
	s.Resize(Resize{Cols: 4})
	expectEq(t, s.cols, 4)
	expectEq(t, s.countRows(), endRows)

	// Our cursor should move to the first row
	expectEq(t, must(s.PointFromPin(point.Active, *p)), point.Active.At(3, 9))

	{
		p2 := must(s.Pin(point.Active.At(0, 9)))
		row := p2.rac().row
		expect(t, !row.Wrap())

		cells := p2.Cells()
		expectEq(t, cells[0].Codepoint(), 0)
		expectEq(t, cells[1].Codepoint(), 1)
		expectEq(t, cells[2].Codepoint(), 0)
		expectEq(t, cells[3].Codepoint(), 1)
	}
}

// zig: terminal/PageList.zig: PageList resize reflow less cols wrap across page boundary cursor in second page
func TestResizeReflowLessColsWrapAcrossPageBoundaryCursorInSecondPage(t *testing.T) {
	s := newList(t, Options{Cols: 5, Rows: 10})
	expectEq(t, s.countPages(), 1)

	// Grow to the capacity of the first page.
	{
		pg := s.pages.first.Page()
		pg.PauseIntegrityChecks(true)
		for range int(pg.Capacity().Rows) - (int(pg.Size.Rows)) {
			s.Grow()
		}
		pg.PauseIntegrityChecks(false)
		expectEq(t, s.countPages(), 1)
		s.growRows(5)
		expectEq(t, s.countPages(), 2)
	}

	// At this point, we have some rows on the first page, and some on the second.
	// We can now wrap across the boundary condition.
	{
		pg := s.pages.first.Page()
		y := int(pg.Size.Rows) - 1
		{
			rac := rowAndCell(pg, 0, y)
			rac.row.SetWrap(true)
		}
		for x := range s.cols {
			rac := rowAndCell(pg, x, y)
			*rac.cell = page.NewCell(uint32(x))
		}
	}
	{
		page2 := s.pages.last.Page()
		y := 0
		{
			rac := rowAndCell(page2, 0, y)
			rac.row.SetWrapContinuation(true)
		}
		for x := range s.cols {
			rac := rowAndCell(page2, x, y)
			*rac.cell = page.NewCell(uint32(x))
		}
	}

	// Put a tracked pin in wrapped row on the last page
	p := s.TrackPin(must(s.Pin(point.Active.At(2, 5))))
	defer s.UntrackPin(p)
	expect(t, p.Node == s.pages.last)
	expect(t, p.Y == 0)

	// PageList.diagram ->
	//
	//      +-----+ = PAGE 0
	//  ... :     :
	//     +--------+ ACTIVE
	// 7892 |     | | 0
	// 7893 |     | | 1
	// 7894 |     | | 2
	// 7895 |     | | 3
	// 7896 |01234… | 4
	//      +-----+ :
	//      +-----+ : = PAGE 1
	//    0 …01234| | 5
	//      :  ^  : : = PIN 0
	//    1 |     | | 6
	//    2 |     | | 7
	//    3 |     | | 8
	//    4 |     | | 9
	//      +-----+ :
	//     +--------+

	// Resize
	s.Resize(Resize{Cols: 4, Cursor: &ResizeCursor{X: 2, Y: 5}})
	expectEq(t, s.cols, 4)

	// PageList.diagram ->
	//
	//      +----+ = PAGE 0
	//  ... :    :
	//     +-------+ ACTIVE
	// 7892 |    | | 0
	// 7893 |    | | 1
	// 7894 |    | | 2
	// 7895 |    | | 3
	// 7896 |0123… | 4
	// 7897 …4012… | 5
	//      :   ^: : = PIN 0
	// 7898 …3400| | 6
	// 7899 |    | | 7
	// 7900 |    | | 8
	// 7901 |    | | 9
	//      +----+ :
	//     +-------+

	// Our cursor should remain on the same cell
	expectEq(t, must(s.PointFromPin(point.Active, *p)), point.Active.At(3, 5))

	{
		// PAGE 0 ROW 7895, ACTIVE 3
		p2 := must(s.Pin(point.Active.At(0, 3)))
		row := p2.rac().row
		expect(t, !row.Wrap())
		expect(t, !row.WrapContinuation())

		cells := p2.Cells()
		expect(t, !cells[0].HasText())
		expect(t, !cells[1].HasText())
		expect(t, !cells[2].HasText())
		expect(t, !cells[3].HasText())
	}
	{
		// PAGE 0 ROW 7896, ACTIVE 4
		p2 := must(s.Pin(point.Active.At(0, 4)))
		row := p2.rac().row
		expect(t, row.Wrap())
		expect(t, !row.WrapContinuation())

		cells := p2.Cells()
		expectEq(t, cells[0].Codepoint(), 0)
		expectEq(t, cells[1].Codepoint(), 1)
		expectEq(t, cells[2].Codepoint(), 2)
		expectEq(t, cells[3].Codepoint(), 3)
	}
	{
		// PAGE 0 ROW 7897, ACTIVE 5
		p2 := must(s.Pin(point.Active.At(0, 5)))
		row := p2.rac().row
		expect(t, row.Wrap())
		expect(t, row.WrapContinuation())

		cells := p2.Cells()
		expectEq(t, cells[0].Codepoint(), 4)
		expectEq(t, cells[1].Codepoint(), 0)
		expectEq(t, cells[2].Codepoint(), 1)
		expectEq(t, cells[3].Codepoint(), 2)
	}
	{
		// PAGE 0 ROW 7898, ACTIVE 6
		p2 := must(s.Pin(point.Active.At(0, 6)))
		row := p2.rac().row
		expect(t, !row.Wrap())
		expect(t, row.WrapContinuation())

		cells := p2.Cells()
		expectEq(t, cells[0].Codepoint(), 3)
		expectEq(t, cells[1].Codepoint(), 4)
	}
	{
		// PAGE 0 ROW 7899, ACTIVE 7
		p2 := must(s.Pin(point.Active.At(0, 7)))
		row := p2.rac().row
		expect(t, !row.Wrap())
		expect(t, !row.WrapContinuation())

		cells := p2.Cells()
		expect(t, !cells[0].HasText())
		expect(t, !cells[1].HasText())
		expect(t, !cells[2].HasText())
		expect(t, !cells[3].HasText())
	}
}

// zig: terminal/PageList.zig: PageList resize reflow more cols cursor in wrapped row
func TestResizeReflowMoreColsCursorInWrappedRow(t *testing.T) {
	s := newList(t, Options{Cols: 2, Rows: 4, MaxSize: new(0)})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()
	{
		{
			rac := rowAndCell(pg, 0, 0)
			rac.row.SetWrap(true)
		}
		for x := range s.cols {
			rac := rowAndCell(pg, x, 0)
			*rac.cell = page.NewCell(uint32(x))
		}
	}
	{
		{
			rac := rowAndCell(pg, 0, 1)
			rac.row.SetWrapContinuation(true)
		}
		for x := range s.cols {
			rac := rowAndCell(pg, x, 1)
			*rac.cell = page.NewCell(uint32(x))
		}
	}

	// Put a tracked pin in the history
	p := s.TrackPin(must(s.Pin(point.Active.At(1, 1))))
	defer s.UntrackPin(p)

	// Resize
	s.Resize(Resize{Cols: 4})
	expectEq(t, s.cols, 4)
	expectEq(t, s.countRows(), 4)

	// Our cursor should move to the first row
	expectEq(t, must(s.PointFromPin(point.Active, *p)), point.Active.At(3, 0))
}

// zig: terminal/PageList.zig: PageList resize reflow more cols cursor in not wrapped row
func TestResizeReflowMoreColsCursorInNotWrappedRow(t *testing.T) {
	s := newList(t, Options{Cols: 2, Rows: 4, MaxSize: new(0)})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()
	{
		{
			rac := rowAndCell(pg, 0, 0)
			rac.row.SetWrap(true)
		}
		for x := range s.cols {
			rac := rowAndCell(pg, x, 0)
			*rac.cell = page.NewCell(uint32(x))
		}
	}
	{
		{
			rac := rowAndCell(pg, 0, 1)
			rac.row.SetWrapContinuation(true)
		}
		for x := range s.cols {
			rac := rowAndCell(pg, x, 1)
			*rac.cell = page.NewCell(uint32(x))
		}
	}

	// Put a tracked pin in the history
	p := s.TrackPin(must(s.Pin(point.Active.At(1, 0))))
	defer s.UntrackPin(p)

	// Resize
	s.Resize(Resize{Cols: 4})
	expectEq(t, s.cols, 4)
	expectEq(t, s.countRows(), 4)

	// Our cursor should move to the first row
	expectEq(t, must(s.PointFromPin(point.Active, *p)), point.Active.At(1, 0))
}

// zig: terminal/PageList.zig: PageList resize reflow more cols cursor in wrapped row that isn't unwrapped
func TestResizeReflowMoreColsCursorInWrappedRowThatIsnTUnwrapped(t *testing.T) {
	s := newList(t, Options{Cols: 2, Rows: 4, MaxSize: new(0)})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()
	{
		{
			rac := rowAndCell(pg, 0, 0)
			rac.row.SetWrap(true)
		}
		for x := range s.cols {
			rac := rowAndCell(pg, x, 0)
			*rac.cell = page.NewCell(uint32(x))
		}
	}
	{
		{
			rac := rowAndCell(pg, 0, 1)
			rac.row.SetWrap(true)
			rac.row.SetWrapContinuation(true)
		}
		for x := range s.cols {
			rac := rowAndCell(pg, x, 1)
			*rac.cell = page.NewCell(uint32(x))
		}
	}
	{
		{
			rac := rowAndCell(pg, 0, 2)
			rac.row.SetWrapContinuation(true)
		}
		for x := range s.cols {
			rac := rowAndCell(pg, x, 2)
			*rac.cell = page.NewCell(uint32(x))
		}
	}

	// Put a tracked pin in the history
	p := s.TrackPin(must(s.Pin(point.Active.At(1, 2))))
	defer s.UntrackPin(p)

	// Resize
	s.Resize(Resize{Cols: 4})
	expectEq(t, s.cols, 4)
	expectEq(t, s.countRows(), 4)

	// Our cursor should move to the first row
	expectEq(t, must(s.PointFromPin(point.Active, *p)), point.Active.At(1, 1))
}

// zig: terminal/PageList.zig: PageList resize reflow more cols no reflow preserves semantic prompt
func TestResizeReflowMoreColsNoReflowPreservesSemanticPrompt(t *testing.T) {
	s := newList(t, Options{Cols: 2, Rows: 4, MaxSize: new(0)})
	{
		expect(t, s.pages.first == s.pages.last)
		pg := s.pages.first.Page()
		rac := rowAndCell(pg, 0, 1)
		rac.row.SetSemanticPrompt(page.PromptPrimary)
	}

	// Resize
	s.Resize(Resize{Cols: 4})
	expectEq(t, s.cols, 4)
	expectEq(t, s.countRows(), 4)

	{
		expect(t, s.pages.first == s.pages.last)
		pg := s.pages.first.Page()
		rac := rowAndCell(pg, 0, 1)
		expect(t, rac.row.SemanticPrompt() == page.PromptPrimary)
	}
}

// zig: terminal/PageList.zig: PageList resize reflow exceeds hyperlink memory forcing capacity increase
func TestResizeReflowExceedsHyperlinkMemoryForcingCapacityIncrease(t *testing.T) {
	s := newList(t, Options{Cols: 2, Rows: 10, MaxSize: new(0)})
	expectEq(t, s.countPages(), 1)

	// Grow to the capacity of the first page and add
	// one more row so that we have two pages total.
	{
		pg := s.pages.first.Page()
		pg.PauseIntegrityChecks(true)
		for range int(pg.Capacity().Rows) - (int(pg.Size.Rows)) {
			s.Grow()
		}
		pg.PauseIntegrityChecks(false)
		expectEq(t, s.countPages(), 1)
		s.growRows(1)
		expectEq(t, s.countPages(), 2)

		// We now have two pages.
		expect(t, s.pages.first != s.pages.last)
		expectEq(t, s.pages.first.next, s.pages.last)
	}

	// We use almost all string alloc capacity with a hyperlink in the final
	// row of the first page, and do the same on the first row of the second
	// page. We also mark the row as wrapped so that when we resize with more
	// cols the row unwraps and we have a single row that requires almost two
	// times the base string alloc capacity.
	//
	// This forces the reflow to increase capacity.
	//
	//  +--+ = PAGE 0
	//  :  :
	//  | X… <- where X is hyperlinked with almost all string cap.
	//  +--+
	//  +--+ = PAGE 1
	//  …X | <- X here also almost hits string cap with a hyperlink.
	//  +--+

	// Almost hit string alloc cap in bottom right of first page.
	// Mark the final row as wrapped.
	{
		pg := s.pages.first.Page()
		uri := strings.Repeat("a", int(page.NewCapacity(0, 0).StringBytes)-1)
		id := noErr2(pg.InsertHyperlink(page.Hyperlink{Implicit: uint32(0), URI: uri}))
		rac := rowAndCell(pg, int(pg.Size.Cols)-1, int(pg.Size.Rows)-1)
		rac.row.SetWrap(true)
		*rac.cell = page.NewCell('X')
		noErr(t, pg.SetHyperlink(rac.row, rac.x, id))
		expectErr(t, errOf(pg.InsertHyperlink(page.Hyperlink{Implicit: uint32(1), URI: "AAAAAAAAAAAAAAAAAAAAAAAAAA"})), page.ErrStringAllocOutOfMemory)
	}

	// Almost hit string alloc cap in top left of second page.
	// Mark the first row as a wrap continuation.
	{
		pg := s.pages.last.Page()
		uri := strings.Repeat("a", int(page.NewCapacity(0, 0).StringBytes)-1)
		id := noErr2(pg.InsertHyperlink(page.Hyperlink{Implicit: uint32(1), URI: uri}))
		rac := rowAndCell(pg, 0, 0)
		rac.row.SetWrapContinuation(true)
		*rac.cell = page.NewCell('X')
		noErr(t, pg.SetHyperlink(rac.row, rac.x, id))
		expectErr(t, errOf(pg.InsertHyperlink(page.Hyperlink{Implicit: uint32(2), URI: "AAAAAAAAAAAAAAAAAAAAAAAAAA"})), page.ErrStringAllocOutOfMemory)
	}

	// Resize to 1 column wider, unwrapping the row.
	s.Resize(Resize{Cols: s.cols + 1})
}

// zig: terminal/PageList.zig: PageList resize reflow hyperlink dupe string alloc chunk rounding
func TestResizeReflowHyperlinkDupeStringAllocChunkRounding(t *testing.T) {
	s := newList(t, Options{Cols: 2, Rows: 10, MaxSize: new(0)})
	expectEq(t, s.countPages(), 1)

	// Grow to the capacity of the first page and add
	// one more row so that we have two pages total.
	{
		pg := s.pages.first.Page()
		pg.PauseIntegrityChecks(true)
		for range int(pg.Capacity().Rows) - (int(pg.Size.Rows)) {
			s.Grow()
		}
		pg.PauseIntegrityChecks(false)
		expectEq(t, s.countPages(), 1)
		s.growRows(1)
		expectEq(t, s.countPages(), 2)

		// We now have two pages.
		expect(t, s.pages.first != s.pages.last)
		expectEq(t, s.pages.first.next, s.pages.last)
	}

	// The string allocator hands out 32-byte chunks and every allocation
	// is rounded up to the chunk size independently. Duping a hyperlink
	// during reflow allocates the URI and the explicit ID separately, so
	// two separate allocations can require one more chunk than a single
	// combined allocation of the same total byte length.
	//
	// We arrange for the reflow target page to have exactly two free
	// chunks (64 bytes) remaining when a hyperlink with a 33-byte URI
	// (2 chunks) and a 31-byte explicit ID (1 chunk) is reflowed into
	// it. The combined byte length (64 bytes -> 2 chunks) fits, but the
	// separate allocations (3 chunks) do not, so the reflow must grow
	// the string capacity rather than panic or drop the hyperlink.
	//
	// The two hyperlinked cells are joined as a single wrapped row so
	// that they are always reflowed into the same target page.
	//
	//  +--+ = PAGE 0
	//  :  :
	//  | A… <- A is hyperlinked with all but 64 bytes of string cap.
	//  +--+
	//  +--+ = PAGE 1
	//  …B | <- B is hyperlinked with a 33-byte URI and 31-byte ID.
	//  +--+
	uriA := strings.Repeat("a", int(page.NewCapacity(0, 0).StringBytes)-64)
	uriB := strings.Repeat("b", 33)
	idB := strings.Repeat("i", 31)

	// Hyperlink A in the bottom right of the first page. Mark the final
	// row as wrapped.
	{
		pg := s.pages.first.Page()
		id := noErr2(pg.InsertHyperlink(page.Hyperlink{Implicit: uint32(0), URI: uriA}))
		rac := rowAndCell(pg, int(pg.Size.Cols)-1, int(pg.Size.Rows)-1)
		rac.row.SetWrap(true)
		*rac.cell = page.NewCell('A')
		noErr(t, pg.SetHyperlink(rac.row, rac.x, id))

		// Sanity check the chunk math: the remaining 64 bytes fit as a
		// single allocation but not as the two separate allocations that
		// inserting (or duping) hyperlink B performs.
		// The source allocates and frees them.
		free := pg.Usage().StringBytes
		expectEq(t, free.Capacity-free.Used, 64)
		expectErr(t, errOf(pg.InsertHyperlink(page.Hyperlink{Explicit: true, ID: idB, URI: uriB})), page.ErrStringAllocOutOfMemory)
	}

	// Hyperlink B in the top left of the second page. Mark the first
	// row as a wrap continuation.
	{
		pg := s.pages.last.Page()
		id := noErr2(pg.InsertHyperlink(page.Hyperlink{Explicit: true, ID: idB, URI: uriB}))
		rac := rowAndCell(pg, 0, 0)
		rac.row.SetWrapContinuation(true)
		*rac.cell = page.NewCell('B')
		noErr(t, pg.SetHyperlink(rac.row, rac.x, id))
	}

	// Resize to 1 column wider, unwrapping the row.
	s.Resize(Resize{Cols: s.cols + 1})

	// Both hyperlinks must have survived the reflow intact.
	found := 0
	nodeIt := s.pages.first
	for node := nodeIt; node != nil; node = node.next {
		pg := node.Page()
		for y := range int(pg.Size.Rows) {
			for x := range int(pg.Size.Cols) {
				rac := rowAndCell(pg, x, y)
				if !rac.cell.Hyperlink() {
					continue
				}
				found++

				link := pg.Hyperlink(must(pg.LookupHyperlink(rac.row, rac.x)))
				if link.Explicit {
					expectEq(t, link.URI, uriB)
					expectEq(t, link.ID, idB)
				} else {
					expectEq(t, link.URI, uriA)
				}
			}
		}
	}
	expectEq(t, found, 2)
}

// zig: terminal/PageList.zig: PageList resize reflow exceeds grapheme memory forcing capacity increase
func TestResizeReflowExceedsGraphemeMemoryForcingCapacityIncrease(t *testing.T) {
	s := newList(t, Options{Cols: 4, Rows: 10, MaxSize: new(0)})
	expectEq(t, s.countPages(), 1)

	// Grow to the capacity of the first page and add
	// one more row so that we have two pages total.
	{
		pg := s.pages.first.Page()
		pg.PauseIntegrityChecks(true)
		for range int(pg.Capacity().Rows) - (int(pg.Size.Rows)) {
			s.Grow()
		}
		pg.PauseIntegrityChecks(false)
		expectEq(t, s.countPages(), 1)
		s.growRows(1)
		expectEq(t, s.countPages(), 2)

		// We now have two pages.
		expect(t, s.pages.first != s.pages.last)
		expectEq(t, s.pages.first.next, s.pages.last)
	}

	// We use all grapheme alloc capacity with four maximum-sized graphemes on
	// each page. The two rows form one wrapped logical line across the page
	// boundary, so resizing wider moves all eight graphemes into one page and
	// requires almost two times the base grapheme alloc capacity.
	//
	// This forces the reflow to increase capacity.
	//
	//  +----+ = PAGE 0
	//  :  :
	//  |XXXX| <- four capped graphemes in one wrapped row.
	//  +----+
	//  +----+ = PAGE 1
	//  |XXXX| <- four more capped graphemes continue the logical line.
	//  +----+
	suffixes := slices.Repeat([]uint32{'a'}, page.GraphemeMaxLen)

	// Fill the final row of the first page and mark it as wrapped.
	{
		pg := s.pages.first.Page()
		y := int(pg.Size.Rows) - 1
		row := pg.Row(y)
		row.SetWrap(true)

		for x := range int(pg.Size.Cols) {
			rac := rowAndCell(pg, x, y)
			*rac.cell = page.NewCell('X')
			noErr(t, pg.SetGraphemes(rac.row, rac.x, suffixes))
		}
		expectEq(t, pg.Usage().GraphemeBytes.Used, pg.Usage().GraphemeBytes.Capacity)
		expect(t, !pg.GraphemesFit(16))
	}

	// Fill the first row of the second page and mark it as a continuation.
	{
		pg := s.pages.last.Page()
		row := pg.Row(0)
		row.SetWrapContinuation(true)

		for x := range int(pg.Size.Cols) {
			rac := rowAndCell(pg, x, 0)
			*rac.cell = page.NewCell('X')
			noErr(t, pg.SetGraphemes(rac.row, rac.x, suffixes))
		}
		expect(t, !pg.GraphemesFit(16))
	}

	// Resize to 1 column wider, unwrapping the row.
	s.Resize(Resize{Cols: s.cols + 1})
}

// zig: terminal/PageList.zig: PageList resize reflow exceeds style memory forcing capacity increase
func TestResizeReflowExceedsStyleMemoryForcingCapacityIncrease(t *testing.T) {
	s := newList(t, Options{Cols: int(page.StdCapacity.Styles) - 1, Rows: 10, MaxSize: new(0)})
	expectEq(t, s.countPages(), 1)

	// Grow to the capacity of the first page and add
	// one more row so that we have two pages total.
	{
		pg := s.pages.first.Page()
		pg.PauseIntegrityChecks(true)
		for range int(pg.Capacity().Rows) - (int(pg.Size.Rows)) {
			s.Grow()
		}
		pg.PauseIntegrityChecks(false)
		expectEq(t, s.countPages(), 1)
		s.growRows(1)
		expectEq(t, s.countPages(), 2)

		// We now have two pages.
		expect(t, s.pages.first != s.pages.last)
		expectEq(t, s.pages.first.next, s.pages.last)
	}

	// Give each cell in the final row of the first page a unique style.
	// Mark the final row as wrapped.
	{
		pg := s.pages.first.Page()
		for x := range s.cols {
			id, err := pg.Styles.Add(page.Style{Bg: page.RGBColor(color.RGB{R: uint8(x), G: uint8(x >> 8), B: uint8(x >> 16)})})
			if err != nil {
				break
			}

			rac := rowAndCell(pg, x, int(pg.Size.Rows)-1)
			rac.row.SetWrap(true)
			rac.row.SetStyled(true)
			*rac.cell = cellOf{cp: 'X', style: id}.cell()
		}
	}

	// Do the same for the first row of the second page.
	// Mark the first row as a wrap continuation.
	{
		pg := s.pages.last.Page()
		for x := range s.cols {
			id, err := pg.Styles.Add(page.Style{Fg: page.RGBColor(color.RGB{R: uint8(x), G: uint8(x >> 8), B: uint8(x >> 16)})})
			if err != nil {
				break
			}

			rac := rowAndCell(pg, x, 0)
			rac.row.SetWrapContinuation(true)
			rac.row.SetStyled(true)
			*rac.cell = cellOf{cp: 'X', style: id}.cell()
		}
	}

	// Resize to twice as wide, fully unwrapping the row.
	s.Resize(Resize{Cols: s.cols * 2})
}

// zig: terminal/PageList.zig: PageList resize reflow more cols unwrap wide spacer head
func TestResizeReflowMoreColsUnwrapWideSpacerHead(t *testing.T) {
	s := newList(t, Options{Cols: 2, Rows: 2, MaxSize: new(0)})
	{
		expect(t, s.pages.first == s.pages.last)
		pg := s.pages.first.Page()

		{
			rac := rowAndCell(pg, 0, 0)
			rac.row.SetWrap(true)
			*rac.cell = page.NewCell('x')
		}
		{
			rac := rowAndCell(pg, 1, 0)
			*rac.cell = cellOf{cp: 0, wide: page.SpacerHead}.cell()
		}
		{
			rac := rowAndCell(pg, 0, 1)
			rac.row.SetWrapContinuation(true)
			*rac.cell = cellOf{cp: '😀', wide: page.WideChar}.cell()
		}
		{
			rac := rowAndCell(pg, 1, 1)
			*rac.cell = cellOf{cp: 0, wide: page.SpacerTail}.cell()
		}
	}

	// Resize
	s.Resize(Resize{Cols: 4})
	expectEq(t, s.cols, 4)
	expectEq(t, s.countRows(), 2)

	{
		expect(t, s.pages.first == s.pages.last)
		pg := s.pages.first.Page()

		{
			rac := rowAndCell(pg, 0, 0)
			expectEq(t, rac.cell.Codepoint(), 'x')
			expectEq(t, rac.cell.Wide(), page.Narrow)
			expect(t, !rac.row.Wrap())
		}
		{
			rac := rowAndCell(pg, 1, 0)
			expectEq(t, rac.cell.Codepoint(), '😀')
			expectEq(t, rac.cell.Wide(), page.WideChar)
		}
		{
			rac := rowAndCell(pg, 2, 0)
			expectEq(t, rac.cell.Codepoint(), 0)
			expectEq(t, rac.cell.Wide(), page.SpacerTail)
		}
	}
}

// zig: terminal/PageList.zig: PageList resize reflow more cols unwrap wide spacer head across two rows
func TestResizeReflowMoreColsUnwrapWideSpacerHeadAcrossTwoRows(t *testing.T) {
	s := newList(t, Options{Cols: 2, Rows: 3, MaxSize: new(0)})
	{
		expect(t, s.pages.first == s.pages.last)
		pg := s.pages.first.Page()

		{
			rac := rowAndCell(pg, 0, 0)
			rac.row.SetWrap(true)
			*rac.cell = page.NewCell('x')
		}
		{
			rac := rowAndCell(pg, 1, 0)
			*rac.cell = page.NewCell('x')
		}
		{
			rac := rowAndCell(pg, 0, 1)
			rac.row.SetWrapContinuation(true)
			rac.row.SetWrap(true)
			*rac.cell = page.NewCell('x')
		}
		{
			rac := rowAndCell(pg, 1, 1)
			*rac.cell = cellOf{cp: 0, wide: page.SpacerHead}.cell()
		}
		{
			rac := rowAndCell(pg, 0, 2)
			rac.row.SetWrapContinuation(true)
			*rac.cell = cellOf{cp: '😀', wide: page.WideChar}.cell()
		}
		{
			rac := rowAndCell(pg, 1, 2)
			*rac.cell = cellOf{cp: 0, wide: page.SpacerTail}.cell()
		}
	}

	// Resize
	s.Resize(Resize{Cols: 4})
	expectEq(t, s.cols, 4)
	expectEq(t, s.countRows(), 3)

	{
		expect(t, s.pages.first == s.pages.last)
		pg := s.pages.first.Page()

		{
			rac := rowAndCell(pg, 0, 0)
			expectEq(t, rac.cell.Codepoint(), 'x')
			expectEq(t, rac.cell.Wide(), page.Narrow)
			expect(t, rac.row.Wrap())
		}
		{
			rac := rowAndCell(pg, 1, 0)
			expectEq(t, rac.cell.Codepoint(), 'x')
			expectEq(t, rac.cell.Wide(), page.Narrow)
		}
		{
			rac := rowAndCell(pg, 2, 0)
			expectEq(t, rac.cell.Codepoint(), 'x')
			expectEq(t, rac.cell.Wide(), page.Narrow)
		}
		{
			rac := rowAndCell(pg, 3, 0)
			expectEq(t, rac.cell.Codepoint(), 0)
			expectEq(t, rac.cell.Wide(), page.SpacerHead)
		}
		{
			rac := rowAndCell(pg, 0, 1)
			expectEq(t, rac.cell.Codepoint(), '😀')
			expectEq(t, rac.cell.Wide(), page.WideChar)
		}
		{
			rac := rowAndCell(pg, 1, 1)
			expectEq(t, rac.cell.Codepoint(), 0)
			expectEq(t, rac.cell.Wide(), page.SpacerTail)
		}
	}
}

// zig: terminal/PageList.zig: PageList resize reflow more cols unwrap still requires wide spacer head
func TestResizeReflowMoreColsUnwrapStillRequiresWideSpacerHead(t *testing.T) {
	s := newList(t, Options{Cols: 2, Rows: 2, MaxSize: new(0)})
	{
		expect(t, s.pages.first == s.pages.last)
		pg := s.pages.first.Page()

		{
			rac := rowAndCell(pg, 0, 0)
			rac.row.SetWrap(true)
			*rac.cell = page.NewCell('x')
		}
		{
			rac := rowAndCell(pg, 1, 0)
			*rac.cell = page.NewCell('x')
		}
		{
			rac := rowAndCell(pg, 0, 1)
			rac.row.SetWrapContinuation(true)
			*rac.cell = cellOf{cp: '😀', wide: page.WideChar}.cell()
		}
		{
			rac := rowAndCell(pg, 1, 1)
			*rac.cell = cellOf{cp: 0, wide: page.SpacerTail}.cell()
		}
	}

	// Resize
	s.Resize(Resize{Cols: 3})
	expectEq(t, s.cols, 3)
	expectEq(t, s.countRows(), 2)

	{
		expect(t, s.pages.first == s.pages.last)
		pg := s.pages.first.Page()

		{
			rac := rowAndCell(pg, 0, 0)
			expectEq(t, rac.cell.Codepoint(), 'x')
			expectEq(t, rac.cell.Wide(), page.Narrow)
			expect(t, rac.row.Wrap())
		}
		{
			rac := rowAndCell(pg, 1, 0)
			expectEq(t, rac.cell.Codepoint(), 'x')
			expectEq(t, rac.cell.Wide(), page.Narrow)
		}
		{
			rac := rowAndCell(pg, 2, 0)
			expectEq(t, rac.cell.Codepoint(), 0)
			expectEq(t, rac.cell.Wide(), page.SpacerHead)
		}
		{
			rac := rowAndCell(pg, 0, 1)
			expectEq(t, rac.cell.Codepoint(), '😀')
			expectEq(t, rac.cell.Wide(), page.WideChar)
		}
		{
			rac := rowAndCell(pg, 1, 1)
			expectEq(t, rac.cell.Codepoint(), 0)
			expectEq(t, rac.cell.Wide(), page.SpacerTail)
		}
	}
}

// zig: terminal/PageList.zig: PageList resize reflow less cols no reflow preserves semantic prompt
func TestResizeReflowLessColsNoReflowPreservesSemanticPrompt(t *testing.T) {
	s := newList(t, Options{Cols: 4, Rows: 4, MaxSize: new(0)})
	{
		expect(t, s.pages.first == s.pages.last)
		pg := s.pages.first.Page()
		{
			rac := rowAndCell(pg, 0, 1)
			rac.row.SetSemanticPrompt(page.PromptPrimary)
		}
		for x := range s.cols {
			rac := rowAndCell(pg, x, 1)
			*rac.cell = page.NewCell(uint32(x))
		}
	}

	// Resize
	s.Resize(Resize{Cols: 2})
	expectEq(t, s.cols, 2)
	expectEq(t, s.countRows(), 4)

	{
		expect(t, s.pages.first == s.pages.last)
		{
			p := must(s.Pin(point.Active.At(0, 1)))
			rac := p.rac()
			expect(t, rac.row.Wrap())
			expect(t, rac.row.SemanticPrompt() == page.PromptPrimary)
		}
		{
			// The rest of the split row continues the prompt. It isn't a
			// second prompt start.
			p := must(s.Pin(point.Active.At(0, 2)))
			rac := p.rac()
			expect(t, rac.row.SemanticPrompt() == page.PromptContinuation)
		}
	}
}

// zig: terminal/PageList.zig: PageList resize reflow semantic prompt marks
func TestResizeReflowSemanticPromptMarks(t *testing.T) {
	// Each case writes rows at cols, reflows to newCols, and checks the marks
	// of the rows from the top. A reflowed prompt must have the marks it would
	// have had if it were printed at the new width. Only its first row is
	// primary, and every other row of it is a continuation.
	const (
		none         = page.PromptNone
		primary      = page.PromptPrimary
		continuation = page.PromptContinuation
	)
	type source struct {
		text string
		mark page.SemanticPrompt
		wrap bool
	}
	for _, tt := range []struct {
		cols, newCols int
		rows          []source
		marks         []page.SemanticPrompt
	}{
		// Splitting a prompt row.
		{4, 2, []source{{"abcd", primary, false}}, []page.SemanticPrompt{primary, continuation}},
		// Splitting a wrapped prompt, where the continuation starts a row.
		{
			4, 2,
			[]source{{"abcd", primary, true}, {"ef", continuation, false}},
			[]page.SemanticPrompt{primary, continuation, continuation},
		},
		// Joining a prompt with its continuation into one row.
		{
			2, 4,
			[]source{{"ab", primary, true}, {"cd", continuation, false}},
			[]page.SemanticPrompt{primary, none},
		},
		// Joining part of a continuation.
		{
			3, 4,
			[]source{{"abc", primary, true}, {"def", continuation, false}},
			[]page.SemanticPrompt{primary, continuation},
		},
		// Joining two prompts in a row, each into its own row.
		{
			2, 4,
			[]source{
				{"ab", primary, true}, {"cd", continuation, false},
				{"ef", primary, true}, {"gh", continuation, false},
			},
			[]page.SemanticPrompt{primary, primary, none},
		},
		// Splitting output doesn't add marks.
		{
			4, 2,
			[]source{{"abcd", none, false}, {"ef", primary, false}},
			[]page.SemanticPrompt{none, none, primary},
		},
	} {
		s := newList(t, Options{Cols: tt.cols, Rows: 4, MaxSize: new(0)})
		pg := s.pages.first.Page()
		for y, src := range tt.rows {
			row := pg.Row(y)
			row.SetSemanticPrompt(src.mark)
			row.SetWrap(src.wrap)
			row.SetWrapContinuation(y > 0 && tt.rows[y-1].wrap)
			for x, c := range src.text {
				*rowAndCell(pg, x, y).cell = page.NewCell(uint32(c))
			}
		}

		s.Resize(Resize{Cols: tt.newCols})

		for y, mark := range tt.marks {
			p := must(s.Pin(point.Screen.At(0, y)))
			expectEq(t, p.Row().SemanticPrompt(), mark)
		}
	}
}

// zig: terminal/PageList.zig: PageList resize reflow less cols no reflow preserves semantic prompt on first line
func TestResizeReflowLessColsNoReflowPreservesSemanticPromptOnFirstLine(t *testing.T) {
	s := newList(t, Options{Cols: 4, Rows: 4, MaxSize: new(0)})
	{
		expect(t, s.pages.first == s.pages.last)
		pg := s.pages.first.Page()
		rac := rowAndCell(pg, 0, 0)
		rac.row.SetSemanticPrompt(page.PromptPrimary)
	}

	// Resize
	s.Resize(Resize{Cols: 2})
	expectEq(t, s.cols, 2)
	expectEq(t, s.countRows(), 4)

	{
		expect(t, s.pages.first == s.pages.last)
		pg := s.pages.first.Page()
		rac := rowAndCell(pg, 0, 0)
		expect(t, rac.row.SemanticPrompt() == page.PromptPrimary)
	}
}

// zig: terminal/PageList.zig: PageList resize reflow less cols wrap preserves semantic prompt
func TestResizeReflowLessColsWrapPreservesSemanticPrompt(t *testing.T) {
	s := newList(t, Options{Cols: 4, Rows: 4, MaxSize: new(0)})
	{
		expect(t, s.pages.first == s.pages.last)
		pg := s.pages.first.Page()
		rac := rowAndCell(pg, 0, 0)
		rac.row.SetSemanticPrompt(page.PromptPrimary)
	}

	// Resize
	s.Resize(Resize{Cols: 2})
	expectEq(t, s.cols, 2)
	expectEq(t, s.countRows(), 4)

	{
		expect(t, s.pages.first == s.pages.last)
		pg := s.pages.first.Page()
		rac := rowAndCell(pg, 0, 0)
		expect(t, rac.row.SemanticPrompt() == page.PromptPrimary)
	}
}

// zig: terminal/PageList.zig: PageList resize reflow less cols no wrapped rows
func TestResizeReflowLessColsNoWrappedRows(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 3, MaxSize: new(0)})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()
	for y := range s.rows {
		end := 4
		expect(t, end < s.cols)
		for x := range 4 {
			rac := rowAndCell(pg, x, y)
			*rac.cell = page.NewCell(uint32(x))
		}
	}

	// Resize
	s.Resize(Resize{Cols: 5})
	expectEq(t, s.cols, 5)
	expectEq(t, s.countRows(), 3)

	it := s.RowIterator(RightDown, point.Screen.At(0, 0), nil)
	for offset, ok := it.Next(); ok; offset, ok = it.Next() {
		for x := range 4 {
			offsetCopy := offset
			offsetCopy.X = x
			rac := offsetCopy.rac()
			cells := offset.Node.Page().Cells(rac.row)
			expectEq(t, len(cells), 5)
			expectEq(t, cells[x].Codepoint(), x)
		}
	}
}

// zig: terminal/PageList.zig: PageList resize reflow less cols wrapped rows
func TestResizeReflowLessColsWrappedRows(t *testing.T) {
	s := newList(t, Options{Cols: 4, Rows: 2})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()
	for y := range s.rows {
		for x := range s.cols {
			rac := rowAndCell(pg, x, y)
			*rac.cell = page.NewCell(uint32(x))
		}
	}

	// Resize
	s.Resize(Resize{Cols: 2})
	expectEq(t, s.cols, 2)
	expectEq(t, s.countRows(), 4)

	// Active moves due to scrollback
	{
		pt := must(s.GetCell(point.Active.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 2))
	}

	it := s.RowIterator(RightDown, point.Screen.At(0, 0), nil)
	{
		// First row should be wrapped
		offset := must(it.Next())
		rac := offset.rac()
		cells := offset.Node.Page().Cells(rac.row)
		expect(t, rac.row.Wrap())
		expectEq(t, len(cells), 2)
		expectEq(t, cells[0].Codepoint(), 0)
	}
	{
		offset := must(it.Next())
		rac := offset.rac()
		cells := offset.Node.Page().Cells(rac.row)
		expect(t, !rac.row.Wrap())
		expectEq(t, len(cells), 2)
		expectEq(t, cells[0].Codepoint(), 2)
	}
	{
		// First row should be wrapped
		offset := must(it.Next())
		rac := offset.rac()
		cells := offset.Node.Page().Cells(rac.row)
		expect(t, rac.row.Wrap())
		expectEq(t, len(cells), 2)
		expectEq(t, cells[0].Codepoint(), 0)
	}
	{
		offset := must(it.Next())
		rac := offset.rac()
		cells := offset.Node.Page().Cells(rac.row)
		expect(t, !rac.row.Wrap())
		expectEq(t, len(cells), 2)
		expectEq(t, cells[0].Codepoint(), 2)
	}
}

// zig: terminal/PageList.zig: PageList resize reflow less cols wrapped rows with graphemes
func TestResizeReflowLessColsWrappedRowsWithGraphemes(t *testing.T) {
	s := newList(t, Options{Cols: 4, Rows: 2})
	{
		expect(t, s.pages.first == s.pages.last)
		pg := s.pages.first.Page()
		for y := range s.rows {
			for x := range s.cols {
				rac := rowAndCell(pg, x, y)
				*rac.cell = page.NewCell(uint32(x))
			}

			rac := rowAndCell(pg, 2, y)
			noErr(t, pg.AppendGrapheme(rac.row, rac.x, 'A'))
		}
	}

	// Resize
	s.Resize(Resize{Cols: 2})
	expectEq(t, s.cols, 2)
	expectEq(t, s.countRows(), 4)

	// Active moves due to scrollback
	{
		pt := must(s.GetCell(point.Active.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 2))
	}

	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()
	it := s.RowIterator(RightDown, point.Screen.At(0, 0), nil)
	{
		// First row should be wrapped
		offset := must(it.Next())
		rac := offset.rac()
		cells := offset.Node.Page().Cells(rac.row)
		expect(t, rac.row.Wrap())
		expectEq(t, len(cells), 2)
		expectEq(t, cells[0].Codepoint(), 0)
	}
	{
		offset := must(it.Next())
		rac := offset.rac()
		cells := offset.Node.Page().Cells(rac.row)
		expect(t, !rac.row.Wrap())
		expect(t, rac.row.Grapheme())
		expectEq(t, len(cells), 2)
		expectEq(t, cells[0].Codepoint(), 2)

		cps := pg.LookupGrapheme(rac.row, rac.x)
		expectEq(t, len(cps), 1)
		expectEq(t, cps[0], 'A')
	}
	{
		// First row should be wrapped
		offset := must(it.Next())
		rac := offset.rac()
		cells := offset.Node.Page().Cells(rac.row)
		expect(t, rac.row.Wrap())
		expectEq(t, len(cells), 2)
		expectEq(t, cells[0].Codepoint(), 0)
	}
	{
		offset := must(it.Next())
		rac := offset.rac()
		cells := offset.Node.Page().Cells(rac.row)
		expect(t, !rac.row.Wrap())
		expect(t, rac.row.Grapheme())
		expectEq(t, len(cells), 2)
		expectEq(t, cells[0].Codepoint(), 2)

		cps := pg.LookupGrapheme(rac.row, rac.x)
		expectEq(t, len(cps), 1)
		expectEq(t, cps[0], 'A')
	}
}

// zig: terminal/PageList.zig: PageList resize reflow less cols cursor in wrapped row
func TestResizeReflowLessColsCursorInWrappedRow(t *testing.T) {
	s := newList(t, Options{Cols: 4, Rows: 2})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()
	for y := range s.rows {
		for x := range s.cols {
			rac := rowAndCell(pg, x, y)
			*rac.cell = page.NewCell(uint32(x))
		}
	}

	// Put a tracked pin in the history
	p := s.TrackPin(must(s.Pin(point.Active.At(2, 1))))
	defer s.UntrackPin(p)

	// Resize
	s.Resize(Resize{Cols: 2})
	expectEq(t, s.cols, 2)
	expectEq(t, s.countRows(), 4)

	// Our cursor should move to the first row
	expectEq(t, must(s.PointFromPin(point.Active, *p)), point.Active.At(0, 1))
}

// zig: terminal/PageList.zig: PageList resize reflow less cols wraps spacer head
func TestResizeReflowLessColsWrapsSpacerHead(t *testing.T) {
	s := newList(t, Options{Cols: 4, Rows: 3, MaxSize: new(0)})
	{
		expect(t, s.pages.first == s.pages.last)
		pg := s.pages.first.Page()

		{
			rac := rowAndCell(pg, 0, 0)
			rac.row.SetWrap(true)
			*rac.cell = page.NewCell('x')
		}
		{
			rac := rowAndCell(pg, 1, 0)
			*rac.cell = page.NewCell('x')
		}
		{
			rac := rowAndCell(pg, 2, 0)
			*rac.cell = page.NewCell('x')
		}
		{
			rac := rowAndCell(pg, 3, 0)
			*rac.cell = cellOf{cp: 0, wide: page.SpacerHead}.cell()
		}
		{
			rac := rowAndCell(pg, 0, 1)
			rac.row.SetWrapContinuation(true)
			*rac.cell = cellOf{cp: '😀', wide: page.WideChar}.cell()
		}
		{
			rac := rowAndCell(pg, 1, 1)
			*rac.cell = cellOf{cp: 0, wide: page.SpacerTail}.cell()
		}
	}

	// Resize
	s.Resize(Resize{Cols: 3})
	expectEq(t, s.cols, 3)
	expectEq(t, s.countRows(), 3)

	{
		expect(t, s.pages.first == s.pages.last)
		pg := s.pages.first.Page()

		{
			rac := rowAndCell(pg, 0, 0)
			expectEq(t, rac.cell.Codepoint(), 'x')
			expectEq(t, rac.cell.Wide(), page.Narrow)
			expect(t, rac.row.Wrap())
		}
		{
			rac := rowAndCell(pg, 1, 0)
			expectEq(t, rac.cell.Codepoint(), 'x')
			expectEq(t, rac.cell.Wide(), page.Narrow)
		}
		{
			rac := rowAndCell(pg, 2, 0)
			expectEq(t, rac.cell.Codepoint(), 'x')
			expectEq(t, rac.cell.Wide(), page.Narrow)
		}
		{
			rac := rowAndCell(pg, 0, 1)
			expectEq(t, rac.cell.Codepoint(), '😀')
			expectEq(t, rac.cell.Wide(), page.WideChar)
		}
		{
			rac := rowAndCell(pg, 1, 1)
			expectEq(t, rac.cell.Codepoint(), 0)
			expectEq(t, rac.cell.Wide(), page.SpacerTail)
		}
	}
}

// zig: terminal/PageList.zig: PageList resize reflow less cols cursor goes to scrollback
func TestResizeReflowLessColsCursorGoesToScrollback(t *testing.T) {
	s := newList(t, Options{Cols: 4, Rows: 2})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()
	for y := range s.rows {
		for x := range s.cols {
			rac := rowAndCell(pg, x, y)
			*rac.cell = page.NewCell(uint32(x))
		}
	}

	// Put a tracked pin in the history
	p := s.TrackPin(must(s.Pin(point.Active.At(2, 0))))
	defer s.UntrackPin(p)

	// Resize
	s.Resize(Resize{Cols: 2})
	expectEq(t, s.cols, 2)
	expectEq(t, s.countRows(), 4)

	// Our cursor should move to the first row
	expect(t, !okOf(s.PointFromPin(point.Active, *p)))
}

// zig: terminal/PageList.zig: PageList resize reflow less cols cursor in unchanged row
func TestResizeReflowLessColsCursorInUnchangedRow(t *testing.T) {
	s := newList(t, Options{Cols: 4, Rows: 2})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()
	for y := range s.rows {
		for x := range 2 {
			rac := rowAndCell(pg, x, y)
			*rac.cell = page.NewCell(uint32(x))
		}
	}

	// Put a tracked pin in the history
	p := s.TrackPin(must(s.Pin(point.Active.At(1, 0))))
	defer s.UntrackPin(p)

	// Resize
	s.Resize(Resize{Cols: 2})
	expectEq(t, s.cols, 2)
	expectEq(t, s.countRows(), 2)

	// Our cursor should move to the first row
	expectEq(t, must(s.PointFromPin(point.Active, *p)), point.Active.At(1, 0))
}

// zig: terminal/PageList.zig: PageList resize reflow less cols cursor in blank cell
func TestResizeReflowLessColsCursorInBlankCell(t *testing.T) {
	s := newList(t, Options{Cols: 6, Rows: 2})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()
	for y := range s.rows {
		for x := range 2 {
			rac := rowAndCell(pg, x, y)
			*rac.cell = page.NewCell(uint32(x))
		}
	}

	// Put a tracked pin in the history
	p := s.TrackPin(must(s.Pin(point.Active.At(2, 0))))
	defer s.UntrackPin(p)

	// Resize
	s.Resize(Resize{Cols: 4})
	expectEq(t, s.cols, 4)
	expectEq(t, s.countRows(), 2)

	// Our cursor should not move
	expectEq(t, must(s.PointFromPin(point.Active, *p)), point.Active.At(2, 0))
}

// zig: terminal/PageList.zig: PageList resize reflow less cols cursor in final blank cell
func TestResizeReflowLessColsCursorInFinalBlankCell(t *testing.T) {
	s := newList(t, Options{Cols: 6, Rows: 2})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()
	for y := range s.rows {
		for x := range 2 {
			rac := rowAndCell(pg, x, y)
			*rac.cell = page.NewCell(uint32(x))
		}
	}

	// Put a tracked pin in the history
	p := s.TrackPin(must(s.Pin(point.Active.At(3, 0))))
	defer s.UntrackPin(p)

	// Resize
	s.Resize(Resize{Cols: 4})
	expectEq(t, s.cols, 4)
	expectEq(t, s.countRows(), 2)

	// Our cursor should move to the first row
	expectEq(t, must(s.PointFromPin(point.Active, *p)), point.Active.At(3, 0))
}

// zig: terminal/PageList.zig: PageList resize reflow pin in blank cells after line break
func TestResizeReflowPinInBlankCellsAfterLineBreak(t *testing.T) {
	for _, tt := range []struct {
		first    string
		wrap     bool
		pinX     int
		cols     int
		expected point.Coordinate
	}{
		// A hard line break starts the pin row at column zero.
		{"abc", false, 5, 8, point.Coordinate{X: 5, Y: 1}},
		// A soft continuation uses the remaining destination columns.
		{"abcdef", true, 3, 8, point.Coordinate{X: 7, Y: 0}},
		// Pending wrap starts the continuation at column zero.
		{"abcdef", true, 2, 3, point.Coordinate{X: 2, Y: 2}},
	} {
		s := newList(t, Options{Cols: 6, Rows: 4})
		pg := s.pages.first.Page()
		pg.Row(0).SetWrap(tt.wrap)
		for x, cp := range tt.first {
			*rowAndCell(pg, x, 0).cell = page.NewCell(uint32(cp))
		}
		rac := rowAndCell(pg, 0, 1)
		rac.row.SetWrapContinuation(tt.wrap)
		*rac.cell = page.NewCell('g')

		p := s.TrackPin(must(s.Pin(point.Active.At(tt.pinX, 1))))
		s.Resize(Resize{Cols: tt.cols})
		expectEq(t, must(s.PointFromPin(point.Active, *p)), point.Point{Tag: point.Active, Coordinate: tt.expected})
		expect(t, p.Cell().IsEmpty())
	}
}

// zig: terminal/PageList.zig: PageList resize reflow less cols cursor in wrapped blank cell
func TestResizeReflowLessColsCursorInWrappedBlankCell(t *testing.T) {
	s := newList(t, Options{Cols: 6, Rows: 2})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()
	for y := range s.rows {
		for x := range 2 {
			rac := rowAndCell(pg, x, y)
			*rac.cell = page.NewCell(uint32(x))
		}
	}

	// Put a tracked pin in the history
	p := s.TrackPin(must(s.Pin(point.Active.At(5, 0))))
	defer s.UntrackPin(p)

	// Resize
	s.Resize(Resize{Cols: 4})
	expectEq(t, s.cols, 4)
	expectEq(t, s.countRows(), 2)

	// Our cursor should move to the first row
	expectEq(t, must(s.PointFromPin(point.Active, *p)), point.Active.At(3, 0))
}

// zig: terminal/PageList.zig: PageList resize reflow less cols blank lines
func TestResizeReflowLessColsBlankLines(t *testing.T) {
	s := newList(t, Options{Cols: 4, Rows: 3, MaxSize: new(0)})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()
	for y := range 1 {
		for x := range 4 {
			rac := rowAndCell(pg, x, y)
			*rac.cell = page.NewCell(uint32(x))
		}
	}

	// Resize
	s.Resize(Resize{Cols: 2})
	expectEq(t, s.cols, 2)
	expectEq(t, s.countRows(), 3)

	it := s.RowIterator(RightDown, point.Active.At(0, 0), nil)
	{
		// First row should be wrapped
		offset := must(it.Next())
		rac := offset.rac()
		cells := offset.Node.Page().Cells(rac.row)
		expect(t, rac.row.Wrap())
		expectEq(t, len(cells), 2)
		expectEq(t, cells[0].Codepoint(), 0)
	}
	{
		offset := must(it.Next())
		rac := offset.rac()
		cells := offset.Node.Page().Cells(rac.row)
		expect(t, !rac.row.Wrap())
		expectEq(t, len(cells), 2)
		expectEq(t, cells[0].Codepoint(), 2)
	}
}

// zig: terminal/PageList.zig: PageList resize reflow less cols blank lines between
func TestResizeReflowLessColsBlankLinesBetween(t *testing.T) {
	s := newList(t, Options{Cols: 4, Rows: 3, MaxSize: new(0)})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()
	{
		for x := range 4 {
			rac := rowAndCell(pg, x, 0)
			*rac.cell = page.NewCell(uint32(x))
		}
	}
	{
		for x := range 4 {
			rac := rowAndCell(pg, x, 2)
			*rac.cell = page.NewCell(uint32(x))
		}
	}

	// Resize
	s.Resize(Resize{Cols: 2})
	expectEq(t, s.cols, 2)
	expectEq(t, s.countRows(), 5)

	it := s.RowIterator(RightDown, point.Active.At(0, 0), nil)
	{
		offset := must(it.Next())
		rac := offset.rac()
		expect(t, !rac.row.Wrap())
	}
	{
		offset := must(it.Next())
		rac := offset.rac()
		cells := offset.Node.Page().Cells(rac.row)
		expect(t, rac.row.Wrap())
		expectEq(t, len(cells), 2)
		expectEq(t, cells[0].Codepoint(), 0)
	}
	{
		offset := must(it.Next())
		rac := offset.rac()
		cells := offset.Node.Page().Cells(rac.row)
		expect(t, !rac.row.Wrap())
		expectEq(t, len(cells), 2)
		expectEq(t, cells[0].Codepoint(), 2)
	}
}

// zig: terminal/PageList.zig: PageList resize reflow less cols blank lines between no scrollback
func TestResizeReflowLessColsBlankLinesBetweenNoScrollback(t *testing.T) {
	s := newList(t, Options{Cols: 5, Rows: 3, MaxSize: new(0)})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()
	{
		rac := rowAndCell(pg, 0, 0)
		*rac.cell = page.NewCell('A')
	}
	{
		rac := rowAndCell(pg, 0, 2)
		*rac.cell = page.NewCell('C')
	}

	// Resize
	s.Resize(Resize{Cols: 2})
	expectEq(t, s.cols, 2)
	expectEq(t, s.countRows(), 3)

	it := s.RowIterator(RightDown, point.Active.At(0, 0), nil)
	{
		offset := must(it.Next())
		rac := offset.rac()
		cells := offset.Node.Page().Cells(rac.row)
		expect(t, !rac.row.Wrap())
		expectEq(t, len(cells), 2)
		expectEq(t, cells[0].Codepoint(), 'A')
	}
	{
		offset := must(it.Next())
		rac := offset.rac()
		cells := offset.Node.Page().Cells(rac.row)
		expectEq(t, cells[0].Codepoint(), 0)
	}
	{
		offset := must(it.Next())
		rac := offset.rac()
		cells := offset.Node.Page().Cells(rac.row)
		expect(t, !rac.row.Wrap())
		expectEq(t, len(cells), 2)
		expectEq(t, cells[0].Codepoint(), 'C')
	}
}

// zig: terminal/PageList.zig: PageList resize reflow less cols cursor not on last line preserves location
func TestResizeReflowLessColsCursorNotOnLastLinePreservesLocation(t *testing.T) {
	s := newList(t, Options{Cols: 5, Rows: 5, MaxSize: new(1)})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()
	for y := range s.rows {
		for x := range 2 {
			rac := rowAndCell(pg, x, y)
			*rac.cell = page.NewCell(uint32(x))
		}
	}

	// Grow blank rows to push our rows back into scrollback
	s.growRows(5)
	expectEq(t, s.countRows(), 10)

	// Put a tracked pin in the history
	p := s.TrackPin(must(s.Pin(point.Active.At(0, 0))))
	defer s.UntrackPin(p)

	// Resize
	s.Resize(Resize{Cols: 4, Cursor: &ResizeCursor{X: 1, Y: 1}})
	expectEq(t, s.cols, 4)
	expectEq(t, s.countRows(), 10)

	// Our cursor should move to the first row
	expectEq(t, must(s.PointFromPin(point.Active, *p)), point.Active.At(0, 0))
}

// zig: terminal/PageList.zig: PageList resize reflow less cols no scrollback pull blank active
func TestResizeReflowLessColsNoScrollbackPullBlankActive(t *testing.T) {
	s := newList(t, Options{Cols: 5, Rows: 5, MaxSize: new(1)})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()
	for y := range s.rows {
		for x := range 2 {
			rac := rowAndCell(pg, x, y)
			*rac.cell = page.NewCell(uint32(x))
		}
	}

	// Grow blank rows to push our rows back into scrollback
	s.growRows(5)
	expectEq(t, s.countRows(), 10)

	p := s.TrackPin(must(s.Pin(point.Active.At(0, 0))))
	defer s.UntrackPin(p)

	// Resize with no cursor. Normally the trailing blank rows would be
	// trimmed and the active area would slide up over our history.
	s.Resize(Resize{Cols: 4, KeepScrollback: true})
	expectEq(t, s.cols, 4)
	expectEq(t, s.countRows(), 10)

	// The top of the active area should not move
	expectEq(t, must(s.PointFromPin(point.Active, *p)), point.Active.At(0, 0))
}

// zig: terminal/PageList.zig: PageList resize reflow less cols copy style
func TestResizeReflowLessColsCopyStyle(t *testing.T) {
	s := newList(t, Options{Cols: 4, Rows: 2, MaxSize: new(0)})
	{
		expect(t, s.pages.first == s.pages.last)
		pg := s.pages.first.Page()

		// Create a style
		style := page.Style{Flags: page.Bold}
		styleId := noErr2(pg.Styles.Add(style))

		for x := range s.cols - 1 {
			rac := rowAndCell(pg, x, 0)
			*rac.cell = cellOf{cp: uint32(x), style: styleId}.cell()
			pg.Styles.Use(styleId)
		}

		// We're over-counted by 1 because `add` implies `use`.
		pg.Styles.Release(styleId)
	}

	// Resize
	s.Resize(Resize{Cols: 2})
	expectEq(t, s.cols, 2)
	expectEq(t, s.countRows(), 2)

	it := s.RowIterator(RightDown, point.Active.At(0, 0), nil)
	for offset, ok := it.Next(); ok; offset, ok = it.Next() {
		for x := range s.cols - 1 {
			offsetCopy := offset
			offsetCopy.X = x
			rac := offsetCopy.rac()
			styleId := rac.cell.StyleID()
			expect(t, styleId != 0)

			style := offset.Node.Page().Styles.Get(styleId)
			expect(t, style.Flags&page.Bold != 0)

			row := rac.row
			expect(t, row.Styled())
		}
	}
}

// zig: terminal/PageList.zig: PageList resize reflow less cols to eliminate a wide char
func TestResizeReflowLessColsToEliminateAWideChar(t *testing.T) {
	s := newList(t, Options{Cols: 2, Rows: 1, MaxSize: new(0)})
	{
		expect(t, s.pages.first == s.pages.last)
		pg := s.pages.first.Page()

		{
			rac := rowAndCell(pg, 0, 0)
			*rac.cell = cellOf{cp: '😀', wide: page.WideChar}.cell()
		}
		{
			rac := rowAndCell(pg, 1, 0)
			*rac.cell = cellOf{cp: 0, wide: page.SpacerTail}.cell()
		}
	}

	// Resize
	s.Resize(Resize{Cols: 1})
	expectEq(t, s.cols, 1)
	expectEq(t, s.countRows(), 1)

	{
		expect(t, s.pages.first == s.pages.last)
		pg := s.pages.first.Page()

		{
			rac := rowAndCell(pg, 0, 0)
			expectEq(t, rac.cell.Codepoint(), 0)
			expectEq(t, rac.cell.Wide(), page.Narrow)
		}
	}
}

// zig: terminal/PageList.zig: PageList resize reflow less cols to wrap a wide char
func TestResizeReflowLessColsToWrapAWideChar(t *testing.T) {
	s := newList(t, Options{Cols: 3, Rows: 1, MaxSize: new(0)})
	{
		expect(t, s.pages.first == s.pages.last)
		pg := s.pages.first.Page()

		{
			rac := rowAndCell(pg, 0, 0)
			*rac.cell = page.NewCell('x')
		}
		{
			rac := rowAndCell(pg, 1, 0)
			*rac.cell = cellOf{cp: '😀', wide: page.WideChar}.cell()
		}
		{
			rac := rowAndCell(pg, 2, 0)
			*rac.cell = cellOf{cp: 0, wide: page.SpacerTail}.cell()
		}
	}

	// Resize
	s.Resize(Resize{Cols: 2})
	expectEq(t, s.cols, 2)
	expectEq(t, s.countRows(), 2)

	{
		expect(t, s.pages.first == s.pages.last)
		pg := s.pages.first.Page()

		{
			rac := rowAndCell(pg, 0, 0)
			expectEq(t, rac.cell.Codepoint(), 'x')
			expectEq(t, rac.cell.Wide(), page.Narrow)
			expect(t, rac.row.Wrap())
		}
		{
			rac := rowAndCell(pg, 1, 0)
			expectEq(t, rac.cell.Codepoint(), 0)
			expectEq(t, rac.cell.Wide(), page.SpacerHead)
		}
		{
			rac := rowAndCell(pg, 0, 1)
			expectEq(t, rac.cell.Codepoint(), '😀')
			expectEq(t, rac.cell.Wide(), page.WideChar)
		}
		{
			rac := rowAndCell(pg, 1, 1)
			expectEq(t, rac.cell.Codepoint(), 0)
			expectEq(t, rac.cell.Wide(), page.SpacerTail)
		}
	}
}

// zig: terminal/PageList.zig: PageList resize reflow less cols wide char bulk run
func TestResizeReflowLessColsWideCharBulkRun(t *testing.T) {
	s := newList(t, Options{Cols: 8, Rows: 1, MaxSize: new(0)})
	{
		expect(t, s.pages.first == s.pages.last)
		pg := s.pages.first.Page()

		// A full row of wide character pairs so the reflow takes
		// the bulk run path.
		for i := range 4 {
			{
				rac := rowAndCell(pg, i*2, 0)
				*rac.cell = cellOf{cp: uint32(0x4E00 + i), wide: page.WideChar}.cell()
			}
			{
				rac := rowAndCell(pg, i*2+1, 0)
				*rac.cell = cellOf{cp: 0, wide: page.SpacerTail}.cell()
			}
		}
	}

	// Resize to exactly two pairs per row: runs end on the row
	// boundary with no spacer heads needed.
	s.Resize(Resize{Cols: 4})
	expectEq(t, s.cols, 4)
	expectEq(t, s.countRows(), 2)

	{
		expect(t, s.pages.first == s.pages.last)
		pg := s.pages.first.Page()

		for i := range 4 {
			y := i / 2
			x := (i % 2) * 2
			{
				rac := rowAndCell(pg, x, y)
				expectEq(t, rac.cell.Codepoint(), 0x4E00+i)
				expectEq(t, rac.cell.Wide(), page.WideChar)
			}
			{
				rac := rowAndCell(pg, x+1, y)
				expectEq(t, rac.cell.Codepoint(), 0)
				expectEq(t, rac.cell.Wide(), page.SpacerTail)
			}
		}

		{
			rac := rowAndCell(pg, 0, 0)
			expect(t, rac.row.Wrap())
			expect(t, !rac.row.WrapContinuation())
		}
		{
			rac := rowAndCell(pg, 0, 1)
			expect(t, !rac.row.Wrap())
			expect(t, rac.row.WrapContinuation())
		}
	}
}

// zig: terminal/PageList.zig: PageList resize reflow less cols wide char bulk run odd cols spacer head
func TestResizeReflowLessColsWideCharBulkRunOddColsSpacerHead(t *testing.T) {
	s := newList(t, Options{Cols: 8, Rows: 1, MaxSize: new(0)})
	{
		expect(t, s.pages.first == s.pages.last)
		pg := s.pages.first.Page()

		for i := range 4 {
			{
				rac := rowAndCell(pg, i*2, 0)
				*rac.cell = cellOf{cp: uint32(0x4E00 + i), wide: page.WideChar}.cell()
			}
			{
				rac := rowAndCell(pg, i*2+1, 0)
				*rac.cell = cellOf{cp: 0, wide: page.SpacerTail}.cell()
			}
		}
	}

	// Resize to an odd number of columns: the bulk run must stop a
	// pair short of the row boundary and the slow path inserts a
	// spacer head in the final column.
	s.Resize(Resize{Cols: 5})
	expectEq(t, s.cols, 5)
	expectEq(t, s.countRows(), 2)

	{
		expect(t, s.pages.first == s.pages.last)
		pg := s.pages.first.Page()

		for i := range 4 {
			y := i / 2
			x := (i % 2) * 2
			{
				rac := rowAndCell(pg, x, y)
				expectEq(t, rac.cell.Codepoint(), 0x4E00+i)
				expectEq(t, rac.cell.Wide(), page.WideChar)
			}
			{
				rac := rowAndCell(pg, x+1, y)
				expectEq(t, rac.cell.Codepoint(), 0)
				expectEq(t, rac.cell.Wide(), page.SpacerTail)
			}
		}

		{
			rac := rowAndCell(pg, 4, 0)
			expectEq(t, rac.cell.Codepoint(), 0)
			expectEq(t, rac.cell.Wide(), page.SpacerHead)
			expect(t, rac.row.Wrap())
		}
		{
			rac := rowAndCell(pg, 4, 1)
			expectEq(t, rac.cell.Wide(), page.Narrow)
			expect(t, rac.row.WrapContinuation())
		}
	}
}

// zig: terminal/PageList.zig: PageList resize reflow less cols wide char bulk run mixed narrow round trip
func TestResizeReflowLessColsWideCharBulkRunMixedNarrowRoundTrip(t *testing.T) {
	// The emoji-in-prose shape: single wide pairs separated by narrow cells,
	// which must all share a single bulk run.
	shape := []cellOf{
		{cp: 0x4E00, wide: page.WideChar},
		{wide: page.SpacerTail},
		{cp: 'x'},
		{cp: 0x4E01, wide: page.WideChar},
		{wide: page.SpacerTail},
		{cp: 'y'},
		{cp: 0x4E02, wide: page.WideChar},
		{wide: page.SpacerTail},
		{cp: 'z'},
	}
	expectCells := func(pg *page.Page, y int, want []cellOf) {
		t.Helper()
		for x, c := range want {
			rac := rowAndCell(pg, x, y)
			expectEq(t, rac.cell.Codepoint(), c.cp)
			expectEq(t, rac.cell.Wide(), c.wide)
		}
	}

	s := newList(t, Options{Cols: 9, Rows: 1, MaxSize: new(0)})
	{
		expect(t, s.pages.first == s.pages.last)
		pg := s.pages.first.Page()
		for x, c := range shape {
			*rowAndCell(pg, x, 0).cell = c.cell()
		}
	}

	// Shrink: the run ends exactly on the row boundary after the second narrow
	// cell.
	s.Resize(Resize{Cols: 6})
	expectEq(t, s.cols, 6)
	expectEq(t, s.countRows(), 2)
	{
		expect(t, s.pages.first == s.pages.last)
		pg := s.pages.first.Page()
		expectCells(pg, 0, shape[:6])
		expectCells(pg, 1, shape[6:])
		expect(t, pg.Row(0).Wrap())
		expect(t, pg.Row(1).WrapContinuation())
	}

	// Grow back: the wrapped rows must rejoin into the original single-row
	// layout.
	s.Resize(Resize{Cols: 9})
	expectEq(t, s.cols, 9)
	expectEq(t, s.countRows(), 1)
	{
		expect(t, s.pages.first == s.pages.last)
		pg := s.pages.first.Page()
		expectCells(pg, 0, shape)
		expect(t, !pg.Row(0).Wrap())
	}
}

// zig: terminal/PageList.zig: PageList resize reflow less cols wide char bulk run styled
func TestResizeReflowLessColsWideCharBulkRunStyled(t *testing.T) {
	s := newList(t, Options{Cols: 8, Rows: 1, MaxSize: new(0)})
	{
		expect(t, s.pages.first == s.pages.last)
		pg := s.pages.first.Page()

		// Create a style
		style := page.Style{Flags: page.Bold}
		styleId := noErr2(pg.Styles.Add(style))

		// Styled pairs: the tail shares the wide cell's style, as
		// the print path writes them.
		for i := range 4 {
			{
				rac := rowAndCell(pg, i*2, 0)
				*rac.cell = cellOf{cp: uint32(0x4E00 + i), wide: page.WideChar, style: styleId}.cell()
				pg.Styles.Use(styleId)
			}
			{
				rac := rowAndCell(pg, i*2+1, 0)
				*rac.cell = cellOf{cp: 0, wide: page.SpacerTail, style: styleId}.cell()
				pg.Styles.Use(styleId)
			}
		}

		// We're over-counted by 1 because `add` implies `use`.
		pg.Styles.Release(styleId)
	}

	// Resize
	s.Resize(Resize{Cols: 4})
	expectEq(t, s.cols, 4)
	expectEq(t, s.countRows(), 2)

	{
		expect(t, s.pages.first == s.pages.last)
		pg := s.pages.first.Page()

		for y := range 2 {
			for x := range 4 {
				rac := rowAndCell(pg, x, y)
				styleId := rac.cell.StyleID()
				expect(t, styleId != 0)

				style := pg.Styles.Get(styleId)
				expect(t, style.Flags&page.Bold != 0)
				expect(t, rac.row.Styled())
				wide := page.WideChar
				if x%2 != 0 {
					wide = page.SpacerTail
				}
				expectEq(t, rac.cell.Wide(), wide)
			}
		}
	}
}

// zig: terminal/PageList.zig: PageList resize reflow less cols wide char bulk run degenerate spacer tail style
func TestResizeReflowLessColsWideCharBulkRunDegenerateSpacerTailStyle(t *testing.T) {
	s := newList(t, Options{Cols: 4, Rows: 1, MaxSize: new(0)})
	{
		expect(t, s.pages.first == s.pages.last)
		pg := s.pages.first.Page()

		// A styled wide cell whose tail does NOT share its style.
		// This can't come from the print path, but the run scan must
		// reject the pair (slow path) rather than rewrite the tail
		// to the wide cell's style.
		style := page.Style{Flags: page.Bold}
		styleId := noErr2(pg.Styles.Add(style))

		{
			rac := rowAndCell(pg, 0, 0)
			*rac.cell = cellOf{cp: 0x4E00, wide: page.WideChar, style: styleId}.cell()
		}
		{
			rac := rowAndCell(pg, 1, 0)
			*rac.cell = cellOf{cp: 0, wide: page.SpacerTail}.cell()
		}
		{
			rac := rowAndCell(pg, 2, 0)
			*rac.cell = page.NewCell('x')
		}
	}

	// Resize
	s.Resize(Resize{Cols: 3})
	expectEq(t, s.cols, 3)
	expectEq(t, s.countRows(), 1)

	{
		expect(t, s.pages.first == s.pages.last)
		pg := s.pages.first.Page()

		{
			rac := rowAndCell(pg, 0, 0)
			expectEq(t, rac.cell.Codepoint(), 0x4E00)
			expectEq(t, rac.cell.Wide(), page.WideChar)
			expect(t, rac.cell.StyleID() != 0)
			style := pg.Styles.Get(rac.cell.StyleID())
			expect(t, style.Flags&page.Bold != 0)
		}
		{
			rac := rowAndCell(pg, 1, 0)
			expectEq(t, rac.cell.Wide(), page.SpacerTail)
			expectEq(t, rac.cell.StyleID(), 0)
		}
		{
			rac := rowAndCell(pg, 2, 0)
			expectEq(t, rac.cell.Codepoint(), 'x')
			expectEq(t, rac.cell.Wide(), page.Narrow)
		}
	}
}

// zig: terminal/PageList.zig: PageList resize reflow less cols to wrap a multi-codepoint grapheme with a spacer head
func TestResizeReflowLessColsToWrapAMultiCodepointGraphemeWithASpacerHead(t *testing.T) {
	s := newList(t, Options{Cols: 4, Rows: 2, MaxSize: new(0)})
	{
		expect(t, s.pages.first == s.pages.last)
		pg := s.pages.first.Page()

		// We want to make the screen look like this:
		//
		// 👨‍👨‍👦‍👦👨‍👨‍👦‍👦

		// First family emoji at (0, 0)
		{
			rac := rowAndCell(pg, 0, 0)
			*rac.cell = cellOf{cp: 0x1F468, wide: page.WideChar}.cell()
			noErr(t, pg.SetGraphemes(rac.row, rac.x, []uint32{0x200D, 0x1F468, 0x200D, 0x1F466, 0x200D, 0x1F466}))
		}
		{
			rac := rowAndCell(pg, 1, 0)
			*rac.cell = cellOf{cp: 0, wide: page.SpacerTail}.cell()
		}
		// Second family emoji at (2, 0)
		{
			rac := rowAndCell(pg, 2, 0)
			*rac.cell = cellOf{cp: 0x1F468, wide: page.WideChar}.cell()
			noErr(t, pg.SetGraphemes(rac.row, rac.x, []uint32{0x200D, 0x1F468, 0x200D, 0x1F466, 0x200D, 0x1F466}))
		}
		{
			rac := rowAndCell(pg, 3, 0)
			*rac.cell = cellOf{cp: 0, wide: page.SpacerTail}.cell()
		}
	}

	// Resize
	s.Resize(Resize{Cols: 3})
	expectEq(t, s.cols, 3)
	expectEq(t, s.countRows(), 2)

	{
		expect(t, s.pages.first == s.pages.last)
		pg := s.pages.first.Page()

		{
			rac := rowAndCell(pg, 0, 0)
			expectEq(t, rac.cell.Codepoint(), 0x1F468)
			expectEq(t, rac.cell.Wide(), page.WideChar)

			cps := pg.LookupGrapheme(rac.row, rac.x)
			expectEq(t, len(cps), 6)
			expectEq(t, cps[0], 0x200D)
			expectEq(t, cps[1], 0x1F468)
			expectEq(t, cps[2], 0x200D)
			expectEq(t, cps[3], 0x1F466)
			expectEq(t, cps[4], 0x200D)
			expectEq(t, cps[5], 0x1F466)

			// Row should be wrapped
			expect(t, rac.row.Wrap())
		}
		{
			rac := rowAndCell(pg, 1, 0)
			expectEq(t, rac.cell.Codepoint(), 0)
			expectEq(t, rac.cell.Wide(), page.SpacerTail)
		}
		{
			rac := rowAndCell(pg, 2, 0)
			expectEq(t, rac.cell.Codepoint(), 0)
			expectEq(t, rac.cell.Wide(), page.SpacerHead)
		}

		{
			rac := rowAndCell(pg, 0, 0)
			expectEq(t, rac.cell.Codepoint(), 0x1F468)
			expectEq(t, rac.cell.Wide(), page.WideChar)

			cps := pg.LookupGrapheme(rac.row, rac.x)
			expectEq(t, len(cps), 6)
			expectEq(t, cps[0], 0x200D)
			expectEq(t, cps[1], 0x1F468)
			expectEq(t, cps[2], 0x200D)
			expectEq(t, cps[3], 0x1F466)
			expectEq(t, cps[4], 0x200D)
			expectEq(t, cps[5], 0x1F466)
		}
		{
			rac := rowAndCell(pg, 1, 1)
			expectEq(t, rac.cell.Codepoint(), 0)
			expectEq(t, rac.cell.Wide(), page.SpacerTail)
		}
	}
}

// zig: terminal/PageList.zig: PageList resize reflow less cols copy kitty placeholder
func TestResizeReflowLessColsCopyKittyPlaceholder(t *testing.T) {
	s := newList(t, Options{Cols: 4, Rows: 2, MaxSize: new(0)})
	{
		expect(t, s.pages.first == s.pages.last)
		pg := s.pages.first.Page()

		// Write unicode placeholders
		for x := range s.cols - 1 {
			rac := rowAndCell(pg, x, 0)
			rac.row.SetKittyVirtualPlaceholder(true)
			*rac.cell = page.NewCell(page.KittyPlaceholder)
		}
	}

	// Resize
	s.Resize(Resize{Cols: 2})
	expectEq(t, s.cols, 2)
	expectEq(t, s.countRows(), 2)

	it := s.RowIterator(RightDown, point.Active.At(0, 0), nil)
	for offset, ok := it.Next(); ok; offset, ok = it.Next() {
		for x := range s.cols - 1 {
			offsetCopy := offset
			offsetCopy.X = x
			rac := offsetCopy.rac()

			row := rac.row
			expect(t, row.KittyVirtualPlaceholder())
		}
	}
}

// zig: terminal/PageList.zig: PageList resize reflow more cols clears kitty placeholder
func TestResizeReflowMoreColsClearsKittyPlaceholder(t *testing.T) {
	s := newList(t, Options{Cols: 4, Rows: 2, MaxSize: new(0)})
	{
		expect(t, s.pages.first == s.pages.last)
		pg := s.pages.first.Page()

		// Write unicode placeholders
		for x := range s.cols - 1 {
			rac := rowAndCell(pg, x, 0)
			rac.row.SetKittyVirtualPlaceholder(true)
			*rac.cell = page.NewCell(page.KittyPlaceholder)
		}
	}

	// Resize smaller then larger
	s.Resize(Resize{Cols: 2})
	s.Resize(Resize{Cols: 4})
	expectEq(t, s.cols, 4)
	expectEq(t, s.countRows(), 2)

	it := s.RowIterator(RightDown, point.Active.At(0, 0), nil)
	{
		row := must(it.Next())
		rac := row.rac()
		expect(t, rac.row.KittyVirtualPlaceholder())
	}
	{
		row := must(it.Next())
		rac := row.rac()
		expect(t, !rac.row.KittyVirtualPlaceholder())
	}
	expect(t, !okOf(it.Next()))
}

// zig: terminal/PageList.zig: PageList resize reflow wrap moves kitty placeholder
func TestResizeReflowWrapMovesKittyPlaceholder(t *testing.T) {
	s := newList(t, Options{Cols: 4, Rows: 2, MaxSize: new(0)})
	{
		expect(t, s.pages.first == s.pages.last)
		pg := s.pages.first.Page()

		// Write unicode placeholders
		for x := 2; x < s.cols-1; x++ {
			rac := rowAndCell(pg, x, 0)
			rac.row.SetKittyVirtualPlaceholder(true)
			*rac.cell = page.NewCell(page.KittyPlaceholder)
		}
	}

	s.Resize(Resize{Cols: 2})
	expectEq(t, s.cols, 2)
	expectEq(t, s.countRows(), 2)

	it := s.RowIterator(RightDown, point.Active.At(0, 0), nil)
	{
		row := must(it.Next())
		rac := row.rac()
		expect(t, !rac.row.KittyVirtualPlaceholder())
	}
	{
		row := must(it.Next())
		rac := row.rac()
		expect(t, rac.row.KittyVirtualPlaceholder())
	}
	expect(t, !okOf(it.Next()))
}
