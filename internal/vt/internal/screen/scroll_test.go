// Ported from Ghostty src/terminal/Screen.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package screen

import (
	"fmt"
	"math"
	"testing"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/color"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/page"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/pagelist"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/point"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/sgr"
)

// zig: terminal/Screen.zig: Screen forwards optional scrollback limits
func TestForwardsOptionalScrollbackLimits(t *testing.T) {
	maxLines := 123
	s := newScreenOpts(t, Options{Cols: 80, Rows: 24, MaxScrollbackLines: ptr(maxLines)})
	maxBytes, limLines := s.Pages.Limits()
	expectEq(t, maxBytes, math.MaxInt)
	expectEq(t, limLines, maxLines)
	expect(t, !s.noScrollback)
}

// zig: terminal/Screen.zig: Screen read and write scrollback
func TestReadAndWriteScrollback(t *testing.T) {
	s := newScreen(t, 80, 2, 1000)
	s.write("hello\nworld\ntest")
	{
		str := s.dump(point.Screen)
		expectEq(t, str, "hello\nworld\ntest")
	}
	{
		str := s.dump(point.Active)
		expectEq(t, str, "world\ntest")
	}
}

// zig: terminal/Screen.zig: Screen read and write no scrollback small
func TestReadAndWriteNoScrollbackSmall(t *testing.T) {
	s := newScreen(t, 80, 2, 0)
	s.write("hello\nworld\ntest")
	{
		str := s.dump(point.Screen)
		expectEq(t, str, "world\ntest")
	}
	{
		str := s.dump(point.Active)
		expectEq(t, str, "world\ntest")
	}
}

// zig: terminal/Screen.zig: Screen read and write no scrollback large
func TestReadAndWriteNoScrollbackLarge(t *testing.T) {
	s := newScreen(t, 80, 2, 0)
	for i := range 1_000 {
		str := fmt.Sprintf("%d\n", i)
		s.write(str)
	}
	s.write("1000")
	{
		str := s.dump(point.Screen)
		expectEq(t, str, "999\n1000")
	}
}

// The cursor style and hyperlink IDs are only meaningful within the page
// the cursor pin points at. scrollClear can move the active area onto a
// later page while the cursor pin stays with its content on an earlier
// page (now scrollback), so the reset in cursorReload must migrate both
// references to the destination page. It previously replaced the pin
// directly and then released the old style ID on the new page.
//
// zig: terminal/Screen.zig: Screen scrollClear across pages migrates cursor style and hyperlink
func TestScrollClearAcrossPagesMigratesCursorStyleAndHyperlink(t *testing.T) {
	s := newScreen(t, 10, 10, math.MaxInt)

	// Fill the first page so the active area spans two pages.
	firstPageSize := s.Pages.First().Capacity().Rows
	s.Pages.First().Page().PauseIntegrityChecks(true)
	for range firstPageSize - 5 {
		s.write("\n")
	}
	s.Pages.First().Page().PauseIntegrityChecks(false)
	s.write("1\n2\n3\n4\n5\n6\n7\n8\n9\n10")
	expect(t, s.Pages.First() != s.Pages.Last())

	// Move the cursor to the top of the active area, which is on the
	// first page, and give it a style and a hyperlink there.
	s.CursorAbsolute(0, 0)
	expect(t, s.Cursor.Pin.Node == s.Pages.First())
	noErr(t, s.SetAttribute(sgr.Attribute{Kind: sgr.Bold}))
	noErr(t, s.StartHyperlink("https://example.com/", "", false))
	oldPage := s.Cursor.Pin.Node.Page()
	oldStyleId := s.Cursor.StyleID
	oldHyperlinkId := s.Cursor.HyperlinkID
	expect(t, oldStyleId != 0)
	expect(t, oldHyperlinkId != 0)

	// All ten active rows are non-empty, so this moves the active area
	// fully onto the second page while the cursor pin stays with its
	// old row, which is now scrollback.
	s.ScrollClear()

	// The cursor was moved to the new active top-left on the second
	// page with its style and hyperlink references rebuilt there.
	newPage := s.Cursor.Pin.Node.Page()
	expect(t, newPage != oldPage)
	expect(t, s.Cursor.StyleID != 0)
	expect(t, s.Cursor.HyperlinkID != 0)
	expect(t, newPage.Styles.RefCount(s.Cursor.StyleID) > 0)
	expect(t, newPage.Hyperlinks.RefCount(s.Cursor.HyperlinkID) > 0)

	// The cursor's references on the old page were released. Nothing
	// else referenced either entry, so both are dead there now.
	expectEq(t, oldPage.Styles.RefCount(oldStyleId), 0)
	expectEq(t, oldPage.Hyperlinks.RefCount(oldHyperlinkId), 0)

	// Printing attaches the migrated style and hyperlink to a cell.
	s.write("B")
}

// zig: terminal/Screen.zig: Screen clearRows active one line
func TestClearRowsActiveOneLine(t *testing.T) {
	s := newScreen(t, 80, 24, 1000)
	s.write("hello, world")
	s.ClearRows(point.Active.At(0, 0), nil, false)
	expect(t, isDirty(s.Pages, point.Active.At(0, 0)))
	str := s.dump(point.Screen)
	expectEq(t, str, "")
}

// zig: terminal/Screen.zig: Screen clearRows active multi line
func TestClearRowsActiveMultiLine(t *testing.T) {
	s := newScreen(t, 80, 24, 1000)
	s.write("hello\nworld")
	s.ClearRows(point.Active.At(0, 0), nil, false)
	expect(t, isDirty(s.Pages, point.Active.At(0, 0)))
	expect(t, isDirty(s.Pages, point.Active.At(0, 1)))
	str := s.dump(point.Screen)
	expectEq(t, str, "")
}

// zig: terminal/Screen.zig: Screen clearRows active styled line
func TestClearRowsActiveStyledLine(t *testing.T) {
	s := newScreen(t, 80, 24, 1000)
	noErr(t, s.SetAttribute(sgr.Attribute{Kind: sgr.Bold}))
	s.write("hello world")
	noErr(t, s.SetAttribute(sgr.Attribute{Kind: sgr.Unset}))

	// We should have one style
	pg := s.Cursor.Pin.Node.Page()
	expectEq(t, pg.Styles.Count(), 1)
	s.ClearRows(point.Active.At(0, 0), nil, false)

	// We should have none because active cleared it
	expectEq(t, pg.Styles.Count(), 0)
	str := s.dump(point.Screen)
	expectEq(t, str, "")
}

// zig: terminal/Screen.zig: Screen clearCells empty range
func TestClearCellsEmptyRange(t *testing.T) {
	s := newScreenOpts(t, DefaultOptions())
	pg := s.Cursor.Pin.Node.Page()
	row := s.Cursor.Row()
	s.ClearCells(pg, row, 0, 0)
}

// zig: terminal/Screen.zig: Screen clearRows uses stored page width
func TestClearRowsUsesStoredPageWidth(t *testing.T) {
	// The source changes the width of the list instead.
	s := newScreen(t, 4, 1, 0)
	s.write("AB")
	node := s.Pages.First()
	node.Page().Size.Cols = 2
	defer func() { node.Page().Size.Cols = 4 }()
	s.ClearRows(point.Screen.At(0, 0), nil, false)
	cells := node.Page().Cells(node.Page().Row(0))
	expectEq(t, len(cells), 2)
	for _, cell := range cells {
		expect(t, cell.IsEmpty())
	}
}

// zig: terminal/Screen.zig: Screen clearRows protected
func TestClearRowsProtected(t *testing.T) {
	s := newScreen(t, 80, 24, 1000)
	s.write("UNPROTECTED")
	s.Cursor.Protected = true
	s.write("PROTECTED")
	s.Cursor.Protected = false
	s.write("UNPROTECTED")
	s.write("\n")
	s.Cursor.Protected = true
	s.write("PROTECTED")
	s.Cursor.Protected = false
	s.write("UNPROTECTED")
	s.Cursor.Protected = true
	s.write("PROTECTED")
	s.Cursor.Protected = false
	s.ClearRows(point.Active.At(0, 0), nil, true)
	str := s.dump(point.Screen)
	expectEq(t, str, "           PROTECTED\nPROTECTED           PROTECTED")
}

