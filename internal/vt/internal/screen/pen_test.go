// Ported from Ghostty src/terminal/Screen.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package screen

import (
	"math"
	"strings"
	"testing"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/page"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/pagelist"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/point"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/sgr"
)

// zig: terminal/Screen.zig: Screen cursorCopy x/y
func TestCursorCopyXY(t *testing.T) {
	s := newScreen(t, 10, 10, 0)
	s.CursorAbsolute(2, 3)
	expect(t, s.Cursor.X == 2)
	expect(t, s.Cursor.Y == 3)
	s2 := newScreen(t, 10, 10, 0)
	noErr(t, s2.CursorCopy(s.Cursor, true))
	expect(t, s2.Cursor.X == 2)
	expect(t, s2.Cursor.Y == 3)
	s2.write("Hello")
	{
		str := s2.dump(point.Screen)
		expectEq(t, str, "\n\n\n  Hello")
	}
}

// zig: terminal/Screen.zig: Screen cursorCopy style deref
func TestCursorCopyStyleDeref(t *testing.T) {
	s := newScreen(t, 10, 10, 0)
	s2 := newScreen(t, 10, 10, 0)
	pg := s2.Cursor.Pin.Node.Page()

	// Bold should create our style
	noErr(t, s2.SetAttribute(sgr.Attribute{Kind: sgr.Bold}))
	expectEq(t, pg.Styles.Count(), 1)
	expect(t, s2.Cursor.Style.Flags&page.Bold != 0)

	// Copy default style, should release our style
	noErr(t, s2.CursorCopy(s.Cursor, true))
	expect(t, s2.Cursor.Style.Flags&page.Bold == 0)
	expectEq(t, pg.Styles.Count(), 0)
}

// zig: terminal/Screen.zig: Screen cursorCopy style deref new page
func TestCursorCopyStyleDerefNewPage(t *testing.T) {
	s := newScreen(t, 10, 10, 0)
	s2 := newScreen(t, 10, 10, 2048)

	// We need to get the cursor on a new page.
	firstPageSize := s2.Pages.First().Capacity().Rows

	// Fill the scrollback with blank lines until
	// there are only 5 rows left on the first page.
	s2.Pages.First().Page().PauseIntegrityChecks(true)
	for range firstPageSize - 5 {
		s2.write("\n")
	}
	s2.Pages.First().Page().PauseIntegrityChecks(false)
	s2.write("1\n2\n3\n4\n5\n6\n7\n8\n9\n10")

	// s2.pages.diagram(...):
	//
	//      +----------+ = PAGE 0
	//  ... :          :
	//     +-------------+ ACTIVE
	// 4300 |1         | | 0
	// 4301 |2         | | 1
	// 4302 |3         | | 2
	// 4303 |4         | | 3
	// 4304 |5         | | 4
	//      +----------+ :
	//      +----------+ : = PAGE 1
	//    0 |6         | | 5
	//    1 |7         | | 6
	//    2 |8         | | 7
	//    3 |9         | | 8
	//    4 |10        | | 9
	//      :  ^       : : = PIN 0
	//      +----------+ :
	//     +-------------+
	// This should be PAGE 1
	pg := s2.Cursor.Pin.Node.Page()

	// It should be the last page in the list.
	expectEq(t, pg, s2.Pages.Last().Page())

	// It should have a previous page.
	expect(t, s2.Cursor.Pin.Node.Prev() != nil)

	// The cursor should be at 2, 9
	expect(t, s2.Cursor.X == 2)
	expect(t, s2.Cursor.Y == 9)

	// Bold should create our style in page 1.
	noErr(t, s2.SetAttribute(sgr.Attribute{Kind: sgr.Bold}))
	expectEq(t, pg.Styles.Count(), 1)
	expect(t, s2.Cursor.Style.Flags&page.Bold != 0)

	// Copy the cursor for the first screen. This should release
	// the style from page 1 and move the cursor back to page 0.
	noErr(t, s2.CursorCopy(s.Cursor, true))
	expect(t, s2.Cursor.Style.Flags&page.Bold == 0)
	expectEq(t, pg.Styles.Count(), 0)

	// The page after the page the cursor is now in should be page 1.
	expectEq(t, s2.Cursor.Pin.Node.Next().Page(), pg)

	// The cursor should be at 0, 0
	expect(t, s2.Cursor.X == 0)
	expect(t, s2.Cursor.Y == 0)
}

// zig: terminal/Screen.zig: Screen cursorCopy style copy
func TestCursorCopyStyleCopy(t *testing.T) {
	s := newScreen(t, 10, 10, 0)
	noErr(t, s.SetAttribute(sgr.Attribute{Kind: sgr.Bold}))
	s2 := newScreen(t, 10, 10, 0)
	pg := s2.Cursor.Pin.Node.Page()
	noErr(t, s2.CursorCopy(s.Cursor, true))
	expect(t, s2.Cursor.Style.Flags&page.Bold != 0)
	expectEq(t, pg.Styles.Count(), 1)
}

