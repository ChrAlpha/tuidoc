// Ported from Ghostty src/terminal/PageList.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package pagelist

import (
	"testing"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/page"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/point"
)

// zig: terminal/PageList.zig: PageList pageIterator single page
func TestPageIteratorSinglePage(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})

	// The viewport should be within a single page
	expect(t, s.pages.first.next == nil)

	// Iterate the active area
	it := s.PageIterator(RightDown, point.Active.At(0, 0), nil)
	{
		chunk := must(it.Next())
		expect(t, chunk.Node == s.pages.first)
		expectEq(t, chunk.Start, 0)
		expectEq(t, chunk.End, s.rows)
	}

	// Should only have one chunk
	expect(t, !okOf(it.Next()))
}

// zig: terminal/PageList.zig: PageList pageIterator two pages
func TestPageIteratorTwoPages(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})

	// Grow to capacity
	page1Node := s.pages.last
	page1 := page1Node.Page()
	page1Node.Page().PauseIntegrityChecks(true)
	for range int(page1.Capacity().Rows) - int(page1.Size.Rows) {
		expect(t, s.Grow() == nil)
	}
	page1Node.Page().PauseIntegrityChecks(false)
	expect(t, s.Grow() != nil)

	// Iterate the active area
	it := s.PageIterator(RightDown, point.Active.At(0, 0), nil)
	{
		chunk := must(it.Next())
		expect(t, chunk.Node == s.pages.first)
		start := chunk.Node.Rows() - s.rows + 1
		expectEq(t, chunk.Start, start)
		expectEq(t, chunk.End, chunk.Node.Rows())
	}
	{
		chunk := must(it.Next())
		expect(t, chunk.Node == s.pages.last)
		start := 0
		expectEq(t, chunk.Start, start)
		expectEq(t, chunk.End, start+1)
	}
	expect(t, !okOf(it.Next()))
}

// zig: terminal/PageList.zig: PageList pageIterator history two pages
func TestPageIteratorHistoryTwoPages(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})

	// Grow to capacity
	page1Node := s.pages.last
	page1 := page1Node.Page()
	page1Node.Page().PauseIntegrityChecks(true)
	for range int(page1.Capacity().Rows) - int(page1.Size.Rows) {
		expect(t, s.Grow() == nil)
	}
	page1Node.Page().PauseIntegrityChecks(false)
	expect(t, s.Grow() != nil)

	// Iterate the active area
	it := s.PageIterator(RightDown, point.History.At(0, 0), nil)
	{
		activeTl := s.TopLeft(point.Active)
		chunk := must(it.Next())
		expect(t, chunk.Node == s.pages.first)
		start := 0
		expectEq(t, chunk.Start, start)
		expectEq(t, chunk.End, activeTl.Y)
	}
	expect(t, !okOf(it.Next()))
}

// zig: terminal/PageList.zig: PageList pageIterator reverse single page
func TestPageIteratorReverseSinglePage(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})

	// The viewport should be within a single page
	expect(t, s.pages.first.next == nil)

	// Iterate the active area
	it := s.PageIterator(LeftUp, point.Active.At(0, 0), nil)
	{
		chunk := must(it.Next())
		expect(t, chunk.Node == s.pages.first)
		expectEq(t, chunk.Start, 0)
		expectEq(t, chunk.End, s.rows)
	}

	// Should only have one chunk
	expect(t, !okOf(it.Next()))
}

// zig: terminal/PageList.zig: PageList pageIterator reverse two pages
func TestPageIteratorReverseTwoPages(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})

	// Grow to capacity
	page1Node := s.pages.last
	page1 := page1Node.Page()
	page1Node.Page().PauseIntegrityChecks(true)
	for range int(page1.Capacity().Rows) - int(page1.Size.Rows) {
		expect(t, s.Grow() == nil)
	}
	page1Node.Page().PauseIntegrityChecks(false)
	expect(t, s.Grow() != nil)

	// Iterate the active area
	it := s.PageIterator(LeftUp, point.Active.At(0, 0), nil)
	count := 0
	{
		chunk := must(it.Next())
		expect(t, chunk.Node == s.pages.last)
		start := 0
		expectEq(t, chunk.Start, start)
		expectEq(t, chunk.End, start+1)
		count += chunk.End - chunk.Start
	}
	{
		chunk := must(it.Next())
		expect(t, chunk.Node == s.pages.first)
		start := chunk.Node.Rows() - s.rows + 1
		expectEq(t, chunk.Start, start)
		expectEq(t, chunk.End, chunk.Node.Rows())
		count += chunk.End - chunk.Start
	}
	expect(t, !okOf(it.Next()))
	expectEq(t, count, s.rows)
}