// zig: terminal/Screen.zig: Screen eraseRows history
func TestEraseRowsHistory(t *testing.T) {
	s := newScreen(t, 5, 5, 1000)
	s.write("1\n2\n3\n4\n5\n6")
	{
		str := s.dump(point.Active)
		expectEq(t, str, "2\n3\n4\n5\n6")
	}
	{
		str := s.dump(point.Screen)
		expectEq(t, str, "1\n2\n3\n4\n5\n6")
	}
	s.EraseHistory(nil)
	{
		str := s.dump(point.Active)
		expectEq(t, str, "2\n3\n4\n5\n6")
	}
	{
		str := s.dump(point.Screen)
		expectEq(t, str, "2\n3\n4\n5\n6")
	}
}

// zig: terminal/Screen.zig: Screen eraseRows history with more lines
func TestEraseRowsHistoryWithMoreLines(t *testing.T) {
	s := newScreen(t, 5, 5, 1000)
	s.write("A\nB\nC\n1\n2\n3\n4\n5\n6")
	{
		str := s.dump(point.Active)
		expectEq(t, str, "2\n3\n4\n5\n6")
	}
	{
		str := s.dump(point.Screen)
		expectEq(t, str, "A\nB\nC\n1\n2\n3\n4\n5\n6")
	}
	s.EraseHistory(nil)
	{
		str := s.dump(point.Active)
		expectEq(t, str, "2\n3\n4\n5\n6")
	}
	{
		str := s.dump(point.Screen)
		expectEq(t, str, "2\n3\n4\n5\n6")
	}
}

// zig: terminal/Screen.zig: Screen eraseRows active partial
func TestEraseRowsActivePartial(t *testing.T) {
	s := newScreen(t, 5, 5, 0)
	s.write("1\n2\n3")
	{
		str := s.dump(point.Active)
		expectEq(t, str, "1\n2\n3")
	}
	s.EraseActive(1)
	{
		str := s.dump(point.Active)
		expectEq(t, str, "3")
	}
	{
		str := s.dump(point.Screen)
		expectEq(t, str, "3")
	}
}

// zig: terminal/Screen.zig: Screen: scrolling
func TestScrolling(t *testing.T) {
	s := newScreen(t, 10, 3, 0)
	noErr(t, s.SetAttribute(sgr.Attribute{Kind: sgr.DirectColorBg, RGB: color.RGB{R: 155, G: 0, B: 0}}))
	s.write("1ABCD\n2EFGH\n3IJKL")

	// Scroll down, should still be bottom
	s.CursorDownScroll()
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "2EFGH\n3IJKL")
	}
	{
		listCell := must(s.Pages.GetCell(point.Active.At(0, 2)))
		cell := listCell.Cell
		expect(t, cell.ContentTag() == page.ContentBgRGB)
		expectEq(t, rgbOf(cell), color.RGB{R: 155, G: 0, B: 0})
	}

	// Everything is dirty because we have no scrollback
	expect(t, isDirty(s.Pages, point.Active.At(0, 0)))
	expect(t, isDirty(s.Pages, point.Active.At(0, 1)))
	expect(t, isDirty(s.Pages, point.Active.At(0, 2)))

	// Scrolling to the bottom does nothing
	s.ScrollActive()
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "2EFGH\n3IJKL")
	}
}

// zig: terminal/Screen.zig: Screen: scrolling with a single-row screen no scrollback
func TestScrollingWithASingleRowScreenNoScrollback(t *testing.T) {
	s := newScreen(t, 10, 1, 0)
	s.write("1ABCD")

	// Scroll down, should still be bottom
	s.CursorDownScroll()
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "")
	}

	// Screen should be dirty
	expect(t, isDirty(s.Pages, point.Active.At(0, 0)))
}

// zig: terminal/Screen.zig: Screen: scrolling with a single-row screen with scrollback
func TestScrollingWithASingleRowScreenWithScrollback(t *testing.T) {
	s := newScreen(t, 10, 1, 1)
	s.write("1ABCD")

	// Scroll down, should still be bottom
	s.CursorDownScroll()
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "")
	}

	// Active should be dirty
	expect(t, isDirty(s.Pages, point.Active.At(0, 0)))

	// Scrollback also dirty because cursor moved from there
	expect(t, isDirty(s.Pages, point.Screen.At(0, 0)))
	s.ScrollDeltaRow(-1)
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "1ABCD")
	}
}

// zig: terminal/Screen.zig: Screen: scrolling across pages preserves style
func TestScrollingAcrossPagesPreservesStyle(t *testing.T) {
	s := newScreen(t, 10, 3, 1)
	noErr(t, s.SetAttribute(sgr.Attribute{Kind: sgr.Bold}))
	s.write("1ABCD\n2EFGH\n3IJKL")
	startPage := s.Pages.Last().Page()

	// Scroll down enough to go to another page
	rem := startPage.Capacity().Rows - startPage.Size.Rows + 1
	startPage.PauseIntegrityChecks(true)
	for range rem {
		s.cursorDownOrScroll()
	}
	startPage.PauseIntegrityChecks(false)

	// We need our page to change for this test o make sense. If this
	// assertion fails then the bug is in the test: we should be scrolling
	// above enough for a new page to show up.
	pg := s.Pages.Last().Page()
	expect(t, startPage != pg)
	styleval := pg.Styles.Get(s.Cursor.StyleID)
	expect(t, styleval.Flags&page.Bold != 0)
}

// zig: terminal/Screen.zig: Screen: scroll down from 0
func TestScrollDownFrom0(t *testing.T) {
	s := newScreen(t, 10, 3, 0)
	s.write("1ABCD\n2EFGH\n3IJKL")

	// Scrolling up does nothing, but allows it
	s.ScrollDeltaRow(-1)
	expect(t, s.Pages.Viewport() == pagelist.ViewportActive)
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "1ABCD\n2EFGH\n3IJKL")
	}
}

// zig: terminal/Screen.zig: Screen: scrollback various cases
func TestScrollbackVariousCases(t *testing.T) {
	s := newScreen(t, 10, 3, 1)
	s.write("1ABCD\n2EFGH\n3IJKL")
	s.CursorDownScroll()
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "2EFGH\n3IJKL")
	}

	// Scrolling to the bottom
	s.ScrollActive()
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "2EFGH\n3IJKL")
	}

	// Scrolling back should make it visible again
	s.ScrollDeltaRow(-1)
	expect(t, s.Pages.Viewport() != pagelist.ViewportActive)
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "1ABCD\n2EFGH\n3IJKL")
	}

	// Scrolling back again should do nothing
	s.ScrollDeltaRow(-1)
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "1ABCD\n2EFGH\n3IJKL")
	}

	// Scrolling to the bottom
	s.ScrollActive()
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "2EFGH\n3IJKL")
	}

	// Scrolling forward with no grow should do nothing
	s.ScrollDeltaRow(1)
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "2EFGH\n3IJKL")
	}

	// Scrolling to the top should work
	s.ScrollTop()
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "1ABCD\n2EFGH\n3IJKL")
	}

	// Should be able to easily clear active area only
	s.ClearRows(point.Active.At(0, 0), nil, false)
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "1ABCD")
	}

	// Scrolling to the bottom
	s.ScrollActive()
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "")
	}
}

