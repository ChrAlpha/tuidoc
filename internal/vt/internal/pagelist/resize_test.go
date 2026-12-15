// Ported from Ghostty src/terminal/PageList.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package pagelist

import (
	"testing"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/page"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/point"
)

// zig: terminal/PageList.zig: PageList resize (no reflow) more rows
func TestResizeNoReflowMoreRows(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 3, MaxSize: new(0)})
	expectEq(t, s.countRows(), 3)

	// Put a tracked pin in the history
	p := s.TrackPin(must(s.Pin(point.Active.At(0, 2))))
	defer s.UntrackPin(p)

	// Resize
	s.Resize(Resize{Rows: 10, NoReflow: true})
	expectEq(t, s.rows, 10)
	expectEq(t, s.countRows(), 10)

	// Our cursor should not move because we have no scrollback so
	// we just grew.
	expectEq(t, must(s.PointFromPin(point.Active, *p)), point.Active.At(0, 2))

	{
		pt := must(s.GetCell(point.Active.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 0))
	}
}

// zig: terminal/PageList.zig: PageList resize (no reflow) more rows with history
func TestResizeNoReflowMoreRowsWithHistory(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 3})
	s.growRows(50)
	{
		pt := must(s.GetCell(point.Active.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 50))
	}

	// Put a tracked pin in the history
	p := s.TrackPin(must(s.Pin(point.Active.At(0, 2))))
	defer s.UntrackPin(p)

	// Resize
	s.Resize(Resize{Rows: 5, NoReflow: true})
	expectEq(t, s.rows, 5)
	expectEq(t, s.countRows(), 53)

	// Our cursor should move since it's in the scrollback
	expectEq(t, must(s.PointFromPin(point.Active, *p)), point.Active.At(0, 4))

	{
		pt := must(s.GetCell(point.Active.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 48))
	}
}

// zig: terminal/PageList.zig: PageList resize (no reflow) less rows
func TestResizeNoReflowLessRows(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 10, MaxSize: new(0)})
	expectEq(t, s.countRows(), 10)

	// This is required for our writing below to work
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()

	// Write into all rows so we don't get trim behavior
	for y := range s.rows {
		rac := rowAndCell(pg, 0, y)
		*rac.cell = page.NewCell('A')
	}

	// Resize
	s.Resize(Resize{Rows: 5, NoReflow: true})
	expectEq(t, s.rows, 5)
	expectEq(t, s.countRows(), 10)
	{
		pt := must(s.GetCell(point.Active.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 5))
	}
}

// zig: terminal/PageList.zig: PageList resize (no reflow) one rows
func TestResizeNoReflowOneRows(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 10, MaxSize: new(0)})
	expectEq(t, s.countRows(), 10)

	// This is required for our writing below to work
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()

	// Write into all rows so we don't get trim behavior
	for y := range s.rows {
		rac := rowAndCell(pg, 0, y)
		*rac.cell = page.NewCell('A')
	}

	// Resize
	s.Resize(Resize{Rows: 1, NoReflow: true})
	expectEq(t, s.rows, 1)
	expectEq(t, s.countRows(), 10)
	{
		pt := must(s.GetCell(point.Active.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 9))
	}
}

// zig: terminal/PageList.zig: PageList resize (no reflow) less rows cursor on bottom
func TestResizeNoReflowLessRowsCursorOnBottom(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 10, MaxSize: new(0)})
	expectEq(t, s.countRows(), 10)

	// This is required for our writing below to work
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()

	// Write into all rows so we don't get trim behavior
	for y := range s.rows {
		rac := rowAndCell(pg, 0, y)
		*rac.cell = page.NewCell(uint32(y))
	}

	// Put a tracked pin in the history
	p := s.TrackPin(must(s.Pin(point.Active.At(0, 9))))
	defer s.UntrackPin(p)
	{
		cursor := must(s.PointFromPin(point.Active, *p))
		get := must(s.GetCell(point.Active.At(cursor.X, cursor.Y)))
		expectEq(t, get.Cell.Codepoint(), 9)
	}

	// Resize
	s.Resize(Resize{Rows: 5, NoReflow: true})
	expectEq(t, s.rows, 5)
	expectEq(t, s.countRows(), 10)

	// Our cursor should move since it's in the scrollback
	expectEq(t, must(s.PointFromPin(point.Active, *p)), point.Active.At(0, 4))

	{
		pt := must(s.GetCell(point.Active.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 5))
	}
}