// zig: terminal/Screen.zig: Screen cursorCopy hyperlink deref
func TestCursorCopyHyperlinkDeref(t *testing.T) {
	s := newScreen(t, 10, 10, 0)
	s2 := newScreen(t, 10, 10, 0)
	pg := s2.Cursor.Pin.Node.Page()

	// Create a hyperlink for the cursor.
	noErr(t, s2.StartHyperlink("https://example.com/", "", false))
	expectEq(t, pg.Hyperlinks.Count(), 1)
	expect(t, s2.Cursor.HyperlinkID != 0)

	// Copy a cursor with no hyperlink, should release our hyperlink.
	noErr(t, s2.CursorCopy(s.Cursor, true))
	expectEq(t, pg.Hyperlinks.Count(), 0)
	expect(t, s2.Cursor.HyperlinkID == 0)
}

// zig: terminal/Screen.zig: Screen write regrows compacted page capacity
func TestWriteRegrowsCompactedPageCapacity(t *testing.T) {
	s := newScreen(t, 80, 24, 0)

	// Compact the active page so every managed capacity dimension is
	// zero, then reload the cursor since its cached row/cell pointers
	// point into the replaced page.
	{
		node := (s.Pages.Compact(s.Cursor.Pin.Node))
		expectEq(t, node.Capacity().Styles, 0)
		expectEq(t, node.Capacity().GraphemeBytes, 0)
		expectEq(t, node.Capacity().StringBytes, 0)
		expectEq(t, node.Capacity().HyperlinkBytes, 0)
		s.CursorReload()
	}

	// Styled write: exercises the manualStyleUpdate single-retry
	// path. Prior to increaseCapacity handling zero dimensions, the
	// retry would fail and the style would be dropped.
	noErr(t, s.SetAttribute(sgr.Attribute{Kind: sgr.Bold}))
	s.write("A")

	// Grapheme write: exercises the appendGrapheme single-retry path.
	// We can't use testWriteString here because it appends graphemes
	// directly on the page without the capacity retry.
	s.write("a")
	noErr(t, s.AppendGrapheme(s.Cursor.X-1, 0x0301))

	// Hyperlink: exercises the startHyperlink retry loop, which used
	// to loop forever when capacity growth from zero didn't grow.
	noErr(t, s.StartHyperlink("https://example.com/", "", false))
	s.write("B")
	s.EndHyperlink()

	// Verify the content landed on the page.
	pg := s.Cursor.Pin.Node.Page()
	expect(t, pg.Styles.Count() >= 1)
	expect(t, pg.Hyperlinks.Count() >= 1)
	expect(t, pg.GraphemeCount() >= 1)
}

// zig: terminal/Screen.zig: Screen cursorCopy hyperlink deref new page
func TestCursorCopyHyperlinkDerefNewPage(t *testing.T) {
	s := newScreen(t, 10, 10, 0)
	s2 := newScreen(t, 10, 10, 2048)

	// We need to get the cursor on a new page.
	firstPageSize := s2.Pages.First().Capacity().Rows

	// Fill the scrollback with blank lines until
	// there are only 5 rows left on the first page.
	s2.Pages.First().Page().PauseIntegrityChecks(true)
	for range firstPageSize - 5 {
		s2.write("\n")
	}
	s2.Pages.First().Page().PauseIntegrityChecks(false)
	s2.write("1\n2\n3\n4\n5\n6\n7\n8\n9\n10")

	// s2.pages.diagram(...):
	//
	//      +----------+ = PAGE 0
	//  ... :          :
	//     +-------------+ ACTIVE
	// 4300 |1         | | 0
	// 4301 |2         | | 1
	// 4302 |3         | | 2
	// 4303 |4         | | 3
	// 4304 |5         | | 4
	//      +----------+ :
	//      +----------+ : = PAGE 1
	//    0 |6         | | 5
	//    1 |7         | | 6
	//    2 |8         | | 7
	//    3 |9         | | 8
	//    4 |10        | | 9
	//      :  ^       : : = PIN 0
	//      +----------+ :
	//     +-------------+
	// This should be PAGE 1
	pg := s2.Cursor.Pin.Node.Page()

	// It should be the last page in the list.
	expectEq(t, pg, s2.Pages.Last().Page())

	// It should have a previous page.
	expect(t, s2.Cursor.Pin.Node.Prev() != nil)

	// The cursor should be at 2, 9
	expect(t, s2.Cursor.X == 2)
	expect(t, s2.Cursor.Y == 9)

	// Create a hyperlink for the cursor, should be in page 1.
	noErr(t, s2.StartHyperlink("https://example.com/", "", false))
	expectEq(t, pg.Hyperlinks.Count(), 1)
	expect(t, s2.Cursor.HyperlinkID != 0)

	// Copy the cursor for the first screen. This should release
	// the hyperlink from page 1 and move the cursor back to page 0.
	noErr(t, s2.CursorCopy(s.Cursor, true))
	expectEq(t, pg.Hyperlinks.Count(), 0)
	expect(t, s2.Cursor.HyperlinkID == 0)

	// The page after the page the cursor is now in should be page 1.
	expectEq(t, s2.Cursor.Pin.Node.Next().Page(), pg)

	// The cursor should be at 0, 0
	expect(t, s2.Cursor.X == 0)
	expect(t, s2.Cursor.Y == 0)
}