// zig: terminal/Screen.zig: Screen: scrollback with multi-row delta
func TestScrollbackWithMultiRowDelta(t *testing.T) {
	s := newScreen(t, 10, 3, 3)
	s.write("1ABCD\n2EFGH\n3IJKL\n4ABCD\n5EFGH\n6IJKL")

	// Scroll to top
	s.ScrollTop()
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "1ABCD\n2EFGH\n3IJKL")
	}

	// Scroll down multiple
	s.ScrollDeltaRow(5)
	expect(t, s.Pages.Viewport() == pagelist.ViewportActive)
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "4ABCD\n5EFGH\n6IJKL")
	}
}

// zig: terminal/Screen.zig: Screen: scrollback empty
func TestScrollbackEmpty(t *testing.T) {
	s := newScreen(t, 10, 3, 50)
	s.write("1ABCD\n2EFGH\n3IJKL")
	s.ScrollDeltaRow(1)
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "1ABCD\n2EFGH\n3IJKL")
	}
}

// zig: terminal/Screen.zig: Screen: scrollback doesn't move viewport if not at bottom
func TestScrollbackDoesnTMoveViewportIfNotAtBottom(t *testing.T) {
	s := newScreen(t, 10, 3, 3)
	s.write("1ABCD\n2EFGH\n3IJKL\n4ABCD\n5EFGH")

	// First test: we scroll up by 1, so we're not at the bottom anymore.
	s.ScrollDeltaRow(-1)
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "2EFGH\n3IJKL\n4ABCD")
	}

	// Next, we scroll back down by 1, this grows the scrollback but we
	// shouldn't move.
	s.CursorDownScroll()
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "2EFGH\n3IJKL\n4ABCD")
	}

	// Scroll again, this clears scrollback so we should move viewports
	// but still see the same thing since our original view fits.
	s.CursorDownScroll()
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "2EFGH\n3IJKL\n4ABCD")
	}
}

// zig: terminal/Screen.zig: Screen: cursorScrollRegionUp simple
func TestCursorScrollRegionUpSimple(t *testing.T) {
	s := newScreen(t, 5, 5, 0)
	s.write("1ABCD\n2EFGH\n3IJKL\n4MNOP\n5QRST")

	// Scroll a region ending at row 2 (zero-indexed) up by one. This
	// emulates a scroll region of rows 0-2 with the cursor at the
	// region bottom.
	s.CursorAbsolute(1, 2)
	s.CursorScrollRegionUp(2)

	// The cursor stays in place, on the new blank row.
	expectEq(t, s.Cursor.X, 1)
	expectEq(t, s.Cursor.Y, 2)

	// Rows in the region scrolled, rows below are unchanged, and
	// nothing was moved into scrollback.
	{
		contents := s.dump(point.Screen)
		expectEq(t, contents, "2EFGH\n3IJKL\n\n4MNOP\n5QRST")
	}
}

// zig: terminal/Screen.zig: Screen: cursorScrollRegionUp renews page generation
func TestCursorScrollRegionUpRenewsPageGeneration(t *testing.T) {
	s := newScreen(t, 5, 5, 0)
	s.write("1ABCD\n2EFGH\n3IJKL\n4MNOP\n5QRST")
	s.CursorAbsolute(0, 2)
	node := s.Cursor.Pin.Node
	serial := node.Serial()
	s.CursorScrollRegionUp(2)
	expect(t, !s.Pages.NodeIsValid(node, serial))
}

// zig: terminal/Screen.zig: Screen: cursorScrollRegionUp region spans pages
func TestCursorScrollRegionUpRegionSpansPages(t *testing.T) {
	s := newScreen(t, 10, 5, 10)

	// We need to get the cursor to a new page
	firstPageSize := s.Pages.First().Capacity().Rows
	s.Pages.First().Page().PauseIntegrityChecks(true)
	for range firstPageSize - 3 {
		s.write("\n")
	}
	s.Pages.First().Page().PauseIntegrityChecks(false)
	s.write("1A\n2B\n3C\n4D\n5E")

	// At this point:
	//      +----------+ = PAGE 0
	//  ... :          :
	//     +-------------+ ACTIVE
	// 4305 |1A00000000| | 0
	// 4306 |2B00000000| | 1
	// 4307 |3C00000000| | 2
	//      +----------+ :
	//      +----------+ : = PAGE 1
	//    0 |4D00000000| | 3
	//      :^         : : = PIN 0
	//    1 |5E00000000| | 4
	//      +----------+ :
	//     +-------------+
	// Move the cursor to the first row of the second page and give it
	// a non-default style. This is important: it verifies that the
	// cursor's style ref stays accounted on the correct page even
	// though eraseRowBounded moves the cursor's tracked pin across
	// the page boundary.
	s.CursorAbsolute(0, 3)
	noErr(t, s.SetAttribute(sgr.Attribute{Kind: sgr.Bold}))
	expect(t, s.Cursor.Pin.Node == s.Pages.Last())
	expectEq(t, s.Cursor.Pin.Y, 0)

	// Scroll a region of active rows 1-3 with the cursor at the region
	// bottom. The region spans the page boundary so this exercises the
	// slow path.
	s.CursorScrollRegionUp(2)

	// The cursor stays in place, on the new blank row.
	expectEq(t, s.Cursor.X, 0)
	expectEq(t, s.Cursor.Y, 3)
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "1A\n3C\n4D\n\n5E")
	}

	// Our cursor style must remain usable: write a styled cell and
	// verify the style ref counting is intact on the cursor's page.
	s.write("X")
	{
		pg := s.Cursor.Pin.Node.Page()
		styles := pg.Styles.Count()
		expectEq(t, styles, 1)
	}
}

// zig: terminal/Screen.zig: Screen: cursorScrollRegionUp region spans pages with background SGR
func TestCursorScrollRegionUpRegionSpansPagesWithBackgroundSGR(t *testing.T) {
	s := newScreen(t, 10, 5, 10)

	// We need to get the cursor to a new page. See the previous test
	// for a diagram of the page layout.
	firstPageSize := s.Pages.First().Capacity().Rows
	s.Pages.First().Page().PauseIntegrityChecks(true)
	for range firstPageSize - 3 {
		s.write("\n")
	}
	s.Pages.First().Page().PauseIntegrityChecks(false)
	s.write("1A\n2B\n3C\n4D\n5E")
	s.CursorAbsolute(0, 3)
	noErr(t, s.SetAttribute(sgr.Attribute{Kind: sgr.DirectColorBg, RGB: color.RGB{R: 0xFF, G: 0, B: 0}}))
	expect(t, s.Cursor.Pin.Node == s.Pages.Last())
	expectEq(t, s.Cursor.Pin.Y, 0)
	s.CursorScrollRegionUp(2)
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "1A\n3C\n4D\n\n5E")
	}

	// The new blank row must be filled with our background color.
	for x := range s.Pages.Cols() {
		listCell := must(s.Pages.GetCell(point.Active.At(x, 3)))
		expect(t, listCell.Cell.ContentTag() == page.ContentBgRGB)
		expectEq(t, rgbOf(listCell.Cell), color.RGB{R: 0xFF, G: 0, B: 0})
	}
}

// zig: terminal/Screen.zig: Screen: cursorScrollRegionUp with styled erased row
func TestCursorScrollRegionUpWithStyledErasedRow(t *testing.T) {
	s := newScreen(t, 5, 3, 0)

	// Write a styled row at the top so the erased row has managed
	// memory that must be released.
	noErr(t, s.SetAttribute(sgr.Attribute{Kind: sgr.Bold}))
	s.write("1ABCD")
	noErr(t, s.SetAttribute(sgr.Attribute{Kind: sgr.Unset}))
	s.write("\n2EFGH\n3IJKL")
	s.CursorAbsolute(0, 2)
	s.CursorScrollRegionUp(2)
	{
		contents := s.dump(point.Screen)
		expectEq(t, contents, "2EFGH\n3IJKL")
	}

	// The style should be gone from the page since the only user
	// was the erased row.
	pg := s.Cursor.Pin.Node.Page()
	expectEq(t, pg.Styles.Count(), 0)
}