// zig: terminal/PageList.zig: PageList resize (no reflow) less rows cursor in scrollback
func TestResizeNoReflowLessRowsCursorInScrollback(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 10, MaxSize: new(0)})
	expectEq(t, s.countRows(), 10)

	// This is required for our writing below to work
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()

	// Write into all rows so we don't get trim behavior
	for y := range s.rows {
		rac := rowAndCell(pg, 0, y)
		*rac.cell = page.NewCell(uint32(y))
	}

	// Put a tracked pin in the history
	p := s.TrackPin(must(s.Pin(point.Active.At(0, 2))))
	defer s.UntrackPin(p)
	{
		cursor := must(s.PointFromPin(point.Active, *p))
		get := must(s.GetCell(point.Active.At(cursor.X, cursor.Y)))
		expectEq(t, get.Cell.Codepoint(), 2)
	}

	// Resize
	s.Resize(Resize{Rows: 5, NoReflow: true})
	expectEq(t, s.rows, 5)
	expectEq(t, s.countRows(), 10)

	// Our cursor should move since it's in the scrollback
	expect(t, !okOf(s.PointFromPin(point.Active, *p)))
	expectEq(t, must(s.PointFromPin(point.Screen, *p)), point.Screen.At(0, 2))

	{
		pt := must(s.GetCell(point.Active.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 5))
	}
}

// zig: terminal/PageList.zig: PageList scrollClear skips blank rows and stops at a spacer
func TestScrollClearSkipsBlankRowsAndStopsAtASpacer(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 6, MaxSize: new(0)})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()
	for y := range s.rows {
		pg.Row(y).SetBlank(false)
	}

	// From the top: text, a wide spacer head with no text, a styled
	// cell with no text, a zero row without the blank bit (the bit is
	// only a hint), and two rows marked blank.
	*rowAndCell(pg, 0, 0).cell = page.NewCell('A')
	rowAndCell(pg, s.cols-1, 1).cell.SetWide(page.SpacerHead)
	pg.Row(1).SetWrap(true)
	rowAndCell(pg, 3, 2).cell.SetStyleID(noErr2(pg.Styles.Add(page.Style{Flags: page.Bold})))
	pg.Row(2).SetStyled(true)
	pg.Row(4).SetBlank(true)
	pg.Row(5).SetBlank(true)
	noErr(t, pg.VerifyIntegrity())

	// Every row below the spacer is empty, so the text and the spacer
	// row scroll into history.
	before := s.countRows()
	s.ScrollClear()
	expectEq(t, s.countRows()-before, 2)
}

// zig: terminal/PageList.zig: PageList resize (no reflow) less rows trims blank lines
func TestResizeNoReflowLessRowsTrimsBlankLines(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 5, MaxSize: new(0)})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()

	// Write codepoint into first line
	{
		rac := rowAndCell(pg, 0, 0)
		*rac.cell = page.NewCell('A')
	}

	// Fill remaining lines with a background color
	for y := 1; y < s.rows; y++ {
		rac := rowAndCell(pg, 0, y)
		*rac.cell = page.NewBgRGBCell(0xFF, 0, 0)
	}

	// Put a tracked pin in the history
	p := s.TrackPin(must(s.Pin(point.Active.At(0, 0))))
	defer s.UntrackPin(p)
	{
		cursor := must(s.PointFromPin(point.Active, *p))
		get := must(s.GetCell(point.Active.At(cursor.X, cursor.Y)))
		expectEq(t, get.Cell.Codepoint(), 'A')
	}

	// Resize
	s.Resize(Resize{Rows: 2, NoReflow: true})
	expectEq(t, s.rows, 2)
	expectEq(t, s.countRows(), 2)

	// Our cursor should not move since we trimmed
	expectEq(t, must(s.PointFromPin(point.Active, *p)), point.Active.At(0, 0))

	{
		pt := must(s.GetCell(point.Active.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 0))
	}
}

