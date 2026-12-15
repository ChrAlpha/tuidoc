package terminal

import (
	"testing"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/ansi"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/color"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/mode"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/osc"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/page"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/pagelist"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/point"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/screen"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/sgr"
)

// zig: terminal/Terminal.zig: Terminal: insertLines simple
func TestInsertLinesSimple(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.str("ABC")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("DEF")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("GHI")
	tm.SetCursorPos(2, 2)
	node := tm.cursor().Pin.Node
	serial := node.Serial()
	tm.Screen().Pages.ClearDirty()
	tm.InsertLines(1)
	expect(t, !tm.Screen().Pages.NodeIsValid(node, serial))
	expect(t, !isDirty(tm, point.Active.At(0, 0)))
	expect(t, isDirty(tm, point.Active.At(0, 1)))
	expect(t, isDirty(tm, point.Active.At(0, 2)))
	expect(t, isDirty(tm, point.Active.At(0, 3)))
	expectEq(t, tm.PlainString(), "ABC\n\nDEF\nGHI")
}

// zig: terminal/Terminal.zig: Terminal: insertLines colors with bg color
func TestInsertLinesColorsWithBgColor(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.str("ABC")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("DEF")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("GHI")
	tm.SetCursorPos(2, 2)
	noErr(t, tm.SetAttribute(sgr.Attribute{Kind: sgr.DirectColorBg, RGB: color.RGB{R: 0xFF, G: 0, B: 0}}))
	tm.InsertLines(1)
	expectEq(t, tm.PlainString(), "ABC\n\nDEF\nGHI")
	for x := range tm.Cols {
		lc := cellAt(tm, point.Active.At(x, 1))
		expectEq(t, lc.Cell.ContentTag(), page.ContentBgRGB)
		expectEq(t, rgbOf(lc.Cell), color.RGB{R: 0xFF, G: 0, B: 0})
	}
}

// zig: terminal/Terminal.zig: Terminal: insertLines handles style refs
func TestInsertLinesHandlesStyleRefs(t *testing.T) {
	tm := newTerm(t, 5, 3)
	tm.str("ABC")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("DEF")
	tm.CarriageReturn()
	tm.Linefeed()
	// For the line being deleted, create a refcounted style
	noErr(t, tm.SetAttribute(sgr.Attribute{Kind: sgr.Bold}))
	tm.str("GHI")
	noErr(t, tm.SetAttribute(sgr.Attribute{Kind: sgr.Unset}))
	// verify we have styles in our style map
	pg := tm.cursor().Page()
	expectEq(t, pg.Styles.Count(), 1)
	tm.SetCursorPos(2, 2)
	tm.InsertLines(1)
	expectEq(t, tm.PlainString(), "ABC\n\nDEF")
	// verify we have no styles in our style map
	expectEq(t, pg.Styles.Count(), 0)
}

// zig: terminal/Terminal.zig: Terminal: insertLines outside of scroll region
func TestInsertLinesOutsideOfScrollRegion(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.str("ABC")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("DEF")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("GHI")
	tm.SetTopAndBottomMargin(3, 4)
	tm.SetCursorPos(2, 2)
	tm.Screen().Pages.ClearDirty()
	tm.InsertLines(1)
	expect(t, !isDirty(tm, point.Active.At(0, 0)))
	expect(t, !isDirty(tm, point.Active.At(0, 1)))
	expect(t, !isDirty(tm, point.Active.At(0, 2)))
	expectEq(t, tm.PlainString(), "ABC\nDEF\nGHI")
}

// zig: terminal/Terminal.zig: Terminal: insertLines top/bottom scroll region
func TestInsertLinesTopBottomScrollRegion(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.str("ABC")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("DEF")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("GHI")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("123")
	tm.SetTopAndBottomMargin(1, 3)
	tm.SetCursorPos(2, 2)
	tm.Screen().Pages.ClearDirty()
	tm.InsertLines(1)
	expect(t, !isDirty(tm, point.Active.At(0, 0)))
	expect(t, isDirty(tm, point.Active.At(0, 1)))
	expect(t, isDirty(tm, point.Active.At(0, 2)))
	expect(t, !isDirty(tm, point.Active.At(0, 3)))
	expectEq(t, tm.PlainString(), "ABC\n\nDEF\n123")
}

// zig: terminal/Terminal.zig: Terminal: insertLines across page boundary marks all shifted rows dirty
func TestInsertLinesAcrossPageBoundaryMarksAllShiftedRowsDirty(t *testing.T) {
	tm := newTermScrollback(t, 10, 5, 1024)
	first_page := tm.Screen().Pages.First()
	first_page_nrows := first_page.Capacity().Rows
	// Fill up the first page minus 3 rows
	for range first_page_nrows - 3 {
		tm.Linefeed()
	}
	// Add content that will cross a page boundary
	tm.str("1AAAA")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("2BBBB")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("3CCCC")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("4DDDD")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("5EEEE")
	// Verify we now have a second page
	second_page := first_page.Next()
	first_serial := first_page.Serial()
	second_serial := second_page.Serial()
	tm.SetCursorPos(1, 1)
	tm.Screen().Pages.ClearDirty()
	tm.InsertLines(1)
	expect(t, !tm.Screen().Pages.NodeIsValid(first_page, first_serial))
	expect(t, !tm.Screen().Pages.NodeIsValid(second_page, second_serial))
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expect(t, isDirty(tm, point.Active.At(0, 1)))
	expect(t, isDirty(tm, point.Active.At(0, 2)))
	expect(t, isDirty(tm, point.Active.At(0, 3)))
	expect(t, isDirty(tm, point.Active.At(0, 4)))
	expectEq(t, tm.PlainString(), "\n1AAAA\n2BBBB\n3CCCC\n4DDDD")
}

// zig: terminal/Terminal.zig: Terminal: insertLines (legacy test)
func TestInsertLinesLegacyTest(t *testing.T) {
	tm := newTerm(t, 2, 5)
	// Initial value
	tm.put('A')
	tm.CarriageReturn()
	tm.Linefeed()
	tm.put('B')
	tm.CarriageReturn()
	tm.Linefeed()
	tm.put('C')
	tm.CarriageReturn()
	tm.Linefeed()
	tm.put('D')
	tm.CarriageReturn()
	tm.Linefeed()
	tm.put('E')
	// Move to row 2
	tm.SetCursorPos(2, 1)
	// Insert two lines
	tm.InsertLines(2)
	expectEq(t, tm.PlainString(), "A\n\n\nB\nC")
}

// zig: terminal/Terminal.zig: Terminal: insertLines zero
func TestInsertLinesZero(t *testing.T) {
	tm := newTerm(t, 2, 5)
	// This should do nothing
	tm.SetCursorPos(1, 1)
	tm.InsertLines(0)
}

// zig: terminal/Terminal.zig: Terminal: insertLines with scroll region
func TestInsertLinesWithScrollRegion(t *testing.T) {
	tm := newTerm(t, 2, 6)
	// Initial value
	tm.put('A')
	tm.CarriageReturn()
	tm.Linefeed()
	tm.put('B')
	tm.CarriageReturn()
	tm.Linefeed()
	tm.put('C')
	tm.CarriageReturn()
	tm.Linefeed()
	tm.put('D')
	tm.CarriageReturn()
	tm.Linefeed()
	tm.put('E')
	tm.SetTopAndBottomMargin(1, 2)
	tm.SetCursorPos(1, 1)
	tm.Screen().Pages.ClearDirty()
	tm.InsertLines(1)
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expect(t, isDirty(tm, point.Active.At(0, 1)))
	expect(t, !isDirty(tm, point.Active.At(0, 2)))
	tm.put('X')
	expectEq(t, tm.PlainString(), "X\nA\nC\nD\nE")
}

// zig: terminal/Terminal.zig: Terminal: insertLines more than remaining
func TestInsertLinesMoreThanRemaining(t *testing.T) {
	tm := newTerm(t, 2, 5)
	// Initial value
	tm.put('A')
	tm.CarriageReturn()
	tm.Linefeed()
	tm.put('B')
	tm.CarriageReturn()
	tm.Linefeed()
	tm.put('C')
	tm.CarriageReturn()
	tm.Linefeed()
	tm.put('D')
	tm.CarriageReturn()
	tm.Linefeed()
	tm.put('E')
	// Move to row 2
	tm.SetCursorPos(2, 1)
	// Insert a bunch of  lines
	tm.Screen().Pages.ClearDirty()
	tm.InsertLines(20)
	expect(t, !isDirty(tm, point.Active.At(0, 0)))
	expect(t, isDirty(tm, point.Active.At(0, 1)))
	expect(t, isDirty(tm, point.Active.At(0, 2)))
	expectEq(t, tm.PlainString(), "A")
}

// zig: terminal/Terminal.zig: Terminal: insertLines resets pending wrap
func TestInsertLinesResetsPendingWrap(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.each("ABCDE")
	expect(t, tm.cursor().PendingWrap)
	tm.InsertLines(1)
	expect(t, !tm.cursor().PendingWrap)
	tm.put('B')
	expectEq(t, tm.PlainString(), "B\nABCDE")
}

// zig: terminal/Terminal.zig: Terminal: insertLines resets wrap
func TestInsertLinesResetsWrap(t *testing.T) {
	tm := newTerm(t, 3, 3)
	tm.put('1')
	tm.CarriageReturn()
	tm.Linefeed()
	tm.each("ABCDEF")
	tm.SetCursorPos(1, 1)
	tm.InsertLines(1)
	tm.put('X')
	expectEq(t, tm.PlainString(), "X\n1\nABC")
	expect(t, !cellAt(tm, point.Active.At(0, 2)).Row.Wrap())
}

