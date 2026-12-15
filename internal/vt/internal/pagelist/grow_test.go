// Ported from Ghostty src/terminal/PageList.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package pagelist

import (
	"fmt"
	"math"
	"testing"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/page"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/point"
)

// zig: terminal/PageList.zig: PageList Cell screenPoint supports long scrollback
func TestCellScreenPointSupportsLongScrollback(t *testing.T) {
	// A modest number of full-size page nodes is enough to exceed the u16
	// row range without allocating any page backing memory. screenPoint only
	// reads the linked metadata while calculating the absolute coordinate.
	pageCount := 307
	rowsPerPage := int(page.StdCapacity.Rows)
	nodes := fakeNodes(pageCount, 1, rowsPerPage)

	expectedY := (pageCount - 1) * rowsPerPage
	expect(t, expectedY > math.MaxUint16)

	cell := Cell{Node: nodes[len(nodes)-1]}
	expectEq(t, cell.ScreenPoint(), point.Screen.At(0, expectedY))
}

// zig: terminal/PageList.zig: PageList set max bytes prunes immediately and can be raised
func TestSetMaxBytesPrunesImmediatelyAndCanBeRaised(t *testing.T) {
	cols := 80
	pageRows := int(initialCapacity(cols).Rows)

	s := newList(t, Options{Cols: cols, Rows: 1})

	// Build four complete pages of history followed by the active row.
	s.growRows(4 * pageRows)
	expectEq(t, s.countPages(), 5)

	removed := s.pages.first
	retained := s.pages.last.prev
	removedPin := s.TrackPin(Pin{Node: removed})
	defer s.UntrackPin(removedPin)
	retainedPin := s.TrackPin(Pin{Node: retained})
	defer s.UntrackPin(retainedPin)

	s.ScrollPin(*retainedPin)
	expectEq(t, s.Scrollbar().Offset, 3*pageRows)

	// The active-area minimum is two pages. Lowering below that immediately
	// removes all older complete historical pages.
	s.SetMaxBytes(new(stdSize))
	expectEq(t, s.limits.bytes.explicit, stdSize)
	expectEq(t, s.limits.bytes.max(), 2*stdSize)
	expectEq(t, s.pageSize, s.limits.bytes.max())
	expectEq(t, s.countPages(), 2)
	expectEq(t, s.totalRows-s.rows, pageRows)
	expectEq(t, s.pages.first, retained)
	expectEq(t, removedPin.Node, retained)
	expect(t, removedPin.Garbage)
	expectEq(t, retainedPin.Node, retained)
	expect(t, !retainedPin.Garbage)
	expectEq(t, s.Scrollbar().Offset, 0)

	// Raising the limit doesn't allocate or otherwise change retained data,
	// but subsequent growth can exceed the previous effective limit.
	limitedSize := s.pageSize
	limitedRows := s.totalRows
	s.SetMaxBytes(new(8 * stdSize))
	expectEq(t, s.pageSize, limitedSize)
	expectEq(t, s.totalRows, limitedRows)
	s.growRows(2 * pageRows)
	expect(t, s.pageSize > limitedSize)

	// Null restores unlimited growth and likewise preserves current data.
	raisedSize := s.pageSize
	raisedRows := s.totalRows
	s.SetMaxBytes(nil)
	expectEq(t, s.limits.bytes.explicit, math.MaxInt)
	expectEq(t, s.pageSize, raisedSize)
	expectEq(t, s.totalRows, raisedRows)
	s.growRows(5 * pageRows)
	expect(t, s.pageSize > 8*stdSize)
}

// zig: terminal/PageList.zig: PageList set max bytes zero preserves active boundary
func TestSetMaxBytesZeroPreservesActiveBoundary(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 1})

	// Make the sole page larger than the effective zero-byte limit. Its first
	// row will be history, but the same indivisible page also contains active.
	for s.pageSize <= s.limits.bytes.min {
		noErr2(s.IncreaseCapacity(s.pages.first, GraphemeBytes))
	}
	s.Grow()
	expectEq(t, s.countPages(), 1)
	expectEq(t, s.TopLeft(point.Active).Node, s.pages.first)
	expect(t, s.TopLeft(point.Active).Y > 0)

	s.ScrollTop()
	expect(t, s.viewport == ViewportTop)

	s.SetMaxBytes(new(0))
	expectEq(t, s.limits.bytes.explicit, 0)
	expect(t, s.pageSize > s.limits.bytes.max())
	expectEq(t, s.countPages(), 1)
	expect(t, s.viewport == ViewportActive)
	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.rows, Offset: 0, Len: s.rows})

	// No-scrollback mode cannot be moved back into the retained boundary row.
	s.ScrollTop()
	expect(t, s.viewport == ViewportActive)
}

// zig: terminal/PageList.zig: PageList set max lines prunes immediately and can be raised
func TestSetMaxLinesPrunesImmediatelyAndCanBeRaised(t *testing.T) {
	cols := 80
	pageRows := int(initialCapacity(cols).Rows)
	loweredLines := pageRows + pageRows/2

	s := newList(t, Options{Cols: cols, Rows: 1})

	s.growRows(4 * pageRows)
	expectEq(t, s.countPages(), 5)

	removed := s.pages.first
	retained := s.pages.last.prev
	removedPin := s.TrackPin(Pin{Node: removed})
	defer s.UntrackPin(removedPin)
	retainedPin := s.TrackPin(Pin{Node: retained})
	defer s.UntrackPin(retainedPin)

	s.ScrollPin(*retainedPin)
	expectEq(t, s.Scrollbar().Offset, 3*pageRows)

	// Whole-page enforcement undershoots a non-page-aligned line limit.
	s.SetMaxLines(new(loweredLines))
	expectEq(t, s.limits.lines.explicit, loweredLines)
	expectEq(t, s.limits.lines.max(), loweredLines)
	expectEq(t, s.totalRows-s.rows, pageRows)
	expectEq(t, s.countPages(), 2)
	expectEq(t, s.pages.first, retained)
	expectEq(t, removedPin.Node, retained)
	expect(t, removedPin.Garbage)
	expectEq(t, retainedPin.Node, retained)
	expect(t, !retainedPin.Garbage)
	expectEq(t, s.Scrollbar().Offset, 0)

	limitedSize := s.pageSize
	limitedRows := s.totalRows
	s.SetMaxLines(new(4 * pageRows))
	expectEq(t, s.pageSize, limitedSize)
	expectEq(t, s.totalRows, limitedRows)
	s.growRows(2 * pageRows)
	expect(t, s.totalRows-s.rows > loweredLines)

	raisedSize := s.pageSize
	raisedRows := s.totalRows
	s.SetMaxLines(nil)
	expectEq(t, s.limits.lines.explicit, math.MaxInt)
	expectEq(t, s.pageSize, raisedSize)
	expectEq(t, s.totalRows, raisedRows)
	s.growRows(3 * pageRows)
	expect(t, s.totalRows-s.rows > 4*pageRows)
}