// zig: terminal/PageList.zig: PageList resize (no reflow) less rows trims blank lines cursor in blank line
func TestResizeNoReflowLessRowsTrimsBlankLinesCursorInBlankLine(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 5, MaxSize: new(0)})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()

	// Write codepoint into first line
	{
		rac := rowAndCell(pg, 0, 0)
		*rac.cell = page.NewCell('A')
	}

	// Fill remaining lines with a background color
	for y := 1; y < s.rows; y++ {
		rac := rowAndCell(pg, 0, y)
		*rac.cell = page.NewBgRGBCell(0xFF, 0, 0)
	}

	// Put a tracked pin in a blank line
	p := s.TrackPin(must(s.Pin(point.Active.At(0, 3))))
	defer s.UntrackPin(p)

	// Resize
	s.Resize(Resize{Rows: 2, NoReflow: true})
	expectEq(t, s.rows, 2)
	expectEq(t, s.countRows(), 4)

	// Our cursor should not move since we trimmed
	expectEq(t, must(s.PointFromPin(point.Active, *p)), point.Active.At(0, 1))
}

// zig: terminal/PageList.zig: PageList resize (no reflow) less rows trims blank lines erases pages
func TestResizeNoReflowLessRowsTrimsBlankLinesErasesPages(t *testing.T) {
	s := newList(t, Options{Cols: 100, Rows: 5, MaxSize: new(0)})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()

	// Resize to take up two pages
	{
		rows := int(pg.Capacity().Rows) + 10
		s.Resize(Resize{Rows: rows, NoReflow: true})
		expectEq(t, s.countPages(), 2)
	}

	// Write codepoint into first line
	{
		rac := rowAndCell(pg, 0, 0)
		*rac.cell = page.NewCell('A')
	}

	// Resize down. Every row except the first is blank so we
	// should erase the second page.
	s.Resize(Resize{Rows: 5, NoReflow: true})
	expectEq(t, s.rows, 5)
	expectEq(t, s.countRows(), 5)
	expectEq(t, s.countPages(), 1)
}

// zig: terminal/PageList.zig: PageList resize (no reflow) more rows extends blank lines
func TestResizeNoReflowMoreRowsExtendsBlankLines(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 3, MaxSize: new(0)})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()

	// Write codepoint into first line
	{
		rac := rowAndCell(pg, 0, 0)
		*rac.cell = page.NewCell('A')
	}

	// Fill remaining lines with a background color
	for y := 1; y < s.rows; y++ {
		rac := rowAndCell(pg, 0, y)
		*rac.cell = page.NewBgRGBCell(0xFF, 0, 0)
	}

	// Resize
	s.Resize(Resize{Rows: 7, NoReflow: true})
	expectEq(t, s.rows, 7)
	expectEq(t, s.countRows(), 7)
	{
		pt := must(s.GetCell(point.Active.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 0))
	}
}

// zig: terminal/PageList.zig: PageList resize (no reflow) more rows contains viewport
func TestResizeNoReflowMoreRowsContainsViewport(t *testing.T) {
	// When the rows are increased we need to make sure that the viewport
	// doesn't end up below the active area if it's currently in pin mode.
	s := newList(t, Options{Cols: 5, Rows: 5, MaxSize: new(1)})
	expect(t, s.pages.first == s.pages.last)

	// Make it so we have scrollback
	s.Grow()

	expectEq(t, s.rows, 5)
	expectEq(t, s.countRows(), 6)

	// Set viewport above active by scrolling up one.
	s.ScrollDeltaRow(-1)
	// The viewport should be a pin now.
	expectEq(t, s.viewport, ViewportTop)

	// Resize
	s.Resize(Resize{Rows: 7, NoReflow: true})
	expectEq(t, s.rows, 7)
	expectEq(t, s.countRows(), 7)

	// Question: maybe the viewport should actually be in the active
	// here and not pinned to the top.
	expectEq(t, s.viewport, ViewportTop)
}

// zig: terminal/PageList.zig: PageList resize (no reflow) less cols
func TestResizeNoReflowLessCols(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 10, MaxSize: new(0)})

	// Resize
	s.Resize(Resize{Cols: 5, NoReflow: true})
	expectEq(t, s.cols, 5)
	expectEq(t, s.countRows(), 10)

	it := s.RowIterator(RightDown, point.Screen.At(0, 0), nil)
	for offset, ok := it.Next(); ok; offset, ok = it.Next() {
		rac := offset.rac()
		cells := offset.Node.Page().Cells(rac.row)
		expectEq(t, len(cells), 5)
	}
}