// zig: terminal/Screen.zig: Screen: scrolling moves viewport
func TestScrollingMovesViewport(t *testing.T) {
	s := newScreen(t, 10, 3, 1)
	s.write("1ABCD\n2EFGH\n3IJKL\n")
	s.write("1ABCD\n2EFGH\n3IJKL")
	s.ScrollDeltaRow(-2)
	{
		// Test our contents rotated
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "2EFGH\n3IJKL\n1ABCD")
	}
	{
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, s.Pages.TopLeft(point.Viewport))), point.Screen.At(0, 1))
	}
}

// zig: terminal/Screen.zig: Screen: scrolling when viewport is pruned
func TestScrollingWhenViewportIsPruned(t *testing.T) {
	s := newScreen(t, 215, 3, 1)

	// Write some to create scrollback and move back into our scrollback.
	s.write("1ABCD\n2EFGH\n3IJKL\n")
	s.write("1ABCD\n2EFGH\n3IJKL")
	s.ScrollDeltaRow(-2)

	// Our viewport is now somewhere pinned. Create so much scrollback
	// that we prune it.
	s.write("\n")
	for range 1000 {
		s.write("1ABCD\n2EFGH\n3IJKL\n")
	}
	s.write("1ABCD\n2EFGH\n3IJKL")
	{
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, s.Pages.TopLeft(point.Viewport))), point.Screen.At(0, 0))
	}
}

// zig: terminal/Screen.zig: Screen: scroll and clear full screen
func TestScrollAndClearFullScreen(t *testing.T) {
	s := newScreen(t, 10, 3, 5)
	s.write("1ABCD\n2EFGH\n3IJKL")
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "1ABCD\n2EFGH\n3IJKL")
	}
	s.ScrollClear()
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "")
	}
	{
		contents := s.dump(point.Screen)
		expectEq(t, contents, "1ABCD\n2EFGH\n3IJKL")
	}
}

// zig: terminal/Screen.zig: Screen: scroll and clear partial screen
func TestScrollAndClearPartialScreen(t *testing.T) {
	s := newScreen(t, 10, 3, 5)
	s.write("1ABCD\n2EFGH")
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "1ABCD\n2EFGH")
	}
	s.ScrollClear()
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "")
	}
	{
		contents := s.dump(point.Screen)
		expectEq(t, contents, "1ABCD\n2EFGH")
	}
}

// zig: terminal/Screen.zig: Screen: scroll and clear empty screen
func TestScrollAndClearEmptyScreen(t *testing.T) {
	s := newScreen(t, 10, 3, 5)
	s.ScrollClear()
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "")
	}
	{
		contents := s.dump(point.Screen)
		expectEq(t, contents, "")
	}
}

// zig: terminal/Screen.zig: Screen: scroll and clear ignore blank lines
func TestScrollAndClearIgnoreBlankLines(t *testing.T) {
	s := newScreen(t, 10, 3, 10)
	s.write("1ABCD\n2EFGH")
	s.ScrollClear()
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "")
	}

	// Move back to top-left
	s.CursorAbsolute(0, 0)

	// Write and clear
	s.write("3ABCD\n")
	{
		contents := s.dump(point.Active)
		expectEq(t, contents, "3ABCD")
	}
	s.ScrollClear()
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "")
	}

	// Move back to top-left
	s.CursorAbsolute(0, 0)
	s.write("X")
	{
		contents := s.dump(point.Screen)
		expectEq(t, contents, "1ABCD\n2EFGH\n3ABCD\nX")
	}
}

// zig: terminal/Screen.zig: Screen: scroll above same page
func TestScrollAboveSamePage(t *testing.T) {
	s := newScreen(t, 10, 3, 10)
	noErr(t, s.SetAttribute(sgr.Attribute{Kind: sgr.DirectColorBg, RGB: color.RGB{R: 155, G: 0, B: 0}}))
	s.write("1ABCD\n2EFGH\n3IJKL")
	s.CursorAbsolute(0, 1)
	s.Pages.ClearDirty()

	// At this point:
	//  +-------------+ ACTIVE
	//   +----------+ : = PAGE 0
	// 0 |1ABCD00000| | 0
	// 1 |2EFGH00000| | 1
	//   :^         : : = PIN 0
	// 2 |3IJKL00000| | 2
	//   +----------+ :
	//  +-------------+
	node := s.Cursor.Pin.Node
	serial := node.Serial()
	s.CursorScrollAbove()
	expect(t, !s.Pages.NodeIsValid(node, serial))

	//	+----------+ = PAGE 0
	//
	// 0 |1ABCD00000|
	//
	//	+-------------+ ACTIVE
	//
	// 1 |2EFGH00000| | 0
	// 2 |          | | 1
	//
	//	:^         : : = PIN 0
	//
	// 3 |3IJKL00000| | 2
	//
	//	 +----------+ :
	//	+-------------+
	//
	// try s.pages.diagram(std.io.getStdErr().writer());
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "2EFGH\n\n3IJKL")
	}
	{
		listCell := must(s.Pages.GetCell(point.Active.At(0, 1)))
		cell := listCell.Cell
		expect(t, cell.ContentTag() == page.ContentBgRGB)
		expectEq(t, rgbOf(cell), color.RGB{R: 155, G: 0, B: 0})
	}

	// Page 0 row 1 (active row 0) is dirty because the cursor moved off of it.
	expect(t, isDirty(s.Pages, point.Active.At(0, 0)))

	// Page 0 row 2 (active row 1) is dirty because it was cleared.
	expect(t, isDirty(s.Pages, point.Active.At(0, 1)))

	// Page 0 row 3 (active row 2) is dirty because it's new.
	expect(t, isDirty(s.Pages, point.Active.At(0, 2)))
}

// zig: terminal/Screen.zig: Screen: scroll above same page but cursor on previous page
func TestScrollAboveSamePageButCursorOnPreviousPage(t *testing.T) {
	s := newScreen(t, 10, 5, 10)

	// We need to get the cursor to a new page
	firstPageSize := s.Pages.First().Capacity().Rows
	s.Pages.First().Page().PauseIntegrityChecks(true)
	for range firstPageSize - 3 {
		s.write("\n")
	}
	s.Pages.First().Page().PauseIntegrityChecks(false)
	noErr(t, s.SetAttribute(sgr.Attribute{Kind: sgr.DirectColorBg, RGB: color.RGB{R: 155, G: 0, B: 0}}))
	s.write("1A\n2B\n3C\n4D\n5E")
	s.CursorAbsolute(0, 1)
	s.Pages.ClearDirty()

	// Ensure we're still on the first page and have a second
	expect(t, s.Cursor.Pin.Node == s.Pages.First())
	expect(t, s.Pages.First().Next() != nil)

	// At this point:
	//      +----------+ = PAGE 0
	//  ... :          :
	//     +-------------+ ACTIVE
	// 4305 |1A00000000| | 0
	// 4306 |2B00000000| | 1
	//      :^         : : = PIN 0
	// 4307 |3C00000000| | 2
	//      +----------+ :
	//      +----------+ : = PAGE 1
	//    0 |4D00000000| | 3
	//    1 |5E00000000| | 4
	//      +----------+ :
	//     +-------------+
	firstNode := s.Pages.First()
	secondNode := firstNode.Next()
	firstSerial := firstNode.Serial()
	secondSerial := secondNode.Serial()
	s.CursorScrollAbove()
	expect(t, !s.Pages.NodeIsValid(firstNode, firstSerial))
	expect(t, !s.Pages.NodeIsValid(secondNode, secondSerial))

	//	    +----------+ = PAGE 0
	//	... :          :
	//
	// 4305 |1A00000000|
	//
	//	+-------------+ ACTIVE
	//
	// 4306 |2B00000000| | 0
	// 4307 |          | | 1
	//
	//	  :^         : : = PIN 0
	//	  +----------+ :
	//	  +----------+ : = PAGE 1
	//	0 |3C00000000| | 2
	//	1 |4D00000000| | 3
	//	2 |5E00000000| | 4
	//	  +----------+ :
	//	 +-------------+
	//
	// try s.pages.diagram(std.io.getStdErr().writer());
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "2B\n\n3C\n4D\n5E")
	}
	{
		listCell := must(s.Pages.GetCell(point.Active.At(0, 1)))
		cell := listCell.Cell
		expect(t, cell.ContentTag() == page.ContentBgRGB)
		expectEq(t, rgbOf(cell), color.RGB{R: 155, G: 0, B: 0})
	}

	// Page 0's penultimate row is dirty because the cursor moved off of it.
	expect(t, isDirty(s.Pages, point.Active.At(0, 0)))

	// The rest of the rows are dirty because they've been modified or are new.
	expect(t, isDirty(s.Pages, point.Active.At(0, 1)))
	expect(t, isDirty(s.Pages, point.Active.At(0, 2)))
	expect(t, isDirty(s.Pages, point.Active.At(0, 3)))
	expect(t, isDirty(s.Pages, point.Active.At(0, 4)))
}

