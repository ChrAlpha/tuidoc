// Ported from Ghostty src/terminal/PageList.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package pagelist

import (
	"slices"
	"testing"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/color"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/page"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/point"
)

// zig: terminal/PageList.zig: PageList reset
func TestReset(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})
	s.Reset()
	expect(t, s.viewport == ViewportActive)
	expect(t, s.pages.first != nil)
	expectEq(t, s.countRows(), s.rows)

	// Active area should be the top
	expectEq(t, s.TopLeft(point.Active), Pin{Node: s.pages.first, Y: 0, X: 0})
}

// zig: terminal/PageList.zig: PageList reset invalidates stale untracked refs even if node memory is reused
func TestResetInvalidatesStaleUntrackedRefsEvenIfNodeMemoryIsReused(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})

	// The source resets until a node is at the address of an old one. Here a
	// node is never at the address of one that is still referenced.
	type ref struct {
		node   *Node
		serial uint64
	}
	var stale []ref
	for range poolLimit * 4 {
		old := ref{s.pages.first, s.pages.first.serial}
		expect(t, old.serial >= s.pageSerialEpoch)
		expect(t, old.serial < s.pageSerial)
		stale = append(stale, old)

		s.Reset()

		node := s.pages.first
		expect(t, s.NodeIsValid(node, node.serial))
		expect(t, node.serial >= s.pageSerialEpoch)
		expect(t, node.serial < s.pageSerial)
		for _, r := range stale {
			expect(t, r.serial < s.pageSerialEpoch)
			expect(t, !s.NodeIsValid(r.node, r.serial))

			// Not even at the same address.
			expect(t, !s.NodeIsValid(node, r.serial))
		}
	}
}

// zig: terminal/PageList.zig: PageList reset across two pages
func TestResetAcrossTwoPages(t *testing.T) {
	// Find a cap that makes it so that rows don't fit on one page.
	rows := 100
	c := must(page.StdCapacity.AdjustCols(uint16(colsForFewerRows(50, rows))))

	// Init
	s := newList(t, Options{Cols: int(c.Cols), Rows: rows})
	s.Reset()
	expect(t, s.viewport == ViewportActive)
	expect(t, s.pages.first != nil)
	expectEq(t, s.countRows(), s.rows)
}

// zig: terminal/PageList.zig: PageList reset moves tracked pins and marks them as garbage
func TestResetMovesTrackedPinsAndMarksThemAsGarbage(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})

	// Create a tracked pin into the active area
	p := s.TrackPin(must(s.Pin(point.Active.At(42, 12))))
	defer s.UntrackPin(p)

	s.Reset()

	// Our added pin should now be garbage
	expect(t, p.Garbage)

	// Viewport pin should not be garbage because it makes sense.
	expect(t, !s.viewportPin.Garbage)
}

// zig: terminal/PageList.zig: PageList clears history
func TestClearsHistory(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})
	s.growRows(30)
	s.Reset()
	expect(t, s.viewport == ViewportActive)
	expect(t, s.pages.first != nil)
	expectEq(t, s.countRows(), s.rows)

	// Active area should be the top
	expectEq(t, s.TopLeft(point.Active), Pin{Node: s.pages.first, Y: 0, X: 0})
}

// zig: terminal/PageList.zig: PageList resize reflow grapheme map capacity exceeded
func TestResizeReflowGraphemeMapCapacityExceeded(t *testing.T) {
	// This test verifies that when reflowing content with many graphemes,
	// the grapheme map capacity is correctly increased when needed.
	s := newList(t, Options{Cols: 4, Rows: 10, MaxSize: new(0)})
	expectEq(t, s.countPages(), 1)

	// Get the grapheme capacity from the page. We need more than this many
	// graphemes in a single destination page to trigger capacity increase
	// during reflow. Since each source page can only hold this many graphemes,
	// we create two source pages with graphemes that will merge into one
	// destination page.
	graphemeCapacity := s.pages.first.Page().GraphemeCapacity()
	// Use slightly more than half the capacity per page, so combined they
	// exceed the capacity of a single destination page.
	graphemesPerPage := graphemeCapacity/2 + graphemeCapacity/4

	// Grow to the capacity of the first page and add more rows
	// so that we have two pages total.
	{
		pg := s.pages.first.Page()
		pg.PauseIntegrityChecks(true)
		for range int(pg.Capacity().Rows) - (int(pg.Size.Rows)) {
			s.Grow()
		}
		pg.PauseIntegrityChecks(false)
		expectEq(t, s.countPages(), 1)
		s.growRows(graphemesPerPage)
		expectEq(t, s.countPages(), 2)

		// We now have two pages.
		expect(t, s.pages.first != s.pages.last)
		expectEq(t, s.pages.first.next, s.pages.last)
	}

	// Add graphemes to both pages. We add graphemes to rows at the END of the
	// first page, and graphemes to rows at the START of the second page.
	// When reflowing to 2 columns, these rows will wrap and stay together
	// on the same destination page, requiring capacity increase.

	// Add graphemes to the end of the first page (last rows)
	{
		pg := s.pages.first.Page()
		startRow := int(pg.Size.Rows) - graphemesPerPage
		for i := range graphemesPerPage {
			y := startRow + i
			rac := rowAndCell(pg, 0, y)
			*rac.cell = page.NewCell('A')
			noErr(t, pg.AppendGrapheme(rac.row, rac.x, 0x0301))
		}
	}

	// Add graphemes to the beginning of the second page
	{
		pg := s.pages.last.Page()
		count := min(graphemesPerPage, int(pg.Size.Rows))
		for y := range count {
			rac := rowAndCell(pg, 0, y)
			*rac.cell = page.NewCell('B')
			noErr(t, pg.AppendGrapheme(rac.row, rac.x, 0x0302))
		}
	}

	// Resize to fewer columns to trigger reflow.
	// The graphemes from both pages will be copied to destination pages.
	// They will all end up in a contiguous region of the destination.
	// If the bug exists (hyperlink_bytes increased instead of grapheme_bytes),
	// this will fail with GraphemeMapOutOfMemory when we exceed capacity.
	s.Resize(Resize{Cols: 2})

	// Verify the resize succeeded
	expectEq(t, s.cols, 2)
}