// zig: terminal/PageList.zig: PageList resize (no reflow) less cols pin in trimmed cols
func TestResizeNoReflowLessColsPinInTrimmedCols(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 10, MaxSize: new(0)})

	// Put a tracked pin in the history
	p := s.TrackPin(must(s.Pin(point.Active.At(8, 2))))
	defer s.UntrackPin(p)

	// Resize
	s.Resize(Resize{Cols: 5, NoReflow: true})
	expectEq(t, s.cols, 5)
	expectEq(t, s.countRows(), 10)

	it := s.RowIterator(RightDown, point.Screen.At(0, 0), nil)
	for offset, ok := it.Next(); ok; offset, ok = it.Next() {
		rac := offset.rac()
		cells := offset.Node.Page().Cells(rac.row)
		expectEq(t, len(cells), 5)
	}

	expectEq(t, must(s.PointFromPin(point.Active, *p)), point.Active.At(4, 2))
}

// zig: terminal/PageList.zig: PageList resize (no reflow) less cols clears graphemes
func TestResizeNoReflowLessColsClearsGraphemes(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 10, MaxSize: new(0)})

	// Add a grapheme.
	pg := s.pages.first.Page()
	{
		rac := rowAndCell(pg, 9, 0)
		*rac.cell = page.NewCell('A')
		noErr(t, pg.AppendGrapheme(rac.row, rac.x, 'A'))
	}
	expectEq(t, pg.GraphemeCount(), 1)

	// Resize
	s.Resize(Resize{Cols: 5, NoReflow: true})
	expectEq(t, s.cols, 5)
	expectEq(t, s.countRows(), 10)

	it := s.PageIterator(RightDown, point.Screen.At(0, 0), nil)
	for chunk, ok := it.Next(); ok; chunk, ok = it.Next() {
		expectEq(t, chunk.Node.Page().GraphemeCount(), 0)
	}
}

// zig: terminal/PageList.zig: PageList resize (no reflow) more cols
func TestResizeNoReflowMoreCols(t *testing.T) {
	s := newList(t, Options{Cols: 5, Rows: 3, MaxSize: new(0)})

	// Resize
	s.Resize(Resize{Cols: 10, NoReflow: true})
	expectEq(t, s.cols, 10)
	expectEq(t, s.countRows(), 3)

	it := s.RowIterator(RightDown, point.Screen.At(0, 0), nil)
	for offset, ok := it.Next(); ok; offset, ok = it.Next() {
		rac := offset.rac()
		cells := offset.Node.Page().Cells(rac.row)
		expectEq(t, len(cells), 10)
	}
}

// zig: terminal/PageList.zig: PageList resize (no reflow) more cols with spacer head
func TestResizeNoReflowMoreColsWithSpacerHead(t *testing.T) {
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
			*rac.cell = cellOf{cp: 0, wide: page.SpacerHead}.cell()
		}
		{
			rac := rowAndCell(pg, 0, 1)
			*rac.cell = cellOf{cp: '😀', wide: page.WideChar}.cell()
		}
		{
			rac := rowAndCell(pg, 1, 1)
			*rac.cell = cellOf{cp: 0, wide: page.SpacerTail}.cell()
		}
	}

	// Resize
	s.Resize(Resize{Cols: 3, NoReflow: true})
	expectEq(t, s.cols, 3)
	expectEq(t, s.countRows(), 3)

	{
		expect(t, s.pages.first == s.pages.last)
		pg := s.pages.first.Page()

		{
			rac := rowAndCell(pg, 0, 0)
			expectEq(t, rac.cell.Codepoint(), 'x')
			expectEq(t, rac.cell.Wide(), page.Narrow)
			// try testing.expect(!rac.row.wrap);
		}
		{
			rac := rowAndCell(pg, 1, 0)
			expectEq(t, rac.cell.Codepoint(), 0)
			expectEq(t, rac.cell.Wide(), page.Narrow)
		}
		{
			rac := rowAndCell(pg, 2, 0)
			expectEq(t, rac.cell.Codepoint(), 0)
			expectEq(t, rac.cell.Wide(), page.Narrow)
		}
	}
}