// zig: terminal/Screen.zig: Screen: scroll above same page but cursor on previous page last row
func TestScrollAboveSamePageButCursorOnPreviousPageLastRow(t *testing.T) {
	s := newScreen(t, 10, 5, 10)

	// We need to get the cursor to a new page
	firstPageSize := s.Pages.First().Capacity().Rows
	s.Pages.First().Page().PauseIntegrityChecks(true)
	for range firstPageSize - 2 {
		s.write("\n")
	}
	s.Pages.First().Page().PauseIntegrityChecks(false)
	noErr(t, s.SetAttribute(sgr.Attribute{Kind: sgr.DirectColorBg, RGB: color.RGB{R: 155, G: 0, B: 0}}))
	s.write("1A\n2B\n3C\n4D\n5E")
	s.CursorAbsolute(0, 1)
	s.Pages.ClearDirty()

	// Ensure we're still on the first page and have a second
	expect(t, s.Cursor.Pin.Node == s.Pages.First())
	expect(t, s.Pages.First().Next() != nil)

	// At this point:
	//      +----------+ = PAGE 0
	//  ... :          :
	//     +-------------+ ACTIVE
	// 4306 |1A00000000| | 0
	// 4307 |2B00000000| | 1
	//      :^         : : = PIN 0
	//      +----------+ :
	//      +----------+ : = PAGE 1
	//    0 |3C00000000| | 2
	//    1 |4D00000000| | 3
	//    2 |5E00000000| | 4
	//      +----------+ :
	//     +-------------+
	s.CursorScrollAbove()

	//	    +----------+ = PAGE 0
	//	... :          :
	//
	// 4306 |1A00000000|
	//
	//	+-------------+ ACTIVE
	//
	// 4307 |2B00000000| | 0
	//
	//	  +----------+ :
	//	  +----------+ : = PAGE 1
	//	0 |          | | 1
	//	  :^         : : = PIN 0
	//	1 |3C00000000| | 2
	//	2 |4D00000000| | 3
	//	3 |5E00000000| | 4
	//	  +----------+ :
	//	 +-------------+
	//
	// try s.pages.diagram(std.io.getStdErr().writer());
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "2B\n\n3C\n4D\n5E")
	}
	{
		listCell := must(s.Pages.GetCell(point.Active.At(0, 1)))
		cell := listCell.Cell
		expect(t, cell.ContentTag() == page.ContentBgRGB)
		expectEq(t, rgbOf(cell), color.RGB{R: 155, G: 0, B: 0})
	}

	// Page 0's final row is dirty because the cursor moved off of it.
	expect(t, isDirty(s.Pages, point.Active.At(0, 0)))

	// Page 1's rows are all dirty because every row was moved.
	expect(t, isDirty(s.Pages, point.Active.At(0, 1)))
	expect(t, isDirty(s.Pages, point.Active.At(0, 2)))
	expect(t, isDirty(s.Pages, point.Active.At(0, 3)))
	expect(t, isDirty(s.Pages, point.Active.At(0, 4)))

	// Attempt to clear the style from the cursor and
	// then assert the integrity of both of our pages.
	//
	// This catches a case of memory corruption where the cursor
	// is moved between pages without accounting for style refs.
	noErr(t, s.SetAttribute(sgr.Attribute{Kind: sgr.ResetBg}))
	s.Pages.First().Page().AssertIntegrity()
	s.Pages.Last().Page().AssertIntegrity()
}

// zig: terminal/Screen.zig: Screen: scroll above creates new page
func TestScrollAboveCreatesNewPage(t *testing.T) {
	s := newScreen(t, 10, 3, 10)

	// We need to get the cursor to a new page
	firstPageSize := s.Pages.First().Capacity().Rows
	s.Pages.First().Page().PauseIntegrityChecks(true)
	for range firstPageSize - 3 {
		s.write("\n")
	}
	s.Pages.First().Page().PauseIntegrityChecks(false)
	noErr(t, s.SetAttribute(sgr.Attribute{Kind: sgr.DirectColorBg, RGB: color.RGB{R: 155, G: 0, B: 0}}))
	s.write("1ABCD\n2EFGH\n3IJKL")
	s.CursorAbsolute(0, 1)
	s.Pages.ClearDirty()

	// Ensure we're still on the first page
	expect(t, s.Cursor.Pin.Node == s.Pages.First())

	// At this point:
	//      +----------+ = PAGE 0
	//  ... :          :
	//     +-------------+ ACTIVE
	// 4305 |1ABCD00000| | 0
	// 4306 |2EFGH00000| | 1
	//      :^         : : = PIN 0
	// 4307 |3IJKL00000| | 2
	//      +----------+ :
	//     +-------------+
	node := s.Pages.First()
	serial := node.Serial()
	s.CursorScrollAbove()
	expect(t, !s.Pages.NodeIsValid(node, serial))

	//	    +----------+ = PAGE 0
	//	... :          :
	//
	// 4305 |1ABCD00000|
	//
	//	+-------------+ ACTIVE
	//
	// 4306 |2EFGH00000| | 0
	// 4307 |          | | 1
	//
	//	  :^         : : = PIN 0
	//	  +----------+ :
	//	  +----------+ : = PAGE 1
	//	0 |3IJKL00000| | 2
	//	  +----------+ :
	//	 +-------------+
	//
	// try s.pages.diagram(std.io.getStdErr().writer());
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "2EFGH\n\n3IJKL")
	}
	{
		listCell := must(s.Pages.GetCell(point.Active.At(0, 1)))
		cell := listCell.Cell
		expect(t, cell.ContentTag() == page.ContentBgRGB)
		expectEq(t, rgbOf(cell), color.RGB{R: 155, G: 0, B: 0})
	}

	// Page 0's penultimate row is dirty because the cursor moved off of it.
	expect(t, isDirty(s.Pages, point.Active.At(0, 0)))

	// Page 0's final row is dirty because it was cleared.
	expect(t, isDirty(s.Pages, point.Active.At(0, 1)))

	// Page 1's row is dirty because it's new.
	expect(t, isDirty(s.Pages, point.Active.At(0, 2)))
}