// zig: terminal/PageList.zig: PageList resize grow cols with unwrap fixes viewport pin
func TestResizeGrowColsWithUnwrapFixesViewportPin(t *testing.T) {
	// Regression test: after resize/reflow, the viewport pin can end up at a
	// position where pin.y + rows > total_rows, causing getBottomRight to panic.

	// The plan is to pin viewport in history, then grow columns to unwrap rows.
	// The unwrap reduces total_rows, but the tracked pin moves to a position
	// that no longer has enough rows below it for the viewport height.
	s := newList(t, Options{Cols: 2, Rows: 10})

	// Make sure we have some history, in this case we have 30 rows of history
	s.growRows(30)
	expectEq(t, s.countRows(), 40)

	// Fill all rows with wrapped content (pairs that unwrap when cols increase)
	it := s.PageIterator(RightDown, point.Screen.At(0, 0), nil)
	for chunk, ok := it.Next(); ok; chunk, ok = it.Next() {
		pg := chunk.Node.Page()
		for y := chunk.Start; y < chunk.End; y++ {
			rac := rowAndCell(pg, 0, y)
			if y%2 == 0 {
				rac.row.SetWrap(true)
			} else {
				rac.row.SetWrapContinuation(true)
			}
			for x := range s.cols {
				*rowAndCell(pg, x, y).cell = page.NewCell('A')
			}
		}
	}
	s.ScrollPin(must(s.Pin(point.Screen.At(0, 28))))
	expect(t, s.viewport == ViewportPin)
	expect(t, okOf(s.BottomRight(point.Viewport)))

	// Resize with reflow: unwraps rows, reducing total_rows
	s.Resize(Resize{Cols: 4})
	expectEq(t, s.cols, 4)
	expect(t, s.countRows() < 40)

	// Used to panic here, so test that we can get the bottom right.
	expect(t, okOf(s.BottomRight(point.Viewport)))
}

// zig: terminal/PageList.zig: PageList grow reuses non-standard page without leak
func TestGrowReusesNonStandardPageWithoutLeak(t *testing.T) {
	// Create a PageList with 3 * std_size max so we can fit multiple pages
	// but will still trigger reuse.
	s := newList(t, Options{Cols: 80, Rows: 24, MaxSize: new(3 * stdSize)})

	// Increase the first page capacity to make it non-standard (larger than std_size).
	for s.pages.first.Page().TotalSize() <= stdSize {
		noErr2(s.IncreaseCapacity(s.pages.first, GraphemeBytes))
	}
	expect(t, s.pages.first.Page().TotalSize() > stdSize)

	// First, fill up the first page's capacity
	firstPage := s.pages.first
	for firstPage.Rows() < int(firstPage.Capacity().Rows) {
		s.Grow()
	}
	s.Grow()
	expect(t, s.pages.first != s.pages.last)

	// Continue growing until we exceed max_size AND the last page is full
	for s.pageSize+stdSize <= s.limits.bytes.max() || s.pages.last.Rows() < int(s.pages.last.Capacity().Rows) {
		s.Grow()
	}
	expect(t, s.pages.first.Page().TotalSize() > stdSize)

	// Verify we have enough rows for active area (so prune path isn't skipped)
	expect(t, s.countRows() >= s.rows)

	// Verify last page is full (so grow will need to allocate/reuse)
	expect(t, int(s.pages.last.Page().Size.Rows) == int(s.pages.last.Capacity().Rows))

	// Remember the first page memory pointer before the reuse attempt
	firstPagePtr := s.pages.first
	firstPageMemPtr := s.pages.first.Page()

	// Create a tracked pin pointing to the non-standard first page
	trackedPin := s.TrackPin(Pin{Node: firstPagePtr, X: 0, Y: 0})
	defer s.UntrackPin(trackedPin)

	// Now grow one more time to trigger the reuse path. Since the first page
	// is non-standard, it should be destroyed (not reused). The testing
	// allocator will detect a leak if destroyNode doesn't properly free
	// the non-standard memory.
	s.Grow()

	// After grow, check if the first page is a different one
	// (meaning the non-standard page was pruned, not reused at the end)
	// The original first page should no longer be the first page
	expect(t, s.pages.first != firstPagePtr)

	// If the non-standard page was properly destroyed and not reused,
	// the last page should not have the same memory pointer
	expect(t, s.pages.last.Page() != firstPageMemPtr)

	// The tracked pin should have been moved to the new first page and marked as garbage
	expectEq(t, trackedPin.Node, s.pages.first)
	expectEq(t, trackedPin.X, 0)
	expectEq(t, trackedPin.Y, 0)
	expect(t, trackedPin.Garbage)
}