// zig: terminal/Terminal.zig: Terminal: insertLines multi-codepoint graphemes
func TestInsertLinesMultiCodepointGraphemes(t *testing.T) {
	tm := newTerm(t, 5, 5)
	// Disable grapheme clustering
	tm.Modes.Set(mode.GraphemeCluster, true)
	tm.str("ABC")
	tm.CarriageReturn()
	tm.Linefeed()
	// This is: 👨‍👩‍👧 (which may or may not render correctly)
	tm.put(0x1F468)
	tm.put(0x200D)
	tm.put(0x1F469)
	tm.put(0x200D)
	tm.put(0x1F467)
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("GHI")
	tm.SetCursorPos(2, 2)
	tm.InsertLines(1)
	expectEq(t, tm.PlainString(), "ABC\n\n👨‍👩‍👧\nGHI")
}

// zig: terminal/Terminal.zig: Terminal: insertLines left/right scroll region
func TestInsertLinesLeftRightScrollRegion(t *testing.T) {
	tm := newTerm(t, 10, 10)
	tm.str("ABC123")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("DEF456")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("GHI789")
	tm.Region.Left = 1
	tm.Region.Right = 3
	tm.SetCursorPos(2, 2)
	tm.Screen().Pages.ClearDirty()
	tm.InsertLines(1)
	expect(t, !isDirty(tm, point.Active.At(0, 0)))
	expect(t, isDirty(tm, point.Active.At(0, 1)))
	expect(t, isDirty(tm, point.Active.At(0, 2)))
	expect(t, isDirty(tm, point.Active.At(0, 3)))
	expectEq(t, tm.PlainString(), "ABC123\nD   56\nGEF489\n HI7")
}

// zig: terminal/Terminal.zig: Terminal: scrollUp moves hyperlink
func TestScrollUpMovesHyperlink(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.str("ABC")
	tm.CarriageReturn()
	tm.Linefeed()
	noErr(t, tm.Screen().StartHyperlink("http://example.com", "", false))
	tm.str("DEF")
	tm.Screen().EndHyperlink()
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("GHI")
	tm.SetCursorPos(2, 2)
	tm.ScrollUp(1)
	expectEq(t, tm.PlainString(), "DEF\nGHI")
	for x := range 3 {
		lc := cellAt(tm, point.Viewport.At(x, 0))
		expect(t, lc.Row.Hyperlink())
		expect(t, lc.Cell.Hyperlink())
		expectEq(t, linkOf(lc), 1)
		expectEq(t, lc.Node.Page().Hyperlinks.Count(), 1)
	}
	for x := range 3 {
		lc := cellAt(tm, point.Viewport.At(x, 1))
		expect(t, !lc.Row.Hyperlink())
		expect(t, !lc.Cell.Hyperlink())
		expectEq(t, linkOf(lc), 0)
	}
}

// zig: terminal/Terminal.zig: Terminal: scrollUp clears hyperlink
func TestScrollUpClearsHyperlink(t *testing.T) {
	tm := newTerm(t, 5, 5)
	noErr(t, tm.Screen().StartHyperlink("http://example.com", "", false))
	tm.str("ABC")
	tm.Screen().EndHyperlink()
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("DEF")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("GHI")
	tm.SetCursorPos(2, 2)
	tm.ScrollUp(1)
	expectEq(t, tm.PlainString(), "DEF\nGHI")
	for x := range 3 {
		lc := cellAt(tm, point.Viewport.At(x, 0))
		expect(t, !lc.Row.Hyperlink())
		expect(t, !lc.Cell.Hyperlink())
		expectEq(t, linkOf(lc), 0)
	}
}

// zig: terminal/Terminal.zig: Terminal: scrollUp top/bottom scroll region
func TestScrollUpTopBottomScrollRegion(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.str("ABC")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("DEF")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("GHI")
	tm.SetTopAndBottomMargin(2, 3)
	tm.SetCursorPos(1, 1)
	tm.Screen().Pages.ClearDirty()
	tm.ScrollUp(1)
	// This is dirty because the cursor moves from this row
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expect(t, isDirty(tm, point.Active.At(0, 1)))
	expect(t, isDirty(tm, point.Active.At(0, 2)))
	expectEq(t, tm.PlainString(), "ABC\nGHI")
}

// zig: terminal/Terminal.zig: Terminal: scrollUp left/right scroll region
func TestScrollUpLeftRightScrollRegion(t *testing.T) {
	tm := newTerm(t, 10, 10)
	tm.str("ABC123")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("DEF456")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("GHI789")
	tm.Region.Left = 1
	tm.Region.Right = 3
	tm.SetCursorPos(2, 2)
	cursor := *tm.cursor()
	tm.Screen().Pages.ClearDirty()
	tm.ScrollUp(1)
	expectEq(t, tm.cursor().X, cursor.X)
	expectEq(t, tm.cursor().Y, cursor.Y)
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expect(t, isDirty(tm, point.Active.At(0, 1)))
	expect(t, isDirty(tm, point.Active.At(0, 2)))
	expectEq(t, tm.PlainString(), "AEF423\nDHI756\nG   89")
}

// zig: terminal/Terminal.zig: Terminal: scrollUp left/right scroll region hyperlink
func TestScrollUpLeftRightScrollRegionHyperlink(t *testing.T) {
	tm := newTerm(t, 10, 10)
	tm.str("ABC123")
	tm.CarriageReturn()
	tm.Linefeed()
	noErr(t, tm.Screen().StartHyperlink("http://example.com", "", false))
	tm.str("DEF456")
	tm.Screen().EndHyperlink()
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("GHI789")
	tm.Region.Left = 1
	tm.Region.Right = 3
	tm.SetCursorPos(2, 2)
	tm.ScrollUp(1)
	expectEq(t, tm.PlainString(), "AEF423\nDHI756\nG   89")
	// First row gets some hyperlinks
	{
		for x := range 1 {
			lc := cellAt(tm, point.Viewport.At(x, 0))
			expect(t, !lc.Cell.Hyperlink())
			expectEq(t, linkOf(lc), 0)
		}
		for x := 1; x < 4; x++ {
			lc := cellAt(tm, point.Viewport.At(x, 0))
			expect(t, lc.Row.Hyperlink())
			expect(t, lc.Cell.Hyperlink())
			expectEq(t, linkOf(lc), 1)
			expectEq(t, lc.Node.Page().Hyperlinks.Count(), 1)
		}
		for x := 4; x < 6; x++ {
			lc := cellAt(tm, point.Viewport.At(x, 0))
			expect(t, !lc.Cell.Hyperlink())
			expectEq(t, linkOf(lc), 0)
		}
	}
	// Second row preserves hyperlink where we didn't scroll
	{
		for x := range 1 {
			lc := cellAt(tm, point.Viewport.At(x, 1))
			expect(t, lc.Row.Hyperlink())
			expect(t, lc.Cell.Hyperlink())
			expectEq(t, linkOf(lc), 1)
			expectEq(t, lc.Node.Page().Hyperlinks.Count(), 1)
		}
		for x := 1; x < 4; x++ {
			lc := cellAt(tm, point.Viewport.At(x, 1))
			expect(t, !lc.Cell.Hyperlink())
			expectEq(t, linkOf(lc), 0)
		}
		for x := 4; x < 6; x++ {
			lc := cellAt(tm, point.Viewport.At(x, 1))
			expect(t, lc.Row.Hyperlink())
			expect(t, lc.Cell.Hyperlink())
			expectEq(t, linkOf(lc), 1)
			expectEq(t, lc.Node.Page().Hyperlinks.Count(), 1)
		}
	}
}

// zig: terminal/Terminal.zig: Terminal: scrollUp preserves pending wrap
func TestScrollUpPreservesPendingWrap(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.SetCursorPos(1, 5)
	tm.put('A')
	tm.SetCursorPos(2, 5)
	tm.put('B')
	tm.SetCursorPos(3, 5)
	tm.put('C')
	tm.ScrollUp(1)
	tm.put('X')
	expectEq(t, tm.PlainString(), "    B\n    C\n\nX")
}

// zig: terminal/Terminal.zig: Terminal: scrollUp full top/bottom region
func TestScrollUpFullTopBottomRegion(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.str("top")
	tm.SetCursorPos(5, 1)
	tm.str("ABCDE")
	tm.SetTopAndBottomMargin(2, 5)
	tm.Screen().Pages.ClearDirty()
	tm.ScrollUp(4)
	// This is dirty because the cursor moves from this row
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expect(t, isDirty(tm, point.Active.At(0, 1)))
	expectEq(t, tm.PlainString(), "top")
}

// zig: terminal/Terminal.zig: Terminal: scrollUp full top/bottomleft/right scroll region
func TestScrollUpFullTopBottomleftRightScrollRegion(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.str("top")
	tm.SetCursorPos(5, 1)
	tm.str("ABCDE")
	tm.Modes.Set(mode.EnableLeftAndRightMargin, true)
	tm.SetTopAndBottomMargin(2, 5)
	tm.SetLeftAndRightMargin(2, 4)
	tm.Screen().Pages.ClearDirty()
	tm.ScrollUp(4)
	// This is dirty because the cursor moves from this row
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	for y := 1; y < 5; y++ {
		expect(t, isDirty(tm, point.Active.At(0, y)))
	}
	expectEq(t, tm.PlainString(), "top\n\n\n\nA   E")
}

