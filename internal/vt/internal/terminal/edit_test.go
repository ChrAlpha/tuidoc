package terminal

import (
	"testing"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/ansi"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/color"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/mode"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/page"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/point"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/sgr"
)

// zig: terminal/Terminal.zig: Terminal: eraseChars simple operation
func TestEraseCharsSimpleOperation(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.each("ABC")
	tm.SetCursorPos(1, 1)
	tm.Screen().Pages.ClearDirty()
	tm.EraseChars(2)
	tm.put('X')
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expect(t, !isDirty(tm, point.Active.At(0, 1)))
	expectEq(t, tm.PlainString(), "X C")
}

// zig: terminal/Terminal.zig: Terminal: eraseChars minimum one
func TestEraseCharsMinimumOne(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.each("ABC")
	tm.SetCursorPos(1, 1)
	tm.Screen().Pages.ClearDirty()
	tm.EraseChars(0)
	tm.put('X')
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expectEq(t, tm.PlainString(), "XBC")
}

// zig: terminal/Terminal.zig: Terminal: eraseChars beyond screen edge
func TestEraseCharsBeyondScreenEdge(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.each("  ABC")
	tm.SetCursorPos(1, 4)
	tm.EraseChars(10)
	expectEq(t, tm.PlainString(), "  A")
}

// zig: terminal/Terminal.zig: Terminal: eraseChars wide character
func TestEraseCharsWideCharacter(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.put('橋')
	tm.each("BC")
	tm.SetCursorPos(1, 1)
	tm.EraseChars(1)
	tm.put('X')
	expectEq(t, tm.PlainString(), "X BC")
}

// zig: terminal/Terminal.zig: Terminal: eraseChars resets pending wrap
func TestEraseCharsResetsPendingWrap(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.each("ABCDE")
	expect(t, tm.cursor().PendingWrap)
	tm.EraseChars(1)
	expect(t, !tm.cursor().PendingWrap)
	tm.put('X')
	expectEq(t, tm.PlainString(), "ABCDX")
}

// zig: terminal/Terminal.zig: Terminal: eraseChars resets wrap
func TestEraseCharsResetsWrap(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.each("ABCDE123")
	expect(t, cellAt(tm, point.Active.At(0, 0)).Row.Wrap())
	tm.SetCursorPos(1, 1)
	tm.EraseChars(1)
	expect(t, !cellAt(tm, point.Active.At(0, 0)).Row.Wrap())
	tm.put('X')
	expectEq(t, tm.PlainString(), "XBCDE\n123")
}

// zig: terminal/Terminal.zig: Terminal: eraseChars preserves background sgr
func TestEraseCharsPreservesBackgroundSgr(t *testing.T) {
	tm := newTerm(t, 10, 10)
	tm.each("ABC")
	tm.SetCursorPos(1, 1)
	noErr(t, tm.SetAttribute(sgr.Attribute{Kind: sgr.DirectColorBg, RGB: color.RGB{R: 0xFF, G: 0, B: 0}}))
	tm.EraseChars(2)
	{
		expectEq(t, tm.PlainString(), "  C")
		{
			lc := cellAt(tm, point.Active.At(0, 0))
			expectEq(t, lc.Cell.ContentTag(), page.ContentBgRGB)
			expectEq(t, rgbOf(lc.Cell), color.RGB{R: 0xFF, G: 0, B: 0})
		}
		{
			lc := cellAt(tm, point.Active.At(1, 0))
			expectEq(t, lc.Cell.ContentTag(), page.ContentBgRGB)
			expectEq(t, rgbOf(lc.Cell), color.RGB{R: 0xFF, G: 0, B: 0})
		}
	}
}

// zig: terminal/Terminal.zig: Terminal: eraseChars handles refcounted styles
func TestEraseCharsHandlesRefcountedStyles(t *testing.T) {
	tm := newTerm(t, 10, 10)
	noErr(t, tm.SetAttribute(sgr.Attribute{Kind: sgr.Bold}))
	tm.put('A')
	tm.put('B')
	noErr(t, tm.SetAttribute(sgr.Attribute{Kind: sgr.Unset}))
	tm.put('C')
	// verify we have styles in our style map
	pg := tm.cursor().Page()
	expectEq(t, pg.Styles.Count(), 1)
	tm.SetCursorPos(1, 1)
	tm.EraseChars(2)
	// verify we have no styles in our style map
	expectEq(t, pg.Styles.Count(), 0)
}

// zig: terminal/Terminal.zig: Terminal: eraseChars protected attributes respected with iso
func TestEraseCharsProtectedAttributesRespectedWithIso(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.SetProtectedMode(ansi.ProtectedISO)
	tm.each("ABC")
	tm.SetCursorPos(1, 1)
	tm.EraseChars(2)
	expectEq(t, tm.PlainString(), "ABC")
}

// zig: terminal/Terminal.zig: Terminal: eraseChars protected attributes ignored with dec most recent
func TestEraseCharsProtectedAttributesIgnoredWithDecMostRecent(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.SetProtectedMode(ansi.ProtectedISO)
	tm.each("ABC")
	tm.SetProtectedMode(ansi.ProtectedDEC)
	tm.SetProtectedMode(ansi.ProtectedOff)
	tm.SetCursorPos(1, 1)
	tm.EraseChars(2)
	expectEq(t, tm.PlainString(), "  C")
}

// zig: terminal/Terminal.zig: Terminal: eraseChars protected attributes ignored with dec set
func TestEraseCharsProtectedAttributesIgnoredWithDecSet(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.SetProtectedMode(ansi.ProtectedDEC)
	tm.each("ABC")
	tm.SetCursorPos(1, 1)
	tm.EraseChars(2)
	expectEq(t, tm.PlainString(), "  C")
}

// zig: terminal/Terminal.zig: Terminal: eraseChars wide char boundary conditions
func TestEraseCharsWideCharBoundaryConditions(t *testing.T) {
	tm := newTerm(t, 8, 1)
	tm.str("😀a😀b😀")
	expectEq(t, tm.PlainString(), "😀a😀b😀")
	tm.SetCursorPos(1, 2)
	tm.EraseChars(3)
	tm.cursor().Page().AssertIntegrity()
	expectEq(t, tm.PlainString(), "     b😀")
}

// zig: terminal/Terminal.zig: Terminal: eraseChars wide char splits proper cell boundaries
func TestEraseCharsWideCharSplitsProperCellBoundaries(t *testing.T) {
	tm := newTerm(t, 30, 1)
	// This is a test for a bug: https://github.com/ghostty-org/ghostty/issues/2817
	// To explain the setup:
	// (1) We need our wide characters starting on an even (1-based) column.
	// (2) We need our cursor to be in the middle somewhere.
	// (3) We need our count to be less than our cursor X and on a split cell.
	// The bug was that we split the wrong cell boundaries.
	tm.str("x食べて下さい")
	expectEq(t, tm.PlainString(), "x食べて下さい")
	tm.SetCursorPos(1, 6)
	tm.EraseChars(4)
	tm.cursor().Page().AssertIntegrity()
	expectEq(t, tm.PlainString(), "x食べ    さい")
}

// zig: terminal/Terminal.zig: Terminal: eraseChars wide char wrap boundary conditions
func TestEraseCharsWideCharWrapBoundaryConditions(t *testing.T) {
	tm := newTerm(t, 8, 3)
	tm.str(".......😀abcde😀......")
	{
		expectEq(t, tm.PlainString(), ".......\n😀abcde\n😀......")
		expectEq(t, tm.PlainStringUnwrapped(), ".......😀abcde😀......")
	}
	tm.SetCursorPos(2, 2)
	tm.EraseChars(3)
	tm.cursor().Page().AssertIntegrity()
	{
		expectEq(t, tm.PlainString(), ".......\n    cde\n😀......")
		expectEq(t, tm.PlainStringUnwrapped(), ".......     cde\n😀......")
	}
}