// zig: terminal/PageList.zig: PageList grow non-standard page prune protection
func TestGrowNonStandardPagePruneProtection(t *testing.T) {
	// This test specifically verifies the fix for the bug where pruning a
	// non-standard page would cause totalRows() < self.rows.
	//
	// Bug trigger conditions (all must be true simultaneously):
	// 1. first page is non-standard (memory.len > std_size)
	// 2. page_size + PagePool.item_size > maxSize() (triggers prune consideration)
	// 3. pages.first != pages.last (have multiple pages)
	// 4. total_rows >= self.rows (have enough rows for active area)
	// 5. total_rows - first.size.rows + 1 < self.rows (prune would lose too many)

	// This is kind of magic and likely depends on std_size.
	rowsCount := 600
	s := newList(t, Options{Cols: 80, Rows: rowsCount, MaxSize: new(stdSize)})

	// Make the first page non-standard
	for s.pages.first.Page().TotalSize() <= stdSize {
		noErr2(s.IncreaseCapacity(s.pages.first, GraphemeBytes))
	}
	expect(t, s.pages.first.Page().TotalSize() > stdSize)

	firstPageNode := s.pages.first
	firstPageCap := int(firstPageNode.Capacity().Rows)

	// Fill first page to capacity
	for firstPageNode.Rows() < firstPageCap {
		s.Grow()
	}
	for s.pages.first == s.pages.last {
		s.Grow()
	}
	expect(t, s.pages.first != s.pages.last)

	// Fill the second page to capacity so that the next grow() triggers prune
	lastNode := s.pages.last
	secondCap := int(lastNode.Capacity().Rows)
	for lastNode.Rows() < secondCap {
		s.Grow()
	}
	total := s.countRows()
	wouldRemain := total - firstPageCap + 1

	// Verify the bug condition is present: pruning first page would leave < rows
	expect(t, wouldRemain < s.rows)

	// Verify prune path conditions are met
	expect(t, s.pages.first != s.pages.last)
	expect(t, s.pageSize+stdSize > s.limits.bytes.max())
	expect(t, s.countRows() >= s.rows)

	// Verify last page is at capacity (so grow must prune or allocate new)
	expectEq(t, lastNode.Rows(), secondCap)

	// The next grow should trigger prune consideration.
	// Without the fix, this would destroy the non-standard first page,
	// leaving only second_cap + 1 rows, which is < self.rows.
	s.Grow()

	// Verify the invariant holds - the fix prevents the destructive prune
	expect(t, s.countRows() >= s.rows)
}

// zig: terminal/PageList.zig: PageList grow carries used capacity to the next page
func TestGrowCarriesUsedCapacityToTheNextPage(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})

	// Grow the style capacity the way dense styled output would and
	// fill half of it with unique styles. Only the number of styles in
	// the set matters, so no cell needs to use them.
	node := s.pages.last
	for int(node.Capacity().Styles) < 4*int(page.StdCapacity.Styles) {
		node = noErr2(s.IncreaseCapacity(node, Styles))
	}
	styles := int(node.Capacity().Styles)
	pg := node.Page()
	for i := range pg.Styles.Cap() / 2 {
		noErr2(pg.Styles.Add(page.Style{Bg: page.RGBColor(color.RGB{R: uint8(i), G: uint8(i >> 8), B: uint8(0)})}))
	}

	// Fill the page and grow into a new one. It starts with the
	// capacity the previous page needed instead of the standard one.
	for node.Rows() < int(node.Capacity().Rows) {
		s.Grow()
	}
	second := s.Grow()
	expectEq(t, int(second.Capacity().Styles), styles)

	// The second page uses no styles. Its successor still keeps the
	// capacity of the page before it (the grow hint), and the page
	// after that is standard again.
	for second.Rows() < int(second.Capacity().Rows) {
		s.Grow()
	}
	third := s.Grow()
	expectEq(t, int(third.Capacity().Styles), styles)
	for third.Rows() < int(third.Capacity().Rows) {
		s.Grow()
	}
	fourth := s.Grow()
	expectEq(t, fourth.Capacity(), initialCapacity(s.cols))
}