// zig: terminal/Screen.zig: Screen cursorCopy hyperlink copy
func TestCursorCopyHyperlinkCopy(t *testing.T) {
	s := newScreen(t, 10, 10, 0)

	// Create a hyperlink for the cursor.
	noErr(t, s.StartHyperlink("https://example.com/", "", false))
	expectEq(t, s.Cursor.Pin.Node.Page().Hyperlinks.Count(), 1)
	expect(t, s.Cursor.HyperlinkID != 0)
	s2 := newScreen(t, 10, 10, 0)
	pg := s2.Cursor.Pin.Node.Page()
	expectEq(t, pg.Hyperlinks.Count(), 0)
	expect(t, s2.Cursor.HyperlinkID == 0)

	// Copy the cursor with the hyperlink.
	noErr(t, s2.CursorCopy(s.Cursor, true))
	expectEq(t, pg.Hyperlinks.Count(), 1)
	expect(t, s2.Cursor.HyperlinkID != 0)
}

// zig: terminal/Screen.zig: Screen cursorCopy hyperlink copy disabled
func TestCursorCopyHyperlinkCopyDisabled(t *testing.T) {
	s := newScreen(t, 10, 10, 0)

	// Create a hyperlink for the cursor.
	noErr(t, s.StartHyperlink("https://example.com/", "", false))
	expectEq(t, s.Cursor.Pin.Node.Page().Hyperlinks.Count(), 1)
	expect(t, s.Cursor.HyperlinkID != 0)
	s2 := newScreen(t, 10, 10, 0)
	pg := s2.Cursor.Pin.Node.Page()
	expectEq(t, pg.Hyperlinks.Count(), 0)
	expect(t, s2.Cursor.HyperlinkID == 0)

	// Copy the cursor with the hyperlink.
	noErr(t, s2.CursorCopy(s.Cursor, false))
	expectEq(t, pg.Hyperlinks.Count(), 0)
	expect(t, s2.Cursor.HyperlinkID == 0)
}

// zig: terminal/Screen.zig: Screen style basics
func TestStyleBasics(t *testing.T) {
	s := newScreen(t, 80, 24, 1000)
	pg := s.Cursor.Pin.Node.Page()
	expectEq(t, pg.Styles.Count(), 0)

	// Set a new style
	noErr(t, s.SetAttribute(sgr.Attribute{Kind: sgr.Bold}))
	expect(t, s.Cursor.StyleID != 0)
	expectEq(t, pg.Styles.Count(), 1)
	expect(t, s.Cursor.Style.Flags&page.Bold != 0)

	// Set another style, we should still only have one since it was unused
	noErr(t, s.SetAttribute(sgr.Attribute{Kind: sgr.Italic}))
	expect(t, s.Cursor.StyleID != 0)
	expectEq(t, pg.Styles.Count(), 1)
	expect(t, s.Cursor.Style.Flags&page.Italic != 0)
}

// zig: terminal/Screen.zig: Screen setAttributes applies several attributes with one style
func TestSetAttributesAppliesSeveralAttributesWithOneStyle(t *testing.T) {
	s := newScreen(t, 80, 24, 1000)
	pg := s.Cursor.Pin.Node.Page()

	// CSI 1;3;38;5;100 m
	noErr(t, s.SetAttributes(sgr.Parser{Params: []uint16{1, 3, 38, 5, 100}}))
	expect(t, s.Cursor.StyleID != 0)
	expectEq(t, pg.Styles.Count(), 1)
	interned := pg.Styles.Get(s.Cursor.StyleID)
	expect(t, *interned == s.Cursor.Style)
	expect(t, interned.Flags&page.Bold != 0)
	expect(t, interned.Flags&page.Italic != 0)
	expectEq(t, interned.Fg, page.PaletteColor(100))

	// A sequence that ends at the committed style keeps the same ID:
	// CSI 0;1;3;38;5;100 m
	id := s.Cursor.StyleID
	noErr(t, s.SetAttributes(sgr.Parser{Params: []uint16{0, 1, 3, 38, 5, 100}}))
	expectEq(t, s.Cursor.StyleID, id)
	expectEq(t, pg.Styles.Count(), 1)

	// A sequence that ends at the default style releases the interned
	// style: CSI 1;0 m
	noErr(t, s.SetAttributes(sgr.Parser{Params: []uint16{1, 0}}))
	expectEq(t, s.Cursor.StyleID, 0)
	expectEq(t, pg.Styles.Count(), 0)

	// An empty sequence (CSI m) is a reset.
	noErr(t, s.SetAttribute(sgr.Attribute{Kind: sgr.Bold}))
	noErr(t, s.SetAttributes(sgr.Parser{Params: []uint16{}}))
	expectEq(t, s.Cursor.StyleID, 0)
	expectEq(t, pg.Styles.Count(), 0)
}