// zig: terminal/Terminal.zig: Terminal: scrollUp creates scrollback in primary screen
func TestScrollUpCreatesScrollbackInPrimaryScreen(t *testing.T) {
	// When in primary screen with full-width scroll region at top,
	// scrollUp (CSI S) should push lines into scrollback like xterm.
	tm := newTermScrollback(t, 5, 5, 10)
	// Fill the screen with content
	tm.str("AAAAA")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("BBBBB")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("CCCCC")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("DDDDD")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("EEEEE")
	tm.Screen().Pages.ClearDirty()
	// Scroll up by 1, which should push "AAAAA" into scrollback
	tm.ScrollUp(1)
	// The cursor row (new empty row) should be dirty
	expect(t, tm.cursor().Row().Dirty())
	// The active screen should now show BBBBB through EEEEE plus one blank line
	expectEq(t, tm.PlainString(), "BBBBB\nCCCCC\nDDDDD\nEEEEE")
	// Now scroll to the top to see scrollback - AAAAA should be there
	tm.Screen().ScrollTop()
	{
		// Should see AAAAA in scrollback
		expectEq(t, tm.PlainString(), "AAAAA\nBBBBB\nCCCCC\nDDDDD\nEEEEE")
	}
}

// zig: terminal/Terminal.zig: Terminal: scrollUp with max_scrollback_bytes zero
func TestScrollUpWithMaxScrollbackBytesZero(t *testing.T) {
	// When max_scrollback_bytes is 0, scrollUp should still work but not retain history
	tm := newTermScrollback(t, 5, 5, 0)
	tm.str("AAAAA")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("BBBBB")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("CCCCC")
	tm.ScrollUp(1)
	// Active screen should show scrolled content
	expectEq(t, tm.PlainString(), "BBBBB\nCCCCC")
	// Scroll to top - should be same as active since no scrollback
	tm.Screen().ScrollTop()
	expectEq(t, tm.PlainString(), "BBBBB\nCCCCC")
}

// zig: terminal/Terminal.zig: Terminal: scrollDown simple
func TestScrollDownSimple(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.str("ABC")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("DEF")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("GHI")
	tm.SetCursorPos(2, 2)
	cursor := *tm.cursor()
	tm.Screen().Pages.ClearDirty()
	tm.ScrollDown(1)
	expectEq(t, tm.cursor().X, cursor.X)
	expectEq(t, tm.cursor().Y, cursor.Y)
	for y := range 5 {
		expect(t, isDirty(tm, point.Active.At(0, y)))
	}
	expectEq(t, tm.PlainString(), "\nABC\nDEF\nGHI")
}

// zig: terminal/Terminal.zig: Terminal: scrollDown hyperlink moves
func TestScrollDownHyperlinkMoves(t *testing.T) {
	tm := newTerm(t, 5, 5)
	noErr(t, tm.Screen().StartHyperlink("http://example.com", "", false))
	tm.str("ABC")
	tm.Screen().EndHyperlink()
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("DEF")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("GHI")
	tm.SetCursorPos(2, 2)
	tm.ScrollDown(1)
	expectEq(t, tm.PlainString(), "\nABC\nDEF\nGHI")
	for x := range 3 {
		lc := cellAt(tm, point.Viewport.At(x, 1))
		expect(t, lc.Row.Hyperlink())
		expect(t, lc.Cell.Hyperlink())
		expectEq(t, linkOf(lc), 1)
		expectEq(t, lc.Node.Page().Hyperlinks.Count(), 1)
	}
	for x := range 3 {
		lc := cellAt(tm, point.Viewport.At(x, 0))
		expect(t, !lc.Row.Hyperlink())
		expect(t, !lc.Cell.Hyperlink())
		expectEq(t, linkOf(lc), 0)
	}
}

// zig: terminal/Terminal.zig: Terminal: scrollDown outside of scroll region
func TestScrollDownOutsideOfScrollRegion(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.str("ABC")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("DEF")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("GHI")
	tm.SetTopAndBottomMargin(3, 4)
	tm.SetCursorPos(2, 2)
	cursor := *tm.cursor()
	tm.Screen().Pages.ClearDirty()
	tm.ScrollDown(1)
	expectEq(t, tm.cursor().X, cursor.X)
	expectEq(t, tm.cursor().Y, cursor.Y)
	expect(t, !isDirty(tm, point.Active.At(0, 0)))
	// This is dirty because the cursor moves from this row
	expect(t, isDirty(tm, point.Active.At(0, 1)))
	expect(t, isDirty(tm, point.Active.At(0, 2)))
	expect(t, isDirty(tm, point.Active.At(0, 3)))
	expectEq(t, tm.PlainString(), "ABC\nDEF\n\nGHI")
}

// zig: terminal/Terminal.zig: Terminal: scrollDown left/right scroll region
func TestScrollDownLeftRightScrollRegion(t *testing.T) {
	tm := newTerm(t, 10, 10)
	tm.str("ABC123")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("DEF456")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("GHI789")
	tm.Region.Left = 1
	tm.Region.Right = 3
	tm.SetCursorPos(2, 2)
	cursor := *tm.cursor()
	tm.Screen().Pages.ClearDirty()
	tm.ScrollDown(1)
	expectEq(t, tm.cursor().X, cursor.X)
	expectEq(t, tm.cursor().Y, cursor.Y)
	for y := range 4 {
		expect(t, isDirty(tm, point.Active.At(0, y)))
	}
	expectEq(t, tm.PlainString(), "A   23\nDBC156\nGEF489\n HI7")
}

// zig: terminal/Terminal.zig: Terminal: scrollDown left/right scroll region hyperlink
func TestScrollDownLeftRightScrollRegionHyperlink(t *testing.T) {
	tm := newTerm(t, 10, 10)
	noErr(t, tm.Screen().StartHyperlink("http://example.com", "", false))
	tm.str("ABC123")
	tm.Screen().EndHyperlink()
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("DEF456")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("GHI789")
	tm.Region.Left = 1
	tm.Region.Right = 3
	tm.SetCursorPos(2, 2)
	tm.ScrollDown(1)
	expectEq(t, tm.PlainString(), "A   23\nDBC156\nGEF489\n HI7")
	// First row preserves hyperlink where we didn't scroll
	{
		for x := range 1 {
			lc := cellAt(tm, point.Viewport.At(x, 0))
			expect(t, lc.Row.Hyperlink())
			expect(t, lc.Cell.Hyperlink())
			expectEq(t, linkOf(lc), 1)
			expectEq(t, lc.Node.Page().Hyperlinks.Count(), 1)
		}
		for x := 1; x < 4; x++ {
			lc := cellAt(tm, point.Viewport.At(x, 0))
			expect(t, !lc.Cell.Hyperlink())
			expectEq(t, linkOf(lc), 0)
		}
		for x := 4; x < 6; x++ {
			lc := cellAt(tm, point.Viewport.At(x, 0))
			expect(t, lc.Row.Hyperlink())
			expect(t, lc.Cell.Hyperlink())
			expectEq(t, linkOf(lc), 1)
			expectEq(t, lc.Node.Page().Hyperlinks.Count(), 1)
		}
	}
	// Second row gets some hyperlinks
	{
		for x := range 1 {
			lc := cellAt(tm, point.Viewport.At(x, 1))
			expect(t, !lc.Cell.Hyperlink())
			expectEq(t, linkOf(lc), 0)
		}
		for x := 1; x < 4; x++ {
			lc := cellAt(tm, point.Viewport.At(x, 1))
			expect(t, lc.Row.Hyperlink())
			expect(t, lc.Cell.Hyperlink())
			expectEq(t, linkOf(lc), 1)
			expectEq(t, lc.Node.Page().Hyperlinks.Count(), 1)
		}
		for x := 4; x < 6; x++ {
			lc := cellAt(tm, point.Viewport.At(x, 1))
			expect(t, !lc.Cell.Hyperlink())
			expectEq(t, linkOf(lc), 0)
		}
	}
}

// zig: terminal/Terminal.zig: Terminal: scrollDown outside of left/right scroll region
func TestScrollDownOutsideOfLeftRightScrollRegion(t *testing.T) {
	tm := newTerm(t, 10, 10)
	tm.str("ABC123")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("DEF456")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("GHI789")
	tm.Region.Left = 1
	tm.Region.Right = 3
	tm.SetCursorPos(1, 1)
	cursor := *tm.cursor()
	tm.Screen().Pages.ClearDirty()
	tm.ScrollDown(1)
	expectEq(t, tm.cursor().X, cursor.X)
	expectEq(t, tm.cursor().Y, cursor.Y)
	for y := range 4 {
		expect(t, isDirty(tm, point.Active.At(0, y)))
	}
	expectEq(t, tm.PlainString(), "A   23\nDBC156\nGEF489\n HI7")
}

// zig: terminal/Terminal.zig: Terminal: scrollDown preserves pending wrap
func TestScrollDownPreservesPendingWrap(t *testing.T) {
	tm := newTerm(t, 5, 10)
	tm.SetCursorPos(1, 5)
	tm.put('A')
	tm.SetCursorPos(2, 5)
	tm.put('B')
	tm.SetCursorPos(3, 5)
	tm.put('C')
	tm.ScrollDown(1)
	tm.put('X')
	expectEq(t, tm.PlainString(), "\n    A\n    B\nX   C")
}