// zig: terminal/PageList.zig: PageList grow keeps capacity through light pages that still use it
func TestGrowKeepsCapacityThroughLightPagesThatStillUseIt(t *testing.T) {
	// A page that uses a dimension lightly, but does use it, keeps the
	// capacity that any of the last `grow_hint_pages` pages needed.
	s := newList(t, Options{Cols: 80, Rows: 24})

	// Grow the style capacity and fill half of it.
	node := s.pages.last
	for range 2 {
		node = noErr2(s.IncreaseCapacity(node, Styles))
	}
	styles := int(node.Capacity().Styles)
	for i := range node.Page().Styles.Cap() / 2 {
		noErr2(node.Page().Styles.Add(page.Style{Bg: page.RGBColor(color.RGB{R: uint8(i), G: uint8(i >> 8), B: uint8(0)})}))
	}

	// Two pages in a row that each use a handful of styles still carry
	// the capacity: the styled page is still within the remembered
	// pages, and a light page is not the end of styled output.
	for node.Rows() < int(node.Capacity().Rows) {
		s.Grow()
	}
	for range growHintPages - 1 {
		node = s.Grow()
		expectEq(t, int(node.Capacity().Styles), styles)
		for i := range 12 {
			noErr2(node.Page().Styles.Add(page.Style{Bg: page.RGBColor(color.RGB{R: uint8(i), G: uint8(1), B: uint8(1)})}))
		}
		for node.Rows() < int(node.Capacity().Rows) {
			s.Grow()
		}
	}

	// A single page with no styles still carries it (its predecessor
	// used styles), and the page after a second one is standard.
	node = s.Grow()
	expectEq(t, int(node.Capacity().Styles), styles)
	for node.Rows() < int(node.Capacity().Rows) {
		s.Grow()
	}
	node = s.Grow()
	expectEq(t, int(node.Capacity().Styles), styles)
	for node.Rows() < int(node.Capacity().Rows) {
		s.Grow()
	}
	node = s.Grow()
	expectEq(t, node.Capacity(), initialCapacity(s.cols))
}

// zig: terminal/PageList.zig: PageList grow carry-over respects byte limit
func TestGrowCarryOverRespectsByteLimit(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24, MaxSize: new(8 * stdSize)})

	// Eight standard pages fill the byte limit exactly.
	for s.countPages() < 8 {
		s.Grow()
	}
	node := s.pages.last
	for node.Rows() < int(node.Capacity().Rows) {
		s.Grow()
	}
	expectEq(t, s.pageSize, 8*stdSize)

	// Grow the last page's style capacity until the style table alone
	// is larger than a pool item, and fill half of it with unique
	// styles. Its successor carries that capacity, so it must be a heap
	// page.
	for range 7 {
		node = noErr2(s.IncreaseCapacity(node, Styles))
	}
	pg := node.Page()
	for i := range pg.Styles.Cap() / 2 {
		noErr2(pg.Styles.Add(page.Style{Bg: page.RGBColor(color.RGB{R: uint8(i), G: uint8(i >> 8), B: uint8(0)})}))
	}
	expect(t, s.pageSize > s.limits.bytes.max())

	// The next page is larger than the pooled page it replaces. Growing
	// must prune enough history to get back under the limit.
	next := s.Grow()
	expectEq(t, next.pooled, false)
	expect(t, s.pageSize <= s.limits.bytes.max())

	// The first page was destroyed instead of reused, and three more were
	// pruned after it. The source checks that their memory is in the pool, but
	// here it is left to the garbage collector.
	expectEq(t, s.countPages(), 5)
}

// zig: terminal/PageList.zig: PageList grow trims rows only while 90% of rows per byte remain
func TestGrowTrimsRowsOnlyWhile90OfRowsPerByteRemain(t *testing.T) {
	// At 80 columns, doubling the style capacity a few times makes a
	// page that doesn't fit a pool item. At first a pooled page with
	// fewer rows keeps enough rows per byte; with more styles it doesn't,
	// so the page goes on the heap with all its rows. Layouts round up to
	// the OS page size, so the doubling where this flips depends on the
	// target. Check each doubling count that doesn't fit until the first
	// heap page, and require both outcomes.
	sawPool := false
	sawHeap := false
	for doublings := 1; doublings < 10; doublings++ {
		s := newList(t, Options{Cols: 80, Rows: 24})

		node := s.pages.last
		for range doublings {
			node = noErr2(s.IncreaseCapacity(node, Styles))
		}

		// `cap` is the carried capacity with all the standard rows.
		c := initialCapacity(s.cols)
		c.Styles = node.Capacity().Styles
		heapSize := page.NewLayout(c).TotalSize
		if heapSize <= stdSize {
			continue
		}
		if heapSize > maxPageSize {
			break
		}
		fitted, ok := c.FitRows(stdSize)
		pool := ok && float64(fitted.Rows)/float64(stdSize) >=
			0.9*float64(c.Rows)/float64(heapSize)

		pg := node.Page()
		for i := range pg.Styles.Cap() / 2 {
			noErr2(pg.Styles.Add(page.Style{Bg: page.RGBColor(color.RGB{R: uint8(i), G: uint8(i >> 8), B: uint8(0)})}))
		}
		for node.Rows() < int(node.Capacity().Rows) {
			s.Grow()
		}
		next := s.Grow()

		expectEq(t, int(next.Capacity().Styles), int(c.Styles))
		if pool {
			sawPool = true
			expectEq(t, next.pooled, true)
			expectEq(t, int(next.Capacity().Rows), fitted.Rows)
			expect(t, int(next.Capacity().Rows) < int(c.Rows))
		} else {
			sawHeap = true
			expectEq(t, next.pooled, false)
			expectEq(t, int(next.Capacity().Rows), int(c.Rows))
			break
		}
	}
	expect(t, sawPool)
	expect(t, sawHeap)
}