// zig: terminal/Terminal.zig: Terminal: eraseChars clearing wrapped wide char marks spacer head row dirty
func TestEraseCharsClearingWrappedWideCharMarksSpacerHeadRowDirty(t *testing.T) {
	tm := newTerm(t, 5, 3)
	// The wide char doesn't fit so it wraps, leaving a spacer head at
	// the end of the first row.
	tm.str("ABCD字")
	{
		lc := cellAt(tm, point.Screen.At(4, 0))
		expectEq(t, lc.Cell.Wide(), page.SpacerHead)
		expect(t, lc.Row.Wrap())
	}
	tm.SetCursorPos(2, 1)
	tm.Screen().Pages.ClearDirty()
	tm.EraseChars(1)
	tm.cursor().Page().AssertIntegrity()
	// Erasing the wide char also clears the spacer head on the previous
	// row, so that row must be dirty too.
	expect(t, isDirty(tm, point.Screen.At(0, 0)))
	expect(t, isDirty(tm, point.Screen.At(0, 1)))
	expect(t, !isDirty(tm, point.Screen.At(0, 2)))
	expectEq(t, cellAt(tm, point.Screen.At(4, 0)).Cell.Wide(), page.Narrow)
}

// zig: terminal/Terminal.zig: Terminal: DECALN
func TestDECALN(t *testing.T) {
	tm := newTerm(t, 2, 2)
	// Initial value
	tm.put('A')
	tm.CarriageReturn()
	tm.Linefeed()
	tm.put('B')
	noErr(t, tm.Decaln())
	expectEq(t, tm.cursor().Y, 0)
	expectEq(t, tm.cursor().X, 0)
	for y := range tm.Rows {
		expect(t, isDirty(tm, point.Active.At(0, y)))
	}
	expectEq(t, tm.PlainString(), "EE\nEE")
}

// zig: terminal/Terminal.zig: Terminal: DECALN resets graphemes with protected mode
func TestDECALNResetsGraphemesWithProtectedMode(t *testing.T) {
	tm := newTerm(t, 3, 3)
	// Add protected mode. A previous version of DECALN accidentally preserved
	// protected mode which left dangling managed memory.
	tm.SetProtectedMode(ansi.ProtectedISO)
	// This is: 👨‍👩‍👧 (which may or may not render correctly)
	tm.Modes.Set(mode.GraphemeCluster, true)
	tm.put(0x1F468)
	tm.put(0x200D)
	tm.put(0x1F469)
	tm.put(0x200D)
	tm.put(0x1F467)
	noErr(t, tm.Decaln())
	expectEq(t, tm.cursor().Y, 0)
	expectEq(t, tm.cursor().X, 0)
	expect(t, tm.cursor().Protected)
	expect(t, tm.Screen().ProtectedMode == ansi.ProtectedISO)
	for y := range tm.Rows {
		expect(t, isDirty(tm, point.Active.At(0, y)))
	}
	expectEq(t, tm.PlainString(), "EEE\nEEE\nEEE")
}

// zig: terminal/Terminal.zig: Terminal: insertBlanks zero
func TestInsertBlanksZero(t *testing.T) {
	tm := newTerm(t, 5, 2)
	tm.put('A')
	tm.put('B')
	tm.put('C')
	tm.SetCursorPos(1, 1)
	tm.InsertBlanks(0)
	expectEq(t, tm.PlainString(), "ABC")
}

// zig: terminal/Terminal.zig: Terminal: insertBlanks
func TestInsertBlanks(t *testing.T) {
	// NOTE: this is not verified with conformance tests, so these
	// tests might actually be verifying wrong behavior.
	tm := newTerm(t, 5, 2)
	tm.put('A')
	tm.put('B')
	tm.put('C')
	tm.SetCursorPos(1, 1)
	tm.Screen().Pages.ClearDirty()
	tm.InsertBlanks(2)
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expect(t, !isDirty(tm, point.Active.At(0, 1)))
	expectEq(t, tm.PlainString(), "  ABC")
}

// zig: terminal/Terminal.zig: Terminal: insertBlanks pushes off end
func TestInsertBlanksPushesOffEnd(t *testing.T) {
	// NOTE: this is not verified with conformance tests, so these
	// tests might actually be verifying wrong behavior.
	tm := newTerm(t, 3, 2)
	tm.put('A')
	tm.put('B')
	tm.put('C')
	tm.SetCursorPos(1, 1)
	tm.Screen().Pages.ClearDirty()
	tm.InsertBlanks(2)
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expectEq(t, tm.PlainString(), "  A")
}

// zig: terminal/Terminal.zig: Terminal: insertBlanks more than size
func TestInsertBlanksMoreThanSize(t *testing.T) {
	// NOTE: this is not verified with conformance tests, so these
	// tests might actually be verifying wrong behavior.
	tm := newTerm(t, 3, 2)
	tm.put('A')
	tm.put('B')
	tm.put('C')
	tm.SetCursorPos(1, 1)
	tm.Screen().Pages.ClearDirty()
	tm.InsertBlanks(5)
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expectEq(t, tm.PlainString(), "")
}

// zig: terminal/Terminal.zig: Terminal: insertBlanks preserves background sgr
func TestInsertBlanksPreservesBackgroundSgr(t *testing.T) {
	tm := newTerm(t, 10, 10)
	tm.each("ABC")
	tm.SetCursorPos(1, 1)
	noErr(t, tm.SetAttribute(sgr.Attribute{Kind: sgr.DirectColorBg, RGB: color.RGB{R: 0xFF, G: 0, B: 0}}))
	tm.InsertBlanks(2)
	expectEq(t, tm.PlainString(), "  ABC")
	{
		lc := cellAt(tm, point.Active.At(0, 0))
		expectEq(t, lc.Cell.ContentTag(), page.ContentBgRGB)
		expectEq(t, rgbOf(lc.Cell), color.RGB{R: 0xFF, G: 0, B: 0})
	}
}

// zig: terminal/Terminal.zig: Terminal: insertBlanks shift off screen
func TestInsertBlanksShiftOffScreen(t *testing.T) {
	tm := newTerm(t, 5, 10)
	tm.each("  ABC")
	tm.SetCursorPos(1, 3)
	tm.Screen().Pages.ClearDirty()
	tm.InsertBlanks(2)
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	tm.put('X')
	expectEq(t, tm.PlainString(), "  X A")
}

// zig: terminal/Terminal.zig: Terminal: insertBlanks split multi-cell character
func TestInsertBlanksSplitMultiCellCharacter(t *testing.T) {
	tm := newTerm(t, 5, 10)
	tm.each("123")
	tm.put('橋')
	tm.SetCursorPos(1, 1)
	tm.Screen().Pages.ClearDirty()
	tm.InsertBlanks(1)
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expectEq(t, tm.PlainString(), " 123")
}