// zig: terminal/Terminal.zig: Terminal: reverseIndex
func TestReverseIndex(t *testing.T) {
	tm := newTerm(t, 2, 5)
	// Initial value
	tm.put('A')
	tm.CarriageReturn()
	tm.Linefeed()
	tm.put('B')
	tm.CarriageReturn()
	tm.Linefeed()
	tm.put('C')
	tm.ReverseIndex()
	tm.put('D')
	tm.CarriageReturn()
	tm.Linefeed()
	tm.CarriageReturn()
	tm.Linefeed()
	expectEq(t, tm.PlainString(), "A\nBD\nC")
}

// zig: terminal/Terminal.zig: Terminal: reverseIndex from the top
func TestReverseIndexFromTheTop(t *testing.T) {
	tm := newTerm(t, 2, 5)
	tm.put('A')
	tm.CarriageReturn()
	tm.Linefeed()
	tm.put('B')
	tm.CarriageReturn()
	tm.Linefeed()
	tm.CarriageReturn()
	tm.Linefeed()
	tm.SetCursorPos(1, 1)
	tm.ReverseIndex()
	tm.put('D')
	tm.CarriageReturn()
	tm.Linefeed()
	tm.SetCursorPos(1, 1)
	tm.ReverseIndex()
	tm.put('E')
	tm.CarriageReturn()
	tm.Linefeed()
	expectEq(t, tm.PlainString(), "E\nD\nA\nB")
}

// zig: terminal/Terminal.zig: Terminal: reverseIndex top of scrolling region
func TestReverseIndexTopOfScrollingRegion(t *testing.T) {
	tm := newTerm(t, 2, 10)
	// Initial value
	tm.SetCursorPos(2, 1)
	tm.put('A')
	tm.CarriageReturn()
	tm.Linefeed()
	tm.put('B')
	tm.CarriageReturn()
	tm.Linefeed()
	tm.put('C')
	tm.CarriageReturn()
	tm.Linefeed()
	tm.put('D')
	tm.CarriageReturn()
	tm.Linefeed()
	// Set our scroll region
	tm.SetTopAndBottomMargin(2, 5)
	tm.SetCursorPos(2, 1)
	tm.ReverseIndex()
	tm.put('X')
	expectEq(t, tm.PlainString(), "\nX\nA\nB\nC")
}

// zig: terminal/Terminal.zig: Terminal: reverseIndex top of screen
func TestReverseIndexTopOfScreen(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.put('A')
	tm.SetCursorPos(2, 1)
	tm.put('B')
	tm.SetCursorPos(3, 1)
	tm.put('C')
	tm.SetCursorPos(1, 1)
	tm.ReverseIndex()
	tm.put('X')
	expectEq(t, tm.PlainString(), "X\nA\nB\nC")
}

// zig: terminal/Terminal.zig: Terminal: reverseIndex not top of screen
func TestReverseIndexNotTopOfScreen(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.put('A')
	tm.SetCursorPos(2, 1)
	tm.put('B')
	tm.SetCursorPos(3, 1)
	tm.put('C')
	tm.SetCursorPos(2, 1)
	tm.ReverseIndex()
	tm.put('X')
	expectEq(t, tm.PlainString(), "X\nB\nC")
}

// zig: terminal/Terminal.zig: Terminal: index
func TestIndex(t *testing.T) {
	tm := newTerm(t, 2, 5)
	tm.Index()
	tm.put('A')
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expect(t, isDirty(tm, point.Active.At(0, 1)))
	expectEq(t, tm.PlainString(), "\nA")
}

// zig: terminal/Terminal.zig: Terminal: index from the bottom
func TestIndexFromTheBottom(t *testing.T) {
	tm := newTerm(t, 2, 5)
	tm.SetCursorPos(5, 1)
	tm.put('A')
	tm.CursorLeft(1)
	tm.Screen().Pages.ClearDirty()
	tm.Index()
	tm.put('B')
	expect(t, isDirty(tm, point.Active.At(0, 3)))
	expect(t, isDirty(tm, point.Active.At(0, 4)))
	expectEq(t, tm.PlainString(), "\n\n\nA\nB")
}

// zig: terminal/Terminal.zig: Terminal: index scrolling with hyperlink
func TestIndexScrollingWithHyperlink(t *testing.T) {
	tm := newTerm(t, 2, 5)
	tm.SetCursorPos(5, 1)
	noErr(t, tm.Screen().StartHyperlink("http://example.com", "", false))
	tm.put('A')
	tm.Screen().EndHyperlink()
	tm.CursorLeft(1)
	tm.Index()
	tm.put('B')
	expectEq(t, tm.PlainString(), "\n\n\nA\nB")
	{
		lc := cellAt(tm, point.Viewport.At(0, 3))
		expect(t, lc.Row.Hyperlink())
		expect(t, lc.Cell.Hyperlink())
		expectEq(t, linkOf(lc), 1)
	}
	{
		lc := cellAt(tm, point.Viewport.At(0, 4))
		expect(t, !lc.Row.Hyperlink())
		expect(t, !lc.Cell.Hyperlink())
		expectEq(t, linkOf(lc), 0)
	}
}

// zig: terminal/Terminal.zig: Terminal: index outside of scrolling region
func TestIndexOutsideOfScrollingRegion(t *testing.T) {
	tm := newTerm(t, 2, 5)
	expectEq(t, tm.cursor().Y, 0)
	tm.SetTopAndBottomMargin(2, 5)
	tm.Index()
	expectEq(t, tm.cursor().Y, 1)
}

// zig: terminal/Terminal.zig: Terminal: index from the bottom outside of scroll region
func TestIndexFromTheBottomOutsideOfScrollRegion(t *testing.T) {
	tm := newTerm(t, 2, 5)
	tm.SetTopAndBottomMargin(1, 2)
	tm.SetCursorPos(5, 1)
	tm.put('A')
	tm.Screen().Pages.ClearDirty()
	tm.Index()
	tm.put('B')
	expect(t, isDirty(tm, point.Active.At(0, 4)))
	expectEq(t, tm.PlainString(), "\n\n\n\nAB")
}

// zig: terminal/Terminal.zig: Terminal: index no scroll region, top of screen
func TestIndexNoScrollRegionTopOfScreen(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.put('A')
	tm.Screen().Pages.ClearDirty()
	tm.Index()
	tm.put('X')
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expect(t, isDirty(tm, point.Active.At(0, 1)))
	expectEq(t, tm.PlainString(), "A\n X")
}

// zig: terminal/Terminal.zig: Terminal: index bottom of primary screen
func TestIndexBottomOfPrimaryScreen(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.SetCursorPos(5, 1)
	tm.put('A')
	tm.Screen().Pages.ClearDirty()
	tm.Index()
	tm.put('X')
	expect(t, isDirty(tm, point.Active.At(0, 3)))
	expect(t, isDirty(tm, point.Active.At(0, 4)))
	expectEq(t, tm.PlainString(), "\n\n\nA\n X")
}

// zig: terminal/Terminal.zig: Terminal: index bottom of primary screen background sgr
func TestIndexBottomOfPrimaryScreenBackgroundSgr(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.SetCursorPos(5, 1)
	tm.put('A')
	noErr(t, tm.SetAttribute(sgr.Attribute{Kind: sgr.DirectColorBg, RGB: color.RGB{R: 0xFF, G: 0, B: 0}}))
	tm.Index()
	{
		expectEq(t, tm.PlainString(), "\n\n\nA")
		for x := range 5 {
			lc := cellAt(tm, point.Active.At(x, 4))
			expectEq(t, lc.Cell.ContentTag(), page.ContentBgRGB)
			expectEq(t, rgbOf(lc.Cell), color.RGB{R: 0xFF, G: 0, B: 0})
		}
	}
}

// zig: terminal/Terminal.zig: Terminal: index inside scroll region
func TestIndexInsideScrollRegion(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.SetTopAndBottomMargin(1, 3)
	tm.put('A')
	tm.Screen().Pages.ClearDirty()
	tm.Index()
	tm.put('X')
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expect(t, isDirty(tm, point.Active.At(0, 1)))
	expectEq(t, tm.PlainString(), "A\n X")
}

// zig: terminal/Terminal.zig: Terminal: index bottom of scroll region with hyperlinks
func TestIndexBottomOfScrollRegionWithHyperlinks(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.SetTopAndBottomMargin(1, 2)
	tm.put('A')
	tm.Index()
	tm.CarriageReturn()
	noErr(t, tm.Screen().StartHyperlink("http://example.com", "", false))
	tm.put('B')
	tm.Screen().EndHyperlink()
	tm.Index()
	tm.CarriageReturn()
	tm.put('C')
	expectEq(t, tm.PlainString(), "B\nC")
	{
		lc := cellAt(tm, point.Viewport.At(0, 0))
		expect(t, lc.Row.Hyperlink())
		expect(t, lc.Cell.Hyperlink())
		expectEq(t, linkOf(lc), 1)
	}
	{
		lc := cellAt(tm, point.Viewport.At(0, 1))
		expect(t, !lc.Row.Hyperlink())
		expect(t, !lc.Cell.Hyperlink())
		expectEq(t, linkOf(lc), 0)
	}
}

