// Ported from Ghostty src/terminal/PageList.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package pagelist

import (
	"testing"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/color"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/page"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/point"
)

// zig: terminal/PageList.zig: PageList split at middle row
func TestSplitAtMiddleRow(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 10, MaxSize: new(0)})

	pg := s.pages.first.Page()

	// Write content to rows: row 0 gets codepoint 0, row 1 gets 1, etc.
	for y := range int(pg.Size.Rows) {
		rac := rowAndCell(pg, 0, y)
		*rac.cell = page.NewCell(uint32(y))
	}

	// Split at row 5 (middle)
	splitPin := Pin{Node: s.pages.first, Y: 5, X: 0}
	noErr(t, s.Split(splitPin))

	// Verify two pages exist
	expect(t, s.pages.first != nil)
	expect(t, s.pages.first.next != nil)

	firstPage := s.pages.first.Page()
	secondPage := s.pages.first.next.Page()

	// First page should have rows 0-4 (5 rows)
	expectEq(t, int(firstPage.Size.Rows), 5)
	// Second page should have rows 5-9 (5 rows)
	expectEq(t, int(secondPage.Size.Rows), 5)

	// Verify content in first page is preserved (rows 0-4 have codepoints 0-4)
	for y := range 5 {
		rac := rowAndCell(firstPage, 0, y)
		expectEq(t, rac.cell.Codepoint(), y)
	}

	// Verify content in second page (original rows 5-9, now at y=0-4)
	for y := range 5 {
		rac := rowAndCell(secondPage, 0, y)
		expectEq(t, rac.cell.Codepoint(), y+5)
	}
}

// zig: terminal/PageList.zig: PageList split at row 0 is no-op
func TestSplitAtRow0IsNoOp(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 10, MaxSize: new(0)})

	pg := s.pages.first.Page()

	// Write content to all rows
	for y := range int(pg.Size.Rows) {
		rac := rowAndCell(pg, 0, y)
		*rac.cell = page.NewCell(uint32(y))
	}

	// Split at row 0 should be a no-op
	splitPin := Pin{Node: s.pages.first, Y: 0, X: 0}
	noErr(t, s.Split(splitPin))

	// Verify only one page exists (no split occurred)
	expect(t, s.pages.first != nil)
	expect(t, s.pages.first.next == nil)

	// Verify all content is still in the original page
	expectEq(t, int(pg.Size.Rows), 10)
	for y := range 10 {
		rac := rowAndCell(pg, 0, y)
		expectEq(t, rac.cell.Codepoint(), y)
	}
}

// zig: terminal/PageList.zig: PageList split at last row
func TestSplitAtLastRow(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 10, MaxSize: new(0)})

	pg := s.pages.first.Page()

	// Write content to all rows
	for y := range int(pg.Size.Rows) {
		rac := rowAndCell(pg, 0, y)
		*rac.cell = page.NewCell(uint32(y))
	}

	// Split at last row (row 9)
	splitPin := Pin{Node: s.pages.first, Y: 9, X: 0}
	noErr(t, s.Split(splitPin))

	// Verify two pages exist
	expect(t, s.pages.first != nil)
	expect(t, s.pages.first.next != nil)

	firstPage := s.pages.first.Page()
	secondPage := s.pages.first.next.Page()

	// First page should have 9 rows
	expectEq(t, int(firstPage.Size.Rows), 9)
	// Second page should have 1 row
	expectEq(t, int(secondPage.Size.Rows), 1)

	// Verify content in second page (original row 9, now at y=0)
	rac := rowAndCell(secondPage, 0, 0)
	expectEq(t, rac.cell.Codepoint(), 9)
}

// zig: terminal/PageList.zig: PageList split single row page returns OutOfSpace
func TestSplitSingleRowPageReturnsOutOfSpace(t *testing.T) {
	// Initialize with 1 row
	s := newList(t, Options{Cols: 10, Rows: 1, MaxSize: new(0)})

	splitPin := Pin{Node: s.pages.first, Y: 0, X: 0}
	result := s.Split(splitPin)

	expectErr(t, result, ErrOutOfSpace)
}