// zig: terminal/Terminal.zig: Terminal: insertBlanks deleting graphemes
func TestInsertBlanksDeletingGraphemes(t *testing.T) {
	tm := newTerm(t, 5, 5)
	// Disable grapheme clustering
	tm.Modes.Set(mode.GraphemeCluster, true)
	tm.str("ABC")
	// This is: 👨‍👩‍👧 (which may or may not render correctly)
	tm.put(0x1F468)
	tm.put(0x200D)
	tm.put(0x1F469)
	tm.put(0x200D)
	tm.put(0x1F467)
	// We should have one cell with graphemes
	pg := tm.cursor().Page()
	expectEq(t, pg.GraphemeCount(), 1)
	tm.SetCursorPos(1, 1)
	tm.Screen().Pages.ClearDirty()
	tm.InsertBlanks(4)
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expectEq(t, tm.PlainString(), "    A")
	// We should have no graphemes
	expectEq(t, pg.GraphemeCount(), 0)
}

// zig: terminal/Terminal.zig: Terminal: insertBlanks shift graphemes
func TestInsertBlanksShiftGraphemes(t *testing.T) {
	tm := newTerm(t, 5, 5)
	// Enable grapheme clustering
	tm.Modes.Set(mode.GraphemeCluster, true)
	tm.str("A")
	// This is: 👨‍👩‍👧 (which may or may not render correctly)
	tm.put(0x1F468)
	tm.put(0x200D)
	tm.put(0x1F469)
	tm.put(0x200D)
	tm.put(0x1F467)
	// We should have one cell with graphemes
	pg := tm.cursor().Page()
	expectEq(t, pg.GraphemeCount(), 1)
	tm.SetCursorPos(1, 1)
	tm.Screen().Pages.ClearDirty()
	tm.InsertBlanks(1)
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expectEq(t, tm.PlainString(), " A👨‍👩‍👧")
	// We should have no graphemes
	expectEq(t, pg.GraphemeCount(), 1)
}

// zig: terminal/Terminal.zig: Terminal: insertBlanks split multi-cell character from tail
func TestInsertBlanksSplitMultiCellCharacterFromTail(t *testing.T) {
	tm := newTerm(t, 5, 10)
	tm.str("橋123")
	tm.SetCursorPos(1, 2)
	tm.InsertBlanks(1)
	expectEq(t, tm.PlainString(), "   12")
}

// zig: terminal/Terminal.zig: Terminal: insertBlanks shifts hyperlinks
func TestInsertBlanksShiftsHyperlinks(t *testing.T) {
	// osc "8;;http://example.com"
	// printf "link"
	// printf "\r"
	// csi "3@"
	// echo
	//
	// link should be preserved, blanks should not be linked
	tm := newTerm(t, 10, 2)
	noErr(t, tm.Screen().StartHyperlink("http://example.com", "", false))
	tm.str("ABC")
	tm.SetCursorPos(1, 1)
	tm.InsertBlanks(2)
	expectEq(t, tm.PlainString(), "  ABC")
	// Verify all our cells have a hyperlink
	for x := 2; x < 5; x++ {
		lc := cellAt(tm, point.Screen.At(x, 0))
		expect(t, lc.Row.Hyperlink())
		expect(t, lc.Cell.Hyperlink())
		expectEq(t, linkOf(lc), 1)
	}
	for x := range 2 {
		lc := cellAt(tm, point.Screen.At(x, 0))
		expect(t, !lc.Cell.Hyperlink())
		expectEq(t, linkOf(lc), 0)
	}
}

// zig: terminal/Terminal.zig: Terminal: insertBlanks pushes hyperlink off end completely
func TestInsertBlanksPushesHyperlinkOffEndCompletely(t *testing.T) {
	tm := newTerm(t, 3, 2)
	noErr(t, tm.Screen().StartHyperlink("http://example.com", "", false))
	tm.str("ABC")
	tm.SetCursorPos(1, 1)
	tm.InsertBlanks(3)
	expectEq(t, tm.PlainString(), "")
	for x := range 3 {
		lc := cellAt(tm, point.Screen.At(x, 0))
		expect(t, !lc.Row.Hyperlink())
		expect(t, !lc.Cell.Hyperlink())
		expectEq(t, linkOf(lc), 0)
	}
}

// zig: terminal/Terminal.zig: Terminal: deleteChars
func TestDeleteChars(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.each("ABCDE")
	tm.SetCursorPos(1, 2)
	tm.Screen().Pages.ClearDirty()
	tm.DeleteChars(2)
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expectEq(t, tm.PlainString(), "ADE")
}

// zig: terminal/Terminal.zig: Terminal: deleteChars zero count
func TestDeleteCharsZeroCount(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.each("ABCDE")
	tm.SetCursorPos(1, 2)
	tm.Screen().Pages.ClearDirty()
	tm.DeleteChars(0)
	expect(t, !isDirty(tm, point.Active.At(0, 0)))
	expectEq(t, tm.PlainString(), "ABCDE")
}

// zig: terminal/Terminal.zig: Terminal: deleteChars more than half
func TestDeleteCharsMoreThanHalf(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.each("ABCDE")
	tm.SetCursorPos(1, 2)
	tm.Screen().Pages.ClearDirty()
	tm.DeleteChars(3)
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expectEq(t, tm.PlainString(), "AE")
}

// zig: terminal/Terminal.zig: Terminal: deleteChars more than line width
func TestDeleteCharsMoreThanLineWidth(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.each("ABCDE")
	tm.SetCursorPos(1, 2)
	tm.Screen().Pages.ClearDirty()
	tm.DeleteChars(10)
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expectEq(t, tm.PlainString(), "A")
}

// zig: terminal/Terminal.zig: Terminal: deleteChars should shift left
func TestDeleteCharsShouldShiftLeft(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.each("ABCDE")
	tm.SetCursorPos(1, 2)
	tm.Screen().Pages.ClearDirty()
	tm.DeleteChars(1)
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expectEq(t, tm.PlainString(), "ACDE")
}

// zig: terminal/Terminal.zig: Terminal: deleteChars resets pending wrap
func TestDeleteCharsResetsPendingWrap(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.each("ABCDE")
	expect(t, tm.cursor().PendingWrap)
	tm.DeleteChars(1)
	expect(t, !tm.cursor().PendingWrap)
	tm.put('X')
	expectEq(t, tm.PlainString(), "ABCDX")
}

// zig: terminal/Terminal.zig: Terminal: deleteChars resets wrap
func TestDeleteCharsResetsWrap(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.each("ABCDE123")
	expect(t, cellAt(tm, point.Active.At(0, 0)).Row.Wrap())
	tm.SetCursorPos(1, 1)
	tm.DeleteChars(1)
	expect(t, !cellAt(tm, point.Active.At(0, 0)).Row.Wrap())
	tm.put('X')
	expectEq(t, tm.PlainString(), "XCDE\n123")
}

// zig: terminal/Terminal.zig: Terminal: deleteChars simple operation
func TestDeleteCharsSimpleOperation(t *testing.T) {
	tm := newTerm(t, 10, 10)
	tm.str("ABC123")
	tm.SetCursorPos(1, 3)
	tm.Screen().Pages.ClearDirty()
	tm.DeleteChars(2)
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expectEq(t, tm.PlainString(), "AB23")
}

// zig: terminal/Terminal.zig: Terminal: deleteChars preserves background sgr
func TestDeleteCharsPreservesBackgroundSgr(t *testing.T) {
	tm := newTerm(t, 10, 10)
	tm.each("ABC123")
	tm.SetCursorPos(1, 3)
	noErr(t, tm.SetAttribute(sgr.Attribute{Kind: sgr.DirectColorBg, RGB: color.RGB{R: 0xFF, G: 0, B: 0}}))
	tm.DeleteChars(2)
	expectEq(t, tm.PlainString(), "AB23")
	for x := tm.Cols - 2; x < tm.Cols; x++ {
		lc := cellAt(tm, point.Active.At(x, 0))
		expectEq(t, lc.Cell.ContentTag(), page.ContentBgRGB)
		expectEq(t, rgbOf(lc.Cell), color.RGB{R: 0xFF, G: 0, B: 0})
	}
}