// zig: terminal/PageList.zig: PageList pageIterator reverse history two pages
func TestPageIteratorReverseHistoryTwoPages(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})

	// Grow to capacity
	page1Node := s.pages.last
	page1 := page1Node.Page()
	page1Node.Page().PauseIntegrityChecks(true)
	for range int(page1.Capacity().Rows) - int(page1.Size.Rows) {
		expect(t, s.Grow() == nil)
	}
	page1Node.Page().PauseIntegrityChecks(false)
	expect(t, s.Grow() != nil)

	// Iterate the active area
	it := s.PageIterator(LeftUp, point.History.At(0, 0), nil)
	{
		activeTl := s.TopLeft(point.Active)
		chunk := must(it.Next())
		expect(t, chunk.Node == s.pages.first)
		start := 0
		expectEq(t, chunk.Start, start)
		expectEq(t, chunk.End, activeTl.Y)
	}
	expect(t, !okOf(it.Next()))
}

// zig: terminal/PageList.zig: PageList PageIterator reverse count includes row zero
func TestPageIteratorReverseCountIncludesRowZero(t *testing.T) {
	s := newList(t, Options{Cols: 2, Rows: 2})

	it := PageIterator{row: s.TopLeft(point.Screen), count: 1, direction: LeftUp}
	chunk := must(it.Next())
	expectEq(t, chunk.Start, 0)
	expectEq(t, chunk.End, 1)
	expect(t, !okOf(it.Next()))
}

// zig: terminal/PageList.zig: PageList PageIterator count crosses page boundaries
func TestPageIteratorCountCrossesPageBoundaries(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})

	first := s.pages.first
	first.Page().PauseIntegrityChecks(true)
	for first.Rows() < int(first.Capacity().Rows) {
		s.Grow()
	}
	first.Page().PauseIntegrityChecks(false)
	second := s.Grow()

	down := PageIterator{row: Pin{Node: first, Y: first.Rows() - 1}, count: 2, direction: RightDown}
	{
		chunk := must(down.Next())
		expectEq(t, chunk.Node, first)
		expectEq(t, chunk.Start, first.Rows()-1)
		expectEq(t, chunk.End, first.Rows())
	}
	{
		chunk := must(down.Next())
		expectEq(t, chunk.Node, second)
		expectEq(t, chunk.Start, 0)
		expectEq(t, chunk.End, 1)
	}
	expect(t, !okOf(down.Next()))

	up := PageIterator{row: Pin{Node: second}, count: 2, direction: LeftUp}
	{
		chunk := must(up.Next())
		expectEq(t, chunk.Node, second)
		expectEq(t, chunk.Start, 0)
		expectEq(t, chunk.End, 1)
	}
	{
		chunk := must(up.Next())
		expectEq(t, chunk.Node, first)
		expectEq(t, chunk.Start, first.Rows()-1)
		expectEq(t, chunk.End, first.Rows())
	}
	expect(t, !okOf(up.Next()))
}

// zig: terminal/PageList.zig: PageList cellIterator
func TestCellIterator(t *testing.T) {
	s := newList(t, Options{Cols: 2, Rows: 2, MaxSize: new(0)})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()
	for y := range s.rows {
		for x := range s.cols {
			rac := rowAndCell(pg, x, y)
			*rac.cell = page.NewCell(uint32(x))
		}
	}

	it := s.CellIterator(RightDown, point.Screen.At(0, 0), nil)
	{
		p := must(it.Next())
		expectEq(t, must(s.PointFromPin(point.Screen, p)), point.Screen.At(0, 0))
	}
	{
		p := must(it.Next())
		expectEq(t, must(s.PointFromPin(point.Screen, p)), point.Screen.At(1, 0))
	}
	{
		p := must(it.Next())
		expectEq(t, must(s.PointFromPin(point.Screen, p)), point.Screen.At(0, 1))
	}
	{
		p := must(it.Next())
		expectEq(t, must(s.PointFromPin(point.Screen, p)), point.Screen.At(1, 1))
	}
	expect(t, !okOf(it.Next()))
}