// zig: terminal/PageList.zig: PageList resize (no reflow) grow cols fast path with spacer head
func TestResizeNoReflowGrowColsFastPathWithSpacerHead(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 3, MaxSize: new(0)})

	// Shrink to 5 cols. The page keeps capacity for 10 cols.
	s.Resize(Resize{Cols: 5, NoReflow: true})
	expectEq(t, s.cols, 5)

	// Place a spacer_head at the last column (col 4) on two rows
	// to simulate a wide character that didn't fit at the right edge.
	{
		pg := s.pages.first.Page()

		// Row 0: 'x' at col 0..3, spacer_head at col 4, wrap = true
		{
			rac := rowAndCell(pg, 0, 0)
			*rac.cell = page.NewCell('x')
		}
		{
			rac := rowAndCell(pg, 4, 0)
			*rac.cell = cellOf{cp: 0, wide: page.SpacerHead}.cell()
			rac.row.SetWrap(true)
		}

		// Row 1: spacer_head at col 4, wrap = true
		{
			rac := rowAndCell(pg, 4, 1)
			*rac.cell = cellOf{cp: 0, wide: page.SpacerHead}.cell()
			rac.row.SetWrap(true)
		}
	}

	// Grow back to 10 cols. This must not leave stale spacer_head
	// cells at col 4 (which is no longer the last column).
	s.Resize(Resize{Cols: 10, NoReflow: true})
	expectEq(t, s.cols, 10)

	// Verify the old spacer_head positions are now narrow.
	{
		pg := s.pages.first.Page()
		{
			rac := rowAndCell(pg, 4, 0)
			expectEq(t, rac.cell.Wide(), page.Narrow)
			expect(t, !rac.row.Wrap())
		}
		{
			rac := rowAndCell(pg, 4, 1)
			expectEq(t, rac.cell.Wide(), page.Narrow)
			expect(t, !rac.row.Wrap())
		}
	}
}

// zig: terminal/PageList.zig: PageList resize (no reflow) more cols forces less rows per page
func TestResizeNoReflowMoreColsForcesLessRowsPerPage(t *testing.T) {
	// This test requires initially that our rows fit into one page.
	cols := 5
	rows := 150
	expect(t, int(must(page.StdCapacity.AdjustCols(uint16(cols))).Rows) >= rows)
	s := newList(t, Options{Cols: cols, Rows: rows, MaxSize: new(0)})

	// Then we need to resize our cols so that our rows per page shrinks.
	// This will force our resize to split our rows across two pages.
	{
		newCols := colsForFewerRows(50, rows)
		s.Resize(Resize{Cols: newCols, NoReflow: true})
		expectEq(t, s.cols, newCols)
		expectEq(t, s.countRows(), rows)
	}

	// Every page except the last should be full
	{
		it := s.pages.first
		for pg := it; pg != nil; pg = pg.next {
			if pg == s.pages.last {
				break
			}
			expectEq(t, pg.Rows(), int(pg.Capacity().Rows))
		}
	}

	// Now we need to resize again to a col size that further shrinks
	// our last capacity.
	{
		pg := s.pages.first.Page()
		expect(t, int(pg.Size.Rows) == int(pg.Capacity().Rows))
		newCols := colsForFewerRows(int(pg.Size.Cols)+50, int(pg.Size.Rows))

		s.Resize(Resize{Cols: newCols, NoReflow: true})
		expectEq(t, s.cols, newCols)
		expectEq(t, s.countRows(), rows)
	}

	// Every page except the last should be full
	{
		it := s.pages.first
		for pg := it; pg != nil; pg = pg.next {
			if pg == s.pages.last {
				break
			}
			expectEq(t, pg.Rows(), int(pg.Capacity().Rows))
		}
	}
}

// zig: terminal/PageList.zig: PageList resize (no reflow) less cols then more cols
func TestResizeNoReflowLessColsThenMoreCols(t *testing.T) {
	s := newList(t, Options{Cols: 5, Rows: 3, MaxSize: new(0)})

	// Resize less
	s.Resize(Resize{Cols: 2, NoReflow: true})
	expectEq(t, s.cols, 2)

	// Resize
	s.Resize(Resize{Cols: 5, NoReflow: true})
	expectEq(t, s.cols, 5)
	expectEq(t, s.countRows(), 3)

	it := s.RowIterator(RightDown, point.Screen.At(0, 0), nil)
	for offset, ok := it.Next(); ok; offset, ok = it.Next() {
		rac := offset.rac()
		cells := offset.Node.Page().Cells(rac.row)
		expectEq(t, len(cells), 5)
	}
}