// zig: terminal/Screen.zig: Screen: scroll above with cursor on non-final row
func TestScrollAboveWithCursorOnNonFinalRow(t *testing.T) {
	s := newScreen(t, 10, 4, 10)

	// Get the cursor to be 2 rows above a new page
	firstPageSize := s.Pages.First().Capacity().Rows
	s.Pages.First().Page().PauseIntegrityChecks(true)
	for range firstPageSize - 3 {
		s.write("\n")
	}
	s.Pages.First().Page().PauseIntegrityChecks(false)

	// Write 3 lines of text, forcing the last line into the first
	// row of a new page. Move our cursor onto the previous page.
	noErr(t, s.SetAttribute(sgr.Attribute{Kind: sgr.DirectColorBg, RGB: color.RGB{R: 155, G: 0, B: 0}}))
	s.write("1AB\n2BC\n3DE\n4FG")
	s.CursorAbsolute(0, 1)
	s.Pages.ClearDirty()

	// Ensure we're still on the first page. So our cursor is on the first
	// page but we have two pages of data.
	expect(t, s.Cursor.Pin.Node == s.Pages.First())

	//      +----------+ = PAGE 0
	//  ... :          :
	//     +-------------+ ACTIVE
	// 4305 |1AB0000000| | 0
	// 4306 |2BC0000000| | 1
	//      :^         : : = PIN 0
	// 4307 |3DE0000000| | 2
	//      +----------+ :
	//      +----------+ : = PAGE 1
	//    0 |4FG0000000| | 3
	//      +----------+ :
	//     +-------------+
	s.CursorScrollAbove()

	//	   +----------+ = PAGE 0
	//	... :          :
	//
	// 4305 |1AB0000000|
	//
	//	+-------------+ ACTIVE
	//
	// 4306 |2BC0000000| | 0
	// 4307 |          | | 1
	//
	//	  :^         : : = PIN 0
	//	  +----------+ :
	//	  +----------+ : = PAGE 1
	//	0 |3DE0000000| | 2
	//	1 |4FG0000000| | 3
	//	  +----------+ :
	//	 +-------------+
	//
	// try s.pages.diagram(std.io.getStdErr().writer());
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "2BC\n\n3DE\n4FG")
	}
	{
		listCell := must(s.Pages.GetCell(point.Active.At(0, 1)))
		cell := listCell.Cell
		expect(t, cell.ContentTag() == page.ContentBgRGB)
		expectEq(t, rgbOf(cell), color.RGB{R: 155, G: 0, B: 0})
	}

	// Page 0's penultimate row is dirty because the cursor moved off of it.
	expect(t, isDirty(s.Pages, point.Active.At(0, 0)))

	// Page 0's final row is dirty because it was cleared.
	expect(t, isDirty(s.Pages, point.Active.At(0, 1)))

	// Page 1's row is dirty because it's new.
	expect(t, isDirty(s.Pages, point.Active.At(0, 2)))
}

// zig: terminal/Screen.zig: Screen: scroll above no scrollback bottom of page
func TestScrollAboveNoScrollbackBottomOfPage(t *testing.T) {
	s := newScreen(t, 10, 3, 0)
	firstPageSize := s.Pages.First().Capacity().Rows
	s.Pages.First().Page().PauseIntegrityChecks(true)
	for range firstPageSize - 3 {
		s.write("\n")
	}
	s.Pages.First().Page().PauseIntegrityChecks(false)
	noErr(t, s.SetAttribute(sgr.Attribute{Kind: sgr.DirectColorBg, RGB: color.RGB{R: 155, G: 0, B: 0}}))
	s.write("1ABCD\n2EFGH\n3IJKL")
	s.CursorAbsolute(0, 1)
	s.Pages.ClearDirty()

	// At this point:
	//  +-------------+ ACTIVE
	//   +----------+ : = PAGE 0
	// 0 |1ABCD00000| | 0
	// 1 |2EFGH00000| | 1
	//   :^         : : = PIN 0
	// 2 |3IJKL00000| | 2
	//   +----------+ :
	//  +-------------+
	s.CursorScrollAbove()

	//	+----------+ = PAGE 0
	//
	// 0 |1ABCD00000|
	//
	//	+-------------+ ACTIVE
	//
	// 1 |2EFGH00000| | 0
	// 2 |          | | 1
	//
	//	:^         : : = PIN 0
	//
	// 3 |3IJKL00000| | 2
	//
	//	 +----------+ :
	//	+-------------+
	//
	// try s.pages.diagram(std.io.getStdErr().writer());
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "2EFGH\n\n3IJKL")
	}
	{
		listCell := must(s.Pages.GetCell(point.Active.At(0, 1)))
		cell := listCell.Cell
		expect(t, cell.ContentTag() == page.ContentBgRGB)
		expectEq(t, rgbOf(cell), color.RGB{R: 155, G: 0, B: 0})
	}

	// Page 0 row 1 (active row 0) is dirty because the cursor moved off of it.
	expect(t, isDirty(s.Pages, point.Active.At(0, 0)))

	// Page 0 row 2 (active row 1) is dirty because it was cleared.
	expect(t, isDirty(s.Pages, point.Active.At(0, 1)))

	// Page 0 row 3 (active row 2) is dirty because it is new.
	expect(t, isDirty(s.Pages, point.Active.At(0, 2)))
}

// zig: terminal/Screen.zig: Screen: scroll above hyperlink-dense row to fresh page
func TestScrollAboveHyperlinkDenseRowToFreshPage(t *testing.T) {
	// Regression test for https://github.com/ghostty-org/ghostty/discussions/13160
	//
	// When a scroll-above operation pushes a row carrying more unique
	// hyperlinks than a fresh page's default hyperlink capacity across
	// a page boundary, the cross-page row clone must increase the
	// destination page's capacity (like insertLines/deleteLines do)
	// rather than error out mid-operation, which leaves the page list
	// half-mutated and aborts later (e.g. in clearCells).
	s := newScreen(t, 10, 5, 10000)

	// Fill the first page so it is exactly full and the cursor is on
	// its last row (which is also the bottom row of the active area).
	// The next grow() will then allocate a fresh page.
	firstPageRows := s.Pages.First().Capacity().Rows
	s.Pages.First().Page().PauseIntegrityChecks(true)
	for range firstPageRows - 1 {
		s.write("\n")
	}
	s.Pages.First().Page().PauseIntegrityChecks(false)
	expect(t, s.Pages.First() == s.Pages.Last())
	expectEq(t, s.Pages.First().Page().Size.Rows, s.Pages.First().Capacity().Rows)
	expectEq(t, s.Cursor.Y, s.Pages.Rows()-1)

	// Fill the bottom row with unique hyperlinks: more than a fresh
	// page can hold with default hyperlink capacity.
	for i := range s.Pages.Cols() {
		uri := fmt.Sprintf("http://example.com/%d", i)
		noErr(t, s.StartHyperlink(uri, "", false))
		s.write("A")
		s.EndHyperlink()
	}
	expectEq(t, s.Cursor.Pin.Node.Page().Hyperlinks.Count(), s.Pages.Cols())

	// Move the cursor above the bottom row and scroll. The dense row is
	// pushed across the page boundary into the freshly allocated page.
	s.CursorAbsolute(0, 1)
	s.CursorScrollAbove()

	// We must have created a second page and the dense row must now be
	// the top row of that page.
	expect(t, s.Pages.First() != s.Pages.Last())

	// All hyperlinks must have survived the scroll intact: every cell
	// flagged as a hyperlink must resolve to a real entry in its page's
	// hyperlink map. A half-applied scroll leaves cells whose hyperlink
	// flag is set but that have no map entry, which aborts in
	// clearCells later.
	for node := s.Pages.First(); node != nil; node = node.Next() {
		pg := node.Page()
		pg.AssertIntegrity()
		for y := range pg.Size.Rows {
			row := pg.Row(int(y))
			if !row.Hyperlink() {
				continue
			}
			for x, cell := range pg.Cells(row) {
				if !cell.Hyperlink() {
					continue
				}
				expect(t, okOf(pg.LookupHyperlink(row, x)))
			}
		}
	}
	{
		lastPage := s.Pages.Last().Page()
		expectEq(t, lastPage.Hyperlinks.Count(), s.Pages.Cols())
	}

	// The dense row is still the bottom row of the active area.
	for x := range s.Pages.Cols() {
		listCell := must(s.Pages.GetCell(point.Active.At(x, 4)))
		expect(t, listCell.Cell.Hyperlink())
		pg := listCell.Node.Page()
		id := must(pg.LookupHyperlink(listCell.Row, listCell.X))
		link := pg.Hyperlink(id)
		expected := fmt.Sprintf("http://example.com/%d", x)
		expectEq(t, link.URI, expected)
	}
}