// zig: terminal/Screen.zig: Screen style reset to default
func TestStyleResetToDefault(t *testing.T) {
	s := newScreen(t, 80, 24, 1000)
	pg := s.Cursor.Pin.Node.Page()
	expectEq(t, pg.Styles.Count(), 0)

	// Set a new style
	noErr(t, s.SetAttribute(sgr.Attribute{Kind: sgr.Bold}))
	expect(t, s.Cursor.StyleID != 0)
	expectEq(t, pg.Styles.Count(), 1)

	// Reset to default
	noErr(t, s.SetAttribute(sgr.Attribute{Kind: sgr.ResetBold}))
	expect(t, s.Cursor.StyleID == 0)
	expectEq(t, pg.Styles.Count(), 0)
}

// zig: terminal/Screen.zig: Screen style reset with unset
func TestStyleResetWithUnset(t *testing.T) {
	s := newScreen(t, 80, 24, 1000)
	pg := s.Cursor.Pin.Node.Page()
	expectEq(t, pg.Styles.Count(), 0)

	// Set a new style
	noErr(t, s.SetAttribute(sgr.Attribute{Kind: sgr.Bold}))
	expect(t, s.Cursor.StyleID != 0)
	expectEq(t, pg.Styles.Count(), 1)

	// Reset to default
	noErr(t, s.SetAttribute(sgr.Attribute{Kind: sgr.Unset}))
	expect(t, s.Cursor.StyleID == 0)
	expectEq(t, pg.Styles.Count(), 0)
}

// zig: terminal/Screen.zig: Screen: cursorDown across pages preserves style
func TestCursorDownAcrossPagesPreservesStyle(t *testing.T) {
	s := newScreen(t, 10, 3, 1)

	// Scroll down enough to go to another page
	startPage := s.Pages.Last().Page()
	rem := startPage.Capacity().Rows
	startPage.PauseIntegrityChecks(true)
	for range rem {
		s.cursorDownOrScroll()
	}
	startPage.PauseIntegrityChecks(false)

	// We need our page to change for this test o make sense. If this
	// assertion fails then the bug is in the test: we should be scrolling
	// above enough for a new page to show up.
	{
		pg := s.Cursor.Pin.Node.Page()
		expect(t, startPage != pg)
	}

	// Scroll back to the previous page
	s.CursorUp(1)
	{
		pg := s.Cursor.Pin.Node.Page()
		expect(t, startPage == pg)
	}

	// Go back up, set a style
	noErr(t, s.SetAttribute(sgr.Attribute{Kind: sgr.Bold}))
	{
		pg := s.Cursor.Pin.Node.Page()
		styleval := pg.Styles.Get(s.Cursor.StyleID)
		expect(t, styleval.Flags&page.Bold != 0)
	}

	// Go back down into the next page and we should have that style
	s.CursorDown(1)
	{
		pg := s.Cursor.Pin.Node.Page()
		styleval := pg.Styles.Get(s.Cursor.StyleID)
		expect(t, styleval.Flags&page.Bold != 0)
	}
}

// zig: terminal/Screen.zig: Screen: cursorUp across pages preserves style
func TestCursorUpAcrossPagesPreservesStyle(t *testing.T) {
	s := newScreen(t, 10, 3, 1)

	// Scroll down enough to go to another page
	startPage := s.Pages.Last().Page()
	rem := startPage.Capacity().Rows
	startPage.PauseIntegrityChecks(true)
	for range rem {
		s.cursorDownOrScroll()
	}
	startPage.PauseIntegrityChecks(false)

	// We need our page to change for this test o make sense. If this
	// assertion fails then the bug is in the test: we should be scrolling
	// above enough for a new page to show up.
	{
		pg := s.Cursor.Pin.Node.Page()
		expect(t, startPage != pg)
	}

	// Go back up, set a style
	noErr(t, s.SetAttribute(sgr.Attribute{Kind: sgr.Bold}))
	{
		pg := s.Cursor.Pin.Node.Page()
		styleval := pg.Styles.Get(s.Cursor.StyleID)
		expect(t, styleval.Flags&page.Bold != 0)
	}

	// Go back down into the prev page and we should have that style
	s.CursorUp(1)
	{
		pg := s.Cursor.Pin.Node.Page()
		expect(t, startPage == pg)
		styleval := pg.Styles.Get(s.Cursor.StyleID)
		expect(t, styleval.Flags&page.Bold != 0)
	}
}

// zig: terminal/Screen.zig: Screen: cursorAbsolute across pages preserves style
func TestCursorAbsoluteAcrossPagesPreservesStyle(t *testing.T) {
	s := newScreen(t, 10, 3, 1)

	// Scroll down enough to go to another page
	startPage := s.Pages.Last().Page()
	rem := startPage.Capacity().Rows
	startPage.PauseIntegrityChecks(true)
	for range rem {
		s.cursorDownOrScroll()
	}
	startPage.PauseIntegrityChecks(false)

	// We need our page to change for this test o make sense. If this
	// assertion fails then the bug is in the test: we should be scrolling
	// above enough for a new page to show up.
	{
		pg := s.Cursor.Pin.Node.Page()
		expect(t, startPage != pg)
	}

	// Go back up, set a style
	noErr(t, s.SetAttribute(sgr.Attribute{Kind: sgr.Bold}))
	{
		pg := s.Cursor.Pin.Node.Page()
		styleval := pg.Styles.Get(s.Cursor.StyleID)
		expect(t, styleval.Flags&page.Bold != 0)
	}

	// Go back down into the prev page and we should have that style
	s.CursorAbsolute(1, 1)
	{
		pg := s.Cursor.Pin.Node.Page()
		expect(t, startPage == pg)
		styleval := pg.Styles.Get(s.Cursor.StyleID)
		expect(t, styleval.Flags&page.Bold != 0)
	}
}