// zig: terminal/Terminal.zig: Terminal: index bottom of scroll region clear hyperlinks
func TestIndexBottomOfScrollRegionClearHyperlinks(t *testing.T) {
	tm := newTermScrollback(t, 5, 5, 0)
	tm.SetTopAndBottomMargin(2, 3)
	tm.SetCursorPos(2, 1)
	noErr(t, tm.Screen().StartHyperlink("http://example.com", "", false))
	tm.put('A')
	tm.Screen().EndHyperlink()
	tm.Index()
	tm.CarriageReturn()
	tm.put('B')
	tm.Index()
	tm.CarriageReturn()
	tm.put('C')
	expectEq(t, tm.PlainString(), "\nB\nC")
	for y := 1; y < 3; y++ {
		lc := cellAt(tm, point.Viewport.At(0, y))
		expect(t, !lc.Row.Hyperlink())
		expect(t, !lc.Cell.Hyperlink())
		expectEq(t, linkOf(lc), 0)
		expectEq(t, lc.Node.Page().Hyperlinks.Count(), 0)
	}
}

// zig: terminal/Terminal.zig: Terminal: index bottom of scroll region with background SGR
func TestIndexBottomOfScrollRegionWithBackgroundSGR(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.SetTopAndBottomMargin(1, 3)
	tm.SetCursorPos(4, 1)
	tm.put('B')
	tm.SetCursorPos(3, 1)
	tm.put('A')
	noErr(t, tm.SetAttribute(sgr.Attribute{Kind: sgr.DirectColorBg, RGB: color.RGB{R: 0xFF, G: 0, B: 0}}))
	tm.Index()
	expectEq(t, tm.PlainString(), "\nA\n\nB")
	for x := range tm.Cols {
		lc := cellAt(tm, point.Active.At(x, 2))
		expectEq(t, lc.Cell.ContentTag(), page.ContentBgRGB)
		expectEq(t, rgbOf(lc.Cell), color.RGB{R: 0xFF, G: 0, B: 0})
	}
}

// zig: terminal/Terminal.zig: Terminal: index bottom of primary screen with scroll region
func TestIndexBottomOfPrimaryScreenWithScrollRegion(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.SetTopAndBottomMargin(1, 3)
	tm.SetCursorPos(3, 1)
	tm.put('A')
	tm.SetCursorPos(5, 1)
	tm.Screen().Pages.ClearDirty()
	tm.Index()
	tm.Index()
	tm.Index()
	tm.put('X')
	for y := range 4 {
		expect(t, !isDirty(tm, point.Active.At(0, y)))
	}
	expect(t, isDirty(tm, point.Active.At(0, 4)))
	expectEq(t, tm.PlainString(), "\n\nA\n\nX")
}

// zig: terminal/Terminal.zig: Terminal: index bottom of scroll region creates scrollback
func TestIndexBottomOfScrollRegionCreatesScrollback(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.SetTopAndBottomMargin(1, 3)
	tm.str("1\n2\n3")
	tm.SetCursorPos(4, 1)
	tm.put('X')
	tm.SetCursorPos(3, 1)
	tm.Index()
	tm.put('Y')
	expectEq(t, dump(tm, point.Viewport, false), "2\n3\nY\nX")
	expectEq(t, dump(tm, point.Screen, false), "1\n2\n3\nY\nX")
}

// zig: terminal/Terminal.zig: Terminal: index bottom of scroll region no scrollback
func TestIndexBottomOfScrollRegionNoScrollback(t *testing.T) {
	tm := newTermScrollback(t, 5, 5, 0)
	tm.SetTopAndBottomMargin(1, 3)
	tm.SetCursorPos(4, 1)
	tm.put('B')
	tm.SetCursorPos(3, 1)
	tm.put('A')
	tm.Screen().Pages.ClearDirty()
	tm.Index()
	tm.put('X')
	expectEq(t, tm.PlainString(), "\nA\n X\nB")
}

// zig: terminal/Terminal.zig: Terminal: index bottom of scroll region blank line preserves SGR
func TestIndexBottomOfScrollRegionBlankLinePreservesSGR(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.SetTopAndBottomMargin(1, 3)
	tm.str("1\n2\n3")
	tm.SetCursorPos(4, 1)
	tm.put('X')
	tm.SetCursorPos(3, 1)
	noErr(t, tm.SetAttribute(sgr.Attribute{Kind: sgr.DirectColorBg, RGB: color.RGB{R: 0xFF, G: 0, B: 0}}))
	tm.Index()
	expectEq(t, dump(tm, point.Viewport, false), "2\n3\n\nX")
	expectEq(t, dump(tm, point.Screen, false), "1\n2\n3\n\nX")
	for x := range tm.Cols {
		lc := cellAt(tm, point.Active.At(x, 2))
		expectEq(t, lc.Cell.ContentTag(), page.ContentBgRGB)
		expectEq(t, rgbOf(lc.Cell), color.RGB{R: 0xFF, G: 0, B: 0})
	}
}

// zig: terminal/Terminal.zig: Terminal: index bottom of alt screen full region
func TestIndexBottomOfAltScreenFullRegion(t *testing.T) {
	tm := newTerm(t, 5, 3)
	tm.SwitchScreenMode(Switch1049, true)
	tm.str("A\nB\nC")
	tm.Index()
	tm.CarriageReturn()
	tm.put('D')
	// Content scrolled up and the scrolled-out row is discarded, NOT
	// moved into scrollback (the alt screen has none).
	expectEq(t, tm.PlainString(), "B\nC\nD")
	expectEq(t, dump(tm, point.Screen, false), "B\nC\nD")
	// Primary screen is untouched.
	tm.SwitchScreenMode(Switch1049, false)
	expectEq(t, tm.PlainString(), "")
}

// zig: terminal/Terminal.zig: Terminal: index bottom of alt screen top region
func TestIndexBottomOfAltScreenTopRegion(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.SwitchScreenMode(Switch1049, true)
	tm.str("1\n2\n3\n4\n5")
	// Region at the top of the screen, excluding the last row. On the
	// alt screen this must NOT create scrollback.
	tm.SetTopAndBottomMargin(1, 4)
	tm.SetCursorPos(4, 1)
	tm.Index()
	tm.put('X')
	expectEq(t, tm.PlainString(), "2\n3\n4\nX\n5")
	expectEq(t, dump(tm, point.Screen, false), "2\n3\n4\nX\n5")
}

// zig: terminal/Terminal.zig: Terminal: scrollUp top region no scrollback
func TestScrollUpTopRegionNoScrollback(t *testing.T) {
	tm := newTermScrollback(t, 5, 5, 0)
	tm.str("A\nB\nC\nD\nE")
	tm.SetTopAndBottomMargin(1, 3)
	tm.ScrollUp(1)
	// The region scrolled and the scrolled-out row is discarded.
	expectEq(t, tm.PlainString(), "B\nC\n\nD\nE")
	expectEq(t, dump(tm, point.Screen, false), "B\nC\n\nD\nE")
}

// zig: terminal/Terminal.zig: Terminal: deleteLines simple
func TestDeleteLinesSimple(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.str("ABC")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("DEF")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("GHI")
	tm.SetCursorPos(2, 2)
	node := tm.cursor().Pin.Node
	serial := node.Serial()
	tm.Screen().Pages.ClearDirty()
	tm.DeleteLines(1)
	expect(t, !tm.Screen().Pages.NodeIsValid(node, serial))
	expect(t, !isDirty(tm, point.Active.At(0, 0)))
	expect(t, isDirty(tm, point.Active.At(0, 1)))
	expect(t, isDirty(tm, point.Active.At(0, 2)))
	expect(t, isDirty(tm, point.Active.At(0, 3)))
	expectEq(t, tm.PlainString(), "ABC\nGHI")
}

// zig: terminal/Terminal.zig: Terminal: deleteLines colors with bg color
func TestDeleteLinesColorsWithBgColor(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.str("ABC")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("DEF")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("GHI")
	tm.SetCursorPos(2, 2)
	noErr(t, tm.SetAttribute(sgr.Attribute{Kind: sgr.DirectColorBg, RGB: color.RGB{R: 0xFF, G: 0, B: 0}}))
	tm.DeleteLines(1)
	expectEq(t, tm.PlainString(), "ABC\nGHI")
	for x := range tm.Cols {
		lc := cellAt(tm, point.Active.At(x, 4))
		expectEq(t, lc.Cell.ContentTag(), page.ContentBgRGB)
		expectEq(t, rgbOf(lc.Cell), color.RGB{R: 0xFF, G: 0, B: 0})
	}
}

// zig: terminal/Terminal.zig: Terminal: deleteLines across page boundary marks all shifted rows dirty
func TestDeleteLinesAcrossPageBoundaryMarksAllShiftedRowsDirty(t *testing.T) {
	tm := newTermScrollback(t, 10, 5, 1024)
	first_page := tm.Screen().Pages.First()
	first_page_nrows := first_page.Capacity().Rows
	// Fill up the first page minus 3 rows
	for range first_page_nrows - 3 {
		tm.Linefeed()
	}
	// Add content that will cross a page boundary
	tm.str("1AAAA")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("2BBBB")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("3CCCC")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("4DDDD")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("5EEEE")
	// Verify we now have a second page
	second_page := first_page.Next()
	first_serial := first_page.Serial()
	second_serial := second_page.Serial()
	tm.SetCursorPos(1, 1)
	tm.Screen().Pages.ClearDirty()
	tm.DeleteLines(1)
	expect(t, !tm.Screen().Pages.NodeIsValid(first_page, first_serial))
	expect(t, !tm.Screen().Pages.NodeIsValid(second_page, second_serial))
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expect(t, isDirty(tm, point.Active.At(0, 1)))
	expect(t, isDirty(tm, point.Active.At(0, 2)))
	expect(t, isDirty(tm, point.Active.At(0, 3)))
	expect(t, isDirty(tm, point.Active.At(0, 4)))
	expectEq(t, tm.PlainString(), "2BBBB\n3CCCC\n4DDDD\n5EEEE")
}