// zig: terminal/Terminal.zig: Terminal: deleteChars split wide character from spacer tail
func TestDeleteCharsSplitWideCharacterFromSpacerTail(t *testing.T) {
	tm := newTerm(t, 6, 10)
	tm.str("A橋123")
	tm.SetCursorPos(1, 3)
	tm.DeleteChars(1)
	expectEq(t, tm.PlainString(), "A 123")
}

// zig: terminal/Terminal.zig: Terminal: deleteChars split wide character from wide
func TestDeleteCharsSplitWideCharacterFromWide(t *testing.T) {
	tm := newTerm(t, 6, 10)
	tm.str("橋123")
	tm.SetCursorPos(1, 1)
	tm.DeleteChars(1)
	{
		lc := cellAt(tm, point.Screen.At(0, 0))
		expectEq(t, lc.Cell.Codepoint(), 0)
		expectEq(t, lc.Cell.Wide(), page.Narrow)
	}
	{
		lc := cellAt(tm, point.Screen.At(1, 0))
		expectEq(t, lc.Cell.Codepoint(), '1')
		expectEq(t, lc.Cell.Wide(), page.Narrow)
	}
}

// zig: terminal/Terminal.zig: Terminal: deleteChars split wide character from end
func TestDeleteCharsSplitWideCharacterFromEnd(t *testing.T) {
	tm := newTerm(t, 6, 10)
	tm.str("A橋123")
	tm.SetCursorPos(1, 1)
	tm.DeleteChars(1)
	{
		lc := cellAt(tm, point.Screen.At(0, 0))
		expectEq(t, lc.Cell.Codepoint(), 0x6A4B)
		expectEq(t, lc.Cell.Wide(), page.WideChar)
	}
	{
		lc := cellAt(tm, point.Screen.At(1, 0))
		expectEq(t, lc.Cell.Codepoint(), 0)
		expectEq(t, lc.Cell.Wide(), page.SpacerTail)
	}
}

// zig: terminal/Terminal.zig: Terminal: deleteChars with a spacer head at the end
func TestDeleteCharsWithASpacerHeadAtTheEnd(t *testing.T) {
	tm := newTerm(t, 5, 10)
	tm.str("0123橋123")
	{
		lc := cellAt(tm, point.Screen.At(4, 0))
		expectEq(t, lc.Cell.Wide(), page.SpacerHead)
		expect(t, lc.Row.Wrap())
	}
	tm.SetCursorPos(1, 1)
	tm.DeleteChars(1)
	{
		lc := cellAt(tm, point.Screen.At(3, 0))
		expectEq(t, lc.Cell.Codepoint(), 0)
		expectEq(t, lc.Cell.Wide(), page.Narrow)
	}
}

// zig: terminal/Terminal.zig: Terminal: deleteChars split wide character tail
func TestDeleteCharsSplitWideCharacterTail(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.SetCursorPos(1, tm.Cols-1)
	tm.put(0x6A4B)
	tm.CarriageReturn()
	tm.DeleteChars(tm.Cols - 1)
	tm.put('0')
	expectEq(t, tm.PlainString(), "0")
}

// zig: terminal/Terminal.zig: Terminal: deleteChars wide char boundary conditions
func TestDeleteCharsWideCharBoundaryConditions(t *testing.T) {
	tm := newTerm(t, 8, 1)
	// EXPLANATION(qwerasd):
	//
	// There are 3 or 4 boundaries to be concerned with in deleteChars,
	// depending on how you count them. Consider the following terminal:
	//
	//   +--------+
	// 0 |.ABCDEF.|
	//   : ^      : (^ = cursor)
	//   +--------+
	//
	// if we DCH 3 we get
	//
	//   +--------+
	// 0 |.DEF....|
	//   +--------+
	//
	// The boundaries exist at the following points then:
	//
	//   +--------+
	// 0 |.ABCDEF.|
	//   :11 22 33:
	//   +--------+
	//
	// I'm counting 2 for double since it's both the end of the deleted
	// content and the start of the content that is shifted in to place.
	//
	// Now consider wide characters (represented as `WW`) at these boundaries:
	//
	//   +--------+
	// 0 |WWaWWbWW|
	//   : ^      : (^ = cursor)
	//   : ^^^    : (^ = deleted by DCH 3)
	//   +--------+
	//
	// -> DCH 3
	// -> The first 2 wide characters are split & destroyed (verified in xterm)
	//
	//   +--------+
	// 0 |..bWW...|
	//   +--------+
	tm.str("😀a😀b😀")
	expectEq(t, tm.PlainString(), "😀a😀b😀")
	tm.SetCursorPos(1, 2)
	tm.DeleteChars(3)
	tm.cursor().Page().AssertIntegrity()
	expectEq(t, tm.PlainString(), "  b😀")
}

// zig: terminal/Terminal.zig: Terminal: deleteChars wide char wrap boundary conditions
func TestDeleteCharsWideCharWrapBoundaryConditions(t *testing.T) {
	tm := newTerm(t, 8, 3)
	// EXPLANATION(qwerasd):
	// (cont. from "Terminal: deleteChars wide char boundary conditions")
	//
	// Additionally consider soft-wrapped wide chars (`H` = spacer head):
	//
	//   +--------+
	// 0 |.......H…
	// 1 …WWabcdeH…
	//   : ^      : (^ = cursor)
	//   : ^^^    : (^ = deleted by DCH 3)
	// 2 …WW......|
	//   +--------+
	//
	// -> DCH 3
	// -> First wide character split and destroyed, including spacer head,
	//    second spacer head removed (verified in xterm).
	// -> Wrap state of row reset
	//
	//   +--------+
	// 0 |........|
	// 1 |.cde....|
	// 2 |WW......|
	//   +--------+
	//
	tm.str(".......😀abcde😀......")
	{
		expectEq(t, tm.PlainString(), ".......\n😀abcde\n😀......")
		expectEq(t, tm.PlainStringUnwrapped(), ".......😀abcde😀......")
	}
	tm.SetCursorPos(2, 2)
	tm.Screen().Pages.ClearDirty()
	tm.DeleteChars(3)
	tm.cursor().Page().AssertIntegrity()
	// Deleting the wide char also clears the spacer head on the previous
	// row, so that row must be dirty too.
	expect(t, isDirty(tm, point.Screen.At(0, 0)))
	expect(t, isDirty(tm, point.Screen.At(0, 1)))
	expect(t, !isDirty(tm, point.Screen.At(0, 2)))
	{
		expectEq(t, tm.PlainString(), ".......\n cde\n😀......")
		expectEq(t, tm.PlainStringUnwrapped(), ".......  cde\n😀......")
	}
}

// zig: terminal/Terminal.zig: Terminal: insertColumns
func TestInsertColumns(t *testing.T) {
	tm := newTerm(t, 8, 3)
	tm.str("abcdefg\nABCDEFG\nzyxwvut")
	tm.SetCursorPos(2, 2)
	tm.InsertColumns(2)
	expectEq(t, tm.cursor().X, 1)
	expectEq(t, tm.cursor().Y, 1)
	expectEq(t, tm.PlainString(), "a  bcdef\nA  BCDEF\nz  yxwvu")
}