// zig: terminal/Screen.zig: Screen: cursorAbsolute to page with insufficient capacity
func TestCursorAbsoluteToPageWithInsufficientCapacity(t *testing.T) {
	// This test checks for a very specific edge case
	// which previously resulted in memory corruption.
	//
	// The conditions for this edge case are as such:
	// - The cursor has an associated style or other managed memory.
	// - The cursor moves to a different page.
	// - The new page is at capacity and must have its capacity adjusted.
	s := newScreen(t, 10, 3, 1)

	// Scroll down enough to go to another page
	startPage := s.Pages.Last().Page()
	startPage.PauseIntegrityChecks(true)
	for range startPage.Capacity().Rows {
		s.cursorDownOrScroll()
	}
	startPage.PauseIntegrityChecks(false)

	// We need our page to change for this test to make sense.
	newPage := s.Cursor.Page()
	expect(t, startPage != newPage)

	// Add styles to the start page until it reaches capacity.
	fillStyles(startPage)

	// Set a style on the cursor.
	noErr(t, s.SetAttribute(sgr.Attribute{Kind: sgr.Bold}))
	expect(t, newPage.Styles.Get(s.Cursor.StyleID).Flags&page.Bold != 0)

	// Go back up into the start page and we should still have that style.
	s.CursorAbsolute(1, 1)
	{
		curPage := s.Cursor.Page()
		// The page we're on now should NOT equal start_page, since its
		// capacity should have been adjusted, which invalidates our ptr.
		expect(t, startPage != curPage)
		// To make sure we DID change pages we check we're not on new_page.
		expect(t, newPage != curPage)
		expect(t, curPage.Styles.Get(s.Cursor.StyleID).Flags&page.Bold != 0)
	}

	s.Cursor.Page().AssertIntegrity()
	newPage.AssertIntegrity()
}

// zig: terminal/Screen.zig: Screen: hyperlink start/end
func TestHyperlinkStartEnd(t *testing.T) {
	s := newScreen(t, 5, 5, 0)
	expect(t, s.Cursor.HyperlinkID == 0)
	{
		pg := s.Cursor.Pin.Node.Page()
		expectEq(t, pg.Hyperlinks.Count(), 0)
	}
	noErr(t, s.StartHyperlink("http://example.com", "", false))
	expect(t, s.Cursor.HyperlinkID != 0)
	{
		pg := s.Cursor.Pin.Node.Page()
		expectEq(t, pg.Hyperlinks.Count(), 1)
	}
	s.EndHyperlink()
	expect(t, s.Cursor.HyperlinkID == 0)
	{
		pg := s.Cursor.Pin.Node.Page()
		expectEq(t, pg.Hyperlinks.Count(), 0)
	}
}

// zig: terminal/Screen.zig: Screen: hyperlink accepts its current values
func TestHyperlinkAcceptsItsCurrentValues(t *testing.T) {
	s := newScreen(t, 5, 5, 0)
	noErr(t, s.StartHyperlink("http://example.com", "current", true))
	current := s.Cursor.Hyperlink
	noErr(t, s.StartHyperlink(current.URI, current.ID, true))
	expectEq(t, s.Cursor.Hyperlink.URI, "http://example.com")
	expect(t, s.Cursor.Hyperlink.Explicit)
	expectEq(t, s.Cursor.Hyperlink.ID, "current")
}

// zig: terminal/Screen.zig: Screen: implicit hyperlink ID wraps
func TestImplicitHyperlinkIDWraps(t *testing.T) {
	s := newScreen(t, 5, 5, 0)

	s.Cursor.HyperlinkImplicitID = math.MaxUint32
	noErr(t, s.StartHyperlink("http://example.com", "", false))
	expectEq(t, s.Cursor.HyperlinkImplicitID, 0)
	expectEq(t, s.Cursor.Hyperlink.Implicit, uint32(math.MaxUint32))

	// A failure must roll the wrapped counter back to its original value as
	// well. The source fails an allocation. Here the links are full.
	s.EndHyperlink()
	fillLinks(s)
	s.Cursor.HyperlinkImplicitID = math.MaxUint32
	expectErr(t, s.StartHyperlink("http://example.com", "", false), pagelist.ErrOutOfSpace)
	expectEq(t, s.Cursor.HyperlinkImplicitID, uint32(math.MaxUint32))
}