// zig: terminal/Terminal.zig: Terminal: deleteLines (legacy)
func TestDeleteLinesLegacy(t *testing.T) {
	tm := newTerm(t, 80, 80)
	// Initial value
	tm.put('A')
	tm.CarriageReturn()
	tm.Linefeed()
	tm.put('B')
	tm.CarriageReturn()
	tm.Linefeed()
	tm.put('C')
	tm.CarriageReturn()
	tm.Linefeed()
	tm.put('D')
	tm.CursorUp(2)
	tm.DeleteLines(1)
	tm.put('E')
	tm.CarriageReturn()
	tm.Linefeed()
	// We should be
	expectEq(t, tm.cursor().X, 0)
	expectEq(t, tm.cursor().Y, 2)
	expectEq(t, tm.PlainString(), "A\nE\nD")
}

// zig: terminal/Terminal.zig: Terminal: deleteLines with scroll region
func TestDeleteLinesWithScrollRegion(t *testing.T) {
	tm := newTerm(t, 80, 80)
	// Initial value
	tm.put('A')
	tm.CarriageReturn()
	tm.Linefeed()
	tm.put('B')
	tm.CarriageReturn()
	tm.Linefeed()
	tm.put('C')
	tm.CarriageReturn()
	tm.Linefeed()
	tm.put('D')
	tm.SetTopAndBottomMargin(1, 3)
	tm.SetCursorPos(1, 1)
	tm.Screen().Pages.ClearDirty()
	tm.DeleteLines(1)
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expect(t, isDirty(tm, point.Active.At(0, 1)))
	expect(t, isDirty(tm, point.Active.At(0, 2)))
	expect(t, !isDirty(tm, point.Active.At(0, 3)))
	tm.put('E')
	tm.CarriageReturn()
	tm.Linefeed()
	// We should be
	// try testing.expectEqual(@as(usize, 0), t.screens.active.cursor.X);
	// try testing.expectEqual(@as(usize, 2), t.screens.active.cursor.Y);
	expectEq(t, tm.PlainString(), "E\nC\n\nD")
}

// zig: terminal/Terminal.zig: Terminal: deleteLines with scroll region, large count
func TestDeleteLinesWithScrollRegionLargeCount(t *testing.T) {
	tm := newTerm(t, 80, 80)
	// Initial value
	tm.put('A')
	tm.CarriageReturn()
	tm.Linefeed()
	tm.put('B')
	tm.CarriageReturn()
	tm.Linefeed()
	tm.put('C')
	tm.CarriageReturn()
	tm.Linefeed()
	tm.put('D')
	tm.SetTopAndBottomMargin(1, 3)
	tm.SetCursorPos(1, 1)
	tm.Screen().Pages.ClearDirty()
	tm.DeleteLines(5)
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expect(t, isDirty(tm, point.Active.At(0, 1)))
	expect(t, isDirty(tm, point.Active.At(0, 2)))
	expect(t, !isDirty(tm, point.Active.At(0, 3)))
	tm.put('E')
	tm.CarriageReturn()
	tm.Linefeed()
	// We should be
	// try testing.expectEqual(@as(usize, 0), t.screens.active.cursor.X);
	// try testing.expectEqual(@as(usize, 2), t.screens.active.cursor.Y);
	expectEq(t, tm.PlainString(), "E\n\n\nD")
}

// zig: terminal/Terminal.zig: Terminal: deleteLines resets pending wrap
func TestDeleteLinesResetsPendingWrap(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.each("ABCDE")
	expect(t, tm.cursor().PendingWrap)
	tm.DeleteLines(1)
	expect(t, !tm.cursor().PendingWrap)
	tm.put('B')
	expectEq(t, tm.PlainString(), "B")
}

// zig: terminal/Terminal.zig: Terminal: deleteLines resets wrap
func TestDeleteLinesResetsWrap(t *testing.T) {
	tm := newTerm(t, 3, 3)
	tm.put('1')
	tm.CarriageReturn()
	tm.Linefeed()
	tm.each("ABCDEF")
	tm.SetTopAndBottomMargin(1, 2)
	tm.SetCursorPos(1, 1)
	tm.DeleteLines(1)
	tm.put('X')
	expectEq(t, tm.PlainString(), "XBC\n\nDEF")
	for y := range tm.Rows {
		expect(t, !cellAt(tm, point.Active.At(0, y)).Row.Wrap())
	}
}

// zig: terminal/Terminal.zig: Terminal: deleteLines left/right scroll region
func TestDeleteLinesLeftRightScrollRegion(t *testing.T) {
	tm := newTerm(t, 10, 10)
	tm.str("ABC123")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("DEF456")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("GHI789")
	tm.Region.Left = 1
	tm.Region.Right = 3
	tm.SetCursorPos(2, 2)
	tm.Screen().Pages.ClearDirty()
	tm.DeleteLines(1)
	expect(t, !isDirty(tm, point.Active.At(0, 0)))
	for y := 1; y < 3; y++ {
		expect(t, isDirty(tm, point.Active.At(0, y)))
	}
	expectEq(t, tm.PlainString(), "ABC123\nDHI756\nG   89")
}

// zig: terminal/Terminal.zig: Terminal: deleteLines left/right scroll region from top
func TestDeleteLinesLeftRightScrollRegionFromTop(t *testing.T) {
	tm := newTerm(t, 10, 10)
	tm.str("ABC123")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("DEF456")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("GHI789")
	tm.Region.Left = 1
	tm.Region.Right = 3
	tm.SetCursorPos(1, 2)
	tm.Screen().Pages.ClearDirty()
	tm.DeleteLines(1)
	for y := range 3 {
		expect(t, isDirty(tm, point.Active.At(0, y)))
	}
	expectEq(t, tm.PlainString(), "AEF423\nDHI756\nG   89")
}

// zig: terminal/Terminal.zig: Terminal: deleteLines left/right scroll region high count
func TestDeleteLinesLeftRightScrollRegionHighCount(t *testing.T) {
	tm := newTerm(t, 10, 10)
	tm.str("ABC123")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("DEF456")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("GHI789")
	tm.Region.Left = 1
	tm.Region.Right = 3
	tm.SetCursorPos(2, 2)
	tm.Screen().Pages.ClearDirty()
	tm.DeleteLines(100)
	expect(t, !isDirty(tm, point.Active.At(0, 0)))
	for y := 1; y < 3; y++ {
		expect(t, isDirty(tm, point.Active.At(0, y)))
	}
	expectEq(t, tm.PlainString(), "ABC123\nD   56\nG   89")
}

// zig: terminal/Terminal.zig: Terminal: deleteLines wide character spacer head
func TestDeleteLinesWideCharacterSpacerHead(t *testing.T) {
	tm := newTerm(t, 5, 3)
	// Initial value
	// +-----+
	// |AAAAA| < Wrapped
	// |BBBB*| < Wrapped     (continued)
	// |WWCCC| < Non-wrapped (continued)
	// +-----+
	// where * represents a spacer head cell
	// and WW is the wide character.
	tm.str("AAAAABBBB\U0001f600CCC")
	// Delete the top line
	// +-----+
	// |BBBB*| < Wrapped
	// |WWCCC| < Non-wrapped (continued)
	// |     | < Non-wrapped
	// +-----+
	// The wrapped rows move together, so the
	// spacer head and wrap are kept.
	tm.SetCursorPos(1, 1)
	tm.DeleteLines(1)
	{
		expectEq(t, tm.PlainString(), "BBBB\n\U0001f600CCC")
		expectEq(t, tm.PlainStringUnwrapped(), "BBBB\U0001f600CCC")
	}
}

// zig: terminal/Terminal.zig: Terminal: deleteLines wide characters split by left/right scroll region boundaries
func TestDeleteLinesWideCharactersSplitByLeftRightScrollRegionBoundaries(t *testing.T) {
	tm := newTerm(t, 5, 2)
	// Initial value
	// +-----+
	// |AAAAA|
	// |WWBWW|
	// +-----+
	// where WW represents a wide character
	tm.str("AAAAA\n\U0001f600B\U0001f600")
	tm.Region.Right = 3
	tm.Region.Left = 1
	// Delete the top line
	//   ###   <- scrolling region
	// +-----+
	// |A B A|
	// |     |
	// +-----+
	// The two wide chars, because they're
	// split by the edge of the scrolling
	// region, get removed.
	tm.SetCursorPos(1, 2)
	tm.DeleteLines(1)
	expectEq(t, tm.PlainString(), "A B A")
}

// zig: terminal/Terminal.zig: Terminal: deleteLines zero
func TestDeleteLinesZero(t *testing.T) {
	tm := newTerm(t, 2, 5)
	// This should do nothing
	tm.SetCursorPos(1, 1)
	tm.DeleteLines(0)
}

// zig: terminal/Terminal.zig: Terminal: insertBlanks no scroll region, fits
func TestInsertBlanksNoScrollRegionFits(t *testing.T) {
	tm := newTerm(t, 10, 10)
	tm.each("ABC")
	tm.SetCursorPos(1, 1)
	tm.Screen().Pages.ClearDirty()
	tm.InsertBlanks(2)
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expectEq(t, tm.PlainString(), "  ABC")
}