// zig: terminal/Terminal.zig: Terminal: deleteColumns
func TestDeleteColumns(t *testing.T) {
	tm := newTerm(t, 8, 3)
	tm.str("abcdefg\nABCDEFG\nzyxwvut")
	tm.SetCursorPos(2, 2)
	tm.DeleteColumns(2)
	expectEq(t, tm.cursor().X, 1)
	expectEq(t, tm.cursor().Y, 1)
	expectEq(t, tm.PlainString(), "adefg\nADEFG\nzwvut")
}

// zig: terminal/Terminal.zig: Terminal: eraseLine simple erase right
func TestEraseLineSimpleEraseRight(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.each("ABCDE")
	tm.SetCursorPos(1, 3)
	tm.Screen().Pages.ClearDirty()
	tm.EraseLine(ansi.EraseLineRight, false)
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expectEq(t, tm.PlainString(), "AB")
}

// zig: terminal/Terminal.zig: Terminal: eraseLine resets pending wrap
func TestEraseLineResetsPendingWrap(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.each("ABCDE")
	expect(t, tm.cursor().PendingWrap)
	tm.EraseLine(ansi.EraseLineRight, false)
	expect(t, !tm.cursor().PendingWrap)
	tm.put('B')
	expectEq(t, tm.PlainString(), "ABCDB")
}

// zig: terminal/Terminal.zig: Terminal: eraseLine resets wrap
func TestEraseLineResetsWrap(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.each("ABCDE123")
	expect(t, cellAt(tm, point.Active.At(0, 0)).Row.Wrap())
	tm.SetCursorPos(1, 1)
	tm.EraseLine(ansi.EraseLineRight, false)
	expect(t, !cellAt(tm, point.Active.At(0, 0)).Row.Wrap())
	tm.put('X')
	expectEq(t, tm.PlainString(), "X\n123")
}

// zig: terminal/Terminal.zig: Terminal: eraseLine right preserves background sgr
func TestEraseLineRightPreservesBackgroundSgr(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.each("ABCDE")
	tm.SetCursorPos(1, 2)
	noErr(t, tm.SetAttribute(sgr.Attribute{Kind: sgr.DirectColorBg, RGB: color.RGB{R: 0xFF, G: 0, B: 0}}))
	tm.EraseLine(ansi.EraseLineRight, false)
	{
		expectEq(t, tm.PlainString(), "A")
		for x := 1; x < 5; x++ {
			lc := cellAt(tm, point.Active.At(x, 0))
			expectEq(t, lc.Cell.ContentTag(), page.ContentBgRGB)
			expectEq(t, rgbOf(lc.Cell), color.RGB{R: 0xFF, G: 0, B: 0})
		}
	}
}

// zig: terminal/Terminal.zig: Terminal: eraseLine right wide character
func TestEraseLineRightWideCharacter(t *testing.T) {
	tm := newTerm(t, 10, 5)
	tm.each("AB")
	tm.put('橋')
	tm.each("DE")
	tm.SetCursorPos(1, 4)
	tm.Screen().Pages.ClearDirty()
	tm.EraseLine(ansi.EraseLineRight, false)
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expectEq(t, tm.PlainString(), "AB")
}

// zig: terminal/Terminal.zig: Terminal: eraseLine right protected attributes respected with iso
func TestEraseLineRightProtectedAttributesRespectedWithIso(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.SetProtectedMode(ansi.ProtectedISO)
	tm.each("ABC")
	tm.SetCursorPos(1, 1)
	tm.Screen().Pages.ClearDirty()
	tm.EraseLine(ansi.EraseLineRight, false)
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expectEq(t, tm.PlainString(), "ABC")
}

// zig: terminal/Terminal.zig: Terminal: eraseLine right protected attributes ignored with dec most recent
func TestEraseLineRightProtectedAttributesIgnoredWithDecMostRecent(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.SetProtectedMode(ansi.ProtectedISO)
	tm.each("ABC")
	tm.SetProtectedMode(ansi.ProtectedDEC)
	tm.SetProtectedMode(ansi.ProtectedOff)
	tm.SetCursorPos(1, 2)
	tm.Screen().Pages.ClearDirty()
	tm.EraseLine(ansi.EraseLineRight, false)
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expectEq(t, tm.PlainString(), "A")
}

// zig: terminal/Terminal.zig: Terminal: eraseLine right protected attributes ignored with dec set
func TestEraseLineRightProtectedAttributesIgnoredWithDecSet(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.SetProtectedMode(ansi.ProtectedDEC)
	tm.each("ABC")
	tm.SetCursorPos(1, 2)
	tm.Screen().Pages.ClearDirty()
	tm.EraseLine(ansi.EraseLineRight, false)
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expectEq(t, tm.PlainString(), "A")
}

// zig: terminal/Terminal.zig: Terminal: eraseLine right protected requested
func TestEraseLineRightProtectedRequested(t *testing.T) {
	tm := newTerm(t, 10, 5)
	tm.each("12345678")
	tm.SetCursorPos(tm.cursor().Y+1, 6)
	tm.SetProtectedMode(ansi.ProtectedDEC)
	tm.put('X')
	tm.SetCursorPos(tm.cursor().Y+1, 4)
	tm.Screen().Pages.ClearDirty()
	tm.EraseLine(ansi.EraseLineRight, true)
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expectEq(t, tm.PlainString(), "123  X")
}

// zig: terminal/Terminal.zig: Terminal: eraseLine simple erase left
func TestEraseLineSimpleEraseLeft(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.each("ABCDE")
	tm.SetCursorPos(1, 3)
	tm.Screen().Pages.ClearDirty()
	tm.EraseLine(ansi.EraseLineLeft, false)
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expectEq(t, tm.PlainString(), "   DE")
}

// zig: terminal/Terminal.zig: Terminal: eraseLine left resets wrap
func TestEraseLineLeftResetsWrap(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.each("ABCDE")
	expect(t, tm.cursor().PendingWrap)
	tm.Screen().Pages.ClearDirty()
	tm.EraseLine(ansi.EraseLineLeft, false)
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expect(t, !tm.cursor().PendingWrap)
	tm.put('B')
	expectEq(t, tm.PlainString(), "    B")
}

// zig: terminal/Terminal.zig: Terminal: eraseLine left preserves background sgr
func TestEraseLineLeftPreservesBackgroundSgr(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.each("ABCDE")
	tm.SetCursorPos(1, 2)
	noErr(t, tm.SetAttribute(sgr.Attribute{Kind: sgr.DirectColorBg, RGB: color.RGB{R: 0xFF, G: 0, B: 0}}))
	tm.EraseLine(ansi.EraseLineLeft, false)
	{
		expectEq(t, tm.PlainString(), "  CDE")
		for x := range 2 {
			lc := cellAt(tm, point.Active.At(x, 0))
			expectEq(t, lc.Cell.ContentTag(), page.ContentBgRGB)
			expectEq(t, rgbOf(lc.Cell), color.RGB{R: 0xFF, G: 0, B: 0})
		}
	}
}

// zig: terminal/Terminal.zig: Terminal: eraseLine left wide character
func TestEraseLineLeftWideCharacter(t *testing.T) {
	tm := newTerm(t, 10, 5)
	tm.each("AB")
	tm.put('橋')
	tm.each("DE")
	tm.SetCursorPos(1, 3)
	tm.Screen().Pages.ClearDirty()
	tm.EraseLine(ansi.EraseLineLeft, false)
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expectEq(t, tm.PlainString(), "    DE")
}