// zig: terminal/PageList.zig: PageList split moves tracked pins
func TestSplitMovesTrackedPins(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 10, MaxSize: new(0)})

	// Track a pin at row 7
	tracked := s.TrackPin(Pin{Node: s.pages.first, Y: 7, X: 3})
	defer s.UntrackPin(tracked)

	// Split at row 5
	splitPin := Pin{Node: s.pages.first, Y: 5, X: 0}
	noErr(t, s.Split(splitPin))

	// The tracked pin should now be in the second page
	expect(t, tracked.Node == s.pages.first.next)
	// y should be adjusted: was 7, split at 5, so new y = 7 - 5 = 2
	expectEq(t, tracked.Y, 2)
	// x should remain unchanged
	expectEq(t, tracked.X, 3)
}

// zig: terminal/PageList.zig: PageList split tracked pin before split point unchanged
func TestSplitTrackedPinBeforeSplitPointUnchanged(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 10, MaxSize: new(0)})

	originalNode := s.pages.first

	// Track a pin at row 2 (before the split point)
	tracked := s.TrackPin(Pin{Node: originalNode, Y: 2, X: 5})
	defer s.UntrackPin(tracked)

	// Split at row 5
	splitPin := Pin{Node: originalNode, Y: 5, X: 0}
	noErr(t, s.Split(splitPin))

	// The tracked pin should remain in the original page
	expect(t, tracked.Node == s.pages.first)
	// y and x should be unchanged
	expectEq(t, tracked.Y, 2)
	expectEq(t, tracked.X, 5)
}

// zig: terminal/PageList.zig: PageList split tracked pin at split point moves to new page
func TestSplitTrackedPinAtSplitPointMovesToNewPage(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 10, MaxSize: new(0)})

	originalNode := s.pages.first

	// Track a pin at the exact split point (row 5)
	tracked := s.TrackPin(Pin{Node: originalNode, Y: 5, X: 4})
	defer s.UntrackPin(tracked)

	// Split at row 5
	splitPin := Pin{Node: originalNode, Y: 5, X: 0}
	noErr(t, s.Split(splitPin))

	// The tracked pin should be in the new page
	expect(t, tracked.Node == s.pages.first.next)
	// y should be 0 since it was at the split point: 5 - 5 = 0
	expectEq(t, tracked.Y, 0)
	// x should remain unchanged
	expectEq(t, tracked.X, 4)
}

// zig: terminal/PageList.zig: PageList split multiple tracked pins across regions
func TestSplitMultipleTrackedPinsAcrossRegions(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 10, MaxSize: new(0)})

	originalNode := s.pages.first

	// Track multiple pins in different regions
	pinBefore := s.TrackPin(Pin{Node: originalNode, Y: 1, X: 0})
	defer s.UntrackPin(pinBefore)
	pinAtSplit := s.TrackPin(Pin{Node: originalNode, Y: 5, X: 2})
	defer s.UntrackPin(pinAtSplit)
	pinAfter1 := s.TrackPin(Pin{Node: originalNode, Y: 7, X: 3})
	defer s.UntrackPin(pinAfter1)
	pinAfter2 := s.TrackPin(Pin{Node: originalNode, Y: 9, X: 8})
	defer s.UntrackPin(pinAfter2)

	// Split at row 5
	splitPin := Pin{Node: originalNode, Y: 5, X: 0}
	noErr(t, s.Split(splitPin))

	firstPage := s.pages.first
	secondPage := firstPage.next

	// Pin before split point stays in original page
	expect(t, pinBefore.Node == firstPage)
	expectEq(t, pinBefore.Y, 1)
	expectEq(t, pinBefore.X, 0)

	// Pin at split point moves to new page with y=0
	expect(t, pinAtSplit.Node == secondPage)
	expectEq(t, pinAtSplit.Y, 0)
	expectEq(t, pinAtSplit.X, 2)

	// Pins after split point move to new page with adjusted y
	expect(t, pinAfter1.Node == secondPage)
	expectEq(t, pinAfter1.Y, 2)
	// 7 - 5 = 2
	expectEq(t, pinAfter1.X, 3)

	expect(t, pinAfter2.Node == secondPage)
	expectEq(t, pinAfter2.Y, 4)
	// 9 - 5 = 4
	expectEq(t, pinAfter2.X, 8)
}