// zig: terminal/PageList.zig: PageList set max limits remain independent
func TestSetMaxLimitsRemainIndependent(t *testing.T) {
	cols := 80
	pageRows := int(initialCapacity(cols).Rows)
	byteLimit := 3 * stdSize
	lineLimit := pageRows / 2

	s := newList(t, Options{Cols: cols, Rows: 1})

	s.growRows(4 * pageRows)

	// The byte setter leaves the line limit unlimited.
	s.SetMaxBytes(new(byteLimit))
	expectEq(t, s.limits.bytes.explicit, byteLimit)
	expectEq(t, s.limits.lines.explicit, math.MaxInt)
	expectEq(t, s.countPages(), 3)
	expectEq(t, s.totalRows-s.rows, 2*pageRows)

	// The smaller runtime line limit prunes one more complete page without
	// changing the configured byte limit. Its effective value is raised to
	// the existing one-page minimum.
	s.SetMaxLines(new(lineLimit))
	expectEq(t, s.limits.bytes.explicit, byteLimit)
	expectEq(t, s.limits.lines.explicit, lineLimit)
	expectEq(t, s.limits.lines.max(), pageRows)
	expectEq(t, s.countPages(), 2)
	expectEq(t, s.totalRows-s.rows, pageRows)

	// Removing only the line limit leaves byte enforcement in effect.
	s.SetMaxLines(nil)
	s.growRows(3 * pageRows)
	expectEq(t, s.pageSize, byteLimit)
	expectEq(t, s.countPages(), 3)
	expect(t, s.totalRows-s.rows > pageRows)
}

// zig: terminal/PageList.zig: PageList max lines uses one-page minimum
func TestMaxLinesUsesOnePageMinimum(t *testing.T) {
	cols := 80
	pageRows := int(initialCapacity(cols).Rows)

	s := newList(t, Options{Cols: cols, Rows: 1, MaxLines: new(pageRows / 2)})

	expectEq(t, s.limits.lines.max(), pageRows)

	// The requested limit is below one page, so a complete page of history
	// remains valid.
	s.growRows(pageRows)
	expectEq(t, s.totalRows-s.rows, pageRows)
	expectEq(t, s.countPages(), 2)

	first := s.pages.first
	oldPageSize := s.pageSize

	// One more row puts us over the effective limit. The now-complete
	// historical page is removed rather than partially trimmed.
	s.Grow()
	expectEq(t, s.totalRows-s.rows, 1)
	expectEq(t, s.countPages(), 1)
	expect(t, s.pages.first != first)
	expectEq(t, s.pageSize, oldPageSize-stdSize)
}

// zig: terminal/PageList.zig: PageList max lines does not round larger limits
func TestMaxLinesDoesNotRoundLargerLimits(t *testing.T) {
	cols := 80
	pageRows := int(initialCapacity(cols).Rows)
	maxLines := pageRows + pageRows/2

	s := newList(t, Options{Cols: cols, Rows: 1, MaxLines: new(maxLines)})

	expectEq(t, s.limits.lines.max(), maxLines)
	s.growRows(maxLines)
	expectEq(t, s.totalRows-s.rows, maxLines)

	first := s.pages.first
	retained := first.next
	removedPin := s.TrackPin(Pin{Node: first})
	defer s.UntrackPin(removedPin)
	retainedPin := s.TrackPin(Pin{Node: retained})
	defer s.UntrackPin(retainedPin)

	s.ScrollPin(*retainedPin)
	expectEq(t, s.Scrollbar().Offset, pageRows)

	oldPageSize := s.pageSize
	s.Grow()

	// Whole-page pruning undershoots the requested limit without rounding it.
	expectEq(t, s.totalRows-s.rows, maxLines+1-pageRows)
	expectEq(t, s.pages.first, retained)
	expectEq(t, removedPin.Node, retained)
	expect(t, removedPin.Garbage)
	expectEq(t, retainedPin.Node, retained)
	expect(t, !retainedPin.Garbage)
	expectEq(t, s.Scrollbar().Offset, 0)
	expectEq(t, s.pageSize, oldPageSize-stdSize)
}

// zig: terminal/PageList.zig: PageList max lines and max size enforce the smaller limit
func TestMaxLinesAndMaxSizeEnforceTheSmallerLimit(t *testing.T) {
	cols := 80
	pageRows := int(initialCapacity(cols).Rows)

	// A line limit of one page keeps the logical allocation below a much
	// larger byte limit.
	{
		s := newList(t, Options{Cols: cols, Rows: 1, MaxSize: new(8 * stdSize), MaxLines: new(pageRows)})

		s.growRows(4 * pageRows)
		expect(t, s.totalRows-s.rows <= s.limits.lines.max())
		expect(t, s.countPages() <= 2)
		expect(t, s.pageSize < s.limits.bytes.max())
	}

	// A two-page byte limit prunes before the larger line limit is reached.
	{
		s := newList(t, Options{Cols: cols, Rows: 1, MaxSize: new(stdSize), MaxLines: new(4 * pageRows)})

		s.growRows(2 * pageRows)
		expect(t, s.totalRows-s.rows < s.limits.lines.max())
		expectEq(t, s.pageSize, s.limits.bytes.max())
	}
}