// zig: terminal/Screen.zig: Screen: hyperlink reuse
func TestHyperlinkReuse(t *testing.T) {
	s := newScreen(t, 5, 5, 0)
	expect(t, s.Cursor.HyperlinkID == 0)
	{
		pg := s.Cursor.Pin.Node.Page()
		expectEq(t, pg.Hyperlinks.Count(), 0)
	}

	// Use it for the first time
	noErr(t, s.StartHyperlink("http://example.com", "", false))
	expect(t, s.Cursor.HyperlinkID != 0)
	id := s.Cursor.HyperlinkID

	// Reuse the same hyperlink, expect we have the same ID
	noErr(t, s.StartHyperlink("http://example.com", "", false))
	expectEq(t, s.Cursor.HyperlinkID, id)
	{
		pg := s.Cursor.Pin.Node.Page()
		expectEq(t, pg.Hyperlinks.Count(), 1)
	}
	s.EndHyperlink()
	expect(t, s.Cursor.HyperlinkID == 0)
	{
		pg := s.Cursor.Pin.Node.Page()
		expectEq(t, pg.Hyperlinks.Count(), 0)
	}
}

// zig: terminal/Screen.zig: Screen: cursorSetHyperlink OOM + URI too large for string alloc
func TestCursorSetHyperlinkOOMURITooLargeForStringAlloc(t *testing.T) {
	s := newScreen(t, 80, 24, 0)

	// Start a hyperlink with a URI that just barely fits in the string alloc.
	// This will ensure that additional string alloc space is needed for the
	// redundant copy of the URI when the page is re-alloced.
	uri := strings.Repeat("a", int(page.StdCapacity.StringBytes)-8)
	noErr(t, s.StartHyperlink(uri, "", false))

	// Figure out how many cells should can have hyperlinks in this page,
	// and write twice that number, to guarantee the capacity needs to be
	// increased at some point.
	baseCapacity := s.Cursor.Page().HyperlinkCapacity()
	baseStringBytes := s.Cursor.Pin.Node.Capacity().StringBytes
	for range baseCapacity * 2 {
		noErr(t, s.CursorSetHyperlink())
		if s.Cursor.X >= s.Pages.Cols()-1 {
			s.cursorDownOrScroll()
			s.CursorHorizontalAbsolute(0)
		} else {
			s.CursorRight(1)
		}
	}

	// Make sure the capacity really did increase.
	expect(t, baseCapacity < s.Cursor.Page().HyperlinkCapacity())
	// And that our string_bytes increased as well.
	expect(t, baseStringBytes < s.Cursor.Pin.Node.Capacity().StringBytes)
}

// zig: terminal/Screen.zig: Screen: increaseCapacity cursor style ref count preserved
func TestIncreaseCapacityCursorStyleRefCountPreserved(t *testing.T) {
	s := newScreen(t, 5, 5, 0)
	noErr(t, s.SetAttribute(sgr.Attribute{Kind: sgr.Bold}))
	s.write("1ABCD")

	// We should have one page and it should be our cursor page
	expect(t, s.Pages.First() == s.Pages.Last())
	expect(t, s.Pages.First() == s.Cursor.Pin.Node)
	oldStyle := s.Cursor.Style
	{
		pg := s.Pages.Last().Page()

		// 5 chars + cursor = 6 refs
		expectEq(t, pg.Styles.RefCount(s.Cursor.StyleID), 6)
	}

	// This forces the page to change via increaseCapacity.
	newNode, err := s.IncreaseCapacity(s.Cursor.Pin.Node, pagelist.GraphemeBytes)
	noErr(t, err)

	// Cursor's page_pin should now point to the new node
	expect(t, s.Cursor.Pin.Node == newNode)

	// Verify cursor's page_cell and page_row are correctly reloaded from the pin
	pageRac := rowAndCell(*s.Cursor.Pin)
	expect(t, s.Cursor.Row() == pageRac.Row)
	expect(t, s.Cursor.Cell() == pageRac.Cell)

	// Style should be preserved
	expectEq(t, s.Cursor.Style, oldStyle)
	expect(t, s.Cursor.StyleID != 0)

	// After increaseCapacity, the 5 chars are cloned (5 refs) and
	// the cursor's style is re-added (1 ref) = 6 total.
	{
		pg := s.Pages.Last().Page()
		refCount := pg.Styles.RefCount(s.Cursor.StyleID)
		expectEq(t, refCount, 6)
	}
}

// zig: terminal/Screen.zig: Screen: increaseCapacity cursor hyperlink ref count preserved
func TestIncreaseCapacityCursorHyperlinkRefCountPreserved(t *testing.T) {
	s := newScreen(t, 5, 5, 0)
	noErr(t, s.StartHyperlink("https://example.com/", "", false))
	s.write("1ABCD")

	// We should have one page and it should be our cursor page
	expect(t, s.Pages.First() == s.Pages.Last())
	expect(t, s.Pages.First() == s.Cursor.Pin.Node)
	{
		pg := s.Pages.Last().Page()

		// Cursor has the hyperlink active = 1 count in hyperlink_set
		expectEq(t, pg.Hyperlinks.Count(), 1)
		expect(t, s.Cursor.HyperlinkID != 0)
		expect(t, s.Cursor.Hyperlink != nil)
	}

	// This forces the page to change via increaseCapacity.
	_, err := s.IncreaseCapacity(s.Cursor.Pin.Node, pagelist.GraphemeBytes)
	noErr(t, err)

	// Hyperlink should be preserved with correct URI
	expect(t, s.Cursor.Hyperlink != nil)
	expect(t, s.Cursor.HyperlinkID != 0)
	expectEq(t, s.Cursor.Hyperlink.URI, "https://example.com/")

	// After increaseCapacity, the hyperlink is re-added to the new page.
	{
		pg := s.Pages.Last().Page()
		expectEq(t, pg.Hyperlinks.Count(), 1)
	}
}