// zig: terminal/Screen.zig: Screen: scroll above hyperlink-dense row to existing page
func TestScrollAboveHyperlinkDenseRowToExistingPage(t *testing.T) {
	// Same as the fresh page variant above but the destination page
	// already exists (fresh_node == null path in cursorScrollAboveRotate).
	s := newScreen(t, 10, 5, 10000)

	// Fill the first page so it is exactly full and the cursor is on
	// its last row.
	firstPageRows := s.Pages.First().Capacity().Rows
	s.Pages.First().Page().PauseIntegrityChecks(true)
	for range firstPageRows - 1 {
		s.write("\n")
	}
	s.Pages.First().Page().PauseIntegrityChecks(false)
	expectEq(t, s.Cursor.Y, s.Pages.Rows()-1)

	// Fill the last row of the first page with unique hyperlinks:
	// more than a page can hold with default hyperlink capacity.
	for i := range s.Pages.Cols() {
		uri := fmt.Sprintf("http://example.com/%d", i)
		noErr(t, s.StartHyperlink(uri, "", false))
		s.write("A")
		s.EndHyperlink()
	}

	// Scroll twice so the active area straddles the page boundary:
	// the last two active rows are on a second page while the dense
	// row remains the last row of the first page.
	s.write("\n\n")
	expect(t, s.Pages.First() != s.Pages.Last())
	expect(t, s.Cursor.Pin.Node == s.Pages.Last())

	// Move the cursor to an active row that is still on the first page
	// and above the dense row, then scroll. grow() has capacity in the
	// last page so no fresh page is allocated, but the dense row still
	// crosses the page boundary during the rotate.
	s.CursorAbsolute(0, 0)
	expect(t, s.Cursor.Pin.Node == s.Pages.First())
	s.CursorScrollAbove()

	// All hyperlinks must have survived the scroll intact: every cell
	// flagged as a hyperlink must resolve to a real entry in its page's
	// hyperlink map.
	for node := s.Pages.First(); node != nil; node = node.Next() {
		pg := node.Page()
		pg.AssertIntegrity()
		for y := range pg.Size.Rows {
			row := pg.Row(int(y))
			if !row.Hyperlink() {
				continue
			}
			for x, cell := range pg.Cells(row) {
				if !cell.Hyperlink() {
					continue
				}
				expect(t, okOf(pg.LookupHyperlink(row, x)))
			}
		}
	}
	{
		lastPage := s.Pages.Last().Page()
		expectEq(t, lastPage.Hyperlinks.Count(), s.Pages.Cols())
	}
}

// zig: terminal/Screen.zig: Screen: clear history with no history
func TestClearHistoryWithNoHistory(t *testing.T) {
	s := newScreen(t, 10, 3, 3)
	s.write("4ABCD\n5EFGH\n6IJKL")
	expect(t, s.Pages.Viewport() == pagelist.ViewportActive)
	s.EraseHistory(nil)
	expect(t, s.Pages.Viewport() == pagelist.ViewportActive)
	{
		// Test our contents rotated
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "4ABCD\n5EFGH\n6IJKL")
	}
	{
		// Test our contents rotated
		contents := s.dump(point.Screen)
		expectEq(t, contents, "4ABCD\n5EFGH\n6IJKL")
	}
}

// zig: terminal/Screen.zig: Screen: clear history
func TestClearHistory(t *testing.T) {
	s := newScreen(t, 10, 3, 3)
	s.write("1ABCD\n2EFGH\n3IJKL\n4ABCD\n5EFGH\n6IJKL")
	expect(t, s.Pages.Viewport() == pagelist.ViewportActive)

	// Scroll to top
	s.ScrollTop()
	{
		// Test our contents rotated
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "1ABCD\n2EFGH\n3IJKL")
	}
	s.EraseHistory(nil)
	expect(t, s.Pages.Viewport() == pagelist.ViewportActive)
	{
		// Test our contents rotated
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "4ABCD\n5EFGH\n6IJKL")
	}
	{
		// Test our contents rotated
		contents := s.dump(point.Screen)
		expectEq(t, contents, "4ABCD\n5EFGH\n6IJKL")
	}
}

// zig: terminal/Screen.zig: Screen: clear above cursor
func TestClearAboveCursor(t *testing.T) {
	s := newScreen(t, 10, 10, 3)
	s.write("4ABCD\n5EFGH\n6IJKL")
	s.ClearRows(point.Active.At(0, 0), ptr(point.Active.At(0, s.Cursor.Y-1)), false)
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "\n\n6IJKL")
	}
	{
		contents := s.dump(point.Screen)
		expectEq(t, contents, "\n\n6IJKL")
	}
	expectEq(t, s.Cursor.X, 5)
	expectEq(t, s.Cursor.Y, 2)
}

// zig: terminal/Screen.zig: Screen: clear above cursor with history
func TestClearAboveCursorWithHistory(t *testing.T) {
	s := newScreen(t, 10, 3, 3)
	s.write("1ABCD\n2EFGH\n3IJKL\n")
	s.write("4ABCD\n5EFGH\n6IJKL")
	s.ClearRows(point.Active.At(0, 0), ptr(point.Active.At(0, s.Cursor.Y-1)), false)
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "\n\n6IJKL")
	}
	{
		contents := s.dump(point.Screen)
		expectEq(t, contents, "1ABCD\n2EFGH\n3IJKL\n\n\n6IJKL")
	}
	expectEq(t, s.Cursor.X, 5)
	expectEq(t, s.Cursor.Y, 2)
}

// zig: terminal/Screen.zig: Screen: cursorScrollRegionUp recycled row has default metadata
func TestCursorScrollRegionUpRecycledRowHasDefaultMetadata(t *testing.T) {
	s := newScreen(t, 5, 5, 0)
	s.write("1ABCD\n2EFGH\n3IJKL\n4MNOP\n5QRST")

	// Simulate the top region row being part of a soft-wrapped,
	// prompt-marked line. Its Row storage is recycled as the new
	// blank cursor row and must not retain the metadata.
	{
		rac := must(s.Pages.GetCell(point.Active.At(0, 0)))
		rac.Row.SetWrap(true)
		rac.Row.SetWrapContinuation(true)
		rac.Row.SetSemanticPrompt(page.PromptPrimary)
	}
	s.CursorAbsolute(1, 2)
	s.CursorScrollRegionUp(2)
	{
		rac := must(s.Pages.GetCell(point.Active.At(0, 2)))
		expect(t, !rac.Row.Wrap())
		expect(t, !rac.Row.WrapContinuation())
		expectEq(t, rac.Row.SemanticPrompt(), page.PromptNone)
	}
	{
		contents := s.dump(point.Screen)
		expectEq(t, contents, "2EFGH\n3IJKL\n\n4MNOP\n5QRST")
	}
}

// zig: terminal/Screen.zig: Screen: cursorScrollRegionUp cross-page recycled row has default metadata
func TestCursorScrollRegionUpCrossPageRecycledRowHasDefaultMetadata(t *testing.T) {
	s := newScreen(t, 10, 5, 10)

	// We need to get the active area to span two pages so that the
	// scroll region does too, exercising the slow path (eraseRowBounded).
	firstPageSize := s.Pages.First().Capacity().Rows
	s.Pages.First().Page().PauseIntegrityChecks(true)
	for range firstPageSize - 3 {
		s.write("\n")
	}
	s.Pages.First().Page().PauseIntegrityChecks(false)
	s.write("1A\n2B\n3C\n4D\n5E")

	// The first row of the last page is the Row storage that ends up
	// recycled as the blank region-bottom row: the erased row's
	// storage stays on the first page (receiving this row's content
	// via clone) while this storage is cleared for the blank row.
	{
		rac := must(s.Pages.GetCell(point.Active.At(0, 3)))
		rac.Row.SetWrap(true)
		rac.Row.SetWrapContinuation(true)
		rac.Row.SetSemanticPrompt(page.PromptPrimary)
	}

	// Region rows 1-3 with the cursor on the region bottom, which is
	// on the second page while the region top is on the first page.
	s.CursorAbsolute(0, 3)
	s.CursorScrollRegionUp(2)
	{
		rac := must(s.Pages.GetCell(point.Active.At(0, 3)))
		expect(t, !rac.Row.Wrap())
		expect(t, !rac.Row.WrapContinuation())
		expectEq(t, rac.Row.SemanticPrompt(), page.PromptNone)
	}
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "1A\n3C\n4D\n\n5E")
	}
}