// zig: terminal/PageList.zig: PageList max lines applies to resize and clone
func TestMaxLinesAppliesToResizeAndClone(t *testing.T) {
	cols := 80
	pageRows := int(initialCapacity(cols).Rows)

	s := newList(t, Options{Cols: cols, Rows: 2, MaxLines: new(pageRows)})

	s.growRows(pageRows)
	expectEq(t, s.totalRows-s.rows, pageRows)

	// Prevent row shrinking from trimming the trailing active row instead of
	// turning it into history.
	cell := must(s.GetCell(point.Active.At(0, 1)))
	*cell.Cell = page.NewCell('A')

	s.Resize(Resize{Rows: 1, NoReflow: true})
	expectEq(t, s.totalRows-s.rows, 1)

	newCols := cols + 1
	s.Resize(Resize{Cols: newCols})
	expectEq(t, s.limits.lines.min, minMaxLines(newCols))

	// Exercise the same active-row shrink through the reflow path. Reflow
	// completes before the newly historical complete page is pruned.
	{
		reflowed := newList(t, Options{Cols: cols, Rows: 2, MaxLines: new(pageRows)})

		reflowed.growRows(pageRows)
		activeCell := must(reflowed.GetCell(point.Active.At(0, 1)))
		*activeCell.Cell = page.NewCell('A')

		reflowed.Resize(Resize{Cols: newCols, Rows: 1})
		expectEq(t, reflowed.limits.lines.min, minMaxLines(newCols))
		expect(t, reflowed.totalRows-reflowed.rows <= reflowed.limits.lines.max() || reflowed.pages.first == reflowed.TopLeft(point.Active).Node)
	}

	cloned := cloneList(t, s, CloneOptions{Top: point.Screen.At(0, 0)})

	expectEq(t, cloned.limits, s.limits)

	cloned.growRows(2 * cloned.limits.lines.max())
	expect(t, cloned.totalRows-cloned.rows <= cloned.limits.lines.max() || cloned.pages.first == cloned.TopLeft(point.Active).Node)
}

// zig: terminal/PageList.zig: PageList grow prune scrollback
func TestGrowPruneScrollback(t *testing.T) {
	// Use std_size to limit scrollback so pruning is triggered.
	s := newList(t, Options{Cols: 80, Rows: 24, MaxSize: new(stdSize)})

	// Grow to capacity
	page1Node := s.pages.last
	page1 := page1Node.Page()
	for range int(page1.Capacity().Rows) - int(page1.Size.Rows) {
		expect(t, s.Grow() == nil)
	}

	// Grow and allocate one more page. Then fill that page up.
	page2Node := s.Grow()
	page2 := page2Node.Page()
	for range int(page2.Capacity().Rows) - int(page2.Size.Rows) {
		expect(t, s.Grow() == nil)
	}

	// Get our page size
	oldPageSize := s.pageSize

	// Create a tracked pin in the first page
	p := s.TrackPin(must(s.Pin(point.Screen.At(0, 0))))
	defer s.UntrackPin(p)
	expect(t, p.Node == s.pages.first)

	// Scroll back to create a pinned viewport (not active)
	pinY := int(page1.Capacity().Rows) / 2
	s.ScrollPin(must(s.Pin(point.Screen.At(0, pinY))))
	expect(t, s.viewport == ViewportPin)

	// Get the scrollbar state to populate the cache
	scrollbarBefore := s.Scrollbar()
	expectEq(t, scrollbarBefore.Offset, pinY)

	// Next should create a new page, but it should reuse our first
	// page since we're at max size.
	fresh := s.Grow()
	expect(t, s.pages.last == fresh)
	expectEq(t, oldPageSize, s.pageSize)

	// Our first should now be page2 and our last should be page1
	expectEq(t, s.pages.first, page2Node)
	expectEq(t, s.pages.last, page1Node)

	// Our tracked pin should point to the top-left of the first page
	expect(t, p.Node == s.pages.first)
	expect(t, p.X == 0)
	expect(t, p.Y == 0)
	expect(t, p.Garbage)

	// Verify the viewport offset cache was invalidated. After pruning,
	// the offset should have changed because we removed rows from
	// the beginning.
	{
		scrollbarAfter := s.Scrollbar()
		rowsPruned := int(page1.Capacity().Rows)
		expectedOffset := max(0, pinY-rowsPruned)
		expectEq(t, scrollbarAfter.Offset, expectedOffset)
	}
}

// zig: terminal/PageList.zig: PageList grow prune scrollback with viewport pin not in pruned page
func TestGrowPruneScrollbackWithViewportPinNotInPrunedPage(t *testing.T) {
	// Use std_size to limit scrollback so pruning is triggered.
	s := newList(t, Options{Cols: 80, Rows: 24, MaxSize: new(stdSize)})

	// Grow to capacity of first page
	page1Node := s.pages.last
	page1 := page1Node.Page()
	for range int(page1.Capacity().Rows) - int(page1.Size.Rows) {
		expect(t, s.Grow() == nil)
	}

	// Grow and allocate second page, then fill it up
	page2Node := s.Grow()
	page2 := page2Node.Page()
	for range int(page2.Capacity().Rows) - int(page2.Size.Rows) {
		expect(t, s.Grow() == nil)
	}

	// Get our page size
	oldPageSize := s.pageSize

	// Scroll back to create a pinned viewport in page2 (NOT page1)
	// This is the key difference from the previous test - the viewport
	// pin is NOT in the page that will be pruned.
	pinY := int(page1.Capacity().Rows) + 5
	s.ScrollPin(must(s.Pin(point.Screen.At(0, pinY))))
	expect(t, s.viewport == ViewportPin)
	expect(t, s.viewportPin.Node == page2Node)

	// Get the scrollbar state to populate the cache
	scrollbarBefore := s.Scrollbar()
	expectEq(t, scrollbarBefore.Offset, pinY)

	// Next grow will trigger pruning of the first page.
	// The viewport_pin.node is page2, not page1, so it won't be moved
	// by the pin update loop, but the cached offset still needs to be
	// invalidated because rows were removed from the beginning.
	fresh := s.Grow()
	expect(t, s.pages.last == fresh)
	expectEq(t, oldPageSize, s.pageSize)

	// Our first should now be page2 (page1 was pruned)
	expectEq(t, s.pages.first, page2Node)

	// The viewport pin should still be on page2, unchanged
	expect(t, s.viewportPin.Node == page2Node)

	// Verify the viewport offset cache was invalidated/updated.
	// After pruning, the offset should have decreased by the number
	// of rows that were pruned.
	scrollbarAfter := s.Scrollbar()
	rowsPruned := int(page1.Capacity().Rows)
	expectedOffset := pinY - rowsPruned
	expectEq(t, scrollbarAfter.Offset, expectedOffset)
}