// zig: terminal/PageList.zig: PageList resize (no reflow) less rows and cols
func TestResizeNoReflowLessRowsAndCols(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 10, MaxSize: new(0)})

	// Resize less
	s.Resize(Resize{Cols: 5, Rows: 7, NoReflow: true})
	expectEq(t, s.cols, 5)
	expectEq(t, s.rows, 7)

	it := s.RowIterator(RightDown, point.Screen.At(0, 0), nil)
	for offset, ok := it.Next(); ok; offset, ok = it.Next() {
		rac := offset.rac()
		cells := offset.Node.Page().Cells(rac.row)
		expectEq(t, len(cells), 5)
	}
}

// zig: terminal/PageList.zig: PageList resize less rows and cols cursor at bottom
func TestResizeLessRowsAndColsCursorAtBottom(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24, MaxSize: new(0)})

	cursorPin := s.TrackPin(must(s.Pin(point.Active.At(0, s.rows-1))))
	defer s.UntrackPin(cursorPin)

	// Shrink both axes such that the original cursor.y is strictly past the
	// new row count, so resizeWithoutReflow leaves self.rows < c.y + 1.
	s.Resize(Resize{Cols: 79, Rows: 20, Cursor: &ResizeCursor{X: 0, Y: 23, Pin: cursorPin}})
	expectEq(t, s.cols, 79)
	expectEq(t, s.rows, 20)

	// remaining_rows saturates to 0, so the cursor lands on the new bottom row.
	expectEq(t, must(s.PointFromPin(point.Active, *cursorPin)), point.Active.At(0, s.rows-1))
}

// zig: terminal/PageList.zig: PageList resize less rows and cols cursor near top pushed to scrollback
func TestResizeLessRowsAndColsCursorNearTopPushedToScrollback(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})

	// Fill every active row with non-blank content so that shrinking rows
	// can't trim trailing blank lines and instead pushes the top rows into
	// scrollback.
	{
		it := s.RowIterator(RightDown, point.Active.At(0, 0), nil)
		for p, ok := it.Next(); ok; p, ok = it.Next() {
			rac := p.rac()
			cells := p.Node.Page().Cells(rac.row)
			for x := range cells {
				cell := &cells[x]
				*cell = page.NewCell(uint32('A' + (x % 26)))
			}
		}
	}

	// Cursor near the top of the active area. After we shrink rows the active
	// area top moves down past this pin, so it ends up in scrollback.
	cursorPin := s.TrackPin(must(s.Pin(point.Active.At(0, 0))))
	defer s.UntrackPin(cursorPin)

	// Shrink both axes with reflow. resizeWithoutReflow shrinks self.rows
	// first, leaving the cursor pin above the new active area, then resizeCols
	// walks .left_up from the cursor pin toward the active-area top.
	s.Resize(Resize{Cols: 79, Rows: 20, Cursor: &ResizeCursor{X: 0, Y: 0, Pin: cursorPin}})
	expectEq(t, s.cols, 79)
	expectEq(t, s.rows, 20)

	// The active area is anchored to the bottom, so shrinking rows pushed the
	// top-of-screen cursor into scrollback: it no longer resolves to an
	// active-area coordinate, but it remains a valid screen pin.
	expect(t, !okOf(s.PointFromPin(point.Active, *cursorPin)))
	expect(t, okOf(s.PointFromPin(point.Screen, *cursorPin)))

	// Integrity must hold after the resize.
	s.AssertIntegrity()
}

// zig: terminal/PageList.zig: PageList resize (no reflow) more rows and less cols
func TestResizeNoReflowMoreRowsAndLessCols(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 10, MaxSize: new(0)})

	// Resize less
	s.Resize(Resize{Cols: 5, Rows: 20, NoReflow: true})
	expectEq(t, s.cols, 5)
	expectEq(t, s.rows, 20)
	expectEq(t, s.countRows(), 20)

	it := s.RowIterator(RightDown, point.Screen.At(0, 0), nil)
	for offset, ok := it.Next(); ok; offset, ok = it.Next() {
		rac := offset.rac()
		cells := offset.Node.Page().Cells(rac.row)
		expectEq(t, len(cells), 5)
	}
}

// zig: terminal/PageList.zig: PageList resize more rows and cols doesn't fit in single std page
func TestResizeMoreRowsAndColsDoesnTFitInSingleStdPage(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 10, MaxSize: new(0)})

	// Resize to a size that requires more than one page to fit our rows.
	newCols := 600
	newRows := 600
	c := must(page.StdCapacity.AdjustCols(uint16(newCols)))
	expect(t, int(c.Rows) < newRows)

	s.Resize(Resize{Cols: newCols, Rows: newRows})
	expectEq(t, s.cols, newCols)
	expectEq(t, s.rows, newRows)
	expectEq(t, s.countRows(), newRows)
}