// zig: terminal/PageList.zig: PageList cellIterator reverse
func TestCellIteratorReverse(t *testing.T) {
	s := newList(t, Options{Cols: 2, Rows: 2, MaxSize: new(0)})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()
	for y := range s.rows {
		for x := range s.cols {
			rac := rowAndCell(pg, x, y)
			*rac.cell = page.NewCell(uint32(x))
		}
	}

	it := s.CellIterator(LeftUp, point.Screen.At(0, 0), nil)
	{
		p := must(it.Next())
		expectEq(t, must(s.PointFromPin(point.Screen, p)), point.Screen.At(1, 1))
	}
	{
		p := must(it.Next())
		expectEq(t, must(s.PointFromPin(point.Screen, p)), point.Screen.At(0, 1))
	}
	{
		p := must(it.Next())
		expectEq(t, must(s.PointFromPin(point.Screen, p)), point.Screen.At(1, 0))
	}
	{
		p := must(it.Next())
		expectEq(t, must(s.PointFromPin(point.Screen, p)), point.Screen.At(0, 0))
	}
	expect(t, !okOf(it.Next()))
}

// zig: terminal/PageList.zig: PageList promptIterator left_up
func TestPromptIteratorLeftUp(t *testing.T) {
	s := newList(t, Options{Cols: 2, Rows: 20, MaxSize: new(0)})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()
	// Normal prompt
	{
		rac := rowAndCell(pg, 0, 3)
		rac.row.SetSemanticPrompt(page.PromptPrimary)
	}
	// Continuation
	{
		rac := rowAndCell(pg, 0, 6)
		rac.row.SetSemanticPrompt(page.PromptPrimary)
	}
	{
		rac := rowAndCell(pg, 0, 7)
		rac.row.SetSemanticPrompt(page.PromptContinuation)
	}
	{
		rac := rowAndCell(pg, 0, 8)
		rac.row.SetSemanticPrompt(page.PromptContinuation)
	}
	// Broken continuation that has non-prompts in between
	{
		rac := rowAndCell(pg, 0, 12)
		rac.row.SetSemanticPrompt(page.PromptContinuation)
	}

	it := s.PromptIterator(LeftUp, point.Screen.At(0, 0), nil)
	{
		p := must(it.Next())
		expectEq(t, must(s.PointFromPin(point.Screen, p)), point.Screen.At(0, 12))
	}
	{
		p := must(it.Next())
		expectEq(t, must(s.PointFromPin(point.Screen, p)), point.Screen.At(0, 6))
	}
	{
		p := must(it.Next())
		expectEq(t, must(s.PointFromPin(point.Screen, p)), point.Screen.At(0, 3))
	}
	expect(t, !okOf(it.Next()))
}

// zig: terminal/PageList.zig: PageList promptIterator right_down
func TestPromptIteratorRightDown(t *testing.T) {
	s := newList(t, Options{Cols: 2, Rows: 20, MaxSize: new(0)})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()
	// Normal prompt
	{
		rac := rowAndCell(pg, 0, 3)
		rac.row.SetSemanticPrompt(page.PromptPrimary)
	}
	// Continuation (prompt on row 6, continuation on rows 7-8)
	{
		rac := rowAndCell(pg, 0, 6)
		rac.row.SetSemanticPrompt(page.PromptPrimary)
	}
	{
		rac := rowAndCell(pg, 0, 7)
		rac.row.SetSemanticPrompt(page.PromptContinuation)
	}
	{
		rac := rowAndCell(pg, 0, 8)
		rac.row.SetSemanticPrompt(page.PromptContinuation)
	}
	// Broken continuation that has non-prompts in between (orphaned continuation at row 12)
	{
		rac := rowAndCell(pg, 0, 12)
		rac.row.SetSemanticPrompt(page.PromptContinuation)
	}

	it := s.PromptIterator(RightDown, point.Screen.At(0, 0), nil)
	{
		p := must(it.Next())
		expectEq(t, must(s.PointFromPin(point.Screen, p)), point.Screen.At(0, 3))
	}
	{
		p := must(it.Next())
		expectEq(t, must(s.PointFromPin(point.Screen, p)), point.Screen.At(0, 6))
	}
	{
		p := must(it.Next())
		expectEq(t, must(s.PointFromPin(point.Screen, p)), point.Screen.At(0, 12))
	}
	expect(t, !okOf(it.Next()))
}