// zig: terminal/PageList.zig: PageList eraseRows invalidates viewport offset cache
func TestEraseRowsInvalidatesViewportOffsetCache(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})

	// Grow so we take up several pages worth of history
	pg := s.pages.last.Page()
	{
		for range int(pg.Capacity().Rows) * 3 {
			s.Grow()
		}
	}

	// Scroll back to create a pinned viewport somewhere in the middle
	// of the scrollback
	pinY := int(pg.Capacity().Rows)
	s.ScrollPin(must(s.Pin(point.Screen.At(0, pinY))))
	expect(t, s.viewport == ViewportPin)
	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.totalRows, Offset: pinY, Len: s.rows})

	// Erase some history rows BEFORE the viewport pin.
	// This removes rows from before our pin, which changes its absolute
	// offset from the top, but the cache is not invalidated.
	rowsToErase := int(pg.Capacity().Rows) / 2
	s.EraseHistory(new(point.History.At(0, rowsToErase-1)))

	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.totalRows, Offset: pinY - rowsToErase, Len: s.rows})
}

// zig: terminal/PageList.zig: PageList eraseRow invalidates viewport offset cache
func TestEraseRowInvalidatesViewportOffsetCache(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})

	// Grow so we take up several pages worth of history
	pg := s.pages.last.Page()
	{
		for range int(pg.Capacity().Rows) * 3 {
			s.Grow()
		}
	}

	// Scroll back to create a pinned viewport somewhere in the middle
	// of the scrollback
	pinY := int(pg.Capacity().Rows)
	s.ScrollPin(must(s.Pin(point.Screen.At(0, pinY))))
	expect(t, s.viewport == ViewportPin)
	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.totalRows, Offset: pinY, Len: s.rows})

	// Erase a single row from the history BEFORE the viewport pin.
	// This removes one row from before our pin, which changes its absolute
	// offset from the top by 1, but the cache is not invalidated.
	s.EraseRow(point.History.At(0, 0))

	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.totalRows, Offset: pinY - 1, Len: s.rows})
}

// zig: terminal/PageList.zig: PageList eraseRowBounded invalidates viewport offset cache
func TestEraseRowBoundedInvalidatesViewportOffsetCache(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})

	// Grow so we take up several pages worth of history
	pg := s.pages.last.Page()
	{
		for range int(pg.Capacity().Rows) * 3 {
			s.Grow()
		}
	}

	// Scroll back to create a pinned viewport somewhere in the middle
	// of the scrollback
	pinY := 4
	s.ScrollPin(must(s.Pin(point.Screen.At(0, pinY))))
	expect(t, s.viewport == ViewportPin)
	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.totalRows, Offset: pinY, Len: s.rows})

	// Erase a row from the history BEFORE the viewport pin with a bounded
	// shift. This removes one row from before our pin, which changes its
	// absolute offset from the top by 1, but the cache is not invalidated.
	s.EraseRowBounded(point.History.At(0, 0), 10)

	// Verify the scrollbar reflects the change (offset decreased by 1)
	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.totalRows, Offset: pinY - 1, Len: s.rows})
}

// zig: terminal/PageList.zig: PageList row erasure renews affected page generations
func TestRowErasureRenewsAffectedPageGenerations(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})
	for s.countPages() < 2 {
		s.Grow()
	}

	first := s.pages.first
	second := first.next
	firstSerial := first.serial
	secondSerial := second.serial

	s.EraseRow(point.History.At(0, 0))
	expect(t, !s.NodeIsValid(first, firstSerial))
	expect(t, !s.NodeIsValid(second, secondSerial))

	firstSerial = first.serial
	secondSerial = second.serial
	s.EraseRowBounded(point.History.At(0, 0), first.Rows()+1)
	expect(t, !s.NodeIsValid(first, firstSerial))
	expect(t, !s.NodeIsValid(second, secondSerial))
}

// zig: terminal/PageList.zig: PageList trailing row truncation renews page generation
func TestTrailingRowTruncationRenewsPageGeneration(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})

	node := s.pages.last
	oldSerial := node.serial
	trimmed := s.trimTrailingBlankRows(1)
	s.totalRows -= trimmed
	expectEq(t, trimmed, 1)
	expect(t, !s.NodeIsValid(node, oldSerial))

	s.Grow()
	expectLiveSerialsValid(t, s)
}

// zig: terminal/PageList.zig: PageList bounded pruning after partial erase preserves live serials
func TestBoundedPruningAfterPartialErasePreservesLiveSerials(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24, MaxSize: new(2 * stdSize)})

	for s.countPages() < 2 {
		s.Grow()
	}
	first := s.pages.first
	oldSerial := first.serial
	oldRows := first.Rows()

	s.EraseHistory(new(point.History.At(0, 0)))
	expectEq(t, s.pages.first, first)
	expectEq(t, first.Rows(), oldRows-1)
	expect(t, !s.NodeIsValid(first, oldSerial))

	fillLastPage(s)
	s.Grow()
	expectLiveSerialsValid(t, s)
}

// zig: terminal/PageList.zig: PageList bounded pruning after split invalidation preserves live serials
func TestBoundedPruningAfterSplitInvalidationPreservesLiveSerials(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24, MaxSize: new(2 * stdSize)})

	for s.countPages() < 2 {
		s.Grow()
	}
	first := s.pages.first
	oldSerial := first.serial

	noErr(t, s.Split(Pin{Node: first, Y: first.Rows() / 2, X: 0}))
	expect(t, !s.NodeIsValid(first, oldSerial))

	fillLastPage(s)
	s.Grow()
	expectLiveSerialsValid(t, s)
}

// zig: terminal/PageList.zig: PageList repeated bounded pruning after split preserves live serials
func TestRepeatedBoundedPruningAfterSplitPreservesLiveSerials(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24, MaxSize: new(3 * stdSize)})

	epoch := s.pageSerialEpoch
	for s.countPages() < 3 {
		s.Grow()
	}
	first := s.pages.first
	noErr(t, s.Split(Pin{Node: first, Y: first.Rows() / 2, X: 0}))

	// The split target has a fresh serial but precedes older successor pages.
	// Prune both the old source and then that target while verifying ordinary
	// list mutation does not advance the whole-list validity epoch.
	for range 2 {
		for s.pages.last.Rows() < int(s.pages.last.Capacity().Rows) {
			s.Grow()
		}
		s.Grow()

		// Ordinary pruning invalidates one generation at a time through live
		// list validation; only reset may begin a new whole-list epoch.
		expectEq(t, s.pageSerialEpoch, epoch)
		expectLiveSerialsValid(t, s)
	}
}