// zig: terminal/PageList.zig: PageList split tracked viewport_pin in split region moves correctly
func TestSplitTrackedViewportPinInSplitRegionMovesCorrectly(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 10, MaxSize: new(0)})

	originalNode := s.pages.first

	// Set viewport_pin to row 7 (after split point)
	s.viewportPin.Node = originalNode
	s.viewportPin.Y = 7
	s.viewportPin.X = 6

	// Split at row 5
	splitPin := Pin{Node: originalNode, Y: 5, X: 0}
	noErr(t, s.Split(splitPin))

	// viewport_pin should be in the new page
	expect(t, s.viewportPin.Node == s.pages.first.next)
	// y should be adjusted: 7 - 5 = 2
	expectEq(t, s.viewportPin.Y, 2)
	// x should remain unchanged
	expectEq(t, s.viewportPin.X, 6)
}

// zig: terminal/PageList.zig: PageList split middle page preserves linked list order
func TestSplitMiddlePagePreservesLinkedListOrder(t *testing.T) {
	// Create a single page with 12 rows
	s := newList(t, Options{Cols: 10, Rows: 12, MaxSize: new(0)})

	// Split at row 4 to create: page1 (rows 0-3), page2 (rows 4-11)
	firstNode := s.pages.first
	splitPin1 := Pin{Node: firstNode, Y: 4, X: 0}
	noErr(t, s.Split(splitPin1))

	// Now we have 2 pages
	page1 := s.pages.first
	page2 := s.pages.first.next
	expectEq(t, page1.Rows(), 4)
	expectEq(t, page2.Rows(), 8)

	// Split page2 at row 4 to create: page1 -> page2 (rows 0-3) -> page3 (rows 4-7)
	splitPin2 := Pin{Node: page2, Y: 4, X: 0}
	noErr(t, s.Split(splitPin2))

	// Now we have 3 pages
	first := s.pages.first
	middle := first.next
	last := middle.next

	// Verify linked list order: first -> middle -> last
	expectEq(t, first, page1)
	expectEq(t, middle, page2)
	expectEq(t, last, s.pages.last)

	// Verify prev pointers
	expect(t, first.prev == nil)
	expectEq(t, middle.prev, first)
	expectEq(t, last.prev, middle)

	// Verify next pointers
	expectEq(t, first.next, middle)
	expectEq(t, middle.next, last)
	expect(t, last.next == nil)

	// Verify row counts
	expectEq(t, first.Rows(), 4)
	expectEq(t, middle.Rows(), 4)
	expectEq(t, last.Rows(), 4)
}

// zig: terminal/PageList.zig: PageList split last page makes new page the last
func TestSplitLastPageMakesNewPageTheLast(t *testing.T) {
	// Create a single page with 10 rows
	s := newList(t, Options{Cols: 10, Rows: 10, MaxSize: new(0)})

	// Split to create 2 pages first
	firstNode := s.pages.first
	splitPin1 := Pin{Node: firstNode, Y: 5, X: 0}
	noErr(t, s.Split(splitPin1))

	// Now split the last page
	lastBeforeSplit := s.pages.last
	expectEq(t, lastBeforeSplit.Rows(), 5)

	splitPin2 := Pin{Node: lastBeforeSplit, Y: 2, X: 0}
	noErr(t, s.Split(splitPin2))

	// The new page should be the new last
	newLast := s.pages.last
	expect(t, newLast != lastBeforeSplit)
	expectEq(t, newLast.prev, lastBeforeSplit)
	expect(t, newLast.next == nil)

	// Verify row counts: original last has 2 rows, new last has 3 rows
	expectEq(t, lastBeforeSplit.Rows(), 2)
	expectEq(t, newLast.Rows(), 3)
}