// zig: terminal/PageList.zig: PageList promptIterator right_down continuation at start
func TestPromptIteratorRightDownContinuationAtStart(t *testing.T) {
	s := newList(t, Options{Cols: 2, Rows: 20, MaxSize: new(0)})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()

	// Prompt continuation at row 0 (no prior rows - simulates trimmed scrollback)
	{
		rac := rowAndCell(pg, 0, 0)
		rac.row.SetSemanticPrompt(page.PromptContinuation)
	}
	{
		rac := rowAndCell(pg, 0, 1)
		rac.row.SetSemanticPrompt(page.PromptContinuation)
	}
	// Normal prompt later
	{
		rac := rowAndCell(pg, 0, 5)
		rac.row.SetSemanticPrompt(page.PromptPrimary)
	}

	it := s.PromptIterator(RightDown, point.Screen.At(0, 0), nil)
	{
		// Should return the first continuation line since there's no prior prompt
		p := must(it.Next())
		expectEq(t, must(s.PointFromPin(point.Screen, p)), point.Screen.At(0, 0))
	}
	{
		p := must(it.Next())
		expectEq(t, must(s.PointFromPin(point.Screen, p)), point.Screen.At(0, 5))
	}
	expect(t, !okOf(it.Next()))
}

// zig: terminal/PageList.zig: PageList promptIterator right_down with prompt before continuation
func TestPromptIteratorRightDownWithPromptBeforeContinuation(t *testing.T) {
	s := newList(t, Options{Cols: 2, Rows: 20, MaxSize: new(0)})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()

	// Prompt on row 2, continuation on rows 3-4
	// Starting iteration from row 3 should still find the prompt at row 2
	{
		rac := rowAndCell(pg, 0, 2)
		rac.row.SetSemanticPrompt(page.PromptPrimary)
	}
	{
		rac := rowAndCell(pg, 0, 3)
		rac.row.SetSemanticPrompt(page.PromptContinuation)
	}
	{
		rac := rowAndCell(pg, 0, 4)
		rac.row.SetSemanticPrompt(page.PromptContinuation)
	}

	// Start iteration from row 3 (middle of the continuation)
	// Since we start on a continuation line, we treat it as the prompt start
	// (handles case where scrollback pruned the actual prompt)
	it := s.PromptIterator(RightDown, point.Screen.At(0, 3), nil)
	{
		p := must(it.Next())
		// Returns row 3 since that's the first prompt-related line we encounter
		expectEq(t, must(s.PointFromPin(point.Screen, p)), point.Screen.At(0, 3))
	}
	expect(t, !okOf(it.Next()))
}

// zig: terminal/PageList.zig: PageList promptIterator right_down limit inclusive
func TestPromptIteratorRightDownLimitInclusive(t *testing.T) {
	s := newList(t, Options{Cols: 2, Rows: 20, MaxSize: new(0)})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()

	// Prompt on row 5
	{
		rac := rowAndCell(pg, 0, 5)
		rac.row.SetSemanticPrompt(page.PromptPrimary)
	}
	// Prompt on row 10
	{
		rac := rowAndCell(pg, 0, 10)
		rac.row.SetSemanticPrompt(page.PromptPrimary)
	}

	// Iterate with limit at row 5 (the prompt row) - should include it
	it := s.PromptIterator(RightDown, point.Screen.At(0, 0), new(point.Screen.At(0, 5)))
	{
		p := must(it.Next())
		expectEq(t, must(s.PointFromPin(point.Screen, p)), point.Screen.At(0, 5))
	}
	expect(t, !okOf(it.Next()))
}

// zig: terminal/PageList.zig: PageList promptIterator left_up limit inclusive
func TestPromptIteratorLeftUpLimitInclusive(t *testing.T) {
	s := newList(t, Options{Cols: 2, Rows: 20, MaxSize: new(0)})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()

	// Prompt on row 5
	{
		rac := rowAndCell(pg, 0, 5)
		rac.row.SetSemanticPrompt(page.PromptPrimary)
	}
	// Prompt on row 10
	{
		rac := rowAndCell(pg, 0, 10)
		rac.row.SetSemanticPrompt(page.PromptPrimary)
	}

	// Iterate with limit at row 10 (the prompt row) - should include it
	// tl_pt is the limit (upper bound), bl_pt is the start point for left_up
	it := s.PromptIterator(LeftUp, point.Screen.At(0, 10), new(point.Screen.At(0, 15)))
	{
		p := must(it.Next())
		expectEq(t, must(s.PointFromPin(point.Screen, p)), point.Screen.At(0, 10))
	}
	expect(t, !okOf(it.Next()))
}