// zig: terminal/Terminal.zig: Terminal: eraseLine left protected attributes respected with iso
func TestEraseLineLeftProtectedAttributesRespectedWithIso(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.SetProtectedMode(ansi.ProtectedISO)
	tm.each("ABC")
	tm.SetCursorPos(1, 1)
	tm.Screen().Pages.ClearDirty()
	tm.EraseLine(ansi.EraseLineLeft, false)
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expectEq(t, tm.PlainString(), "ABC")
}

// zig: terminal/Terminal.zig: Terminal: eraseLine left protected attributes ignored with dec most recent
func TestEraseLineLeftProtectedAttributesIgnoredWithDecMostRecent(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.SetProtectedMode(ansi.ProtectedISO)
	tm.each("ABC")
	tm.SetProtectedMode(ansi.ProtectedDEC)
	tm.SetProtectedMode(ansi.ProtectedOff)
	tm.SetCursorPos(1, 2)
	tm.Screen().Pages.ClearDirty()
	tm.EraseLine(ansi.EraseLineLeft, false)
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expectEq(t, tm.PlainString(), "  C")
}

// zig: terminal/Terminal.zig: Terminal: eraseLine left protected attributes ignored with dec set
func TestEraseLineLeftProtectedAttributesIgnoredWithDecSet(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.SetProtectedMode(ansi.ProtectedDEC)
	tm.each("ABC")
	tm.SetCursorPos(1, 2)
	tm.Screen().Pages.ClearDirty()
	tm.EraseLine(ansi.EraseLineLeft, false)
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expectEq(t, tm.PlainString(), "  C")
}

// zig: terminal/Terminal.zig: Terminal: eraseLine left protected requested
func TestEraseLineLeftProtectedRequested(t *testing.T) {
	tm := newTerm(t, 10, 5)
	tm.each("123456789")
	tm.SetCursorPos(tm.cursor().Y+1, 6)
	tm.SetProtectedMode(ansi.ProtectedDEC)
	tm.put('X')
	tm.SetCursorPos(tm.cursor().Y+1, 8)
	tm.Screen().Pages.ClearDirty()
	tm.EraseLine(ansi.EraseLineLeft, true)
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expectEq(t, tm.PlainString(), "     X  9")
}

// zig: terminal/Terminal.zig: Terminal: eraseLine complete preserves background sgr
func TestEraseLineCompletePreservesBackgroundSgr(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.each("ABCDE")
	tm.SetCursorPos(1, 2)
	noErr(t, tm.SetAttribute(sgr.Attribute{Kind: sgr.DirectColorBg, RGB: color.RGB{R: 0xFF, G: 0, B: 0}}))
	tm.EraseLine(ansi.EraseLineComplete, false)
	{
		expectEq(t, tm.PlainString(), "")
		for x := range 5 {
			lc := cellAt(tm, point.Active.At(x, 0))
			expectEq(t, lc.Cell.ContentTag(), page.ContentBgRGB)
			expectEq(t, rgbOf(lc.Cell), color.RGB{R: 0xFF, G: 0, B: 0})
		}
	}
}

// zig: terminal/Terminal.zig: Terminal: eraseLine complete resets wrap
func TestEraseLineCompleteResetsWrap(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.each("ABCDE123")
	expect(t, cellAt(tm, point.Active.At(0, 0)).Row.Wrap())
	tm.SetCursorPos(1, 1)
	tm.EraseLine(ansi.EraseLineComplete, false)
	expect(t, !cellAt(tm, point.Active.At(0, 0)).Row.Wrap())
	tm.put('X')
	noErr(t, tm.Resize(Resize{Cols: 10, Rows: 5}))
	expectEq(t, tm.PlainString(), "X\n123")
}

// zig: terminal/Terminal.zig: Terminal: eraseLine complete clears kitty placeholder flag
func TestEraseLineCompleteClearsKittyPlaceholderFlag(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.put(page.KittyPlaceholder)
	expect(t, cellAt(tm, point.Active.At(0, 0)).Row.KittyVirtualPlaceholder())
	tm.EraseLine(ansi.EraseLineComplete, false)
	expect(t, !cellAt(tm, point.Active.At(0, 0)).Row.KittyVirtualPlaceholder())
}

// zig: terminal/Terminal.zig: Terminal: eraseLine complete protected attributes respected with iso
func TestEraseLineCompleteProtectedAttributesRespectedWithIso(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.SetProtectedMode(ansi.ProtectedISO)
	tm.each("ABC")
	tm.SetCursorPos(1, 1)
	tm.Screen().Pages.ClearDirty()
	tm.EraseLine(ansi.EraseLineComplete, false)
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expectEq(t, tm.PlainString(), "ABC")
}

// zig: terminal/Terminal.zig: Terminal: eraseLine complete protected attributes ignored with dec most recent
func TestEraseLineCompleteProtectedAttributesIgnoredWithDecMostRecent(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.SetProtectedMode(ansi.ProtectedISO)
	tm.each("ABC")
	tm.SetProtectedMode(ansi.ProtectedDEC)
	tm.SetProtectedMode(ansi.ProtectedOff)
	tm.SetCursorPos(1, 2)
	tm.Screen().Pages.ClearDirty()
	tm.EraseLine(ansi.EraseLineComplete, false)
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expectEq(t, tm.PlainString(), "")
}

// zig: terminal/Terminal.zig: Terminal: eraseLine complete protected attributes ignored with dec set
func TestEraseLineCompleteProtectedAttributesIgnoredWithDecSet(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.SetProtectedMode(ansi.ProtectedDEC)
	tm.each("ABC")
	tm.SetCursorPos(1, 2)
	tm.Screen().Pages.ClearDirty()
	tm.EraseLine(ansi.EraseLineComplete, false)
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expectEq(t, tm.PlainString(), "")
}

// zig: terminal/Terminal.zig: Terminal: eraseLine complete protected requested
func TestEraseLineCompleteProtectedRequested(t *testing.T) {
	tm := newTerm(t, 10, 5)
	tm.each("123456789")
	tm.SetCursorPos(tm.cursor().Y+1, 6)
	tm.SetProtectedMode(ansi.ProtectedDEC)
	tm.put('X')
	tm.SetCursorPos(tm.cursor().Y+1, 8)
	tm.Screen().Pages.ClearDirty()
	tm.EraseLine(ansi.EraseLineComplete, true)
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expectEq(t, tm.PlainString(), "     X")
}

// zig: terminal/Terminal.zig: Terminal: eraseDisplay complete twice leaves blank rows undirtied
func TestEraseDisplayCompleteTwiceLeavesBlankRowsUndirtied(t *testing.T) {
	tm := newTerm(t, 5, 3)
	tm.each("ABC")
	tm.EraseDisplay(ansi.EraseDisplayComplete, false)
	tm.Screen().Pages.ClearDirty()
	tm.Flags.Dirty = Dirty{}
	tm.EraseDisplay(ansi.EraseDisplayComplete, false)
	// The cells didn't change, so the row isn't marked dirty. The
	// terminal's clear flag still requests a full redraw.
	expect(t, !isDirty(tm, point.Active.At(0, 0)))
	expect(t, tm.Flags.Dirty.Clear)
}