// zig: terminal/PageList.zig: PageList grow reuses a pruned page for a larger layout
func TestGrowReusesAPrunedPageForALargerLayout(t *testing.T) {
	// This needs a width where a standard page leaves room in its pool item
	// for a larger layout. Wide rows can leave a gap of more than an OS page.
	styles := 4 * page.StdCapacity.Styles
	cols := 256
	for ; ; cols++ {
		std := initialCapacity(cols)
		c := std
		c.Styles = styles
		oldSize, newSize := page.NewLayout(std).TotalSize, page.NewLayout(c).TotalSize
		if std.Rows > 4 && oldSize < newSize && newSize <= stdSize {
			break
		}
	}

	s := newList(t, Options{Cols: cols, Rows: 4, MaxSize: new(4 * stdSize)})

	// Fill the byte limit with standard pages, then give the last page a
	// larger style capacity for the next page to carry.
	for s.countPages() < 4 {
		s.Grow()
	}
	node := s.pages.last
	for node.Rows() < node.rowsCap() {
		s.Grow()
	}
	for range 2 {
		node = noErr2(s.IncreaseCapacity(node, Styles))
	}
	expectEq(t, node.Capacity().Styles, styles)
	useStyles(node.Page(), node.Page().Styles.Cap()/2)

	// The pruned first page is reused with a layout larger than before.
	first := s.pages.first
	oldLen := first.Page().TotalSize()
	next := s.Grow()
	expect(t, next == first)
	expect(t, next.pooled)
	expectEq(t, next.Capacity().Styles, styles)
	expect(t, next.Page().TotalSize() > oldLen)

	// Every row and every style of the new layout is usable.
	for next.Rows() < next.rowsCap() {
		s.Grow()
	}
	pg := next.Page()
	for y := range pg.Rows() {
		*pg.Cell(pg.Row(y), int(pg.Size.Cols)-1) = page.NewCell('A')
	}
	useStyles(pg, pg.Styles.Cap()-1)
	expectEq(t, pg.Styles.Count(), pg.Styles.Cap()-1)
	noErr(t, pg.VerifyIntegrity())
}

// zig: terminal/PageList.zig: PageList reset clears the grow hint
func TestResetClearsTheGrowHint(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})

	node := s.pages.last
	for node.Rows() < int(node.Capacity().Rows) {
		s.Grow()
	}
	s.Grow()
	expect(t, s.growHints != [growHintPages]growHint{})

	s.Reset()
	expect(t, s.growHints == [growHintPages]growHint{})
}

// zig: terminal/PageList.zig: PageList grow returns to the byte limit after a styled burst
func TestGrowReturnsToTheByteLimitAfterAStyledBurst(t *testing.T) {
	// At 215 by 215 the minimum byte limit is two pool items. Pages with
	// trimmed rows hold less of the active area, so during a burst of
	// styled output the page list needs a third. Once new pages are
	// standard again it must get back under the limit.
	s := newList(t, Options{Cols: 215, Rows: 215, MaxSize: new(0)})
	expectEq(t, s.limits.bytes.max(), 2*stdSize)

	// 4096 styles carry into the next two pages, which are trimmed.
	node := s.pages.last
	for range 5 {
		node = noErr2(s.IncreaseCapacity(node, Styles))
	}
	for i := range node.Page().Styles.Cap() / 2 {
		noErr2(node.Page().Styles.Add(page.Style{Bg: page.RGBColor(color.RGB{R: uint8(i), G: uint8(i >> 8), B: uint8(0)})}))
	}
	for range 10 {
		last := s.pages.last
		for last.Rows() < int(last.Capacity().Rows) {
			s.Grow()
		}
		s.Grow()
	}

	expectEq(t, s.pages.last.Capacity(), initialCapacity(s.cols))
	expect(t, s.pageSize <= s.limits.bytes.max())
}

// zig: terminal/PageList.zig: PageList grow trims rows on a narrow terminal
func TestGrowTrimsRowsOnANarrowTerminal(t *testing.T) {
	// Narrow terminals have many rows per page. On 32-bit targets that
	// used to overflow the rows per byte check, so this test only catches
	// a regression when run on wasm32.
	s := newList(t, Options{Cols: 20, Rows: 24})

	node := s.pages.last
	for node.Rows() < int(node.Capacity().Rows) {
		s.Grow()
	}

	hint := initialCapacity(s.cols)
	hint.Styles = 129
	h := growHint{need: hint, set: true}
	for d := range h.used {
		h.used[d] = true
	}
	s.pushGrowHint(h)
	next := s.Grow()
	expectEq(t, next.pooled, true)
	expectEq(t, next.Capacity(), must(hint.FitRows(stdSize)))
}