// zig: terminal/PageList.zig: PageList split first page keeps original as first
func TestSplitFirstPageKeepsOriginalAsFirst(t *testing.T) {
	// Create 2 pages by splitting
	s := newList(t, Options{Cols: 10, Rows: 10, MaxSize: new(0)})

	originalFirst := s.pages.first
	splitPin1 := Pin{Node: originalFirst, Y: 5, X: 0}
	noErr(t, s.Split(splitPin1))

	// Get second page (created by first split)
	secondPage := s.pages.first.next

	// Now split the first page again
	splitPin2 := Pin{Node: s.pages.first, Y: 2, X: 0}
	noErr(t, s.Split(splitPin2))

	// Original first should still be first
	expectEq(t, s.pages.first, originalFirst)
	expect(t, s.pages.first.prev == nil)

	// New page should be inserted between first and second
	inserted := s.pages.first.next
	expect(t, inserted != secondPage)
	expectEq(t, inserted.next, secondPage)

	// Verify row counts: first has 2, inserted has 3, second has 5
	expectEq(t, s.pages.first.Rows(), 2)
	expectEq(t, inserted.Rows(), 3)
	expectEq(t, secondPage.Rows(), 5)
}

// zig: terminal/PageList.zig: PageList split preserves wrap flags
func TestSplitPreservesWrapFlags(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 10, MaxSize: new(0)})

	pg := s.pages.first.Page()

	// Set wrap flags on rows that will be in the second page after split
	// Row 5: wrap = true (this is the start of a wrapped line)
	// Row 6: wrap_continuation = true (this continues the wrap)
	// Row 7: wrap = true, wrap_continuation = true (wrapped and continues)
	{
		rac5 := rowAndCell(pg, 0, 5)
		rac5.row.SetWrap(true)

		rac6 := rowAndCell(pg, 0, 6)
		rac6.row.SetWrapContinuation(true)

		rac7 := rowAndCell(pg, 0, 7)
		rac7.row.SetWrap(true)
		rac7.row.SetWrapContinuation(true)
	}

	// Split at row 5
	splitPin := Pin{Node: s.pages.first, Y: 5, X: 0}
	noErr(t, s.Split(splitPin))

	secondPage := s.pages.first.next.Page()

	// Verify wrap flags are preserved in new page
	// Original row 5 is now row 0 in second page
	{
		rac0 := rowAndCell(secondPage, 0, 0)
		expect(t, rac0.row.Wrap())
		expect(t, !rac0.row.WrapContinuation())
	}

	// Original row 6 is now row 1 in second page
	{
		rac1 := rowAndCell(secondPage, 0, 1)
		expect(t, !rac1.row.Wrap())
		expect(t, rac1.row.WrapContinuation())
	}

	// Original row 7 is now row 2 in second page
	{
		rac2 := rowAndCell(secondPage, 0, 2)
		expect(t, rac2.row.Wrap())
		expect(t, rac2.row.WrapContinuation())
	}
}