// zig: terminal/Terminal.zig: Terminal: eraseDisplay below skips blank rows
func TestEraseDisplayBelowSkipsBlankRows(t *testing.T) {
	tm := newTerm(t, 5, 3)
	tm.EraseDisplay(ansi.EraseDisplayComplete, false)
	tm.SetCursorPos(1, 1)
	tm.each("ABC")
	activeRow(tm, 1).SetWrap(true)
	tm.Screen().Pages.ClearDirty()
	tm.SetCursorPos(1, 1)
	tm.EraseDisplay(ansi.EraseDisplayBelow, false)
	// The row with text is cleared, marked dirty and now blank.
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expect(t, activeRow(tm, 0).Blank())
	// The blank row is skipped. Its metadata is reset, but it isn't
	// marked dirty because its cells didn't change.
	expect(t, !isDirty(tm, point.Active.At(0, 1)))
	expect(t, !activeRow(tm, 1).Wrap())
	expect(t, activeRow(tm, 1).Blank())
}

// zig: terminal/Terminal.zig: Terminal: protected eraseDisplay leaves blank rows alone
func TestProtectedEraseDisplayLeavesBlankRowsAlone(t *testing.T) {
	tm := newTerm(t, 5, 3)
	tm.EraseDisplay(ansi.EraseDisplayComplete, false)
	activeRow(tm, 1).SetWrap(true)
	tm.Screen().Pages.ClearDirty()
	// A protected erase keeps row metadata, so a blank row is untouched.
	tm.EraseDisplay(ansi.EraseDisplayComplete, true)
	expect(t, !isDirty(tm, point.Active.At(0, 1)))
	expect(t, activeRow(tm, 1).Wrap())
	expect(t, activeRow(tm, 1).Blank())
}

// zig: terminal/Terminal.zig: Terminal: eraseChars on a blank row keeps it blank
func TestEraseCharsOnABlankRowKeepsItBlank(t *testing.T) {
	tm := newTerm(t, 5, 3)
	tm.EraseDisplay(ansi.EraseDisplayComplete, false)
	activeRow(tm, 1).SetWrap(true)
	tm.SetCursorPos(2, 2)
	tm.Screen().Pages.ClearDirty()
	tm.EraseChars(2)
	expect(t, activeRow(tm, 1).Blank())
	expect(t, isDirty(tm, point.Active.At(0, 1)))
	expect(t, !activeRow(tm, 1).Wrap())
	noErr(t, tm.cursor().Page().VerifyIntegrity())
}

// zig: terminal/Terminal.zig: Terminal: protected erases on a blank row keep it blank
func TestProtectedErasesOnABlankRowKeepItBlank(t *testing.T) {
	tm := newTerm(t, 5, 3)
	// After ISO protection has been used, every erase respects it.
	tm.EraseDisplay(ansi.EraseDisplayComplete, false)
	tm.SetProtectedMode(ansi.ProtectedISO)
	tm.SetProtectedMode(ansi.ProtectedOff)
	tm.SetCursorPos(2, 3)
	tm.EraseLine(ansi.EraseLineComplete, false)
	tm.EraseLine(ansi.EraseLineRight, true)
	tm.EraseChars(3)
	expect(t, activeRow(tm, 1).Blank())
	noErr(t, tm.cursor().Page().VerifyIntegrity())
}

// zig: terminal/Terminal.zig: Terminal: eraseDisplay simple erase below
func TestEraseDisplaySimpleEraseBelow(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.each("ABC")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.each("DEF")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.each("GHI")
	tm.SetCursorPos(2, 2)
	tm.Screen().Pages.ClearDirty()
	tm.EraseDisplay(ansi.EraseDisplayBelow, false)
	expect(t, !isDirty(tm, point.Active.At(0, 0)))
	expect(t, isDirty(tm, point.Active.At(0, 1)))
	expect(t, isDirty(tm, point.Active.At(0, 2)))
	expectEq(t, tm.PlainString(), "ABC\nD")
}

// zig: terminal/Terminal.zig: Terminal: eraseDisplay erase below preserves SGR bg
func TestEraseDisplayEraseBelowPreservesSGRBg(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.each("ABC")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.each("DEF")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.each("GHI")
	tm.SetCursorPos(2, 2)
	noErr(t, tm.SetAttribute(sgr.Attribute{Kind: sgr.DirectColorBg, RGB: color.RGB{R: 0xFF, G: 0, B: 0}}))
	tm.EraseDisplay(ansi.EraseDisplayBelow, false)
	{
		expectEq(t, tm.PlainString(), "ABC\nD")
		for x := 1; x < 5; x++ {
			lc := cellAt(tm, point.Active.At(x, 1))
			expectEq(t, lc.Cell.ContentTag(), page.ContentBgRGB)
			expectEq(t, rgbOf(lc.Cell), color.RGB{R: 0xFF, G: 0, B: 0})
		}
	}
}

// zig: terminal/Terminal.zig: Terminal: eraseDisplay below split multi-cell
func TestEraseDisplayBelowSplitMultiCell(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.str("AB橋C")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("DE橋F")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("GH橋I")
	tm.SetCursorPos(2, 4)
	tm.EraseDisplay(ansi.EraseDisplayBelow, false)
	expectEq(t, tm.PlainString(), "AB橋C\nDE")
}

// zig: terminal/Terminal.zig: Terminal: eraseDisplay below protected attributes respected with iso
func TestEraseDisplayBelowProtectedAttributesRespectedWithIso(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.SetProtectedMode(ansi.ProtectedISO)
	tm.each("ABC")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.each("DEF")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.each("GHI")
	tm.SetCursorPos(2, 2)
	tm.EraseDisplay(ansi.EraseDisplayBelow, false)
	expectEq(t, tm.PlainString(), "ABC\nDEF\nGHI")
}

// zig: terminal/Terminal.zig: Terminal: eraseDisplay below protected attributes ignored with dec most recent
func TestEraseDisplayBelowProtectedAttributesIgnoredWithDecMostRecent(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.SetProtectedMode(ansi.ProtectedISO)
	tm.each("ABC")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.each("DEF")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.each("GHI")
	tm.SetProtectedMode(ansi.ProtectedDEC)
	tm.SetProtectedMode(ansi.ProtectedOff)
	tm.SetCursorPos(2, 2)
	tm.EraseDisplay(ansi.EraseDisplayBelow, false)
	expectEq(t, tm.PlainString(), "ABC\nD")
}

// zig: terminal/Terminal.zig: Terminal: eraseDisplay below protected attributes ignored with dec set
func TestEraseDisplayBelowProtectedAttributesIgnoredWithDecSet(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.SetProtectedMode(ansi.ProtectedDEC)
	tm.each("ABC")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.each("DEF")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.each("GHI")
	tm.SetCursorPos(2, 2)
	tm.EraseDisplay(ansi.EraseDisplayBelow, false)
	expectEq(t, tm.PlainString(), "ABC\nD")
}

// zig: terminal/Terminal.zig: Terminal: eraseDisplay below protected attributes respected with force
func TestEraseDisplayBelowProtectedAttributesRespectedWithForce(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.SetProtectedMode(ansi.ProtectedDEC)
	tm.each("ABC")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.each("DEF")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.each("GHI")
	tm.SetCursorPos(2, 2)
	tm.EraseDisplay(ansi.EraseDisplayBelow, true)
	expectEq(t, tm.PlainString(), "ABC\nDEF\nGHI")
}

// zig: terminal/Terminal.zig: Terminal: eraseDisplay simple erase above
func TestEraseDisplaySimpleEraseAbove(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.each("ABC")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.each("DEF")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.each("GHI")
	tm.SetCursorPos(2, 2)
	tm.Screen().Pages.ClearDirty()
	tm.EraseDisplay(ansi.EraseDisplayAbove, false)
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expect(t, isDirty(tm, point.Active.At(0, 1)))
	expect(t, !isDirty(tm, point.Active.At(0, 2)))
	expectEq(t, tm.PlainString(), "\n  F\nGHI")
}