// zig: terminal/PageList.zig: PageList bounded pruning after front replacement preserves live serials
func TestBoundedPruningAfterFrontReplacementPreservesLiveSerials(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24, MaxSize: new(2 * stdSize)})

	for s.countPages() < 2 {
		s.Grow()
	}
	old := s.pages.first
	oldSerial := old.serial
	replacement := noErr2(s.IncreaseCapacity(old, Rehash))
	expect(t, replacement != old)
	expect(t, !s.NodeIsValid(old, oldSerial))

	fillLastPage(s)
	s.Grow()

	expectLiveSerialsValid(t, s)
}

// zig: terminal/PageList.zig: PageList bounded pruning after middle replacement preserves live serials
func TestBoundedPruningAfterMiddleReplacementPreservesLiveSerials(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24, MaxSize: new(3 * stdSize)})

	for s.countPages() < 3 {
		s.Grow()
	}
	old := s.pages.first.next
	oldSerial := old.serial
	replacement := noErr2(s.IncreaseCapacity(old, Rehash))
	expect(t, replacement != old)
	expect(t, !s.NodeIsValid(old, oldSerial))

	// Prune the original first page and then the fresh middle replacement.
	for range 2 {
		fillLastPage(s)
		s.Grow()
		expectLiveSerialsValid(t, s)
	}
}

// zig: terminal/PageList.zig: PageList eraseRowBounded multi-page invalidates viewport offset cache
func TestEraseRowBoundedMultiPageInvalidatesViewportOffsetCache(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})

	// Grow so we take up several pages worth of history
	pg := s.pages.last.Page()
	{
		for range int(pg.Capacity().Rows) * 3 {
			s.Grow()
		}
	}

	// Scroll back to create a pinned viewport somewhere in the middle
	// of the scrollback, after the first page
	pinY := int(pg.Capacity().Rows) + 1
	s.ScrollPin(must(s.Pin(point.Screen.At(0, pinY))))
	expect(t, s.viewport == ViewportPin)
	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.totalRows, Offset: pinY, Len: s.rows})

	// Erase a row from the beginning of history with a limit that spans
	// across multiple pages. This ensures we hit the code path where
	// eraseRowBounded finds the limit boundary in a subsequent page.
	limit := int(pg.Capacity().Rows) + 10
	s.EraseRowBounded(point.History.At(0, 0), limit)

	// Verify the scrollbar reflects the change (offset decreased by 1)
	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.totalRows, Offset: pinY - 1, Len: s.rows})
}

// zig: terminal/PageList.zig: PageList eraseRowBounded full page shift invalidates viewport offset cache
func TestEraseRowBoundedFullPageShiftInvalidatesViewportOffsetCache(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})

	// Grow so we take up several pages worth of history
	pg := s.pages.last.Page()
	{
		for range int(pg.Capacity().Rows) * 4 {
			s.Grow()
		}
	}

	// Scroll back to create a pinned viewport somewhere well beyond
	// the first two pages
	pinY := 5
	s.ScrollPin(must(s.Pin(point.Screen.At(0, pinY))))
	expect(t, s.viewport == ViewportPin)
	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.totalRows, Offset: pinY, Len: s.rows})

	// Erase a row from the beginning of history with a limit that is
	// larger than multiple full pages. This ensures we hit the code path
	// where eraseRowBounded continues looping through entire pages,
	// rotating all rows in each page until it reaches the limit or
	// runs out of pages.
	limit := int(pg.Capacity().Rows)*2 + 10
	s.EraseRowBounded(point.History.At(0, 0), limit)

	// Verify the scrollbar reflects the change (offset decreased by 1)
	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.totalRows, Offset: pinY - 1, Len: s.rows})
}

// zig: terminal/PageList.zig: PageList eraseRowBounded exhausts pages invalidates viewport offset cache
func TestEraseRowBoundedExhaustsPagesInvalidatesViewportOffsetCache(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})

	// Grow so we take up several pages worth of history
	pg := s.pages.last.Page()
	{
		for range int(pg.Capacity().Rows) * 3 {
			s.Grow()
		}
	}

	// Our total rows should include history
	totalRowsBefore := s.countRows()
	expect(t, totalRowsBefore > s.rows)

	// Scroll back to create a pinned viewport somewhere in the history,
	// well after the erase will complete
	pinY := int(pg.Capacity().Rows)*2 + 10
	s.ScrollPin(must(s.Pin(point.Screen.At(0, pinY))))
	expect(t, s.viewport == ViewportPin)
	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.totalRows, Offset: pinY, Len: s.rows})

	// Erase a row from the beginning of history with a limit that is
	// LARGER than all remaining pages combined. This ensures we exhaust
	// all pages in the while loop and reach the cleanup code after the loop.
	limit := totalRowsBefore * 2
	s.EraseRowBounded(point.History.At(0, 0), limit)

	// Verify the scrollbar reflects the change (offset decreased by 1)
	expectEq(t, s.Scrollbar(), Scrollbar{Total: s.totalRows, Offset: pinY - 1, Len: s.rows})
}

// zig: terminal/PageList.zig: PageList increaseCapacity to increase styles
func TestIncreaseCapacityToIncreaseStyles(t *testing.T) {
	s := newList(t, Options{Cols: 2, Rows: 2, MaxSize: new(0)})

	originalStylesCap := int(s.pages.first.Capacity().Styles)

	{
		expect(t, s.pages.first == s.pages.last)
		pg := s.pages.first.Page()

		// Write all our data so we can assert its the same after
		for y := range s.rows {
			for x := range s.cols {
				rac := rowAndCell(pg, x, y)
				*rac.cell = page.NewCell(uint32(x))
			}
		}
	}

	// Increase our styles
	noErr2(s.IncreaseCapacity(s.pages.first, Styles))

	{
		expect(t, s.pages.first == s.pages.last)
		pg := s.pages.first.Page()

		// Verify capacity doubled
		expectEq(t, int(pg.Capacity().Styles), originalStylesCap*2)

		// Verify data preserved
		for y := range s.rows {
			for x := range s.cols {
				rac := rowAndCell(pg, x, y)
				expectEq(t, rac.cell.Codepoint(), x)
			}
		}
	}
}