// zig: terminal/PageList.zig: PageList split preserves styled cells
func TestSplitPreservesStyledCells(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 10, MaxSize: new(0)})

	pg := s.pages.first.Page()

	// Create a style and apply it to cells in rows 5-7 (which will be in the second page)
	style := page.Style{Flags: page.Bold}
	styleId := noErr2(pg.Styles.Add(style))

	for y := 5; y < 8; y++ {
		rac := rowAndCell(pg, 0, y)
		*rac.cell = cellOf{cp: 'S', style: styleId}.cell()
		rac.row.SetStyled(true)
		pg.Styles.Use(styleId)
	}
	// Release the extra ref from add
	pg.Styles.Release(styleId)

	// Split at row 5
	splitPin := Pin{Node: s.pages.first, Y: 5, X: 0}
	noErr(t, s.Split(splitPin))

	firstPage := s.pages.first.Page()
	secondPage := s.pages.first.next.Page()

	// First page should have no styles (all styled rows moved to second page)
	expectEq(t, firstPage.Styles.Count(), 0)

	// Second page should have exactly 1 style (the bold style, used by 3 cells)
	expectEq(t, secondPage.Styles.Count(), 1)

	// Verify styled cells are preserved in new page
	for y := range 3 {
		rac := rowAndCell(secondPage, 0, y)
		expectEq(t, rac.cell.Codepoint(), 'S')
		expect(t, rac.cell.StyleID() != 0)

		gotStyle := secondPage.Styles.Get(rac.cell.StyleID())
		expect(t, gotStyle.Flags&page.Bold != 0)
		expect(t, rac.row.Styled())
	}
}

// zig: terminal/PageList.zig: PageList split preserves grapheme clusters
func TestSplitPreservesGraphemeClusters(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 10, MaxSize: new(0)})

	pg := s.pages.first.Page()

	// Add a grapheme cluster to row 6 (will be row 1 in second page after split at 5)
	{
		rac := rowAndCell(pg, 0, 6)
		*rac.cell = page.NewCell(0x1F468)
		noErr(t, pg.SetGraphemes(rac.row, rac.x, []uint32{0x200D, 0x1F469}))
	}

	// Split at row 5
	splitPin := Pin{Node: s.pages.first, Y: 5, X: 0}
	noErr(t, s.Split(splitPin))

	firstPage := s.pages.first.Page()
	secondPage := s.pages.first.next.Page()

	// First page should have no graphemes (the grapheme row moved to second page)
	expectEq(t, firstPage.GraphemeCount(), 0)

	// Second page should have exactly 1 grapheme
	expectEq(t, secondPage.GraphemeCount(), 1)

	// Verify grapheme is preserved in new page (original row 6 is now row 1)
	{
		rac := rowAndCell(secondPage, 0, 1)
		expectEq(t, rac.cell.Codepoint(), 0x1F468)
		expect(t, rac.row.Grapheme())

		cps := secondPage.LookupGrapheme(rac.row, rac.x)
		expectEq(t, len(cps), 2)
		expectEq(t, cps[0], 0x200D)
		expectEq(t, cps[1], 0x1F469)
	}
}

// zig: terminal/PageList.zig: PageList split preserves hyperlinks
func TestSplitPreservesHyperlinks(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 10, MaxSize: new(0)})

	pg := s.pages.first.Page()

	// Add a hyperlink to row 7 (will be row 2 in second page after split at 5)
	hyperlinkId := noErr2(pg.InsertHyperlink(page.Hyperlink{Implicit: uint32(0), URI: "https://example.com"}))
	{
		rac := rowAndCell(pg, 0, 7)
		*rac.cell = page.NewCell('L')
		noErr(t, pg.SetHyperlink(rac.row, rac.x, hyperlinkId))
	}

	// Split at row 5
	splitPin := Pin{Node: s.pages.first, Y: 5, X: 0}
	noErr(t, s.Split(splitPin))

	firstPage := s.pages.first.Page()
	secondPage := s.pages.first.next.Page()

	// First page should have no hyperlinks (the hyperlink row moved to second page)
	expectEq(t, firstPage.Hyperlinks.Count(), 0)

	// Second page should have exactly 1 hyperlink
	expectEq(t, secondPage.Hyperlinks.Count(), 1)

	// Verify hyperlink is preserved in new page (original row 7 is now row 2)
	{
		rac := rowAndCell(secondPage, 0, 2)
		expectEq(t, rac.cell.Codepoint(), 'L')
		expect(t, rac.cell.Hyperlink())

		id := must(secondPage.LookupHyperlink(rac.row, rac.x))
		expectEq(t, secondPage.Hyperlink(id).URI, "https://example.com")
	}
}