// zig: terminal/Terminal.zig: Terminal: insertBlanks inside left/right scroll region
func TestInsertBlanksInsideLeftRightScrollRegion(t *testing.T) {
	tm := newTerm(t, 10, 10)
	tm.Region.Left = 2
	tm.Region.Right = 4
	tm.SetCursorPos(1, 3)
	tm.each("ABC")
	tm.SetCursorPos(1, 3)
	tm.Screen().Pages.ClearDirty()
	tm.InsertBlanks(2)
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	tm.put('X')
	expectEq(t, tm.PlainString(), "  X A")
}

// zig: terminal/Terminal.zig: Terminal: insertBlanks outside left/right scroll region
func TestInsertBlanksOutsideLeftRightScrollRegion(t *testing.T) {
	tm := newTerm(t, 6, 10)
	tm.SetCursorPos(1, 4)
	tm.each("ABC")
	tm.Region.Left = 2
	tm.Region.Right = 4
	expect(t, tm.cursor().PendingWrap)
	tm.Screen().Pages.ClearDirty()
	tm.InsertBlanks(2)
	expect(t, !isDirty(tm, point.Active.At(0, 0)))
	expect(t, !tm.cursor().PendingWrap)
	tm.put('X')
	expectEq(t, tm.PlainString(), "   ABX")
}

// zig: terminal/Terminal.zig: Terminal: insertBlanks left/right scroll region large count
func TestInsertBlanksLeftRightScrollRegionLargeCount(t *testing.T) {
	tm := newTerm(t, 10, 10)
	tm.Modes.Set(mode.Origin, true)
	tm.Modes.Set(mode.EnableLeftAndRightMargin, true)
	tm.SetLeftAndRightMargin(3, 5)
	tm.SetCursorPos(1, 1)
	tm.Screen().Pages.ClearDirty()
	tm.InsertBlanks(140)
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	tm.put('X')
	expectEq(t, tm.PlainString(), "  X")
}

// zig: terminal/Terminal.zig: Terminal: deleteChars outside scroll region
func TestDeleteCharsOutsideScrollRegion(t *testing.T) {
	tm := newTerm(t, 6, 10)
	tm.str("ABC123")
	tm.Region.Left = 2
	tm.Region.Right = 4
	expect(t, tm.cursor().PendingWrap)
	tm.Screen().Pages.ClearDirty()
	tm.DeleteChars(2)
	expect(t, !isDirty(tm, point.Active.At(0, 0)))
	expect(t, tm.cursor().PendingWrap)
	expectEq(t, tm.PlainString(), "ABC123")
}

// zig: terminal/Terminal.zig: Terminal: deleteChars inside scroll region
func TestDeleteCharsInsideScrollRegion(t *testing.T) {
	tm := newTerm(t, 6, 10)
	tm.str("ABC123")
	tm.Region.Left = 2
	tm.Region.Right = 4
	tm.SetCursorPos(1, 4)
	tm.Screen().Pages.ClearDirty()
	tm.DeleteChars(1)
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expectEq(t, tm.PlainString(), "ABC2 3")
}

// zig: terminal/Terminal.zig: Terminal: insertColumns outside scrolling region
func TestInsertColumnsOutsideScrollingRegion(t *testing.T) {
	tm := newTerm(t, 8, 4)
	tm.str("abcdefg\nABCDEFG")
	tm.Modes.Set(mode.EnableLeftAndRightMargin, true)
	tm.SetLeftAndRightMargin(2, 5)
	tm.SetCursorPos(1, 1)
	tm.InsertColumns(10)
	tm.SetTopAndBottomMargin(3, 4)
	tm.SetCursorPos(1, 3)
	tm.InsertColumns(10)
	expectEq(t, tm.PlainString(), "abcdefg\nABCDEFG")
}

// zig: terminal/Terminal.zig: Terminal: forwardIndex scrolls whole screen at right edge
func TestForwardIndexScrollsWholeScreenAtRightEdge(t *testing.T) {
	tm := newTerm(t, 4, 2)
	tm.str("abcd")
	expect(t, tm.cursor().PendingWrap)
	tm.ForwardIndex()
	expect(t, !tm.cursor().PendingWrap)
	expectEq(t, tm.cursor().X, 3)
	expectEq(t, tm.PlainString(), "bcd")
}

// zig: terminal/Terminal.zig: Terminal: eraseDisplay scroll complete
func TestEraseDisplayScrollComplete(t *testing.T) {
	tm := newTerm(t, 10, 5)
	tm.put('A')
	tm.CarriageReturn()
	tm.Linefeed()
	tm.EraseDisplay(ansi.EraseDisplayScrollComplete, false)
	expectEq(t, tm.PlainString(), "")
}

// zig: terminal/Terminal.zig: Terminal: index in prompt mode marks new row as prompt continuation
func TestIndexInPromptModeMarksNewRowAsPromptContinuation(t *testing.T) {
	// This tests the Fish shell workaround: when in prompt mode and we get
	// a newline, assume the new row is a prompt continuation (since Fish
	// doesn't emit OSC133 k=s markers for continuation lines).
	tm := newTerm(t, 10, 5)
	// Start a prompt
	tm.SemanticPrompt(osc.SemanticPrompt{Action: osc.PromptStart})
	tm.each("hello")
	// Verify first row is marked as prompt
	expectEq(t, cellAt(tm, point.Active.At(0, 0)).Row.SemanticPrompt(), page.PromptPrimary)
	// Now do a linefeed while still in prompt mode
	tm.CarriageReturn()
	tm.Linefeed()
	// The new row should automatically be marked as prompt continuation
	expectEq(t, cellAt(tm, point.Active.At(0, 1)).Row.SemanticPrompt(), page.PromptContinuation)
	// The cursor semantic content should still be prompt
	expectEq(t, tm.cursor().SemanticContent, page.SemanticPromptContent)
}

// zig: terminal/Terminal.zig: Terminal: index in input mode does not mark new row as prompt
func TestIndexInInputModeDoesNotMarkNewRowAsPrompt(t *testing.T) {
	// Input mode should NOT trigger prompt continuation on newline
	// (only prompt mode does, not input mode)
	tm := newTerm(t, 10, 5)
	// Start a prompt then switch to input
	tm.SemanticPrompt(osc.SemanticPrompt{Action: osc.PromptStart})
	tm.each("$ ")
	tm.SemanticPrompt(osc.SemanticPrompt{Action: osc.EndPromptStartInput})
	tm.each("echo \\")
	// Linefeed while in input mode
	tm.CarriageReturn()
	tm.Linefeed()
	// The new row should be marked as prompt continuation
	expectEq(t, cellAt(tm, point.Active.At(0, 1)).Row.SemanticPrompt(), page.PromptContinuation)
	// Our cursor should still be in input
	expectEq(t, tm.cursor().SemanticContent, page.SemanticInput)
}

// zig: terminal/Terminal.zig: Terminal: index in output mode does not mark new row as prompt
func TestIndexInOutputModeDoesNotMarkNewRowAsPrompt(t *testing.T) {
	// Output mode should NOT trigger prompt continuation
	tm := newTerm(t, 10, 5)
	// Complete prompt cycle: prompt -> input -> output
	tm.SemanticPrompt(osc.SemanticPrompt{Action: osc.PromptStart})
	tm.each("$ ")
	tm.SemanticPrompt(osc.SemanticPrompt{Action: osc.EndPromptStartInput})
	tm.each("ls")
	tm.SemanticPrompt(osc.SemanticPrompt{Action: osc.EndInputStartOutput})
	// Linefeed while in output mode
	tm.CarriageReturn()
	tm.Linefeed()
	// The new row should NOT be marked as a prompt
	expectEq(t, cellAt(tm, point.Active.At(0, 1)).Row.SemanticPrompt(), page.PromptNone)
}

// zig: terminal/Terminal.zig: Terminal: resize without scrollback pull
func TestResizeWithoutScrollbackPull(t *testing.T) {
	tm := newTerm(t, 5, 3)
	tm.Flags.KeepScrollback = true
	// This is configuration so it should survive a reset.
	tm.FullReset()
	expect(t, tm.Flags.KeepScrollback)
	tm.str("1\n2\n3\n4\n5")
	noErr(t, tm.Resize(Resize{Cols: 5, Rows: 5}))
	expectEq(t, tm.cursor().Y, 2)
	expectEq(t, tm.PlainString(), "3\n4\n5")
}

// zig: terminal/Terminal.zig: Terminal: DECCOLM resets scroll region
func TestDECCOLMResetsScrollRegion(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.Modes.Set(mode.EnableLeftAndRightMargin, true)
	tm.SetTopAndBottomMargin(2, 3)
	tm.SetLeftAndRightMargin(3, 5)
	tm.Modes.Set(mode.EnableMode3, true)
	noErr(t, tm.Deccolm(false))
	expect(t, tm.Modes.Get(mode.EnableLeftAndRightMargin))
	expectEq(t, tm.Region.Top, 0)
	expectEq(t, tm.Region.Bottom, 4)
	expectEq(t, tm.Region.Left, 0)
	expectEq(t, tm.Region.Right, 79)
}