// zig: terminal/PageList.zig: PageList resize (no reflow) more cols remaps pins in backfill path
func TestResizeNoReflowMoreColsRemapsPinsInBackfillPath(t *testing.T) {
	// Regression test: when resizeWithoutReflowGrowCols copies rows to a previous
	// page with spare capacity, tracked pins in those rows must be remapped.
	// Without the fix, pins become dangling pointers when the original page is destroyed.
	cols := 5
	c := must(page.StdCapacity.AdjustCols(uint16(cols)))
	s := newList(t, Options{Cols: cols, Rows: int(c.Rows)})

	// Grow until we have two pages.
	for s.pages.first == s.pages.last {
		s.Grow()
	}
	firstPage := s.pages.first
	secondPage := s.pages.last
	expect(t, firstPage != secondPage)

	// Trim a history row so the first page has spare capacity.
	// This triggers the backfill path in resizeWithoutReflowGrowCols.
	s.EraseHistory(new(point.History.At(0, 0)))
	expect(t, firstPage.Rows() < int(firstPage.Capacity().Rows))

	// Ensure the resize takes the slow path (new capacity > current capacity).
	newCols := cols + 1
	adjusted := must(secondPage.Capacity().AdjustCols(uint16(newCols)))
	expect(t, int(secondPage.Capacity().Cols) < int(adjusted.Cols))

	// Track a pin in row 0 of the second page. This row will be copied
	// to the first page during backfill and the pin must be remapped.
	tracked := s.TrackPin(Pin{Node: secondPage, X: 0, Y: 0})
	defer s.UntrackPin(tracked)

	// Write a marker character to the tracked cell so we can verify
	// the pin points to the correct cell after resize.
	marker := 'X'
	*tracked.rac().cell = page.NewCell(uint32(marker))

	s.Resize(Resize{Cols: newCols, NoReflow: true})

	// Verify the pin points to a valid node still in the page list.
	found := false
	it := s.pages.first
	for node := it; node != nil; node = node.next {
		if node == tracked.Node {
			found = true
			break
		}
	}
	expect(t, found)
	expect(t, tracked.Y < tracked.Node.Rows())

	// Verify the pin still points to the cell with our marker content.
	cell := tracked.rac().cell
	expectEq(t, cell.ContentTag(), page.ContentCodepoint)
	expectEq(t, cell.Codepoint(), marker)
}

// zig: terminal/PageList.zig: PageList resize (no reflow) more cols remaps viewport pin when backfill stops early
func TestResizeNoReflowMoreColsRemapsViewportPinWhenBackfillStopsEarly(t *testing.T) {
	// Regression test: the backfill in resizeWithoutReflowGrowCols stops
	// at the first row that doesn't fit in the previous page (here, its
	// graphemes exceed that page's capacity). The rows copied before it
	// must still have their tracked pins remapped, or a viewport scrolled
	// onto one of them is left on the destroyed page.
	cols := 5
	newCols := cols + 1
	newCap := must(page.StdCapacity.AdjustCols(uint16(newCols)))

	s := newList(t, Options{Cols: cols, Rows: 10})

	// Three pages with the active area entirely in the last one. In Debug
	// builds every grow checks the whole last page, so filling a page one
	// row at a time checks it thousands of times. Pause each page's checks
	// while it fills, and check it once when the next page starts.
	{
		cur := s.pages.last
		cur.Page().PauseIntegrityChecks(true)
		for s.countPages() < 3 {
			if newNode := s.Grow(); newNode != nil {
				cur.Page().PauseIntegrityChecks(false)
				cur.Page().AssertIntegrity()
				cur = newNode
				cur.Page().PauseIntegrityChecks(true)
			}
		}
		cur.Page().PauseIntegrityChecks(false)
		cur.Page().AssertIntegrity()
	}
	for range s.rows {
		s.Grow()
	}
	expectEq(t, s.countPages(), 3)

	// Leave the first page one row longer than a page at the new width
	// holds, so its copy ends in a one-row page with spare capacity that
	// the second page backfills.
	{
		first := s.pages.first
		expect(t, first.Rows() > int(newCap.Rows)+1)
		s.EraseHistory(new(point.History.At(0, first.Rows()-(int(newCap.Rows)+1)-1)))
		expectEq(t, s.pages.first, first)
		expectEq(t, first.Rows(), int(newCap.Rows)+1)
	}

	// Give the second page more grapheme capacity than the backfill
	// target has and fill its row 1 past the target's capacity. Row 0
	// is plain, so the backfill copies it and then stops at row 1.
	cps := slices.Repeat([]uint32{0x0301}, 64)
	second := s.pages.first.next
	for range 3 {
		second = noErr2(s.IncreaseCapacity(second, GraphemeBytes))
	}
	{
		pg := second.Page()
		rac := rowAndCell(pg, 0, 0)
		*rac.cell = page.NewCell('X')

		for x := range cols {
			g := rowAndCell(pg, x, 1)
			*g.cell = page.NewCell('G')
			noErr(t, pg.SetGraphemes(g.row, g.x, cps))
		}
	}

	// Scroll the viewport to the row the backfill copies.
	s.ScrollPin(Pin{Node: second, Y: 0})
	expect(t, s.viewport == ViewportPin)
	offset := s.Scrollbar().Offset

	s.Resize(Resize{Cols: newCols, NoReflow: true})

	// The viewport is still on the same row, in a live page.
	expect(t, s.viewport == ViewportPin)
	expectEq(t, s.Scrollbar().Offset, offset)
	{
		cell := s.viewportPin.rac().cell
		expectEq(t, cell.Codepoint(), 'X')
	}

	// The backfilled page ends at the viewport row. The row that didn't
	// fit was retired from it in the default state, without leaking the
	// graphemes it partially copied.
	{
		node := s.viewportPin.Node
		pg := node.Page()
		expectEq(t, node.Rows(), s.viewportPin.Y+1)
		retired, _ := retiredRow(pg, node.Rows())
		expect(t, !retired.ManagedMemory())
		expectEq(t, pg.GraphemeCount(), 0)
	}

	// The row that didn't fit keeps its graphemes in the next page.
	{
		p := must(s.viewportPin.Down(1))
		expect(t, p.Node != s.viewportPin.Node)
		rac := p.rac()
		expectEq(t, rac.cell.Codepoint(), 'G')
		expectEq(t, len(p.Node.Page().LookupGrapheme(rac.row, rac.x)), len(cps))
	}
}