// zig: terminal/PageList.zig: PageList increaseCapacity styles projects capacity from page density
func TestIncreaseCapacityStylesProjectsCapacityFromPageDensity(t *testing.T) {
	s := newList(t, Options{Cols: 2, Rows: 2, MaxSize: new(0)})

	originalCap := int(s.pages.first.Capacity().Styles)

	// Write styled cells so the page has a measurable per-row style
	// density (unlike the plain doubling test above, which grows a
	// page with no styles in use).
	bold := page.Style{Flags: page.Bold}
	{
		expect(t, s.pages.first == s.pages.last)
		pg := s.pages.first.Page()

		for y := range s.rows {
			for x := range s.cols {
				rac := rowAndCell(pg, x, y)
				styleId := noErr2(pg.Styles.Add(bold))
				rac.row.SetStyled(true)
				*rac.cell = cellOf{cp: uint32(x + 1), style: styleId}.cell()
			}
		}
	}

	noErr2(s.IncreaseCapacity(s.pages.first, Styles))

	{
		expect(t, s.pages.first == s.pages.last)
		pg := s.pages.first.Page()

		// The page uses only two active rows out of thousands of rows
		// of capacity, so the projected full-page need saturates the
		// 32x-per-event growth bound instead of merely doubling.
		expectEq(t, int(pg.Capacity().Styles), originalCap*32)

		// All cell content and styles are preserved by the growth.
		for y := range s.rows {
			for x := range s.cols {
				rac := rowAndCell(pg, x, y)
				expectEq(t, rac.cell.Codepoint(), x+1)
				expect(t, rac.cell.StyleID() != 0)
				expectEq(t, *pg.Styles.Get(rac.cell.StyleID()), bold)
			}
		}
	}
}

// zig: terminal/PageList.zig: PageList increaseCapacity to increase graphemes
func TestIncreaseCapacityToIncreaseGraphemes(t *testing.T) {
	s := newList(t, Options{Cols: 2, Rows: 2, MaxSize: new(0)})

	originalCap := int(s.pages.first.Capacity().GraphemeBytes)

	{
		expect(t, s.pages.first == s.pages.last)
		pg := s.pages.first.Page()

		for y := range s.rows {
			for x := range s.cols {
				rac := rowAndCell(pg, x, y)
				*rac.cell = page.NewCell(uint32(x))
			}
		}
	}

	noErr2(s.IncreaseCapacity(s.pages.first, GraphemeBytes))

	{
		expect(t, s.pages.first == s.pages.last)
		pg := s.pages.first.Page()

		expectEq(t, int(pg.Capacity().GraphemeBytes), originalCap*2)

		for y := range s.rows {
			for x := range s.cols {
				rac := rowAndCell(pg, x, y)
				expectEq(t, rac.cell.Codepoint(), x)
			}
		}
	}
}

// zig: terminal/PageList.zig: PageList increaseCapacity graphemes projects capacity from page density
func TestIncreaseCapacityGraphemesProjectsCapacityFromPageDensity(t *testing.T) {
	s := newList(t, Options{Cols: 2, Rows: 2, MaxSize: new(0)})

	originalCap := int(s.pages.first.Capacity().GraphemeBytes)

	// Write cells with grapheme data so the page has a measurable
	// per-row grapheme density (unlike the plain doubling test above,
	// which grows a page with no grapheme usage).
	{
		expect(t, s.pages.first == s.pages.last)
		pg := s.pages.first.Page()

		for y := range s.rows {
			for x := range s.cols {
				rac := rowAndCell(pg, x, y)
				*rac.cell = page.NewCell(uint32(x + 1))
				noErr(t, pg.AppendGrapheme(rac.row, rac.x, 0x0301))
				noErr(t, pg.AppendGrapheme(rac.row, rac.x, 0x0302))
			}
		}
	}

	noErr2(s.IncreaseCapacity(s.pages.first, GraphemeBytes))

	{
		expect(t, s.pages.first == s.pages.last)
		pg := s.pages.first.Page()

		// The page uses only two active rows out of thousands of rows
		// of capacity, so the projected full-page need saturates the
		// 32x-per-event growth bound instead of merely doubling.
		expectEq(t, int(pg.Capacity().GraphemeBytes), originalCap*32)

		// All cell and grapheme content is preserved by the growth.
		expectEq(t, pg.GraphemeCount(), s.rows*s.cols)
		for y := range s.rows {
			for x := range s.cols {
				rac := rowAndCell(pg, x, y)
				expectEq(t, rac.cell.Codepoint(), x+1)
				cps := pg.LookupGrapheme(rac.row, rac.x)
				expectEq(t, len(cps), 2)
				expectEq(t, cps[0], 0x0301)
				expectEq(t, cps[1], 0x0302)
			}
		}
	}
}

// zig: terminal/PageList.zig: PageList increaseCapacity to increase hyperlinks
func TestIncreaseCapacityToIncreaseHyperlinks(t *testing.T) {
	s := newList(t, Options{Cols: 2, Rows: 2, MaxSize: new(0)})

	originalCap := int(s.pages.first.Capacity().HyperlinkBytes)

	{
		expect(t, s.pages.first == s.pages.last)
		pg := s.pages.first.Page()

		for y := range s.rows {
			for x := range s.cols {
				rac := rowAndCell(pg, x, y)
				*rac.cell = page.NewCell(uint32(x))
			}
		}
	}

	noErr2(s.IncreaseCapacity(s.pages.first, HyperlinkBytes))

	{
		expect(t, s.pages.first == s.pages.last)
		pg := s.pages.first.Page()

		expectEq(t, int(pg.Capacity().HyperlinkBytes), originalCap*2)

		for y := range s.rows {
			for x := range s.cols {
				rac := rowAndCell(pg, x, y)
				expectEq(t, rac.cell.Codepoint(), x)
			}
		}
	}
}