// zig: terminal/PageList.zig: PageList eraseRow recycled row has default metadata
func TestEraseRowRecycledRowHasDefaultMetadata(t *testing.T) {
	s := newList(t, Options{Cols: 5, Rows: 3})

	// Simulate the top row being part of a soft-wrapped, prompt-marked
	// line. Erasing it recycles its Row storage as the new blank
	// bottom row, which must not retain any of this metadata.
	{
		rac := must(s.GetCell(point.Active.At(0, 0)))
		rac.Row.SetWrap(true)
		rac.Row.SetWrapContinuation(true)
		rac.Row.SetSemanticPrompt(page.PromptPrimary)
	}

	s.EraseRow(point.Active.At(0, 0))

	{
		rac := must(s.GetCell(point.Active.At(0, 2)))
		expect(t, !rac.Row.Wrap())
		expect(t, !rac.Row.WrapContinuation())
		expectEq(t, rac.Row.SemanticPrompt(), page.PromptNone)
	}
}

// zig: terminal/PageList.zig: PageList eraseRowBounded recycled row has default metadata
func TestEraseRowBoundedRecycledRowHasDefaultMetadata(t *testing.T) {
	// A limit smaller than the remaining rows in the page exercises
	// the bounded-rotate branch; a larger limit exercises the fallback
	// branch that clears the final row after a full rotation.
	for _, limit := range []int{1, 10} {
		s := newList(t, Options{Cols: 5, Rows: 3})

		{
			rac := must(s.GetCell(point.Active.At(0, 0)))
			rac.Row.SetWrap(true)
			rac.Row.SetWrapContinuation(true)
			rac.Row.SetSemanticPrompt(page.PromptPrimary)
		}

		s.EraseRowBounded(point.Active.At(0, 0), limit)

		recycledY := min(limit, 2)
		rac := must(s.GetCell(point.Active.At(0, recycledY)))
		expect(t, !rac.Row.Wrap())
		expect(t, !rac.Row.WrapContinuation())
		expectEq(t, rac.Row.SemanticPrompt(), page.PromptNone)
	}
}

// zig: terminal/PageList.zig: PageList eraseActive regrown rows have default metadata
func TestEraseActiveRegrownRowsHaveDefaultMetadata(t *testing.T) {
	s := newList(t, Options{Cols: 5, Rows: 3})

	// Mark the rows that will be erased. eraseActive retires their
	// storage into unused page capacity and then regrows the active
	// area, re-exposing the same Row storage via the grow() fast path.
	for y := range 2 {
		rac := must(s.GetCell(point.Active.At(0, y)))
		rac.Row.SetWrap(true)
		rac.Row.SetWrapContinuation(true)
		rac.Row.SetSemanticPrompt(page.PromptPrimary)
	}

	s.EraseActive(1)

	for y := range 3 {
		rac := must(s.GetCell(point.Active.At(0, y)))
		expect(t, !rac.Row.Wrap())
		expect(t, !rac.Row.WrapContinuation())
		expectEq(t, rac.Row.SemanticPrompt(), page.PromptNone)
	}
}