// zig: terminal/PageList.zig: PageList compact pool page produces exact-size heap page
func TestCompactPoolPageProducesExactSizeHeapPage(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24, MaxSize: new(0)})

	// A freshly created page is pool-owned at std_size.
	node := s.pages.first
	expectEq(t, node.pooled, true)
	expect(t, node.Page().TotalSize() <= stdSize)
	originalSize := node.Page().Size

	// Compacting it should produce a much smaller exact-size heap page.
	newNode := (s.Compact(node))
	expectEq(t, newNode.pooled, false)
	expect(t, newNode.Page().TotalSize() < stdSize)
	expectEq(t, newNode.Rows(), originalSize.Rows)
	expectEq(t, newNode.Cols(), originalSize.Cols)
	expectEq(t, s.pages.first, newNode)

	// Our page size accounting should exactly match the compacted
	// page since it is the only page in the list.
	expectEq(t, s.pageSize, newNode.Page().TotalSize())

	// Compacting again should be a no-op since it is already exact.
	expect(t, s.Compact(newNode) == nil)
}

// zig: terminal/PageList.zig: PageList compact then grow allocates new page
func TestCompactThenGrowAllocatesNewPage(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})

	// Compact the only page. It now has no spare row capacity.
	node := (s.Compact(s.pages.first))
	expectEq(t, int(node.Capacity().Rows), node.Rows())

	// Growing must allocate a fresh standard page from the pool,
	// exercising that a compacted page remains a valid live page.
	s.Grow()
	expect(t, s.pages.first != s.pages.last)
	expectEq(t, s.pages.last.pooled, true)
	expectEq(t, s.countRows(), 25)
}

// zig: terminal/PageList.zig: PageList compact then reset frees heap pages
func TestCompactThenResetFreesHeapPages(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24, MaxSize: new(0)})

	// Compact the only page so the list contains a sub-std_size
	// heap-owned page.
	node := (s.Compact(s.pages.first))
	expectEq(t, node.pooled, false)
	expect(t, node.Page().TotalSize() < stdSize)

	// Reset must free the heap page (testing allocator catches leaks
	// and invalid frees) and rebuild from the pool.
	s.Reset()
	expectEq(t, s.pages.first.pooled, true)
	expectEq(t, s.countRows(), s.rows)
}

// zig: terminal/PageList.zig: PageList compact then clone
func TestCompactThenClone(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})

	// Write a marker so we can verify contents survive.
	{
		node := s.pages.first
		rac := rowAndCell(node.Page(), 1, 2)
		*rac.cell = page.NewCell('X')
	}

	// Compact so the source list contains a sub-std_size heap page.
	node := (s.Compact(s.pages.first))
	expectEq(t, node.pooled, false)
	expect(t, node.Page().TotalSize() < stdSize)

	s2 := cloneList(t, s, CloneOptions{Top: point.Screen.At(0, 0)})
	expectEq(t, s2.countRows(), s.rows)

	// Verify the marker survived the clone.
	{
		node2 := s2.pages.first
		rac := rowAndCell(node2.Page(), 1, 2)
		expectEq(t, rac.cell.Codepoint(), 'X')
	}
}

// zig: terminal/PageList.zig: PageList compact oversized page
func TestCompactOversizedPage(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})

	// Grow until we have multiple pages
	page1Node := s.pages.first
	page1Node.Page().PauseIntegrityChecks(true)
	for range int(page1Node.Capacity().Rows) - page1Node.Rows() {
		s.Grow()
	}
	page1Node.Page().PauseIntegrityChecks(false)
	s.Grow()
	expect(t, s.pages.first != s.pages.last)

	node := s.pages.first

	// Write content to verify it's preserved
	{
		pg := node.Page()
		for y := range int(pg.Size.Rows) {
			for x := range s.cols {
				rac := rowAndCell(pg, x, y)
				*rac.cell = page.NewCell(uint32(x + y*s.cols))
			}
		}
	}

	// Create a tracked pin on this page
	tracked := s.TrackPin(Pin{Node: node, X: 5, Y: 10})
	defer s.UntrackPin(tracked)

	// Make the page oversized
	for node.Page().TotalSize() <= stdSize {
		node = noErr2(s.IncreaseCapacity(node, GraphemeBytes))
	}
	expect(t, node.Page().TotalSize() > stdSize)
	oversizedLen := node.Page().TotalSize()
	originalSize := node.Page().Size
	secondNode := node.next

	// Set dirty flag after increaseCapacity
	node.Page().Dirty = true

	// Compact the page
	newNode := s.Compact(node)
	expect(t, newNode != nil)

	// Verify memory is smaller
	expect(t, newNode.Page().TotalSize() < oversizedLen)

	// Verify size preserved
	expectEq(t, newNode.Rows(), originalSize.Rows)
	expectEq(t, newNode.Cols(), originalSize.Cols)

	// Verify dirty flag preserved
	expect(t, newNode.Page().Dirty)

	// Verify linked list integrity
	expectEq(t, s.pages.first, newNode)
	expect(t, newNode.prev == nil)
	expectEq(t, newNode.next, secondNode)
	expectEq(t, secondNode.prev, newNode)

	// Verify pin updated correctly
	expectEq(t, tracked.Node, newNode)
	expectEq(t, tracked.X, 5)
	expectEq(t, tracked.Y, 10)

	// Verify content preserved
	pg := newNode.Page()
	for y := range int(pg.Size.Rows) {
		for x := range s.cols {
			rac := rowAndCell(pg, x, y)
			expectEq(t, rac.cell.Codepoint(), x+y*s.cols)
		}
	}
}