// zig: terminal/PageList.zig: PageList resize (no reflow) empty screen
func TestResizeNoReflowEmptyScreen(t *testing.T) {
	s := newList(t, Options{Cols: 5, Rows: 5, MaxSize: new(0)})

	// Resize
	s.Resize(Resize{Cols: 10, Rows: 10, NoReflow: true})
	expectEq(t, s.cols, 10)
	expectEq(t, s.rows, 10)
	expectEq(t, s.countRows(), 10)

	it := s.RowIterator(RightDown, point.Screen.At(0, 0), nil)
	for offset, ok := it.Next(); ok; offset, ok = it.Next() {
		rac := offset.rac()
		cells := offset.Node.Page().Cells(rac.row)
		expectEq(t, len(cells), 10)
	}
}

// zig: terminal/PageList.zig: PageList resize (no reflow) more cols forces smaller cap
func TestResizeNoReflowMoreColsForcesSmallerCap(t *testing.T) {
	// We want a cap that forces us to have less rows
	c := must(page.StdCapacity.AdjustCols(uint16(100)))
	cap2 := must(page.StdCapacity.AdjustCols(uint16(500)))
	expectEq(t, int(cap2.Cols), 500)
	expect(t, int(cap2.Rows) < int(c.Rows))

	// Create initial cap, fits in one page
	s := newList(t, Options{Cols: int(c.Cols), Rows: int(c.Rows)})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()
	for y := range s.rows {
		for x := range s.cols {
			rac := rowAndCell(pg, x, y)
			*rac.cell = page.NewCell('A')
		}
	}

	// Resize to our large cap
	rows := s.countRows()
	s.Resize(Resize{Cols: int(cap2.Cols), NoReflow: true})

	// Our total rows should be the same, and contents should be the same.
	expectEq(t, s.countRows(), rows)
	it := s.RowIterator(RightDown, point.Screen.At(0, 0), nil)
	for offset, ok := it.Next(); ok; offset, ok = it.Next() {
		rac := offset.rac()
		cells := offset.Node.Page().Cells(rac.row)
		expectEq(t, len(cells), int(cap2.Cols))
		expectEq(t, cells[0].Codepoint(), 'A')
	}
}

// zig: terminal/PageList.zig: PageList resize (no reflow) more rows adds blank rows if cursor at bottom
func TestResizeNoReflowMoreRowsAddsBlankRowsIfCursorAtBottom(t *testing.T) {
	s := newList(t, Options{Cols: 5, Rows: 3})

	// Grow to 5 total rows, simulating 3 active + 2 scrollback
	s.growRows(2)
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()
	for y := range s.countRows() {
		rac := rowAndCell(pg, 0, y)
		*rac.cell = page.NewCell(uint32(y))
	}

	// Active should be on row 3
	{
		pt := must(s.GetCell(point.Active.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 2))
	}

	// Put a tracked pin in the history
	p := s.TrackPin(must(s.Pin(point.Active.At(0, s.rows-2))))
	defer s.UntrackPin(p)
	originalCursor := must(s.PointFromPin(point.Active, *p))
	{
		get := must(s.GetCell(point.Active.At(originalCursor.X, originalCursor.Y)))
		expectEq(t, get.Cell.Codepoint(), 3)
	}

	// Resize
	s.limits.resize(s.cols, 10)
	s.resizeWithoutReflow(s.cols, 10, Resize{NoReflow: true, Cursor: &ResizeCursor{X: 0, Y: s.rows - 2}})
	expectEq(t, s.cols, 5)
	expectEq(t, s.rows, 10)

	// Our cursor should not change
	expectEq(t, must(s.PointFromPin(point.Active, *p)), originalCursor)

	// 12 because we have our 10 rows in the active + 2 in the scrollback
	// because we're preserving the cursor.
	expectEq(t, s.countRows(), 12)

	// Active should be at the same place it was.
	{
		pt := must(s.GetCell(point.Active.At(0, 0))).ScreenPoint()
		expectEq(t, pt, point.Screen.At(0, 2))
	}

	// Go through our active, we should get only 3,4,5
	for y := range 3 {
		get := must(s.GetCell(point.Active.At(0, y)))
		expected := y + 2
		expectEq(t, get.Cell.Codepoint(), expected)
	}
}