// zig: terminal/Screen.zig: Screen: increaseCapacity cursor with both style and hyperlink preserved
func TestIncreaseCapacityCursorWithBothStyleAndHyperlinkPreserved(t *testing.T) {
	s := newScreen(t, 5, 5, 0)

	// Set both a non-default style AND an active hyperlink.
	// Write one character first with bold to mark the row as styled,
	// then start the hyperlink and write more characters.
	noErr(t, s.SetAttribute(sgr.Attribute{Kind: sgr.Bold}))
	noErr(t, s.StartHyperlink("https://example.com/", "", false))
	s.write("1ABCD")

	// We should have one page and it should be our cursor page
	expect(t, s.Pages.First() == s.Pages.Last())
	expect(t, s.Pages.First() == s.Cursor.Pin.Node)
	oldStyle := s.Cursor.Style
	{
		pg := s.Pages.Last().Page()

		// 5 chars + cursor = 6 refs for bold style
		expectEq(t, pg.Styles.RefCount(s.Cursor.StyleID), 6)

		// Cursor has the hyperlink active = 1 count in hyperlink_set
		expectEq(t, pg.Hyperlinks.Count(), 1)
		expect(t, s.Cursor.StyleID != 0)
		expect(t, s.Cursor.HyperlinkID != 0)
		expect(t, s.Cursor.Hyperlink != nil)
	}

	// This forces the page to change via increaseCapacity.
	_, err := s.IncreaseCapacity(s.Cursor.Pin.Node, pagelist.GraphemeBytes)
	noErr(t, err)

	// Style should be preserved
	expectEq(t, s.Cursor.Style, oldStyle)
	expect(t, s.Cursor.StyleID != 0)

	// Hyperlink should be preserved with correct URI
	expect(t, s.Cursor.Hyperlink != nil)
	expect(t, s.Cursor.HyperlinkID != 0)
	expectEq(t, s.Cursor.Hyperlink.URI, "https://example.com/")

	// After increaseCapacity, both style and hyperlink are re-added to the new page.
	{
		pg := s.Pages.Last().Page()
		refCount := pg.Styles.RefCount(s.Cursor.StyleID)
		expectEq(t, refCount, 6)
		expectEq(t, pg.Hyperlinks.Count(), 1)
	}
}

// zig: terminal/Screen.zig: Screen: increaseCapacity non-cursor page returns early
func TestIncreaseCapacityNonCursorPageReturnsEarly(t *testing.T) {
	// Test that calling increaseCapacity on a page that is NOT the cursor's
	// page properly delegates to pages.increaseCapacity without doing the
	// extra cursor accounting (style/hyperlink re-adding).
	s := newScreen(t, 80, 24, 10000)

	// Set up a custom style and hyperlink on the cursor
	noErr(t, s.SetAttribute(sgr.Attribute{Kind: sgr.Bold}))
	noErr(t, s.StartHyperlink("https://example.com/", "", false))
	s.write("Hello")

	// Store cursor state before growing pages
	oldStyle := s.Cursor.Style
	oldStyleId := s.Cursor.StyleID
	oldHyperlink := s.Cursor.Hyperlink
	oldHyperlinkId := s.Cursor.HyperlinkID

	// The cursor is on the first (and only) page
	expect(t, s.Pages.First() == s.Pages.Last())
	expect(t, s.Cursor.Pin.Node == s.Pages.First())

	// Grow pages until we have multiple pages. The cursor's pin stays on
	// the first page since we're just adding rows.
	firstPageNode := s.Pages.First()
	firstPageNode.Page().PauseIntegrityChecks(true)
	for range int(firstPageNode.Capacity().Rows) - firstPageNode.Rows() {
		_ = s.Pages.Grow()
	}
	firstPageNode.Page().PauseIntegrityChecks(false)
	_ = s.Pages.Grow()

	// Now we have two pages
	expect(t, s.Pages.First() != s.Pages.Last())
	secondPage := s.Pages.Last()

	// Cursor should still be on the first page (where it was created)
	expect(t, s.Cursor.Pin.Node == s.Pages.First())
	expect(t, s.Cursor.Pin.Node != secondPage)
	secondPageStylesCap := secondPage.Capacity().Styles
	cursorPageStylesCap := s.Cursor.Pin.Node.Capacity().Styles

	// Call increaseCapacity on the second page (NOT the cursor's page)
	newSecondPage, err := s.IncreaseCapacity(secondPage, pagelist.Styles)
	noErr(t, err)

	// The second page should have increased capacity
	expectEq(t, newSecondPage.Capacity().Styles, secondPageStylesCap*2)

	// The cursor's page (first page) should be unchanged
	expectEq(t, s.Cursor.Pin.Node.Capacity().Styles, cursorPageStylesCap)

	// Cursor state should be completely unchanged since we didn't touch its page
	expectEq(t, s.Cursor.Style, oldStyle)
	expectEq(t, s.Cursor.StyleID, oldStyleId)
	expectEq(t, s.Cursor.Hyperlink, oldHyperlink)
	expectEq(t, s.Cursor.HyperlinkID, oldHyperlinkId)

	// Verify hyperlink is still valid
	expect(t, s.Cursor.Hyperlink != nil)
	expectEq(t, s.Cursor.Hyperlink.URI, "https://example.com/")
}