// zig: terminal/PageList.zig: PageList split retired rows have default state
func TestSplitRetiredRowsHaveDefaultState(t *testing.T) {
	s := newList(t, Options{Cols: 5, Rows: 10})

	// Put metadata and a background-colored (non-zero, but text-free)
	// cell on a row that the split will move to the new page. The
	// retired Row storage on the source page goes back into unused
	// capacity that grow() re-exposes without clearing.
	{
		rac := must(s.GetCell(point.Active.At(0, 7)))
		rac.Row.SetWrap(true)
		rac.Row.SetSemanticPrompt(page.PromptPrimary)
		*rac.Cell = page.NewBgPaletteCell(42)
	}

	node := s.pages.first
	noErr(t, s.Split(must(s.Pin(point.Active.At(0, 5)))))

	// The source page was truncated to 5 rows; peek at the retired
	// storage beyond size.rows.
	pg := node.Page()
	expectEq(t, int(pg.Size.Rows), 5)
	for y := 5; y < 10; y++ {
		row, cells := retiredRow(pg, y)
		expect(t, !row.Wrap())
		expect(t, !row.WrapContinuation())
		expectEq(t, row.SemanticPrompt(), page.PromptNone)
		for _, cell := range cells {
			expect(t, cell.IsZero())
		}
	}
}

// zig: terminal/PageList.zig: PageList resize trimmed rows have default state
func TestResizeTrimmedRowsHaveDefaultState(t *testing.T) {
	s := newList(t, Options{Cols: 5, Rows: 5})

	// A trailing blank row has no text, so shrinking rows trims it,
	// but it can still carry metadata (e.g. a blank prompt
	// continuation line) and background-colored cells. Trimming
	// retires the storage into unused capacity that grow()
	// re-exposes without clearing.
	{
		rac := must(s.GetCell(point.Active.At(0, 4)))
		rac.Row.SetWrapContinuation(true)
		rac.Row.SetSemanticPrompt(page.PromptContinuation)
		*rac.Cell = page.NewBgPaletteCell(42)
	}

	s.Resize(Resize{Rows: 4, NoReflow: true})
	s.Resize(Resize{Rows: 5, NoReflow: true})

	{
		rac := must(s.GetCell(point.Active.At(0, 4)))
		expect(t, !rac.Row.Wrap())
		expect(t, !rac.Row.WrapContinuation())
		expectEq(t, rac.Row.SemanticPrompt(), page.PromptNone)
		expect(t, rac.Cell.IsZero())
	}
}

// zig: terminal/PageList.zig: PageList scaleUsage
func TestScaleUsage(t *testing.T) {
	usage := page.Usage{
		Styles:        page.Amount{Used: 300, Capacity: 1000},
		GraphemeBytes: page.Amount{Used: 0, Capacity: 4096},
		StringBytes:   page.Amount{Used: 3000, Capacity: 8192},
		HyperlinkSet:  page.Amount{Used: 50, Capacity: 100},
		HyperlinkMap:  page.Amount{Used: 90, Capacity: 100},
	}

	// 450 rows scaled to 600: every amount used grows by a third, and
	// the hyperlink map is capped at its capacity.
	up := scaleUsage(usage, 450, 600)
	expectEq(t, up.Styles.Used, 400)
	expectEq(t, up.GraphemeBytes.Used, 0)
	expectEq(t, up.StringBytes.Used, 4000)
	expectEq(t, up.HyperlinkSet.Used, 66)
	expectEq(t, up.HyperlinkMap.Used, 100)
	expectEq(t, up.Styles.Capacity, 1000)

	// Scaling to fewer rows shrinks the amounts. A page with no rows
	// has nothing to scale.
	expectEq(t, scaleUsage(usage, 1200, 600).Styles.Used, 150)
	expectEq(t, scaleUsage(usage, 0, 600), usage)
}