// zig: terminal/PageList.zig: PageList destroyed pool page reuse is zeroed
func TestDestroyedPoolPageReuseIsZeroed(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})

	// Create a page and scribble over it, then destroy it so that its memory
	// returns to the pool. Unlike in the source, that is only the case if
	// another page is expected soon.
	node := s.createPage(initialCapacity(80))
	pg := node.Page()
	pg.Size.Rows = pg.Capacity().Rows
	for y := range pg.Rows() {
		cells := pg.Cells(pg.Row(y))
		for x := range cells {
			cells[x] = page.NewCell('A')
		}
		pg.Row(y).SetDirty(true)
		pg.Row(y).SetWrap(true)
	}
	useStyles(pg, pg.Styles.Cap()-1)
	useStrings(pg, 100)
	s.destroyNode(node, retain)

	// Reusing it must produce a fully valid, zeroed page.
	node2 := s.createPage(initialCapacity(80))
	pg2 := node2.Page()
	expect(t, pg2 == pg)
	pg2.Size.Rows = pg2.Capacity().Rows
	for y := range pg2.Rows() {
		row := *pg2.Row(y)
		expect(t, !row.Dirty() && !row.Wrap())
		for _, c := range pg2.Cells(pg2.Row(y)) {
			expect(t, c.IsZero())
		}
	}
	fresh := page.New(initialCapacity(80)).Usage()
	expectEq(t, pg2.Usage(), fresh)
	pg2.AssertIntegrity()
	s.destroyNode(node2, reclaim)
}

// zig: terminal/PageList.zig: PageList increaseCapacity from zero-capacity dimensions
func TestIncreaseCapacityFromZeroCapacityDimensions(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24, MaxSize: new(0)})

	// Compact the only page. A plain page has no styled, grapheme,
	// or hyperlink content so the exact capacity is zero in every
	// managed dimension.
	node := (s.Compact(s.pages.first))
	expectEq(t, int(node.Capacity().Styles), 0)
	expectEq(t, int(node.Capacity().GraphemeBytes), 0)
	expectEq(t, int(node.Capacity().StringBytes), 0)
	expectEq(t, int(node.Capacity().HyperlinkBytes), 0)
	expectEq(t, int(node.Capacity().HyperlinkCells), 0)

	// Increasing each dimension from zero must actually grow it.
	// Regression: 0 * 2 == 0 used to "succeed" without growing,
	// which turned caller retry loops into infinite loops.
	node = noErr2(s.IncreaseCapacity(node, Styles))
	expect(t, int(node.Capacity().Styles) > 0)
	node = noErr2(s.IncreaseCapacity(node, GraphemeBytes))
	expect(t, int(node.Capacity().GraphemeBytes) > 0)
	node = noErr2(s.IncreaseCapacity(node, StringBytes))
	expect(t, int(node.Capacity().StringBytes) > 0)
	node = noErr2(s.IncreaseCapacity(node, HyperlinkBytes))
	expect(t, int(node.Capacity().HyperlinkBytes) > 0)
	node = noErr2(s.IncreaseCapacity(node, HyperlinkCells))
	expect(t, int(node.Capacity().HyperlinkCells) > 0)

	// Increasing a non-zero dimension still doubles.
	styles := int(node.Capacity().Styles)
	node = noErr2(s.IncreaseCapacity(node, Styles))
	expectEq(t, int(node.Capacity().Styles), styles*2)
}

// zig: terminal/PageList.zig: PageList compact after increaseCapacity
func TestCompactAfterIncreaseCapacity(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24, MaxSize: new(0)})

	node := s.pages.first

	// Grow the page capacity. The content is unchanged, so compaction
	// should always shrink it back down to an exact-size heap page.
	node = noErr2(s.IncreaseCapacity(node, GraphemeBytes))
	grownLen := node.Page().TotalSize()

	newNode := (s.Compact(node))
	expectEq(t, newNode.pooled, false)
	expect(t, newNode.Page().TotalSize() < grownLen)
	expect(t, newNode.Page().TotalSize() < stdSize)
}