// zig: terminal/Terminal.zig: Terminal: eraseDisplay erase above preserves SGR bg
func TestEraseDisplayEraseAbovePreservesSGRBg(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.each("ABC")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.each("DEF")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.each("GHI")
	tm.SetCursorPos(2, 2)
	noErr(t, tm.SetAttribute(sgr.Attribute{Kind: sgr.DirectColorBg, RGB: color.RGB{R: 0xFF, G: 0, B: 0}}))
	tm.EraseDisplay(ansi.EraseDisplayAbove, false)
	{
		expectEq(t, tm.PlainString(), "\n  F\nGHI")
		for x := range 2 {
			lc := cellAt(tm, point.Active.At(x, 1))
			expectEq(t, lc.Cell.ContentTag(), page.ContentBgRGB)
			expectEq(t, rgbOf(lc.Cell), color.RGB{R: 0xFF, G: 0, B: 0})
		}
	}
}

// zig: terminal/Terminal.zig: Terminal: eraseDisplay above split multi-cell
func TestEraseDisplayAboveSplitMultiCell(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.str("AB橋C")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("DE橋F")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("GH橋I")
	tm.SetCursorPos(2, 3)
	tm.EraseDisplay(ansi.EraseDisplayAbove, false)
	expectEq(t, tm.PlainString(), "\n    F\nGH橋I")
}

// zig: terminal/Terminal.zig: Terminal: eraseDisplay above protected attributes respected with iso
func TestEraseDisplayAboveProtectedAttributesRespectedWithIso(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.SetProtectedMode(ansi.ProtectedISO)
	tm.each("ABC")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.each("DEF")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.each("GHI")
	tm.SetCursorPos(2, 2)
	tm.EraseDisplay(ansi.EraseDisplayAbove, false)
	expectEq(t, tm.PlainString(), "ABC\nDEF\nGHI")
}

// zig: terminal/Terminal.zig: Terminal: eraseDisplay above protected attributes ignored with dec most recent
func TestEraseDisplayAboveProtectedAttributesIgnoredWithDecMostRecent(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.SetProtectedMode(ansi.ProtectedISO)
	tm.each("ABC")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.each("DEF")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.each("GHI")
	tm.SetProtectedMode(ansi.ProtectedDEC)
	tm.SetProtectedMode(ansi.ProtectedOff)
	tm.SetCursorPos(2, 2)
	tm.EraseDisplay(ansi.EraseDisplayAbove, false)
	expectEq(t, tm.PlainString(), "\n  F\nGHI")
}

// zig: terminal/Terminal.zig: Terminal: eraseDisplay above protected attributes ignored with dec set
func TestEraseDisplayAboveProtectedAttributesIgnoredWithDecSet(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.SetProtectedMode(ansi.ProtectedDEC)
	tm.each("ABC")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.each("DEF")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.each("GHI")
	tm.SetCursorPos(2, 2)
	tm.EraseDisplay(ansi.EraseDisplayAbove, false)
	expectEq(t, tm.PlainString(), "\n  F\nGHI")
}

// zig: terminal/Terminal.zig: Terminal: eraseDisplay above protected attributes respected with force
func TestEraseDisplayAboveProtectedAttributesRespectedWithForce(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.SetProtectedMode(ansi.ProtectedDEC)
	tm.each("ABC")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.each("DEF")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.each("GHI")
	tm.SetCursorPos(2, 2)
	tm.EraseDisplay(ansi.EraseDisplayAbove, true)
	expectEq(t, tm.PlainString(), "ABC\nDEF\nGHI")
}

// zig: terminal/Terminal.zig: Terminal: eraseDisplay protected complete
func TestEraseDisplayProtectedComplete(t *testing.T) {
	tm := newTerm(t, 10, 5)
	tm.put('A')
	tm.CarriageReturn()
	tm.Linefeed()
	tm.each("123456789")
	tm.SetCursorPos(tm.cursor().Y+1, 6)
	tm.SetProtectedMode(ansi.ProtectedDEC)
	tm.put('X')
	tm.SetCursorPos(tm.cursor().Y+1, 4)
	tm.Screen().Pages.ClearDirty()
	tm.EraseDisplay(ansi.EraseDisplayComplete, true)
	for y := range tm.Rows {
		expect(t, isDirty(tm, point.Active.At(0, y)))
	}
	expectEq(t, tm.PlainString(), "\n     X")
}

// zig: terminal/Terminal.zig: Terminal: eraseDisplay protected below
func TestEraseDisplayProtectedBelow(t *testing.T) {
	tm := newTerm(t, 10, 5)
	tm.put('A')
	tm.CarriageReturn()
	tm.Linefeed()
	tm.each("123456789")
	tm.SetCursorPos(tm.cursor().Y+1, 6)
	tm.SetProtectedMode(ansi.ProtectedDEC)
	tm.put('X')
	tm.SetCursorPos(tm.cursor().Y+1, 4)
	tm.EraseDisplay(ansi.EraseDisplayBelow, true)
	expectEq(t, tm.PlainString(), "A\n123  X")
}

// zig: terminal/Terminal.zig: Terminal: eraseDisplay protected above
func TestEraseDisplayProtectedAbove(t *testing.T) {
	tm := newTerm(t, 10, 3)
	tm.put('A')
	tm.CarriageReturn()
	tm.Linefeed()
	tm.each("123456789")
	tm.SetCursorPos(tm.cursor().Y+1, 6)
	tm.SetProtectedMode(ansi.ProtectedDEC)
	tm.put('X')
	tm.SetCursorPos(tm.cursor().Y+1, 8)
	tm.EraseDisplay(ansi.EraseDisplayAbove, true)
	expectEq(t, tm.PlainString(), "\n     X  9")
}

// zig: terminal/Terminal.zig: Terminal: softReset ends ISO protection for erase
func TestSoftResetEndsISOProtectionForErase(t *testing.T) {
	tm := newTerm(t, 10, 10)
	tm.SetProtectedMode(ansi.ProtectedISO)
	tm.put('A')
	tm.SetProtectedMode(ansi.ProtectedOff)
	tm.SoftReset()
	tm.EraseDisplay(ansi.EraseDisplayComplete, false)
	expectEq(t, tm.PlainString(), "")
}

// zig: terminal/Terminal.zig: Terminal: eraseDisplay complete ignores stale prompt on recycled row
func TestEraseDisplayCompleteIgnoresStalePromptOnRecycledRow(t *testing.T) {
	tm := newTerm(t, 10, 3)
	// Screen content that must NOT enter the scrollback on a clear.
	tm.str("hello")
	// Mark row 1 as a prompt row and then discard it with a region
	// scroll, recycling its storage as the blank bottom row. Set `seen`
	// as OSC 133 would, or eraseDisplay skips the prompt check entirely
	// and this test passes without testing anything.
	cellAt(tm, point.Active.At(0, 1)).Row.SetSemanticPrompt(page.PromptPrimary)
	tm.Screen().SemanticPrompt.Seen = true
	tm.SetTopAndBottomMargin(2, 3)
	tm.SetCursorPos(3, 1)
	tm.Linefeed()
	tm.SetTopAndBottomMargin(0, 0)
	// ED2: since no prompt is on screen, this must NOT take the
	// scroll-and-clear path that pushes content into scrollback. A
	// stale prompt flag on the recycled blank bottom row would.
	tm.EraseDisplay(ansi.EraseDisplayComplete, false)
	expectEq(t, tm.Screen().Pages.TotalRows(), tm.Screen().Pages.Rows())
}