// zig: terminal/PageList.zig: PageList grow measures trimmed pages per row
func TestGrowMeasuresTrimmedPagesPerRow(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})
	standard := initialCapacity(s.cols)

	// A heap page with the standard row count and large string and style
	// storage, 40% of each in use. Its capacity is too large for a pool
	// item, so the next page is a pooled page with fewer rows.
	node := s.pages.last
	for range 5 {
		node = noErr2(s.IncreaseCapacity(node, StringBytes))
	}
	for range 3 {
		node = noErr2(s.IncreaseCapacity(node, Styles))
	}
	big := node.Capacity()
	expectEq(t, int(big.Rows), int(standard.Rows))

	// Fill each page with the same content per row: 40% of the storage
	// for a page with the standard row count.
	for range 3 {
		pg := node.Page()
		rows := int(pg.Capacity().Rows)
		styles := pg.Styles.Cap() * 4 / 10 * rows / int(standard.Rows)
		for i := range styles {
			noErr2(pg.Styles.Add(page.Style{Bg: page.RGBColor(color.RGB{R: uint8(i), G: uint8(i >> 8), B: uint8(0)})}))
		}
		strings := pg.Usage().StringBytes.Capacity * 4 / 10 * rows / int(standard.Rows)
		useStrings(pg, strings)
		for node.Rows() < rows {
			s.Grow()
		}
		node = s.Grow()
		expectEq(t, int(node.Capacity().StringBytes), int(big.StringBytes))
		expectEq(t, int(node.Capacity().Styles), int(big.Styles))
		expect(t, int(node.Capacity().Rows) < int(standard.Rows))
	}
}

// zig: terminal/PageList.zig: PageList grow requests trimmed page usage per row
func TestGrowRequestsTrimmedPageUsagePerRow(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})
	standard := initialCapacity(s.cols)

	// A full page using half of its large string storage passes that
	// capacity on, and the next page only fits a pool item with fewer rows.
	node := s.pages.last
	for range 5 {
		node = noErr2(s.IncreaseCapacity(node, StringBytes))
	}
	useStrings(node.Page(), 32*1024)
	for node.Rows() < int(node.Capacity().Rows) {
		s.Grow()
	}
	node = s.Grow()
	rows := int(node.Capacity().Rows)
	expect(t, rows < int(standard.Rows))

	// Use a tenth of its string storage, which shrinks it. The next page
	// has the standard row count, so it asks for room for this content
	// scaled to that many rows.
	pg := node.Page()
	useStrings(pg, pg.Usage().StringBytes.Capacity/10)
	for node.Rows() < rows {
		s.Grow()
	}

	used := pg.Usage().StringBytes.Used
	need := s.utilizationCapacity(node)
	expectEq(t, int(need.StringBytes), headroom(used*int(standard.Rows)/rows))
}

// zig: terminal/PageList.zig: PageList grow shrinks a mostly unused capacity to its headroom
func TestGrowShrinksAMostlyUnusedCapacityToItsHeadroom(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})
	standard := initialCapacity(s.cols)

	// A page with 16 times the standard style and string storage, using
	// a quarter of its styles and 30% of its strings. Both are under a
	// third, so the next page shrinks each to `headroom` of what is in
	// use: smaller than before, but larger than the standard.
	node := s.pages.last
	for range 4 {
		node = noErr2(s.IncreaseCapacity(node, Styles))
	}
	for range 4 {
		node = noErr2(s.IncreaseCapacity(node, StringBytes))
	}
	pg := node.Page()
	for i := range pg.Styles.Cap() / 4 {
		noErr2(pg.Styles.Add(page.Style{Bg: page.RGBColor(color.RGB{R: uint8(i), G: uint8(i >> 8), B: uint8(0)})}))
	}
	useStrings(pg, pg.Usage().StringBytes.Capacity*3/10)
	for node.Rows() < int(node.Capacity().Rows) {
		s.Grow()
	}
	usage := pg.Usage()

	next := s.Grow().Capacity()
	expectEq(t, int(next.Styles), page.StyleCapacityForCount(headroom(usage.Styles.Used)))
	expectEq(t, int(next.StringBytes), headroom(usage.StringBytes.Used))
	expect(t, int(next.Styles) > int(standard.Styles) && int(next.Styles) < 16*int(standard.Styles))
	expect(t, int(next.StringBytes) > int(standard.StringBytes) && int(next.StringBytes) < 16*int(standard.StringBytes))
}