// zig: terminal/Screen.zig: Screen: cursorDown to page with insufficient capacity
func TestCursorDownToPageWithInsufficientCapacity(t *testing.T) {
	// Regression test for https://github.com/ghostty-org/ghostty/issues/10282
	//
	// In the source, cursorChangePin can increase the capacity of the new page,
	// and a copy of the pin is stale then.

	// Small screen to make page boundary crossing easy to set up
	s := newScreen(t, 10, 3, 1)

	// Scroll down enough to create a second page
	startPage := s.Pages.Last().Page()
	startPage.PauseIntegrityChecks(true)
	for range startPage.Capacity().Rows {
		s.cursorDownOrScroll()
	}
	startPage.PauseIntegrityChecks(false)

	// Cursor should now be on a new page
	newPage := s.Cursor.Page()
	expect(t, startPage != newPage)

	// Fill new_page's style map to capacity.
	fillStyles(newPage)

	// Move cursor to start of active area and set a style
	s.CursorAbsolute(0, 0)
	noErr(t, s.SetAttribute(sgr.Attribute{Kind: sgr.Bold}))
	expect(t, s.Cursor.Style.Flags&page.Bold != 0)
	expect(t, s.Cursor.StyleID != 0)

	// Find the row just before the page boundary
	found := false
	for row := range s.Pages.Rows() - 1 {
		s.CursorAbsolute(0, row)
		next, ok := s.Cursor.Pin.Down(1)
		if !ok || next.Node == s.Cursor.Pin.Node {
			continue
		}
		expect(t, next.Node.Page() == newPage)
		s.CursorDown(1)
		expectEq(t, s.Cursor.Y, row+1)
		expect(t, s.Cursor.Style.Flags&page.Bold != 0)
		found = true
		break
	}
	expect(t, found)
}

// zig: terminal/Screen.zig: Screen setAttribute increases capacity when style map is full
func TestSetAttributeIncreasesCapacityWhenStyleMapIsFull(t *testing.T) {
	// Tests that setAttribute succeeds when the style map is full by
	// increasing page capacity. When capacity is at max and increaseCapacity
	// returns OutOfSpace, manualStyleUpdate will split the page instead.
	s := newScreen(t, 10, 5, 10)
	s.write("line1\nline2\nline3\nline4\nline5")

	// Get the page and fill its style map to capacity
	pg := s.Cursor.Page()
	originalStylesCapacity := pg.Capacity().Styles
	fillStyles(pg)

	// This should succeed by increasing capacity (or splitting if at max capacity)
	noErr(t, s.SetAttribute(sgr.Attribute{Kind: sgr.Bold}))
	expect(t, s.Cursor.Style.Flags&page.Bold != 0)
	expect(t, s.Cursor.StyleID != 0)

	// Either the capacity increased or the page was split/changed
	currentPage := s.Cursor.Page()
	expect(t, currentPage.Capacity().Styles > originalStylesCapacity || currentPage != pg)
}

// zig: terminal/Screen.zig: Screen setAttribute splits page on OutOfSpace at max styles
func TestSetAttributeSplitsPageOnOutOfSpaceAtMaxStyles(t *testing.T) {
	s := newScreen(t, 10, 10, 0)

	// Write content to multiple rows so we have something to split
	s.write("line1\nline2\nline3\nline4\nline5")
	originalNode := s.Cursor.Pin.Node

	// Increase the page's style capacity to max.
	for s.Cursor.Pin.Node.Capacity().Styles < math.MaxUint16 {
		if _, err := s.IncreaseCapacity(s.Cursor.Pin.Node, pagelist.Styles); err != nil {
			break
		}
	}
	pg := s.Cursor.Page()
	expectEq(t, pg.Capacity().Styles, math.MaxUint16)

	fillStyles(pg)

	// At max capacity, increaseCapacity will return OutOfSpace, triggering page split
	nodeBeforeSet := s.Cursor.Pin.Node
	noErr(t, s.SetAttribute(sgr.Attribute{Kind: sgr.Bold}))
	expect(t, s.Cursor.Style.Flags&page.Bold != 0)
	expect(t, s.Cursor.StyleID != 0)

	// The page should have been split
	expect(t, s.Cursor.Pin.Node != nodeBeforeSet || nodeBeforeSet.Next() != nil ||
		nodeBeforeSet.Prev() != nil || s.Cursor.Pin.Node != originalNode)
}