// zig: terminal/Terminal.zig: Terminal: alt screen scroll up recycled row has default metadata
func TestAltScreenScrollUpRecycledRowHasDefaultMetadata(t *testing.T) {
	tm := newTerm(t, 5, 3)
	tm.SwitchScreenMode(Switch1049, true)
	// A soft-wrapped line across rows 0-1 and a prompt mark on row 0.
	for range 7 {
		tm.put('A')
	}
	cellAt(tm, point.Active.At(0, 0)).Row.SetSemanticPrompt(page.PromptPrimary)
	// Scroll up: with no scrollback, row 0 is discarded and its Row
	// storage recycled as the new blank bottom row.
	tm.ScrollUp(1)
	{
		rac := cellAt(tm, point.Active.At(0, 2))
		expect(t, !rac.Row.Wrap())
		expect(t, !rac.Row.WrapContinuation())
		expectEq(t, rac.Row.SemanticPrompt(), page.PromptNone)
	}
}

// zig: terminal/Terminal.zig: Terminal: insertLines count over region blanks row metadata
func TestInsertLinesCountOverRegionBlanksRowMetadata(t *testing.T) {
	tm := newTerm(t, 5, 5)
	// A soft-wrapped line across rows 0-2 so that row 1 has both wrap
	// flags set, plus a prompt mark on row 1.
	for range 12 {
		tm.put('A')
	}
	cellAt(tm, point.Active.At(0, 1)).Row.SetSemanticPrompt(page.PromptPrimary)
	// Insert more lines than remain in the region: every row from the
	// cursor to the region bottom is blanked in place, with no shifts.
	tm.SetCursorPos(2, 1)
	tm.InsertLines(10)
	for y := 1; y < 5; y++ {
		rac := cellAt(tm, point.Active.At(0, y))
		expect(t, !rac.Row.Wrap())
		expect(t, !rac.Row.WrapContinuation())
		expectEq(t, rac.Row.SemanticPrompt(), page.PromptNone)
	}
}

// zig: terminal/Terminal.zig: Terminal: deleteLines count over region blanks row metadata
func TestDeleteLinesCountOverRegionBlanksRowMetadata(t *testing.T) {
	tm := newTerm(t, 5, 5)
	for range 12 {
		tm.put('A')
	}
	cellAt(tm, point.Active.At(0, 1)).Row.SetSemanticPrompt(page.PromptPrimary)
	tm.SetCursorPos(2, 1)
	tm.DeleteLines(10)
	for y := 1; y < 5; y++ {
		rac := cellAt(tm, point.Active.At(0, y))
		expect(t, !rac.Row.Wrap())
		expect(t, !rac.Row.WrapContinuation())
		expectEq(t, rac.Row.SemanticPrompt(), page.PromptNone)
	}
}

// zig: terminal/Terminal.zig: Terminal: deleteLines blank row does not retain semantic prompt
func TestDeleteLinesBlankRowDoesNotRetainSemanticPrompt(t *testing.T) {
	tm := newTerm(t, 5, 3)
	// Mark row 0 as a prompt row, then delete it. The blank row that
	// appears at the region bottom reuses the deleted row's storage
	// and must not read as a prompt (e.g. for prompt navigation).
	tm.put('$')
	cellAt(tm, point.Active.At(0, 0)).Row.SetSemanticPrompt(page.PromptPrimary)
	tm.SetCursorPos(1, 1)
	tm.DeleteLines(1)
	{
		rac := cellAt(tm, point.Active.At(0, 2))
		expect(t, !rac.Row.Wrap())
		expect(t, !rac.Row.WrapContinuation())
		expectEq(t, rac.Row.SemanticPrompt(), page.PromptNone)
	}
}

// zig: terminal/Terminal.zig: Terminal: eraseDisplay complete at prompt not on last row scrolls
func TestEraseDisplayCompleteAtPromptNotOnLastRowScrolls(t *testing.T) {
	tm := newTerm(t, 10, 15)
	// Command output, then a prompt in the middle of the screen with
	// blank rows below it, like `seq 1 10` in a fresh tall window.
	for range 10 {
		tm.str("x")
		tm.CarriageReturn()
		tm.Linefeed()
	}
	tm.SemanticPrompt(osc.SemanticPrompt{Action: osc.PromptStart})
	tm.str("$ ")
	tm.SemanticPrompt(osc.SemanticPrompt{Action: osc.EndPromptStartInput})
	// What bash/zsh send for clear-screen
	tm.SetCursorPos(1, 1)
	tm.EraseDisplay(ansi.EraseDisplayComplete, false)
	expect(t, tm.Screen().Pages.TotalRows() > tm.Screen().Pages.Rows())
}

// zig: terminal/Terminal.zig: Terminal: eraseDisplay complete at input-only prompt scrolls
func TestEraseDisplayCompleteAtInputOnlyPromptScrolls(t *testing.T) {
	tm := newTerm(t, 10, 15)
	// Command output, then a shell that only emits OSC 133;B (input
	// start) and never 133;A. Rows typed after the input mark are
	// marked as prompt continuations on linefeed, so a full erase must
	// still scroll before clearing.
	for range 10 {
		tm.str("x")
		tm.CarriageReturn()
		tm.Linefeed()
	}
	tm.SemanticPrompt(osc.SemanticPrompt{Action: osc.EndPromptStartInput})
	tm.str("echo hi")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("more")
	tm.SetCursorPos(1, 1)
	tm.EraseDisplay(ansi.EraseDisplayComplete, false)
	expect(t, tm.Screen().Pages.TotalRows() > tm.Screen().Pages.Rows())
}

// zig: terminal/Terminal.zig: Terminal: eraseDisplay complete at input prompt copied from alt screen scrolls
func TestEraseDisplayCompleteAtInputPromptCopiedFromAltScreenScrolls(t *testing.T) {
	tm := newTerm(t, 10, 15)
	for range 10 {
		tm.str("x")
		tm.CarriageReturn()
		tm.Linefeed()
	}
	// The only OSC 133 is seen on the alternate screen. Leaving it with
	// mode 1047 copies the cursor, including its input content, back to
	// the primary screen, so rows typed there are prompt continuations.
	tm.SwitchScreenMode(Switch1047, true)
	tm.SemanticPrompt(osc.SemanticPrompt{Action: osc.EndPromptStartInput})
	tm.SwitchScreenMode(Switch1047, false)
	expectEq(t, tm.Screens.ActiveKey(), screen.Primary)
	tm.str("echo hi")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("more")
	tm.SetCursorPos(1, 1)
	tm.EraseDisplay(ansi.EraseDisplayComplete, false)
	expect(t, tm.Screen().Pages.TotalRows() > tm.Screen().Pages.Rows())
}

// zig: terminal/Terminal.zig: Terminal: resize grows rows while viewport is scrolled up
func TestResizeGrowsRowsWhileViewportIsScrolledUp(t *testing.T) {
	tm := newTerm(t, 2, 1)
	tm.str("abcd")
	tm.str("e")
	tm.ScrollDelta(-1)
	tm.str("fgh")
	expectEq(t, tm.Screen().Pages.Viewport(), pagelist.ViewportPin)
	// Reflow to 4 columns leaves two rows, so growing to four pulls in
	// every row and the scrolled-up viewport becomes the active area.
	noErr(t, tm.Resize(Resize{Cols: 4, Rows: 4}))
	expectEq(t, tm.Screen().Pages.Viewport(), pagelist.ViewportActive)
}

// zig: terminal/Terminal.zig: Terminal: insertLines preserves wrap of rows shifted together
func TestInsertLinesPreservesWrapOfRowsShiftedTogether(t *testing.T) {
	tm := newTerm(t, 3, 4)
	tm.str("ABCDE")
	tm.SetTopAndBottomMargin(1, 3)
	tm.SetCursorPos(1, 1)
	tm.InsertLines(1)
	expectEq(t, tm.PlainStringUnwrapped(), "\nABCDE")
}

// zig: terminal/Terminal.zig: Terminal: deleteLines preserves wrap of rows shifted together
func TestDeleteLinesPreservesWrapOfRowsShiftedTogether(t *testing.T) {
	tm := newTerm(t, 3, 4)
	tm.put('1')
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("ABCDE")
	tm.SetTopAndBottomMargin(1, 3)
	tm.SetCursorPos(1, 1)
	tm.DeleteLines(1)
	expectEq(t, tm.PlainStringUnwrapped(), "ABCDE")
}

// zig: terminal/Terminal.zig: Terminal: insertLines and deleteLines clear a spacer head with its wrap
func TestInsertLinesAndDeleteLinesClearASpacerHeadWithItsWrap(t *testing.T) {
	// Both operations take away the row that the wide character
	// wrapped to, so the row above no longer wraps.
	for _, op := range []string{"\x1b[L", "\x1b[M"} {
		tm := newTerm(t, 5, 4)
		// +-----+
		// |AAAA*| < Wrapped
		// |WWB  | < Non-wrapped (continued)
		// +-----+
		// where * represents a spacer head cell
		// and WW is the wide character.
		tm.str("AAAA\U0001f600B")
		{
			lc := cellAt(tm, point.Active.At(4, 0))
			expect(t, lc.Row.Wrap())
			expectEq(t, lc.Cell.Wide(), page.SpacerHead)
		}
		tm.SetCursorPos(2, 1)
		{
			s := newStream(tm)
			s.NextSlice([]byte(op))
		}
		lc := cellAt(tm, point.Active.At(4, 0))
		expect(t, !lc.Row.Wrap())
		expectEq(t, lc.Cell.Wide(), page.Narrow)
	}
}