// zig: terminal/Screen.zig: Screen: cursorScrollAbove cross-page recycled row has default metadata
func TestCursorScrollAboveCrossPageRecycledRowHasDefaultMetadata(t *testing.T) {
	s := newScreen(t, 10, 5, 10)

	// Get the cursor page and the last page to differ so that
	// cursorScrollAbove takes the cross-page rotate path.
	firstPageSize := s.Pages.First().Capacity().Rows
	s.Pages.First().Page().PauseIntegrityChecks(true)
	for range firstPageSize - 3 {
		s.write("\n")
	}
	s.Pages.First().Page().PauseIntegrityChecks(false)
	s.write("1A\n2B\n3C\n4D\n5E")
	s.CursorAbsolute(0, 1)
	expect(t, s.Cursor.Pin.Node == s.Pages.First())
	expect(t, s.Pages.First().Next() != nil)

	// The last row of the cursor page is the Row storage that gets
	// recycled as the new blank row below the cursor after its content
	// is moved down to the next page.
	{
		rac := must(s.Pages.GetCell(point.Active.At(0, 2)))
		rac.Row.SetWrap(true)
		rac.Row.SetWrapContinuation(true)
		rac.Row.SetSemanticPrompt(page.PromptPrimary)
	}
	s.CursorScrollAbove()

	// One row scrolled into history, so the blank row is at active
	// y=1 (just below the cursor's original row).
	{
		rac := must(s.Pages.GetCell(point.Active.At(0, 1)))
		expect(t, !rac.Row.Wrap())
		expect(t, !rac.Row.WrapContinuation())
		expectEq(t, rac.Row.SemanticPrompt(), page.PromptNone)
	}
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "2B\n\n3C\n4D\n5E")
	}
}

// zig: terminal/Screen.zig: Screen: cursorDownScroll no scrollback recycled row has default metadata
func TestCursorDownScrollNoScrollbackRecycledRowHasDefaultMetadata(t *testing.T) {
	s := newScreen(t, 5, 3, 0)
	s.write("1ABCD\n2EFGH\n3IJKL")
	{
		rac := must(s.Pages.GetCell(point.Active.At(0, 0)))
		rac.Row.SetWrap(true)
		rac.Row.SetWrapContinuation(true)
		rac.Row.SetSemanticPrompt(page.PromptPrimary)
	}
	s.CursorAbsolute(0, 2)
	s.CursorDownScroll()
	{
		rac := must(s.Pages.GetCell(point.Active.At(0, 2)))
		expect(t, !rac.Row.Wrap())
		expect(t, !rac.Row.WrapContinuation())
		expectEq(t, rac.Row.SemanticPrompt(), page.PromptNone)
	}
}

// zig: terminal/Screen.zig: Screen: cursorDownScroll single row no scrollback resets metadata
func TestCursorDownScrollSingleRowNoScrollbackResetsMetadata(t *testing.T) {
	s := newScreen(t, 5, 1, 0)
	s.write("1ABCD")
	{
		rac := must(s.Pages.GetCell(point.Active.At(0, 0)))
		rac.Row.SetWrap(true)
		rac.Row.SetWrapContinuation(true)
		rac.Row.SetSemanticPrompt(page.PromptPrimary)
	}
	s.CursorDownScroll()
	{
		rac := must(s.Pages.GetCell(point.Active.At(0, 0)))
		expect(t, !rac.Row.Wrap())
		expect(t, !rac.Row.WrapContinuation())
		expectEq(t, rac.Row.SemanticPrompt(), page.PromptNone)
	}
}

// zig: terminal/Screen.zig: Screen: scrollClear cursor page pruned keeps per-page style id
func TestScrollClearCursorPagePrunedKeepsPerPageStyleId(t *testing.T) {
	// A scrollback limit of 0 lines still keeps one page of rows, which
	// is the smallest amount allowed. This means the oldest page is
	// deleted as soon as all of its rows have scrolled into history.
	s := newScreenOpts(t, Options{Cols: 10, Rows: 3, MaxScrollbackLines: ptr(0)})

	// Fill the first page and put two more rows on a second page. Every
	// row has text so that scrollClear scrolls the whole active area.
	pageRows := s.Pages.First().Capacity().Rows
	for range pageRows + 1 {
		s.write("x\n")
	}
	s.write("x")
	expect(t, s.Pages.First() != s.Pages.Last())

	// Move the cursor to the top of the active area, which is the last
	// row of the first page. Making it bold gives the cursor a style ID
	// that only exists on the first page.
	s.CursorAbsolute(0, 0)
	expect(t, s.Cursor.Pin.Node == s.Pages.First())
	noErr(t, s.SetAttribute(sgr.Attribute{Kind: sgr.Bold}))
	expect(t, s.Cursor.StyleID != 0)
	firstNode := s.Pages.First()

	// Clearing scrolls all 3 active rows into history. The first page is
	// now entirely history, so the scrollback limit deletes it and the
	// cursor pin is moved to another page.
	s.ScrollClear()
	expect(t, s.Cursor.Pin.Node != firstNode)

	// The cursor's style must be registered on the page it moved to.
	pg := s.Cursor.Pin.Node.Page()
	expect(t, s.Cursor.StyleID != 0)
	expect(t, pg.Styles.RefCount(s.Cursor.StyleID) > 0)
	expect(t, !s.Cursor.Pin.Garbage)

	// Printing must work and produce a bold cell.
	s.write("y")
	{
		listCell := must(s.Pages.GetCell(point.Active.At(0, 0)))
		cellStyle := listCell.Style()
		expect(t, cellStyle.Flags&page.Bold != 0)
	}
}

// zig: terminal/Screen.zig: Screen: scrollClear cursor page pruned keeps per-page hyperlink id
func TestScrollClearCursorPagePrunedKeepsPerPageHyperlinkId(t *testing.T) {
	// Same setup as the style test above, but with a hyperlink instead
	// of a style. Hyperlink IDs are also only valid on one page.
	s := newScreenOpts(t, Options{Cols: 10, Rows: 3, MaxScrollbackLines: ptr(0)})
	pageRows := s.Pages.First().Capacity().Rows
	for range pageRows + 1 {
		s.write("x\n")
	}
	s.write("x")
	expect(t, s.Pages.First() != s.Pages.Last())
	s.CursorAbsolute(0, 0)
	expect(t, s.Cursor.Pin.Node == s.Pages.First())
	noErr(t, s.StartHyperlink("http://example.com", "", false))
	expect(t, s.Cursor.HyperlinkID != 0)
	firstNode := s.Pages.First()
	s.ScrollClear()
	expect(t, s.Cursor.Pin.Node != firstNode)

	// The cursor's hyperlink must be registered on the page it moved to.
	pg := s.Cursor.Pin.Node.Page()
	expect(t, s.Cursor.HyperlinkID != 0)
	expect(t, pg.Hyperlinks.RefCount(s.Cursor.HyperlinkID) > 0)
	expect(t, !s.Cursor.Pin.Garbage)

	// Printing must work and produce a cell with a hyperlink.
	s.write("y")
	{
		listCell := must(s.Pages.GetCell(point.Active.At(0, 0)))
		expect(t, listCell.Cell.Hyperlink())
	}
}