// zig: terminal/PageList.zig: PageList increaseCapacity to increase string_bytes
func TestIncreaseCapacityToIncreaseStringBytes(t *testing.T) {
	s := newList(t, Options{Cols: 2, Rows: 2, MaxSize: new(0)})

	originalCap := int(s.pages.first.Capacity().StringBytes)

	{
		expect(t, s.pages.first == s.pages.last)
		pg := s.pages.first.Page()

		for y := range s.rows {
			for x := range s.cols {
				rac := rowAndCell(pg, x, y)
				*rac.cell = page.NewCell(uint32(x))
			}
		}
	}

	noErr2(s.IncreaseCapacity(s.pages.first, StringBytes))

	{
		expect(t, s.pages.first == s.pages.last)
		pg := s.pages.first.Page()

		expectEq(t, int(pg.Capacity().StringBytes), originalCap*2)

		for y := range s.rows {
			for x := range s.cols {
				rac := rowAndCell(pg, x, y)
				expectEq(t, rac.cell.Codepoint(), x)
			}
		}
	}
}

// zig: terminal/PageList.zig: PageList increaseCapacity hyperlinks grows once for one link per row
func TestIncreaseCapacityHyperlinksGrowsOnceForOneLinkPerRow(t *testing.T) {
	// A page that starts receiving a unique hyperlink on every row
	// projects its hyperlink and string capacity from the rows written
	// so far, so each grows once and then holds the full page.
	s := newList(t, Options{Cols: 80, Rows: 1})

	stdCap := initialCapacity(s.cols)
	expectEq(t, s.pages.first.Capacity(), stdCap)

	linkCells := 8
	var grows [numDimensions]int
	for y := range int(stdCap.Rows) {
		if y > 0 {
			expect(t, s.Grow() == nil)
		}

		for {
			pg := s.pages.last.Page()
			expectEq(t, int(pg.Size.Rows), y+1)

			dim, ok := writeLink(pg, y, y, linkCells)
			if ok {
				break
			}

			grows[dim]++
			noErr2(s.IncreaseCapacity(s.pages.last, dim))
		}
	}

	// The page is full, holds every link, and grew each dimension once.
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()
	expectEq(t, int(pg.Size.Rows), int(stdCap.Rows))
	expectEq(t, pg.Hyperlinks.Count(), int(stdCap.Rows))
	expectEq(t, pg.HyperlinkCount(), int(stdCap.Rows)*linkCells)
	expectEq(t, grows[HyperlinkBytes], 1)
	expectEq(t, grows[HyperlinkCells], 1)
	expectEq(t, grows[StringBytes], 1)
	expectEq(t, grows[Styles], 0)
	expectEq(t, grows[GraphemeBytes], 0)
}

// zig: terminal/PageList.zig: PageList increaseCapacity hyperlink map grows hyperlink_cells only
func TestIncreaseCapacityHyperlinkMapGrowsHyperlinkCellsOnly(t *testing.T) {
	// Filling the hyperlink map with one link grows the map's capacity
	// and leaves the set's alone, and the other way around.
	s := newList(t, Options{Cols: 80, Rows: 24})

	stdCap := initialCapacity(s.cols)
	expectEq(t, s.pages.first.Capacity(), stdCap)

	// One link on every cell of the page until the map is full.
	{
		pg := s.pages.first.Page()
		id := noErr2(pg.InsertHyperlink(page.Hyperlink{Implicit: uint32(1), URI: "http://example.com"}))
		linked := 0
	outer:
		for y := range s.rows {
			for x := range s.cols {
				rac := rowAndCell(pg, x, y)
				*rac.cell = page.NewCell('A')
				if linked > 0 {
					pg.Hyperlinks.Use(id)
				}
				if err := pg.SetHyperlink(rac.row, rac.x, id); err != nil {
					expectErr(t, err, page.ErrHyperlinkMapOutOfMemory)
					pg.Hyperlinks.Release(id)
					break outer
				}
				linked++
			}
		}
		expectEq(t, linked, pg.HyperlinkCapacity())
		expectEq(t, pg.Hyperlinks.Count(), 1)
	}

	node := noErr2(s.IncreaseCapacity(s.pages.first, HyperlinkCells))
	c := node.Capacity()
	expect(t, int(c.HyperlinkCells) > int(stdCap.HyperlinkCells))
	expectEq(t, int(c.HyperlinkBytes), int(stdCap.HyperlinkBytes))
	expectEq(t, int(c.StringBytes), int(stdCap.StringBytes))
	expectEq(t, int(c.Styles), int(stdCap.Styles))
	expectEq(t, int(c.GraphemeBytes), int(stdCap.GraphemeBytes))

	// The map holds every link and still has room: the projection
	// sized it for the whole page at the measured density.
	pg := node.Page()
	expect(t, pg.HyperlinkCount() < pg.HyperlinkCapacity())
	expectEq(t, pg.Hyperlinks.Count(), 1)

	// Growing the set does not touch the map.
	node2 := noErr2(s.IncreaseCapacity(node, HyperlinkBytes))
	cap2 := node2.Capacity()
	expectEq(t, int(cap2.HyperlinkCells), int(c.HyperlinkCells))
	expect(t, int(cap2.HyperlinkBytes) > int(c.HyperlinkBytes))
}

// zig: terminal/PageList.zig: PageList utilizationCapacity carries a minimum hyperlink set
func TestUtilizationCapacityCarriesAMinimumHyperlinkSet(t *testing.T) {
	// A page with a few links carries a set that holds at least
	// `hyperlink_set_carry_min` links, so that the next page's link
	// count can vary without shrinking and regrowing the set. A page
	// with no links carries the standard set.
	s := newList(t, Options{Cols: 80, Rows: 24})
	node := s.pages.first
	stdCap := initialCapacity(s.cols)

	expectEq(t, int(s.utilizationCapacity(node).HyperlinkBytes), int(stdCap.HyperlinkBytes))

	for i := range 5 {
		uri := fmt.Sprintf("http://example.com/%d", i)
		for {
			pg := s.pages.first.Page()
			id, err := pg.InsertHyperlink(page.Hyperlink{Implicit: uint32(i), URI: uri})
			if err == page.ErrHyperlinkSetOutOfMemory {
				noErr2(s.IncreaseCapacity(s.pages.first, HyperlinkBytes))
				continue
			}
			noErr(t, err)
			rac := rowAndCell(pg, 0, i)
			*rac.cell = page.NewCell('A')
			noErr(t, pg.SetHyperlink(rac.row, rac.x, id))
			break
		}
	}
	c := s.utilizationCapacity(s.pages.first)
	expect(t, int(c.HyperlinkBytes) >= page.HyperlinkBytesForCount(hyperlinkSetCarryMin))
	expectEq(t, int(c.HyperlinkCells), int(stdCap.HyperlinkCells))
}

