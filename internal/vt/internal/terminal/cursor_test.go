package terminal

import (
	"math"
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

// zig: terminal/Terminal.zig: Terminal: setCursorPos saturates overflowing origin offsets
func TestSetCursorPosSaturatesOverflowingOriginOffsets(t *testing.T) {
	tm := newTerm(t, 10, 10)
	tm.Region = point.Region{Top: 2, Bottom: 7, Left: 3, Right: 8}
	tm.Modes.Set(mode.Origin, true)
	tm.SetCursorPos(math.MaxInt, math.MaxInt)
	expectEq(t, tm.cursor().X, 8)
	expectEq(t, tm.cursor().Y, 7)
}

// zig: terminal/Terminal.zig: Terminal: setCursorRow and setCursorCol in origin mode
func TestSetCursorRowAndSetCursorColInOriginMode(t *testing.T) {
	tm := newTerm(t, 10, 10)
	tm.Region = point.Region{Top: 2, Bottom: 7, Left: 3, Right: 8}
	tm.Modes.Set(mode.Origin, true)
	tm.SetCursorPos(2, 2)
	// Only the requested coordinate changes, relative to the margins.
	tm.SetCursorCol(1)
	expectEq(t, tm.cursor().X, 3)
	expectEq(t, tm.cursor().Y, 3)
	tm.SetCursorRow(1)
	expectEq(t, tm.cursor().X, 3)
	expectEq(t, tm.cursor().Y, 2)
}

// zig: terminal/Terminal.zig: Terminal: cursorRowRelative and cursorColRelative in origin mode
func TestCursorRowRelativeAndCursorColRelativeInOriginMode(t *testing.T) {
	tm := newTerm(t, 10, 10)
	tm.Region = point.Region{Top: 2, Bottom: 7, Left: 3, Right: 8}
	tm.Modes.Set(mode.Origin, true)
	tm.SetCursorPos(2, 2)
	tm.CursorColRelative(2)
	expectEq(t, tm.cursor().X, 6)
	expectEq(t, tm.cursor().Y, 3)
	tm.CursorRowRelative(2)
	expectEq(t, tm.cursor().X, 6)
	expectEq(t, tm.cursor().Y, 5)
	// Large moves stop at the edges of the scrolling region.
	tm.CursorColRelative(100)
	tm.CursorRowRelative(100)
	expectEq(t, tm.cursor().X, 8)
	expectEq(t, tm.cursor().Y, 7)
}

// zig: terminal/Terminal.zig: Terminal: cursorRowRelative and cursorColRelative stop at screen edge
func TestCursorRowRelativeAndCursorColRelativeStopAtScreenEdge(t *testing.T) {
	tm := newTerm(t, 10, 10)
	tm.SetCursorPos(3, 4)
	tm.CursorColRelative(2)
	tm.CursorRowRelative(1)
	expectEq(t, tm.cursor().X, 5)
	expectEq(t, tm.cursor().Y, 3)
	tm.CursorColRelative(math.MaxInt)
	tm.CursorRowRelative(math.MaxInt)
	expectEq(t, tm.cursor().X, 9)
	expectEq(t, tm.cursor().Y, 9)
}

// zig: terminal/Terminal.zig: Terminal: linefeed and carriage return
func TestLinefeedAndCarriageReturn(t *testing.T) {
	tm := newTerm(t, 80, 80)
	// Print and CR.
	tm.each("hello")
	tm.Screen().Pages.ClearDirty()
	tm.CarriageReturn()
	// CR should not mark row dirty because it doesn't change rendering.
	expect(t, !isDirty(tm, point.Screen.At(0, 0)))
	tm.Linefeed()
	// LF marks row dirty due to cursor movement
	expect(t, isDirty(tm, point.Screen.At(0, 0)))
	expect(t, isDirty(tm, point.Screen.At(0, 1)))
	tm.each("world")
	expectEq(t, tm.cursor().Y, 1)
	expectEq(t, tm.cursor().X, 5)
	expectEq(t, tm.PlainString(), "hello\nworld")
}

// zig: terminal/Terminal.zig: Terminal: linefeed unsets pending wrap
func TestLinefeedUnsetsPendingWrap(t *testing.T) {
	tm := newTerm(t, 5, 80)
	// Basic grid writing
	tm.each("hello")
	expect(t, tm.cursor().PendingWrap == true)
	tm.Screen().Pages.ClearDirty()
	tm.Linefeed()
	expect(t, isDirty(tm, point.Screen.At(0, 0)))
	expect(t, isDirty(tm, point.Screen.At(0, 1)))
	expect(t, tm.cursor().PendingWrap == false)
}

// zig: terminal/Terminal.zig: Terminal: linefeed mode automatic carriage return
func TestLinefeedModeAutomaticCarriageReturn(t *testing.T) {
	tm := newTerm(t, 10, 10)
	// Basic grid writing
	tm.Modes.Set(mode.Linefeed, true)
	tm.str("123456")
	tm.Linefeed()
	tm.put('X')
	expectEq(t, tm.PlainString(), "123456\nX")
}

// zig: terminal/Terminal.zig: Terminal: carriage return unsets pending wrap
func TestCarriageReturnUnsetsPendingWrap(t *testing.T) {
	tm := newTerm(t, 5, 80)
	// Basic grid writing
	tm.each("hello")
	expect(t, tm.cursor().PendingWrap == true)
	tm.CarriageReturn()
	expect(t, tm.cursor().PendingWrap == false)
}

// zig: terminal/Terminal.zig: Terminal: carriage return origin mode moves to left margin
func TestCarriageReturnOriginModeMovesToLeftMargin(t *testing.T) {
	tm := newTerm(t, 5, 80)
	tm.Modes.Set(mode.Origin, true)
	tm.cursor().X = 0
	tm.Region.Left = 2
	tm.CarriageReturn()
	expectEq(t, tm.cursor().X, 2)
}

// zig: terminal/Terminal.zig: Terminal: carriage return left of left margin moves to zero
func TestCarriageReturnLeftOfLeftMarginMovesToZero(t *testing.T) {
	tm := newTerm(t, 5, 80)
	tm.cursor().X = 1
	tm.Region.Left = 2
	tm.CarriageReturn()
	expectEq(t, tm.cursor().X, 0)
}

// zig: terminal/Terminal.zig: Terminal: carriage return right of left margin moves to left margin
func TestCarriageReturnRightOfLeftMarginMovesToLeftMargin(t *testing.T) {
	tm := newTerm(t, 5, 80)
	tm.cursor().X = 3
	tm.Region.Left = 2
	tm.CarriageReturn()
	expectEq(t, tm.cursor().X, 2)
}

// zig: terminal/Terminal.zig: Terminal: backspace
func TestBackspace(t *testing.T) {
	tm := newTerm(t, 80, 80)
	// BS
	tm.each("hello")
	tm.Backspace()
	tm.put('y')
	expectEq(t, tm.cursor().Y, 0)
	expectEq(t, tm.cursor().X, 5)
	expectEq(t, tm.PlainString(), "helly")
}

// zig: terminal/Terminal.zig: Terminal: horizontal tabs
func TestHorizontalTabs(t *testing.T) {
	tm := newTerm(t, 20, 5)
	// HT
	tm.put('1')
	tm.HorizontalTab()
	expectEq(t, tm.cursor().X, 8)
	// HT
	tm.HorizontalTab()
	expectEq(t, tm.cursor().X, 16)
	// HT at the end
	tm.HorizontalTab()
	expectEq(t, tm.cursor().X, 19)
	tm.HorizontalTab()
	expectEq(t, tm.cursor().X, 19)
}

// zig: terminal/Terminal.zig: Terminal: horizontal tabs starting on tabstop
func TestHorizontalTabsStartingOnTabstop(t *testing.T) {
	tm := newTerm(t, 20, 5)
	tm.SetCursorPos(tm.cursor().Y, 9)
	tm.put('X')
	tm.SetCursorPos(tm.cursor().Y, 9)
	tm.HorizontalTab()
	tm.put('A')
	expectEq(t, tm.PlainString(), "        X       A")
}

// zig: terminal/Terminal.zig: Terminal: horizontal tabs with right margin
func TestHorizontalTabsWithRightMargin(t *testing.T) {
	tm := newTerm(t, 20, 5)
	tm.Region.Left = 2
	tm.Region.Right = 5
	tm.SetCursorPos(tm.cursor().Y, 1)
	tm.put('X')
	tm.HorizontalTab()
	tm.put('A')
	expectEq(t, tm.PlainString(), "X    A")
}

// zig: terminal/Terminal.zig: Terminal: horizontal tabs back
func TestHorizontalTabsBack(t *testing.T) {
	tm := newTerm(t, 20, 5)
	// Edge of screen
	tm.SetCursorPos(tm.cursor().Y, 20)
	// HT
	tm.HorizontalTabBack()
	expectEq(t, tm.cursor().X, 16)
	// HT
	tm.HorizontalTabBack()
	expectEq(t, tm.cursor().X, 8)
	// HT
	tm.HorizontalTabBack()
	expectEq(t, tm.cursor().X, 0)
	tm.HorizontalTabBack()
	expectEq(t, tm.cursor().X, 0)
}

// zig: terminal/Terminal.zig: Terminal: horizontal tabs back starting on tabstop
func TestHorizontalTabsBackStartingOnTabstop(t *testing.T) {
	tm := newTerm(t, 20, 5)
	tm.SetCursorPos(tm.cursor().Y, 9)
	tm.put('X')
	tm.SetCursorPos(tm.cursor().Y, 9)
	tm.HorizontalTabBack()
	tm.put('A')
	expectEq(t, tm.PlainString(), "A       X")
}

// zig: terminal/Terminal.zig: Terminal: horizontal tabs with left margin in origin mode
func TestHorizontalTabsWithLeftMarginInOriginMode(t *testing.T) {
	tm := newTerm(t, 20, 5)
	tm.Modes.Set(mode.Origin, true)
	tm.Region.Left = 2
	tm.Region.Right = 5
	tm.SetCursorPos(1, 2)
	tm.put('X')
	tm.HorizontalTabBack()
	tm.put('A')
	expectEq(t, tm.PlainString(), "  AX")
}

// zig: terminal/Terminal.zig: Terminal: horizontal tab back with cursor before left margin
func TestHorizontalTabBackWithCursorBeforeLeftMargin(t *testing.T) {
	tm := newTerm(t, 20, 5)
	tm.Modes.Set(mode.Origin, true)
	tm.SaveCursor()
	tm.Modes.Set(mode.EnableLeftAndRightMargin, true)
	tm.SetLeftAndRightMargin(5, 0)
	tm.RestoreCursor()
	tm.HorizontalTabBack()
	tm.put('X')
	expectEq(t, tm.PlainString(), "X")
}

// zig: terminal/Terminal.zig: Terminal: cursorPos resets wrap
func TestCursorPosResetsWrap(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.each("ABCDE")
	expect(t, tm.cursor().PendingWrap)
	tm.SetCursorPos(1, 1)
	expect(t, !tm.cursor().PendingWrap)
	tm.put('X')
	expectEq(t, tm.PlainString(), "XBCDE")
}

// zig: terminal/Terminal.zig: Terminal: cursorPos off the screen
func TestCursorPosOffTheScreen(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.SetCursorPos(500, 500)
	tm.put('X')
	expectEq(t, tm.PlainString(), "\n\n\n\n    X")
}

// zig: terminal/Terminal.zig: Terminal: cursorPos relative to origin
func TestCursorPosRelativeToOrigin(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.Region.Top = 2
	tm.Region.Bottom = 3
	tm.Modes.Set(mode.Origin, true)
	tm.SetCursorPos(1, 1)
	tm.put('X')
	expectEq(t, tm.PlainString(), "\n\nX")
}

// zig: terminal/Terminal.zig: Terminal: cursorPos relative to origin with left/right
func TestCursorPosRelativeToOriginWithLeftRight(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.Region.Top = 2
	tm.Region.Bottom = 3
	tm.Region.Left = 2
	tm.Region.Right = 4
	tm.Modes.Set(mode.Origin, true)
	tm.SetCursorPos(1, 1)
	tm.put('X')
	expectEq(t, tm.PlainString(), "\n\n  X")
}

// zig: terminal/Terminal.zig: Terminal: cursorPos limits with full scroll region
func TestCursorPosLimitsWithFullScrollRegion(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.Region.Top = 2
	tm.Region.Bottom = 3
	tm.Region.Left = 2
	tm.Region.Right = 4
	tm.Modes.Set(mode.Origin, true)
	tm.SetCursorPos(500, 500)
	tm.put('X')
	expectEq(t, tm.PlainString(), "\n\n\n    X")
}

// zig: terminal/Terminal.zig: Terminal: setCursorPos (original test)
func TestSetCursorPosOriginalTest(t *testing.T) {
	tm := newTerm(t, 80, 80)
	expectEq(t, tm.cursor().X, 0)
	expectEq(t, tm.cursor().Y, 0)
	// Setting it to 0 should keep it zero (1 based)
	tm.SetCursorPos(0, 0)
	expectEq(t, tm.cursor().X, 0)
	expectEq(t, tm.cursor().Y, 0)
	// Should clamp to size
	tm.SetCursorPos(81, 81)
	expectEq(t, tm.cursor().X, 79)
	expectEq(t, tm.cursor().Y, 79)
	// Should reset pending wrap
	tm.SetCursorPos(0, 80)
	tm.put('c')
	expect(t, tm.cursor().PendingWrap)
	tm.SetCursorPos(0, 80)
	expect(t, !tm.cursor().PendingWrap)
	// Origin mode
	tm.Modes.Set(mode.Origin, true)
	// No change without a scroll region
	tm.SetCursorPos(81, 81)
	expectEq(t, tm.cursor().X, 79)
	expectEq(t, tm.cursor().Y, 79)
	// Set the scroll region
	tm.SetTopAndBottomMargin(10, tm.Rows)
	tm.SetCursorPos(0, 0)
	expectEq(t, tm.cursor().X, 0)
	expectEq(t, tm.cursor().Y, 9)
	tm.SetCursorPos(1, 1)
	expectEq(t, tm.cursor().X, 0)
	expectEq(t, tm.cursor().Y, 9)
	tm.SetCursorPos(100, 0)
	expectEq(t, tm.cursor().X, 0)
	expectEq(t, tm.cursor().Y, 79)
	tm.SetTopAndBottomMargin(10, 11)
	tm.SetCursorPos(2, 0)
	expectEq(t, tm.cursor().X, 0)
	expectEq(t, tm.cursor().Y, 10)
}

// zig: terminal/Terminal.zig: Terminal: scrollUp with max_scrollback_bytes zero and top margin
func TestScrollUpWithMaxScrollbackBytesZeroAndTopMargin(t *testing.T) {
	// When max_scrollback_bytes is 0 and top margin is set, should use deleteLines path
	tm := newTermScrollback(t, 5, 5, 0)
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
	// Set top margin (not at row 0)
	tm.SetTopAndBottomMargin(2, 5)
	tm.ScrollUp(1)
	{
		// First row preserved, rest scrolled
		expectEq(t, tm.PlainString(), "AAAAA\nCCCCC\nDDDDD")
	}
}

// zig: terminal/Terminal.zig: Terminal: scrollUp with max_scrollback_bytes zero and left/right margin
func TestScrollUpWithMaxScrollbackBytesZeroAndLeftRightMargin(t *testing.T) {
	// When max_scrollback_bytes is 0 with left/right margins, uses deleteLines path
	tm := newTermScrollback(t, 10, 5, 0)
	tm.str("AAAAABBBBB")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("CCCCCDDDDD")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("EEEEEFFFFF")
	// Set left/right margins (columns 2-6, 1-indexed = indices 1-5)
	tm.Modes.Set(mode.EnableLeftAndRightMargin, true)
	tm.SetLeftAndRightMargin(2, 6)
	tm.ScrollUp(1)
	{
		// cols 1-5 scroll, col 0 and cols 6+ preserved
		expectEq(t, tm.PlainString(), "ACCCCDBBBB\nCEEEEFDDDD\nE     FFFF")
	}
}

// zig: terminal/Terminal.zig: Terminal: reverseIndex top/bottom margins
func TestReverseIndexTopBottomMargins(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.put('A')
	tm.SetCursorPos(2, 1)
	tm.put('B')
	tm.SetCursorPos(3, 1)
	tm.put('C')
	tm.SetTopAndBottomMargin(2, 3)
	tm.SetCursorPos(2, 1)
	tm.ReverseIndex()
	expectEq(t, tm.PlainString(), "A\n\nB")
}

// zig: terminal/Terminal.zig: Terminal: reverseIndex outside top/bottom margins
func TestReverseIndexOutsideTopBottomMargins(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.put('A')
	tm.SetCursorPos(2, 1)
	tm.put('B')
	tm.SetCursorPos(3, 1)
	tm.put('C')
	tm.SetTopAndBottomMargin(2, 3)
	tm.SetCursorPos(1, 1)
	tm.ReverseIndex()
	expectEq(t, tm.PlainString(), "A\nB\nC")
}

// zig: terminal/Terminal.zig: Terminal: reverseIndex left/right margins
func TestReverseIndexLeftRightMargins(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.str("ABC")
	tm.SetCursorPos(2, 1)
	tm.str("DEF")
	tm.SetCursorPos(3, 1)
	tm.str("GHI")
	tm.Modes.Set(mode.EnableLeftAndRightMargin, true)
	tm.SetLeftAndRightMargin(2, 3)
	tm.SetCursorPos(1, 2)
	tm.ReverseIndex()
	expectEq(t, tm.PlainString(), "A\nDBC\nGEF\n HI")
}

// zig: terminal/Terminal.zig: Terminal: reverseIndex outside left/right margins
func TestReverseIndexOutsideLeftRightMargins(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.str("ABC")
	tm.SetCursorPos(2, 1)
	tm.str("DEF")
	tm.SetCursorPos(3, 1)
	tm.str("GHI")
	tm.Modes.Set(mode.EnableLeftAndRightMargin, true)
	tm.SetLeftAndRightMargin(2, 3)
	tm.SetCursorPos(1, 1)
	tm.ReverseIndex()
	expectEq(t, tm.PlainString(), "ABC\nDEF\nGHI")
}

// zig: terminal/Terminal.zig: Terminal: index outside left/right margin
func TestIndexOutsideLeftRightMargin(t *testing.T) {
	tm := newTerm(t, 10, 5)
	tm.SetTopAndBottomMargin(1, 3)
	tm.Region.Left = 3
	tm.Region.Right = 5
	tm.SetCursorPos(3, 3)
	tm.put('A')
	tm.SetCursorPos(3, 1)
	tm.Screen().Pages.ClearDirty()
	tm.Index()
	tm.put('X')
	expect(t, isDirty(tm, point.Active.At(0, 2)))
	expectEq(t, tm.PlainString(), "\n\nX A")
}

// zig: terminal/Terminal.zig: Terminal: index inside left/right margin
func TestIndexInsideLeftRightMargin(t *testing.T) {
	tm := newTerm(t, 10, 5)
	tm.str("AAAAAA")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("AAAAAA")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("AAAAAA")
	tm.Modes.Set(mode.EnableLeftAndRightMargin, true)
	tm.SetTopAndBottomMargin(1, 3)
	tm.SetLeftAndRightMargin(1, 3)
	tm.SetCursorPos(3, 1)
	tm.Screen().Pages.ClearDirty()
	tm.Index()
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expect(t, isDirty(tm, point.Active.At(0, 1)))
	expect(t, isDirty(tm, point.Active.At(0, 2)))
	expectEq(t, tm.cursor().Y, 2)
	expectEq(t, tm.cursor().X, 0)
	expectEq(t, tm.PlainString(), "AAAAAA\nAAAAAA\n   AAA")
}

// zig: terminal/Terminal.zig: Terminal: index bottom of scroll region with top margin and background SGR
func TestIndexBottomOfScrollRegionWithTopMarginAndBackgroundSGR(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.str("1\n2\n3\n4\n5")
	tm.SetTopAndBottomMargin(2, 4)
	tm.SetCursorPos(4, 1)
	noErr(t, tm.SetAttribute(sgr.Attribute{Kind: sgr.DirectColorBg, RGB: color.RGB{R: 0xFF, G: 0, B: 0}}))
	tm.Index()
	// The region (rows 2-4) scrolled up, rows outside are unchanged.
	expectEq(t, tm.PlainString(), "1\n3\n4\n\n5")
	// The cursor is on the new blank row.
	expectEq(t, tm.cursor().Y, 3)
	// The new blank row must be filled with our background color.
	for x := range tm.Cols {
		lc := cellAt(tm, point.Active.At(x, 3))
		expectEq(t, lc.Cell.ContentTag(), page.ContentBgRGB)
		expectEq(t, rgbOf(lc.Cell), color.RGB{R: 0xFF, G: 0, B: 0})
	}
}

// zig: terminal/Terminal.zig: Terminal: cursorUp basic
func TestCursorUpBasic(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.SetCursorPos(3, 1)
	tm.put('A')
	tm.CursorUp(10)
	tm.put('X')
	expectEq(t, tm.PlainString(), " X\n\nA")
}

// zig: terminal/Terminal.zig: Terminal: cursorUp below top scroll margin
func TestCursorUpBelowTopScrollMargin(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.SetTopAndBottomMargin(2, 4)
	tm.SetCursorPos(3, 1)
	tm.put('A')
	tm.CursorUp(5)
	tm.put('X')
	expectEq(t, tm.PlainString(), "\n X\nA")
}

// zig: terminal/Terminal.zig: Terminal: cursorUp above top scroll margin
func TestCursorUpAboveTopScrollMargin(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.SetTopAndBottomMargin(3, 5)
	tm.SetCursorPos(3, 1)
	tm.put('A')
	tm.SetCursorPos(2, 1)
	tm.CursorUp(10)
	tm.put('X')
	expectEq(t, tm.PlainString(), "X\n\nA")
}

// zig: terminal/Terminal.zig: Terminal: cursorUp resets wrap
func TestCursorUpResetsWrap(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.each("ABCDE")
	expect(t, tm.cursor().PendingWrap)
	tm.CursorUp(1)
	expect(t, !tm.cursor().PendingWrap)
	tm.put('X')
	expectEq(t, tm.PlainString(), "ABCDX")
}

// zig: terminal/Terminal.zig: Terminal: cursorLeft no wrap
func TestCursorLeftNoWrap(t *testing.T) {
	tm := newTerm(t, 10, 5)
	tm.put('A')
	tm.CarriageReturn()
	tm.Linefeed()
	tm.put('B')
	tm.CursorLeft(10)
	expectEq(t, tm.PlainString(), "A\nB")
}

// zig: terminal/Terminal.zig: Terminal: cursorLeft stops at left margin
func TestCursorLeftStopsAtLeftMargin(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.Region.Left = 2
	tm.SetCursorPos(1, 4)
	tm.CursorLeft(100)
	tm.put('X')
	expectEq(t, tm.PlainString(), "  X")
}

// zig: terminal/Terminal.zig: Terminal: cursorLeft left of left margin
func TestCursorLeftLeftOfLeftMargin(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.Region.Left = 3
	tm.SetCursorPos(1, 3)
	tm.CursorLeft(100)
	tm.put('X')
	expectEq(t, tm.PlainString(), "X")
}

// zig: terminal/Terminal.zig: Terminal: backspace at left margin
func TestBackspaceAtLeftMargin(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.Region.Left = 2
	tm.SetCursorPos(1, 3)
	tm.Backspace()
	tm.put('X')
	expectEq(t, tm.PlainString(), "  X")
}

// zig: terminal/Terminal.zig: Terminal: cursorLeft unsets pending wrap state
func TestCursorLeftUnsetsPendingWrapState(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.each("ABCDE")
	expect(t, tm.cursor().PendingWrap)
	tm.CursorLeft(1)
	expect(t, !tm.cursor().PendingWrap)
	tm.put('X')
	expectEq(t, tm.PlainString(), "ABCXE")
}

// zig: terminal/Terminal.zig: Terminal: cursorLeft unsets pending wrap state with longer jump
func TestCursorLeftUnsetsPendingWrapStateWithLongerJump(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.each("ABCDE")
	expect(t, tm.cursor().PendingWrap)
	tm.CursorLeft(3)
	expect(t, !tm.cursor().PendingWrap)
	tm.put('X')
	expectEq(t, tm.PlainString(), "AXCDE")
}

// zig: terminal/Terminal.zig: Terminal: cursorLeft reverse wrap with pending wrap state
func TestCursorLeftReverseWrapWithPendingWrapState(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.Modes.Set(mode.Wraparound, true)
	tm.Modes.Set(mode.ReverseWrap, true)
	tm.each("ABCDE")
	expect(t, tm.cursor().PendingWrap)
	tm.CursorLeft(1)
	expect(t, !tm.cursor().PendingWrap)
	tm.put('X')
	expectEq(t, tm.PlainString(), "ABCDX")
}

// zig: terminal/Terminal.zig: Terminal: cursorLeft reverse wrap with pending wrap above top margin
func TestCursorLeftReverseWrapWithPendingWrapAboveTopMargin(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.Modes.Set(mode.Wraparound, true)
	tm.Modes.Set(mode.ReverseWrap, true)
	tm.Modes.Set(mode.EnableLeftAndRightMargin, true)
	tm.SetLeftAndRightMargin(1, 2)
	tm.each("AB")
	tm.SaveCursor()
	// Restore pending wrap at the left margin, above the top margin.
	tm.SetLeftAndRightMargin(2, 5)
	tm.SetTopAndBottomMargin(3, 5)
	tm.RestoreCursor()
	expect(t, tm.cursor().PendingWrap)
	tm.CursorLeft(1)
	expect(t, !tm.cursor().PendingWrap)
	expectEq(t, tm.cursor().X, 1)
	expectEq(t, tm.cursor().Y, 0)
	tm.put('X')
	expectEq(t, tm.PlainString(), "AX")
}

// zig: terminal/Terminal.zig: Terminal: cursorLeft reverse wrap extended with pending wrap state
func TestCursorLeftReverseWrapExtendedWithPendingWrapState(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.Modes.Set(mode.Wraparound, true)
	tm.Modes.Set(mode.ReverseWrapExtended, true)
	tm.each("ABCDE")
	expect(t, tm.cursor().PendingWrap)
	tm.CursorLeft(1)
	expect(t, !tm.cursor().PendingWrap)
	tm.put('X')
	expectEq(t, tm.PlainString(), "ABCDX")
}

// zig: terminal/Terminal.zig: Terminal: cursorLeft reverse wrap
func TestCursorLeftReverseWrap(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.Modes.Set(mode.Wraparound, true)
	tm.Modes.Set(mode.ReverseWrap, true)
	tm.each("ABCDE1")
	tm.CursorLeft(2)
	tm.put('X')
	expect(t, tm.cursor().PendingWrap)
	expectEq(t, tm.PlainString(), "ABCDX\n1")
}

// zig: terminal/Terminal.zig: Terminal: cursorLeft reverse wrap with no soft wrap
func TestCursorLeftReverseWrapWithNoSoftWrap(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.Modes.Set(mode.Wraparound, true)
	tm.Modes.Set(mode.ReverseWrap, true)
	tm.each("ABCDE")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.put('1')
	tm.CursorLeft(2)
	tm.put('X')
	expectEq(t, tm.PlainString(), "ABCDE\nX")
}

// zig: terminal/Terminal.zig: Terminal: cursorLeft reverse wrap before left margin
func TestCursorLeftReverseWrapBeforeLeftMargin(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.Modes.Set(mode.Wraparound, true)
	tm.Modes.Set(mode.ReverseWrap, true)
	tm.SetTopAndBottomMargin(3, 0)
	tm.CursorLeft(1)
	tm.put('X')
	expectEq(t, tm.PlainString(), "\n\nX")
}

// zig: terminal/Terminal.zig: Terminal: cursorLeft extended reverse wrap
func TestCursorLeftExtendedReverseWrap(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.Modes.Set(mode.Wraparound, true)
	tm.Modes.Set(mode.ReverseWrapExtended, true)
	tm.each("ABCDE")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.put('1')
	tm.CursorLeft(2)
	tm.put('X')
	expectEq(t, tm.PlainString(), "ABCDX\n1")
}

// zig: terminal/Terminal.zig: Terminal: cursorLeft extended reverse wrap bottom wraparound
func TestCursorLeftExtendedReverseWrapBottomWraparound(t *testing.T) {
	tm := newTerm(t, 5, 3)
	tm.Modes.Set(mode.Wraparound, true)
	tm.Modes.Set(mode.ReverseWrapExtended, true)
	tm.each("ABCDE")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.put('1')
	tm.CursorLeft(1 + tm.Cols + 1)
	tm.put('X')
	expectEq(t, tm.PlainString(), "ABCDE\n1\n    X")
}

// zig: terminal/Terminal.zig: Terminal: cursorLeft extended reverse wrap is priority if both set
func TestCursorLeftExtendedReverseWrapIsPriorityIfBothSet(t *testing.T) {
	tm := newTerm(t, 5, 3)
	tm.Modes.Set(mode.Wraparound, true)
	tm.Modes.Set(mode.ReverseWrap, true)
	tm.Modes.Set(mode.ReverseWrapExtended, true)
	tm.each("ABCDE")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.put('1')
	tm.CursorLeft(1 + tm.Cols + 1)
	tm.put('X')
	expectEq(t, tm.PlainString(), "ABCDE\n1\n    X")
}

// zig: terminal/Terminal.zig: Terminal: cursorLeft extended reverse wrap above top scroll region
func TestCursorLeftExtendedReverseWrapAboveTopScrollRegion(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.Modes.Set(mode.Wraparound, true)
	tm.Modes.Set(mode.ReverseWrapExtended, true)
	tm.SetTopAndBottomMargin(3, 0)
	tm.SetCursorPos(2, 1)
	tm.CursorLeft(1000)
	expectEq(t, tm.cursor().X, 0)
	expectEq(t, tm.cursor().Y, 0)
}

// zig: terminal/Terminal.zig: Terminal: cursorLeft reverse wrap on first row
func TestCursorLeftReverseWrapOnFirstRow(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.Modes.Set(mode.Wraparound, true)
	tm.Modes.Set(mode.ReverseWrap, true)
	tm.SetTopAndBottomMargin(3, 0)
	tm.SetCursorPos(1, 2)
	tm.CursorLeft(1000)
	expectEq(t, tm.cursor().X, 0)
	expectEq(t, tm.cursor().Y, 0)
}

// zig: terminal/Terminal.zig: Terminal: cursorDown basic
func TestCursorDownBasic(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.put('A')
	tm.CursorDown(10)
	tm.put('X')
	expectEq(t, tm.PlainString(), "A\n\n\n\n X")
}

// zig: terminal/Terminal.zig: Terminal: cursorDown above bottom scroll margin
func TestCursorDownAboveBottomScrollMargin(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.SetTopAndBottomMargin(1, 3)
	tm.put('A')
	tm.CursorDown(10)
	tm.put('X')
	expectEq(t, tm.PlainString(), "A\n\n X")
}

// zig: terminal/Terminal.zig: Terminal: cursorDown below bottom scroll margin
func TestCursorDownBelowBottomScrollMargin(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.SetTopAndBottomMargin(1, 3)
	tm.put('A')
	tm.SetCursorPos(4, 1)
	tm.CursorDown(10)
	tm.put('X')
	expectEq(t, tm.PlainString(), "A\n\n\n\nX")
}

// zig: terminal/Terminal.zig: Terminal: cursorDown resets wrap
func TestCursorDownResetsWrap(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.each("ABCDE")
	expect(t, tm.cursor().PendingWrap)
	tm.CursorDown(1)
	expect(t, !tm.cursor().PendingWrap)
	tm.put('X')
	expectEq(t, tm.PlainString(), "ABCDE\n    X")
}

// zig: terminal/Terminal.zig: Terminal: cursorRight resets wrap
func TestCursorRightResetsWrap(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.each("ABCDE")
	expect(t, tm.cursor().PendingWrap)
	tm.CursorRight(1)
	expect(t, !tm.cursor().PendingWrap)
	tm.put('X')
	expectEq(t, tm.PlainString(), "ABCDX")
}

// zig: terminal/Terminal.zig: Terminal: cursorRight to the edge of screen
func TestCursorRightToTheEdgeOfScreen(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.CursorRight(100)
	tm.put('X')
	expectEq(t, tm.PlainString(), "    X")
}

// zig: terminal/Terminal.zig: Terminal: cursorRight left of right margin
func TestCursorRightLeftOfRightMargin(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.Region.Right = 2
	tm.CursorRight(100)
	tm.put('X')
	expectEq(t, tm.PlainString(), "  X")
}

// zig: terminal/Terminal.zig: Terminal: cursorRight right of right margin
func TestCursorRightRightOfRightMargin(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.Region.Right = 2
	tm.SetCursorPos(1, 4)
	tm.CursorRight(100)
	tm.put('X')
	expectEq(t, tm.PlainString(), "    X")
}

// zig: terminal/Terminal.zig: Terminal: deleteLines with scroll region, cursor outside of region
func TestDeleteLinesWithScrollRegionCursorOutsideOfRegion(t *testing.T) {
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
	tm.SetCursorPos(4, 1)
	tm.Screen().Pages.ClearDirty()
	tm.DeleteLines(1)
	for y := range 4 {
		expect(t, !isDirty(tm, point.Active.At(0, y)))
	}
	expectEq(t, tm.PlainString(), "A\nB\nC\nD")
}

// zig: terminal/Terminal.zig: Terminal: deleteLines wide character spacer head left scroll margin
func TestDeleteLinesWideCharacterSpacerHeadLeftScrollMargin(t *testing.T) {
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
	tm.Region.Left = 2
	// Delete the top line
	//    ###  <- scrolling region
	// +-----+
	// |AABB | < Wrapped
	// |BBCCC| < Wrapped     (continued)
	// |WW   | < Non-wrapped (continued)
	// +-----+
	// This should convert the spacer head to
	// a regular empty cell, but due to the
	// left scrolling margin, wrap state should
	// remain.
	tm.SetCursorPos(1, 3)
	tm.DeleteLines(1)
	{
		expectEq(t, tm.PlainString(), "AABB\nBBCCC\n\U0001f600")
		expectEq(t, tm.PlainStringUnwrapped(), "AABB BBCCC\U0001f600")
	}
}

// zig: terminal/Terminal.zig: Terminal: deleteLines wide character spacer head right scroll margin
func TestDeleteLinesWideCharacterSpacerHeadRightScrollMargin(t *testing.T) {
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
	tm.Region.Right = 3
	// Delete the top line
	//  ####   <- scrolling region
	// +-----+
	// |BBBBA| < Wrapped
	// |WWCC | < Wrapped     (continued)
	// |    C| < Non-wrapped (continued)
	// +-----+
	// This should convert the spacer head to
	// a regular empty cell, but due to the
	// right scrolling margin, wrap state should
	// remain.
	tm.SetCursorPos(1, 1)
	tm.DeleteLines(1)
	{
		expectEq(t, tm.PlainString(), "BBBBA\n\U0001f600CC\n    C")
		expectEq(t, tm.PlainStringUnwrapped(), "BBBBA\U0001f600CC     C")
	}
}

// zig: terminal/Terminal.zig: Terminal: deleteLines wide character spacer head left and right scroll margin
func TestDeleteLinesWideCharacterSpacerHeadLeftAndRightScrollMargin(t *testing.T) {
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
	tm.Region.Right = 3
	tm.Region.Left = 2
	// Delete the top line
	//    ##   <- scrolling region
	// +-----+
	// |AABBA| < Wrapped
	// |BBCC*| < Wrapped     (continued)
	// |WW  C| < Non-wrapped (continued)
	// +-----+
	// Because there is both a left scrolling
	// margin > 1 and a right scrolling margin
	// the spacer head should remain, and the
	// wrap state should be untouched.
	tm.SetCursorPos(1, 3)
	tm.DeleteLines(1)
	{
		expectEq(t, tm.PlainString(), "AABBA\nBBCC\n\U0001f600  C")
		expectEq(t, tm.PlainStringUnwrapped(), "AABBABBCC\U0001f600  C")
	}
}

// zig: terminal/Terminal.zig: Terminal: deleteLines wide character spacer head left (< 2) and right scroll margin
func TestDeleteLinesWideCharacterSpacerHeadLeft2AndRightScrollMargin(t *testing.T) {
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
	tm.Region.Right = 3
	tm.Region.Left = 1
	// Delete the top line
	//   ###   <- scrolling region
	// +-----+
	// |ABBBA| < Wrapped
	// |B CC | < Wrapped     (continued)
	// |    C| < Non-wrapped (continued)
	// +-----+
	// Because the left margin is 1, the wide
	// char is split, and therefore removed,
	// along with the spacer head - however,
	// wrap state should be untouched.
	tm.SetCursorPos(1, 2)
	tm.DeleteLines(1)
	{
		expectEq(t, tm.PlainString(), "ABBBA\nB CC\n    C")
		expectEq(t, tm.PlainStringUnwrapped(), "ABBBAB CC     C")
	}
}

// zig: terminal/Terminal.zig: Terminal: decaln reset margins
func TestDecalnResetMargins(t *testing.T) {
	tm := newTerm(t, 3, 3)
	// Initial value
	tm.Modes.Set(mode.Origin, true)
	tm.SetTopAndBottomMargin(2, 3)
	noErr(t, tm.Decaln())
	tm.ScrollDown(1)
	expectEq(t, tm.PlainString(), "\nEEE\nEEE")
}

// zig: terminal/Terminal.zig: Terminal: insertBlanks wide char straddling right margin
func TestInsertBlanksWideCharStraddlingRightMargin(t *testing.T) {
	// Crash found by AFL++ fuzzer.
	//
	// When a wide character straddles the right scroll margin (head at the
	// margin, spacer_tail just beyond it), insertBlanks shifts the wide head
	// away via swapCells but leaves the orphaned spacer_tail in place,
	// causing a page integrity violation.
	tm := newTerm(t, 10, 5)
	// Fill row: A B C D 橋 _ _ _ _ _
	// Positions: 0 1 2 3 4W 5T 6 7 8 9
	tm.SetCursorPos(1, 1)
	tm.each("ABCD")
	tm.put('橋')
	// Set right margin so the wide head is AT the boundary and the
	// spacer_tail is just outside it.
	tm.Region.Right = 4
	// Position cursor at x=2 (1-indexed col 3) and insert one blank.
	// This triggers the swap loop which displaces the wide head at
	// position 4 without clearing the spacer_tail at position 5.
	tm.SetCursorPos(1, 3)
	tm.InsertBlanks(1)
	expectEq(t, tm.PlainString(), "AB CD")
}

// zig: terminal/Terminal.zig: Terminal: insertBlanks wide char spacer_tail orphaned beyond right margin
func TestInsertBlanksWideCharSpacerTailOrphanedBeyondRightMargin(t *testing.T) {
	// Regression test for AFL++ crash.
	//
	// When insertBlanks clears the entire region from cursor to the right
	// margin (scroll_amount == 0), a wide character whose head is AT the
	// right margin gets cleared but its spacer_tail just beyond the margin
	// is left behind, causing a page integrity violation:
	//   "spacer tail not following wide"
	tm := newTerm(t, 10, 5)
	// Fill cols 0–9 with wide chars: 中中中中中
	// Positions: 0W 1T 2W 3T 4W 5T 6W 7T 8W 9T
	for range 5 {
		tm.put(0x4E2D)
	}
	// Set left/right margins so that the last wide char (cols 8–9)
	// straddles the boundary: head at col 8 (inside), tail at col 9 (outside).
	tm.Modes.Set(mode.EnableLeftAndRightMargin, true)
	tm.SetLeftAndRightMargin(1, 9)
	// Cursor is now at (0, 0) after DECSLRM.  Print a narrow char to
	// advance cursor to col 1.
	tm.put('a')
	// ICH 8: insert 8 blanks at cursor x=1.
	// rem = right(8) - x(1) + 1 = 8, adjusted_count = 8, scroll_amount = 0.
	// The code clears cols 1–8 without noticing the spacer_tail at col 9.
	tm.InsertBlanks(8)
	expectEq(t, tm.PlainString(), "a")
}

// zig: terminal/Terminal.zig: Terminal: deleteChars wide char across right margin
func TestDeleteCharsWideCharAcrossRightMargin(t *testing.T) {
	tm := newTerm(t, 8, 3)
	// scroll region
	//    VVVVVV
	//  +-######-+
	//  |.abcdeWW|
	//  : ^      : (^ = cursor)
	//  +--------+
	//
	// DCH 1
	tm.str("123456橋")
	tm.Modes.Set(mode.EnableLeftAndRightMargin, true)
	tm.SetLeftAndRightMargin(2, 7)
	expectEq(t, tm.PlainString(), "123456橋")
	tm.SetCursorPos(1, 2)
	tm.DeleteChars(1)
	tm.cursor().Page().AssertIntegrity()
	// NOTE: This behavior is slightly inconsistent with xterm. xterm
	// _visually_ splits the wide character (half the wide character shows
	// up in col 6 and half in col 8). In all other wide char split scenarios,
	// xterm clears the cell. Therefore, we've chosen to clear the cell here.
	// Given we have space, we also could actually preserve it, but I haven't
	// yet found a terminal that behaves that way. We should be open to
	// revisiting this behavior but for now we're going with the simpler
	// impl.
	expectEq(t, tm.PlainString(), "13456")
}

// zig: terminal/Terminal.zig: Terminal: insertColumns with margins
func TestInsertColumnsWithMargins(t *testing.T) {
	tm := newTerm(t, 8, 4)
	tm.str("abcdefg\nABCDEFG\nzyxwvut\nZYXWVUT")
	tm.Modes.Set(mode.EnableLeftAndRightMargin, true)
	tm.SetLeftAndRightMargin(2, 5)
	tm.SetTopAndBottomMargin(2, 3)
	tm.SetCursorPos(2, 3)
	tm.InsertColumns(1)
	expectEq(t, tm.PlainString(), "abcdefg\nAB CDFG\nzy xwut\nZYXWVUT")
}

// zig: terminal/Terminal.zig: Terminal: deleteColumns with margins
func TestDeleteColumnsWithMargins(t *testing.T) {
	tm := newTerm(t, 8, 4)
	tm.str("abcdefg\nABCDEFG\nzyxwvut\nZYXWVUT")
	tm.Modes.Set(mode.EnableLeftAndRightMargin, true)
	tm.SetLeftAndRightMargin(2, 5)
	tm.SetTopAndBottomMargin(2, 3)
	tm.SetCursorPos(2, 3)
	tm.DeleteColumns(99)
	expectEq(t, tm.PlainString(), "abcdefg\nAB   FG\nzy   ut\nZYXWVUT")
}

// zig: terminal/Terminal.zig: Terminal: backIndex moves cursor left
func TestBackIndexMovesCursorLeft(t *testing.T) {
	tm := newTerm(t, 8, 3)
	tm.SetCursorPos(2, 5)
	tm.BackIndex()
	expectEq(t, tm.cursor().X, 3)
	expectEq(t, tm.cursor().Y, 1)
	// Left of the left margin it still moves, but stops at the screen edge.
	tm.Modes.Set(mode.EnableLeftAndRightMargin, true)
	tm.SetLeftAndRightMargin(3, 5)
	tm.SetCursorPos(1, 2)
	tm.BackIndex()
	expectEq(t, tm.cursor().X, 0)
	tm.BackIndex()
	expectEq(t, tm.cursor().X, 0)
}

// zig: terminal/Terminal.zig: Terminal: backIndex scrolls at left margin
func TestBackIndexScrollsAtLeftMargin(t *testing.T) {
	tm := newTerm(t, 8, 5)
	tm.str(" abcde\n fghij\n klmno\n pqrst\n uvwxy")
	tm.Modes.Set(mode.EnableLeftAndRightMargin, true)
	tm.SetLeftAndRightMargin(3, 5)
	tm.SetTopAndBottomMargin(2, 4)
	tm.SetCursorPos(3, 3)
	tm.BackIndex()
	expectEq(t, tm.cursor().X, 2)
	expectEq(t, tm.cursor().Y, 2)
	expectEq(t, tm.PlainString(), " abcde\n f ghj\n k lmo\n p qrt\n uvwxy")
}

// zig: terminal/Terminal.zig: Terminal: forwardIndex moves cursor right
func TestForwardIndexMovesCursorRight(t *testing.T) {
	tm := newTerm(t, 8, 3)
	tm.SetCursorPos(2, 5)
	tm.ForwardIndex()
	expectEq(t, tm.cursor().X, 5)
	expectEq(t, tm.cursor().Y, 1)
	// Right of the right margin it still moves, but stops at the screen edge.
	tm.Modes.Set(mode.EnableLeftAndRightMargin, true)
	tm.SetLeftAndRightMargin(3, 5)
	tm.SetCursorPos(1, 7)
	tm.ForwardIndex()
	expectEq(t, tm.cursor().X, 7)
	tm.ForwardIndex()
	expectEq(t, tm.cursor().X, 7)
}

// zig: terminal/Terminal.zig: Terminal: forwardIndex scrolls at right margin
func TestForwardIndexScrollsAtRightMargin(t *testing.T) {
	tm := newTerm(t, 8, 5)
	tm.str(" abcde\n fghij\n klmno\n pqrst\n uvwxy")
	tm.Modes.Set(mode.EnableLeftAndRightMargin, true)
	tm.SetLeftAndRightMargin(3, 5)
	tm.SetTopAndBottomMargin(2, 4)
	tm.SetCursorPos(3, 5)
	tm.ForwardIndex()
	expectEq(t, tm.cursor().X, 4)
	expectEq(t, tm.cursor().Y, 2)
	expectEq(t, tm.PlainString(), " abcde\n fhi j\n kmn o\n prs t\n uvwxy")
}

// zig: terminal/Terminal.zig: Terminal: tabClear single
func TestTabClearSingle(t *testing.T) {
	tm := newTerm(t, 30, 5)
	tm.HorizontalTab()
	tm.TabClear(ansi.TabClearCurrent)
	expect(t, !isDirty(tm, point.Active.At(0, 0)))
	tm.SetCursorPos(1, 1)
	tm.HorizontalTab()
	expectEq(t, tm.cursor().X, 16)
}

// zig: terminal/Terminal.zig: Terminal: tabClear all
func TestTabClearAll(t *testing.T) {
	tm := newTerm(t, 30, 5)
	tm.TabClear(ansi.TabClearAll)
	expect(t, !isDirty(tm, point.Active.At(0, 0)))
	tm.SetCursorPos(1, 1)
	tm.HorizontalTab()
	expectEq(t, tm.cursor().X, 29)
}

// zig: terminal/Terminal.zig: Terminal: eraseDisplay complete preserves cursor
func TestEraseDisplayCompletePreservesCursor(t *testing.T) {
	tm := newTerm(t, 5, 5)
	// Set our cursur
	noErr(t, tm.SetAttribute(sgr.Attribute{Kind: sgr.Bold}))
	tm.str("AAAA")
	expect(t, tm.cursor().StyleID != 0)
	// Erasing the display may detect that our style is no longer in use
	// and prune our style, which we don't want because its still our
	// active cursor.
	tm.EraseDisplay(ansi.EraseDisplayComplete, false)
	expect(t, tm.cursor().StyleID != 0)
}

// zig: terminal/Terminal.zig: Terminal: cursorIsAtPrompt
func TestCursorIsAtPrompt(t *testing.T) {
	tm := newTerm(t, 10, 3)
	expect(t, !tm.CursorIsAtPrompt())
	tm.SemanticPrompt(osc.SemanticPrompt{Action: osc.PromptStart})
	expect(t, tm.CursorIsAtPrompt())
	tm.each("$ ")
	// Input is also a prompt
	tm.SemanticPrompt(osc.SemanticPrompt{Action: osc.EndPromptStartInput})
	expect(t, tm.CursorIsAtPrompt())
	tm.each("ls")
	// But once we say we're starting output, we're not a prompt
	// (cursor is not at x=0, so the Fish heuristic doesn't trigger)
	tm.SemanticPrompt(osc.SemanticPrompt{Action: osc.EndInputStartOutput})
	// Still a prompt because this line has a prompt
	expect(t, tm.CursorIsAtPrompt())
	tm.Linefeed()
	expect(t, !tm.CursorIsAtPrompt())
	// Until we know we're at a prompt again
	tm.Linefeed()
	tm.SemanticPrompt(osc.SemanticPrompt{Action: osc.PromptStart})
	expect(t, tm.CursorIsAtPrompt())
}

// zig: terminal/Terminal.zig: Terminal: cursorIsAtPrompt alternate screen
func TestCursorIsAtPromptAlternateScreen(t *testing.T) {
	tm := newTerm(t, 3, 2)
	expect(t, !tm.CursorIsAtPrompt())
	tm.SemanticPrompt(osc.SemanticPrompt{Action: osc.PromptStart})
	expect(t, tm.CursorIsAtPrompt())
	// Secondary screen is never a prompt
	tm.SwitchScreenMode(Switch1049, true)
	expect(t, !tm.CursorIsAtPrompt())
	tm.SemanticPrompt(osc.SemanticPrompt{Action: osc.PromptStart})
	expect(t, !tm.CursorIsAtPrompt())
}

// zig: terminal/Terminal.zig: Terminal: cursor defaults do not override explicit cursor
func TestCursorDefaultsDoNotOverrideExplicitCursor(t *testing.T) {
	tm := newTerm(t, 10, 10)
	tm.SetCursorStyle(ansi.CursorBlinkingBar)
	expect(t, !tm.Cursor.IsDefault)
	expectEq(t, tm.cursor().Shape, screen.CursorBar)
	expect(t, tm.Modes.Get(mode.CursorBlinking))
	// New defaults are retained without replacing the explicit appearance.
	tm.SetDefaultCursorShape(screen.CursorUnderline)
	tm.SetDefaultCursorBlink(false)
	expectEq(t, tm.Cursor.DefaultShape, screen.CursorUnderline)
	expectEq(t, tm.Cursor.DefaultBlink, false)
	expectEq(t, tm.cursor().Shape, screen.CursorBar)
	expect(t, tm.Modes.Get(mode.CursorBlinking))
	// Selecting the default applies the values that changed above.
	tm.SetCursorStyle(ansi.CursorDefault)
	expect(t, tm.Cursor.IsDefault)
	expectEq(t, tm.cursor().Shape, screen.CursorUnderline)
	expect(t, !tm.Modes.Get(mode.CursorBlinking))
	// A full reset also leaves the cursor on the configured defaults.
	tm.SetCursorStyle(ansi.CursorSteadyBlock)
	tm.FullReset()
	expect(t, tm.Cursor.IsDefault)
	expectEq(t, tm.cursor().Shape, screen.CursorUnderline)
	expect(t, !tm.Modes.Get(mode.CursorBlinking))
}

// zig: terminal/Terminal.zig: Terminal: fullReset with a non-empty saved cursor
func TestFullResetWithANonEmptySavedCursor(t *testing.T) {
	tm := newTerm(t, 80, 80)
	noErr(t, tm.SetAttribute(sgr.Attribute{Kind: sgr.DirectColorFg, RGB: color.RGB{R: 0xFF, G: 0, B: 0x7F}}))
	noErr(t, tm.SetAttribute(sgr.Attribute{Kind: sgr.DirectColorBg, RGB: color.RGB{R: 0xFF, G: 0, B: 0x7F}}))
	tm.SaveCursor()
	tm.FullReset()
	expect(t, cellAt(tm, point.Active.At(tm.cursor().X, tm.cursor().Y)).Cell.StyleID() == 0)
	expectEq(t, tm.cursor().StyleID, 0)
}

// zig: terminal/Terminal.zig: Terminal: softReset margins
func TestSoftResetMargins(t *testing.T) {
	tm := newTerm(t, 10, 10)
	tm.SetTopAndBottomMargin(3, 4)
	tm.Modes.Set(mode.EnableLeftAndRightMargin, true)
	tm.SetLeftAndRightMargin(5, 6)
	tm.SoftReset()
	expect(t, !tm.Modes.Get(mode.EnableLeftAndRightMargin))
	expectEq(t, tm.Region, point.Region{Top: 0, Bottom: 9, Left: 0, Right: 9})
}

// zig: terminal/Terminal.zig: Terminal: softReset keeps the cursor and screen
func TestSoftResetKeepsTheCursorAndScreen(t *testing.T) {
	tm := newTerm(t, 10, 10)
	tm.str("hello")
	tm.SetCursorPos(6, 5)
	tm.SoftReset()
	expectEq(t, tm.cursor().X, 4)
	expectEq(t, tm.cursor().Y, 5)
	expectEq(t, tm.PlainString(), "hello")
}

// zig: terminal/Terminal.zig: Terminal: softReset saved cursor
func TestSoftResetSavedCursor(t *testing.T) {
	tm := newTerm(t, 10, 10)
	tm.SetCursorPos(6, 5)
	noErr(t, tm.SetAttribute(sgr.Attribute{Kind: sgr.Bold}))
	tm.SaveCursor()
	tm.SoftReset()
	tm.RestoreCursor()
	expectEq(t, tm.cursor().X, 0)
	expectEq(t, tm.cursor().Y, 0)
	expect(t, tm.cursor().Style.Flags&page.Bold == 0)
}

// zig: terminal/Terminal.zig: Terminal: resize with reflow and saved cursor
func TestResizeWithReflowAndSavedCursor(t *testing.T) {
	tm := newTerm(t, 2, 3)
	tm.str("1A2B")
	tm.SetCursorPos(2, 2)
	expectEq(t, cellAt(tm, point.Active.At(tm.cursor().X, tm.cursor().Y)).Cell.Codepoint(), 'B')
	expectEq(t, tm.PlainString(), "1A\n2B")
	tm.SaveCursor()
	noErr(t, tm.Resize(Resize{Cols: 5, Rows: 3}))
	tm.RestoreCursor()
	expectEq(t, tm.PlainString(), "1A2B")
	// Verify our cursor is still in the same place
	expectEq(t, cellAt(tm, point.Active.At(tm.cursor().X, tm.cursor().Y)).Cell.Codepoint(), 'B')
}

// zig: terminal/Terminal.zig: Terminal: resize with reflow and saved cursor pending wrap
func TestResizeWithReflowAndSavedCursorPendingWrap(t *testing.T) {
	tm := newTerm(t, 2, 3)
	tm.str("1A2B")
	expectEq(t, cellAt(tm, point.Active.At(tm.cursor().X, tm.cursor().Y)).Cell.Codepoint(), 'B')
	expectEq(t, tm.PlainString(), "1A\n2B")
	tm.SaveCursor()
	noErr(t, tm.Resize(Resize{Cols: 5, Rows: 3}))
	tm.RestoreCursor()
	expectEq(t, tm.PlainString(), "1A2B")
	// Pending wrap should be reset
	tm.put('X')
	expectEq(t, tm.PlainString(), "1A2BX")
}

// zig: terminal/Terminal.zig: Terminal: saved cursor survives repeated widening
func TestSavedCursorSurvivesRepeatedWidening(t *testing.T) {
	tm := newTerm(t, 4, 5)
	tm.str("abc\nAAA|")
	tm.SaveCursor()
	noErr(t, tm.Resize(Resize{Cols: 5, Rows: 5}))
	noErr(t, tm.Resize(Resize{Cols: 6, Rows: 5}))
	tm.RestoreCursor()
	tm.put('X')
	expectEq(t, tm.PlainString(), "abc\nAAA|X")
}

// zig: terminal/Terminal.zig: Terminal: mode 47 copies cursor both directions
func TestMode47CopiesCursorBothDirections(t *testing.T) {
	tm := newTerm(t, 5, 5)
	// Color our cursor red
	noErr(t, tm.SetAttribute(sgr.Attribute{Kind: sgr.DirectColorFg, RGB: color.RGB{R: 0xFF, G: 0, B: 0x7F}}))
	// Go to alt screen with mode 47
	tm.SwitchScreenMode(Switch47, true)
	expectEq(t, tm.Screens.ActiveKey(), screen.Alternate)
	// Verify that our style is set
	{
		expect(t, tm.cursor().StyleID != 0)
		pg := tm.cursor().Page()
		expectEq(t, pg.Styles.Count(), 1)
		expect(t, pg.Styles.RefCount(tm.cursor().StyleID) > 0)
	}
	// Set a new style
	noErr(t, tm.SetAttribute(sgr.Attribute{Kind: sgr.DirectColorFg, RGB: color.RGB{R: 0, G: 0xFF, B: 0}}))
	// Go back to primary
	tm.SwitchScreenMode(Switch47, false)
	expectEq(t, tm.Screens.ActiveKey(), screen.Primary)
	// Verify that our style is still set
	{
		expect(t, tm.cursor().StyleID != 0)
		pg := tm.cursor().Page()
		expectEq(t, pg.Styles.Count(), 1)
		expect(t, pg.Styles.RefCount(tm.cursor().StyleID) > 0)
	}
}

// zig: terminal/Terminal.zig: Terminal: mode 1047 copies cursor both directions
func TestMode1047CopiesCursorBothDirections(t *testing.T) {
	tm := newTerm(t, 5, 5)
	// Color our cursor red
	noErr(t, tm.SetAttribute(sgr.Attribute{Kind: sgr.DirectColorFg, RGB: color.RGB{R: 0xFF, G: 0, B: 0x7F}}))
	// Go to alt screen with mode 47
	tm.SwitchScreenMode(Switch1047, true)
	expectEq(t, tm.Screens.ActiveKey(), screen.Alternate)
	// Verify that our style is set
	{
		expect(t, tm.cursor().StyleID != 0)
		pg := tm.cursor().Page()
		expectEq(t, pg.Styles.Count(), 1)
		expect(t, pg.Styles.RefCount(tm.cursor().StyleID) > 0)
	}
	// Set a new style
	noErr(t, tm.SetAttribute(sgr.Attribute{Kind: sgr.DirectColorFg, RGB: color.RGB{R: 0, G: 0xFF, B: 0}}))
	// Go back to primary
	tm.SwitchScreenMode(Switch1047, false)
	expectEq(t, tm.Screens.ActiveKey(), screen.Primary)
	// Verify that our style is still set
	{
		expect(t, tm.cursor().StyleID != 0)
		pg := tm.cursor().Page()
		expectEq(t, pg.Styles.Count(), 1)
		expect(t, pg.Styles.RefCount(tm.cursor().StyleID) > 0)
	}
}

// zig: terminal/Terminal.zig: Terminal: deleteLines wide char at right margin with full clear
func TestDeleteLinesWideCharAtRightMarginWithFullClear(t *testing.T) {
	tm := newTerm(t, 80, 24)
	// Place a wide character at col 39 (1-indexed) on several rows.
	// The wide cell lands at col 38 (0-indexed) with spacer_tail at col 39.
	tm.SetCursorPos(10, 39)
	tm.put(0x4E2D)
	// Set left/right scroll margins so scrolling_region.right = 38.
	// clearCells will clear cells[4..39], which includes the wide cell
	// at col 38 but NOT the spacer_tail at col 39.
	tm.Modes.Set(mode.EnableLeftAndRightMargin, true)
	tm.SetLeftAndRightMargin(5, 39)
	// scrollUp with count >= region height causes deleteLines to clear
	// ALL rows without any shifting, so rowWillBeShifted is never called
	// and the orphaned spacer_tail at col 39 triggers a page integrity
	// violation in clearCells.
	tm.ScrollUp(tm.Rows)
}

// zig: terminal/Terminal.zig: Terminal: scroll region linefeed recycled row has default metadata
func TestScrollRegionLinefeedRecycledRowHasDefaultMetadata(t *testing.T) {
	tm := newTerm(t, 5, 5)
	// A soft-wrapped line across rows 0-2 so that row 1 has both wrap
	// flags set. Mark row 1 as a prompt as well (OSC 133 A would).
	for range 12 {
		tm.put('A')
	}
	cellAt(tm, point.Active.At(0, 1)).Row.SetSemanticPrompt(page.PromptPrimary)
	// DECSTBM rows 2-4, cursor to the region bottom, and linefeed:
	// row 1 is discarded and its Row storage recycled as the new
	// blank region-bottom row.
	tm.SetTopAndBottomMargin(2, 4)
	tm.SetCursorPos(4, 1)
	tm.Linefeed()
	{
		rac := cellAt(tm, point.Active.At(0, 3))
		expect(t, !rac.Row.Wrap())
		expect(t, !rac.Row.WrapContinuation())
		expectEq(t, rac.Row.SemanticPrompt(), page.PromptNone)
	}
}

// zig: terminal/Terminal.zig: Terminal: resize grows rows while viewport is scrolled up, cursor not at bottom
func TestResizeGrowsRowsWhileViewportIsScrolledUpCursorNotAtBottom(t *testing.T) {
	tm := newTerm(t, 5, 3)
	tm.str("1\r\n2\r\n3\r\n4\r\n5\r\n6")
	tm.SetCursorPos(1, 1)
	tm.ScrollDelta(-1)
	expectEq(t, tm.Screen().Pages.Viewport(), pagelist.ViewportPin)
	// The cursor isn't at the bottom, so no scrollback is pulled down and
	// the viewport stays scrolled up.
	noErr(t, tm.Resize(Resize{Cols: 5, Rows: 6}))
	expectEq(t, tm.Screen().Pages.Viewport(), pagelist.ViewportPin)
}