// zig: terminal/PageList.zig: PageList grow carries one link per row onto pooled pages
func TestGrowCarriesOneLinkPerRowOntoPooledPages(t *testing.T) {
	// A stream with a short unique link on every row fills the set with
	// one link per row and the map with a few cells per row. The next
	// page carries that capacity, which fits a pool item with most of
	// its rows, so the pages stay pooled.
	s := newList(t, Options{Cols: 120, Rows: 80})

	stdCap := initialCapacity(s.cols)
	linkCells := 4
	pages := 0
	i := 0
	for ; pages < 3; i++ {
		// Write a unique link into the bottom row of the last page,
		// growing whatever runs out of room.
		for {
			p := s.pages.last.Page()
			y := int(p.Size.Rows) - 1
			dim, ok := writeLink(p, y, i, linkCells)
			if ok {
				break
			}
			noErr2(s.IncreaseCapacity(s.pages.last, dim))
		}

		if n := s.Grow(); n != nil {
			pages++
		}
	}
	it := s.pages.first.next
	n := 0
	for node := it; node != nil; node = node.next {
		n++
		expectEq(t, node.pooled, true)
		c := node.Capacity()
		expect(t, int(c.HyperlinkBytes) > int(stdCap.HyperlinkBytes))
		expect(t, int(c.HyperlinkCells) > int(stdCap.HyperlinkCells))
		expect(t, int(c.Rows)*5 >= int(stdCap.Rows)*4)
	}
	expectEq(t, n, 3)
}

// zig: terminal/PageList.zig: PageList increaseCapacity tracked pins
func TestIncreaseCapacityTrackedPins(t *testing.T) {
	s := newList(t, Options{Cols: 2, Rows: 2, MaxSize: new(0)})

	// Create a tracked pin on the first page
	tracked := s.TrackPin(must(s.Pin(point.Active.At(1, 1))))
	defer s.UntrackPin(tracked)

	oldNode := s.pages.first
	expectEq(t, tracked.Node, oldNode)

	// Increase capacity
	newNode := noErr2(s.IncreaseCapacity(s.pages.first, Styles))

	// Pin should now point to the new node
	expectEq(t, tracked.Node, newNode)
	expectEq(t, tracked.X, 1)
	expectEq(t, tracked.Y, 1)
}

// zig: terminal/PageList.zig: PageList increaseCapacity returns OutOfSpace at max capacity
func TestIncreaseCapacityReturnsOutOfSpaceAtMaxCapacity(t *testing.T) {
	s := newList(t, Options{Cols: 2, Rows: 2, MaxSize: new(0)})

	// Keep increasing styles capacity until we get OutOfSpace
	maxStyles := math.MaxUint16
	for {
		if _, err := s.IncreaseCapacity(s.pages.first, Styles); err != nil {
			// Before ErrOutOfSpace, we should have reached the maximum.
			expectErr(t, err, ErrOutOfSpace)
			expectEq(t, s.pages.first.Capacity().Styles, maxStyles)
			break
		}
	}
}

// zig: terminal/PageList.zig: PageList increaseCapacity after col shrink
func TestIncreaseCapacityAfterColShrink(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 2, MaxSize: new(0)})

	// Shrink columns
	s.Resize(Resize{Cols: 5, NoReflow: true})
	expectEq(t, s.cols, 5)

	{
		pg := s.pages.first.Page()
		expectEq(t, int(pg.Size.Cols), 5)
		expect(t, int(pg.Capacity().Cols) >= 10)
	}

	// Increase capacity
	noErr2(s.IncreaseCapacity(s.pages.first, Styles))

	{
		pg := s.pages.first.Page()
		// size.cols should still be 5, not reverted to capacity.cols
		expectEq(t, int(pg.Size.Cols), 5)
		expectEq(t, s.cols, 5)
	}
}

// zig: terminal/PageList.zig: PageList increaseCapacity multi-page
func TestIncreaseCapacityMultiPage(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})

	// Grow to create a second page
	page1Node := s.pages.last
	page1Node.Page().PauseIntegrityChecks(true)
	for range int(page1Node.Capacity().Rows) - page1Node.Rows() {
		expect(t, s.Grow() == nil)
	}
	page1Node.Page().PauseIntegrityChecks(false)
	expect(t, s.Grow() != nil)

	// Now we have two pages
	expect(t, s.pages.first != s.pages.last)
	page2Node := s.pages.last

	page1StylesCap := int(s.pages.first.Capacity().Styles)
	page2StylesCap := int(page2Node.Capacity().Styles)

	// Increase capacity on the first page only
	noErr2(s.IncreaseCapacity(s.pages.first, Styles))

	// First page capacity should be doubled
	expectEq(t, int(s.pages.first.Capacity().Styles), page1StylesCap*2)

	// Second page should be unchanged
	expectEq(t, int(s.pages.last.Capacity().Styles), page2StylesCap)
}

// zig: terminal/PageList.zig: PageList increaseCapacity preserves dirty flag
func TestIncreaseCapacityPreservesDirtyFlag(t *testing.T) {
	s := newList(t, Options{Cols: 2, Rows: 4, MaxSize: new(0)})

	// Set page dirty flag and mark some rows as dirty
	pg := s.pages.first.Page()
	pg.Dirty = true

	rows := pg.Rows()
	rows[0].SetDirty(true)
	rows[1].SetDirty(false)
	rows[2].SetDirty(true)
	rows[3].SetDirty(false)

	// Increase capacity
	newNode := noErr2(s.IncreaseCapacity(s.pages.first, Styles))

	// The page dirty flag should be preserved
	expect(t, newNode.Page().Dirty)

	// Row dirty flags should be preserved
	newRows := newNode.Page().Rows()
	expect(t, newRows[0].Dirty())
	expect(t, !newRows[1].Dirty())
	expect(t, newRows[2].Dirty())
	expect(t, !newRows[3].Dirty())
}
