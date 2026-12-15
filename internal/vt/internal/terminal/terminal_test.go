package terminal

import (
	"testing"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/ansi"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/charset"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/color"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/mode"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/osc"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/page"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/point"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/screen"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/sgr"
)

// zig: terminal/Terminal.zig: Terminal: resize resets synchronized output
func TestResizeResetsSynchronizedOutput(t *testing.T) {
	tm := newTerm(t, 10, 5)
	tm.Modes.Set(mode.SynchronizedOutput, true)
	noErr(t, tm.Resize(Resize{Cols: 10, Rows: 5}))
	expect(t, !tm.Modes.Get(mode.SynchronizedOutput))
}

// zig: terminal/Terminal.zig: Terminal: resize preserves pixel dimensions when omitted
func TestResizePreservesPixelDimensionsWhenOmitted(t *testing.T) {
	tm := newTerm(t, 10, 5)
	tm.WidthPx = 90
	tm.HeightPx = 90
	noErr(t, tm.Resize(Resize{Cols: 20, Rows: 10}))
	expectEq(t, tm.WidthPx, 90)
	expectEq(t, tm.HeightPx, 90)
}

// zig: terminal/Terminal.zig: Terminal: resize updates pixels without changing cell dimensions
func TestResizeUpdatesPixelsWithoutChangingCellDimensions(t *testing.T) {
	tm := newTerm(t, 10, 5)
	noErr(t, tm.Resize(Resize{Cols: 10, Rows: 5, Cell: &CellSize{9, 18}}))
	expectEq(t, tm.WidthPx, 90)
	expectEq(t, tm.HeightPx, 90)
}

// zig: terminal/Terminal.zig: Terminal: enabling grapheme mode handles stored breaks
func TestEnablingGraphemeModeHandlesStoredBreaks(t *testing.T) {
	tm := newTerm(t, 5, 1)
	tm.Modes.Set(mode.GraphemeCluster, false)
	tm.put('a')
	tm.put(0x200B)
	tm.Modes.Set(mode.GraphemeCluster, true)
	tm.put(0x0301)
	expectEq(t, tm.PlainString(), "a\xE2\x80\x8B\xCC\x81")
}

// zig: terminal/Terminal.zig: Terminal: ignored VS16 doesn't mark dirty
func TestIgnoredVS16DoesnTMarkDirty(t *testing.T) {
	tm := newTerm(t, 5, 5)
	// Disable grapheme clustering
	tm.Modes.Set(mode.GraphemeCluster, false)
	tm.put(0x2764)
	expect(t, isDirty(tm, point.Screen.At(0, 0)))
	tm.Screen().Pages.ClearDirty()
	tm.put(0xFE0F)
	expect(t, !isDirty(tm, point.Screen.At(0, 0)))
}

// zig: terminal/Terminal.zig: Terminal: invalid VS16 doesn't mark dirty
func TestInvalidVS16DoesnTMarkDirty(t *testing.T) {
	tm := newTerm(t, 5, 5)
	// Disable grapheme clustering
	tm.Modes.Set(mode.GraphemeCluster, false)
	tm.put('x')
	expect(t, isDirty(tm, point.Screen.At(0, 0)))
	tm.Screen().Pages.ClearDirty()
	tm.put(0xFE0F)
	expect(t, !isDirty(tm, point.Screen.At(0, 0)))
}

// zig: terminal/Terminal.zig: Terminal: variation selectors apply to preceding codepoint
func TestVariationSelectorsApplyToPrecedingCodepoint(t *testing.T) {
	tm := newTerm(t, 5, 5)
	// Enable grapheme clustering
	tm.Modes.Set(mode.GraphemeCluster, true)
	// Pirate flag: black flag + ZWJ + skull and crossbones + VS16.
	tm.put(0x1F3F4)
	tm.put(0x200D)
	tm.put(0x2620)
	tm.put(0xFE0F)
	lc := cellAt(tm, point.Screen.At(0, 0))
	expectEq(t, lc.Cell.Codepoint(), 0x1F3F4)
	expect(t, lc.Cell.HasGrapheme())
	expectSlice(t, graphemeOf(lc), []uint32{0x200D, 0x2620, 0xFE0F})
}

// zig: terminal/Terminal.zig: Terminal: keypad sequence VS15
func TestKeypadSequenceVS15(t *testing.T) {
	tm := newTerm(t, 80, 80)
	// Enable grapheme clustering
	tm.Modes.Set(mode.GraphemeCluster, true)
	// This is: "#︎" (number sign with text presentation selector)
	tm.put(0x23)
	tm.put(0xFE0E)
	// VS15 should combine with the base character into a single grapheme cluster,
	// taking 1 cell (narrow character).
	expectEq(t, tm.cursor().Y, 0)
	expectEq(t, tm.cursor().X, 1)
	// Row should be dirty
	expect(t, isDirty(tm, point.Screen.At(0, 0)))
	// The base emoji should be in cell 0 with the skin tone as a grapheme
	{
		lc := cellAt(tm, point.Screen.At(0, 0))
		expectEq(t, lc.Cell.Codepoint(), 0x23)
		expect(t, lc.Cell.HasGrapheme())
		expectEq(t, lc.Cell.Wide(), page.Narrow)
	}
}

// zig: terminal/Terminal.zig: Terminal: keypad sequence VS16
func TestKeypadSequenceVS16(t *testing.T) {
	tm := newTerm(t, 80, 80)
	// Enable grapheme clustering
	tm.Modes.Set(mode.GraphemeCluster, true)
	// This is: "#️" (number sign with emoji presentation selector)
	tm.put(0x23)
	tm.put(0xFE0F)
	// VS16 should combine with the base character into a single grapheme cluster,
	// taking 2 cells (wide character).
	expectEq(t, tm.cursor().Y, 0)
	expectEq(t, tm.cursor().X, 2)
	// Row should be dirty
	expect(t, isDirty(tm, point.Screen.At(0, 0)))
	// The base emoji should be in cell 0 with the skin tone as a grapheme
	{
		lc := cellAt(tm, point.Screen.At(0, 0))
		expectEq(t, lc.Cell.Codepoint(), 0x23)
		expect(t, lc.Cell.HasGrapheme())
		expectEq(t, lc.Cell.Wide(), page.WideChar)
	}
}

// zig: terminal/Terminal.zig: Terminal: setTopAndBottomMargin simple
func TestSetTopAndBottomMarginSimple(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.str("ABC")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("DEF")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("GHI")
	tm.SetTopAndBottomMargin(0, 0)
	tm.Screen().Pages.ClearDirty()
	tm.ScrollDown(1)
	// Mark the rows we moved as dirty.
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expect(t, isDirty(tm, point.Active.At(0, 1)))
	expect(t, isDirty(tm, point.Active.At(0, 2)))
	expect(t, isDirty(tm, point.Active.At(0, 3)))
	expectEq(t, tm.PlainString(), "\nABC\nDEF\nGHI")
}

// zig: terminal/Terminal.zig: Terminal: setTopAndBottomMargin top only
func TestSetTopAndBottomMarginTopOnly(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.str("ABC")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("DEF")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("GHI")
	tm.SetTopAndBottomMargin(2, 0)
	tm.Screen().Pages.ClearDirty()
	tm.ScrollDown(1)
	// This is dirty because the cursor moves from this row
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expect(t, isDirty(tm, point.Active.At(0, 1)))
	expect(t, isDirty(tm, point.Active.At(0, 2)))
	expect(t, isDirty(tm, point.Active.At(0, 3)))
	expectEq(t, tm.PlainString(), "ABC\n\nDEF\nGHI")
}

// zig: terminal/Terminal.zig: Terminal: setTopAndBottomMargin top and bottom
func TestSetTopAndBottomMarginTopAndBottom(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.str("ABC")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("DEF")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("GHI")
	tm.SetTopAndBottomMargin(1, 2)
	tm.Screen().Pages.ClearDirty()
	tm.ScrollDown(1)
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expect(t, isDirty(tm, point.Active.At(0, 1)))
	expect(t, !isDirty(tm, point.Active.At(0, 2)))
	expectEq(t, tm.PlainString(), "\nABC\nGHI")
}

// zig: terminal/Terminal.zig: Terminal: setTopAndBottomMargin top equal to bottom
func TestSetTopAndBottomMarginTopEqualToBottom(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.str("ABC")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("DEF")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("GHI")
	tm.SetTopAndBottomMargin(2, 2)
	tm.Screen().Pages.ClearDirty()
	tm.ScrollDown(1)
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expect(t, isDirty(tm, point.Active.At(0, 1)))
	expect(t, isDirty(tm, point.Active.At(0, 2)))
	expect(t, isDirty(tm, point.Active.At(0, 3)))
	expectEq(t, tm.PlainString(), "\nABC\nDEF\nGHI")
}

// zig: terminal/Terminal.zig: Terminal: setLeftAndRightMargin simple
func TestSetLeftAndRightMarginSimple(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.str("ABC")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("DEF")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("GHI")
	tm.Modes.Set(mode.EnableLeftAndRightMargin, true)
	tm.SetLeftAndRightMargin(0, 0)
	tm.Screen().Pages.ClearDirty()
	tm.EraseChars(1)
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expect(t, !isDirty(tm, point.Active.At(0, 1)))
	expectEq(t, tm.PlainString(), " BC\nDEF\nGHI")
}

// zig: terminal/Terminal.zig: Terminal: setLeftAndRightMargin left only
func TestSetLeftAndRightMarginLeftOnly(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.str("ABC")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("DEF")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("GHI")
	tm.Modes.Set(mode.EnableLeftAndRightMargin, true)
	tm.SetLeftAndRightMargin(2, 0)
	expectEq(t, tm.Region.Left, 1)
	expectEq(t, tm.Region.Right, tm.Cols-1)
	tm.SetCursorPos(1, 2)
	tm.Screen().Pages.ClearDirty()
	tm.InsertLines(1)
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expect(t, isDirty(tm, point.Active.At(0, 1)))
	expect(t, isDirty(tm, point.Active.At(0, 2)))
	expect(t, isDirty(tm, point.Active.At(0, 3)))
	expectEq(t, tm.PlainString(), "A\nDBC\nGEF\n HI")
}

// zig: terminal/Terminal.zig: Terminal: setLeftAndRightMargin left and right
func TestSetLeftAndRightMarginLeftAndRight(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.str("ABC")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("DEF")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("GHI")
	tm.Modes.Set(mode.EnableLeftAndRightMargin, true)
	tm.SetLeftAndRightMargin(1, 2)
	tm.SetCursorPos(1, 2)
	tm.Screen().Pages.ClearDirty()
	tm.InsertLines(1)
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expect(t, isDirty(tm, point.Active.At(0, 1)))
	expect(t, isDirty(tm, point.Active.At(0, 2)))
	expect(t, isDirty(tm, point.Active.At(0, 3)))
	expectEq(t, tm.PlainString(), "  C\nABF\nDEI\nGH")
}

// zig: terminal/Terminal.zig: Terminal: setLeftAndRightMargin left equal right
func TestSetLeftAndRightMarginLeftEqualRight(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.str("ABC")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("DEF")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("GHI")
	tm.Modes.Set(mode.EnableLeftAndRightMargin, true)
	tm.SetLeftAndRightMargin(2, 2)
	tm.SetCursorPos(1, 2)
	tm.Screen().Pages.ClearDirty()
	tm.InsertLines(1)
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expect(t, isDirty(tm, point.Active.At(0, 1)))
	expect(t, isDirty(tm, point.Active.At(0, 2)))
	expect(t, isDirty(tm, point.Active.At(0, 3)))
	expectEq(t, tm.PlainString(), "\nABC\nDEF\nGHI")
}

// zig: terminal/Terminal.zig: Terminal: setLeftAndRightMargin mode 69 unset
func TestSetLeftAndRightMarginMode69Unset(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.str("ABC")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("DEF")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.str("GHI")
	tm.Modes.Set(mode.EnableLeftAndRightMargin, false)
	tm.SetLeftAndRightMargin(1, 2)
	tm.SetCursorPos(1, 2)
	tm.Screen().Pages.ClearDirty()
	tm.InsertLines(1)
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expect(t, isDirty(tm, point.Active.At(0, 1)))
	expect(t, isDirty(tm, point.Active.At(0, 2)))
	expect(t, isDirty(tm, point.Active.At(0, 3)))
	expectEq(t, tm.PlainString(), "\nABC\nDEF\nGHI")
}

// zig: terminal/Terminal.zig: Terminal: default style is empty
func TestDefaultStyleIsEmpty(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.put('A')
	{
		lc := cellAt(tm, point.Screen.At(0, 0))
		expectEq(t, lc.Cell.Codepoint(), 'A')
		expectEq(t, lc.Cell.StyleID(), 0)
	}
}

// zig: terminal/Terminal.zig: Terminal: bold style
func TestBoldStyle(t *testing.T) {
	tm := newTerm(t, 5, 5)
	noErr(t, tm.SetAttribute(sgr.Attribute{Kind: sgr.Bold}))
	tm.put('A')
	{
		lc := cellAt(tm, point.Screen.At(0, 0))
		expectEq(t, lc.Cell.Codepoint(), 'A')
		expect(t, lc.Cell.StyleID() != 0)
		pg := tm.cursor().Page()
		expect(t, pg.Styles.RefCount(tm.cursor().StyleID) > 1)
	}
}

// zig: terminal/Terminal.zig: Terminal: garbage collect overwritten
func TestGarbageCollectOverwritten(t *testing.T) {
	tm := newTerm(t, 5, 5)
	noErr(t, tm.SetAttribute(sgr.Attribute{Kind: sgr.Bold}))
	tm.put('A')
	tm.SetCursorPos(1, 1)
	noErr(t, tm.SetAttribute(sgr.Attribute{Kind: sgr.Unset}))
	tm.put('B')
	{
		lc := cellAt(tm, point.Screen.At(0, 0))
		expectEq(t, lc.Cell.Codepoint(), 'B')
		expect(t, lc.Cell.StyleID() == 0)
	}
	// verify we have no styles in our style map
	expectEq(t, tm.cursor().Page().Styles.Count(), 0)
}

// zig: terminal/Terminal.zig: Terminal: do not garbage collect old styles in use
func TestDoNotGarbageCollectOldStylesInUse(t *testing.T) {
	tm := newTerm(t, 5, 5)
	noErr(t, tm.SetAttribute(sgr.Attribute{Kind: sgr.Bold}))
	tm.put('A')
	noErr(t, tm.SetAttribute(sgr.Attribute{Kind: sgr.Unset}))
	tm.put('B')
	{
		lc := cellAt(tm, point.Screen.At(1, 0))
		expectEq(t, lc.Cell.Codepoint(), 'B')
		expect(t, lc.Cell.StyleID() == 0)
	}
	// verify we have no styles in our style map
	expectEq(t, tm.cursor().Page().Styles.Count(), 1)
}

// zig: terminal/Terminal.zig: Terminal: decaln preserves color
func TestDecalnPreservesColor(t *testing.T) {
	tm := newTerm(t, 3, 3)
	// Initial value
	noErr(t, tm.SetAttribute(sgr.Attribute{Kind: sgr.DirectColorBg, RGB: color.RGB{R: 0xFF, G: 0, B: 0}}))
	tm.Modes.Set(mode.Origin, true)
	tm.SetTopAndBottomMargin(2, 3)
	noErr(t, tm.Decaln())
	tm.ScrollDown(1)
	expectEq(t, tm.PlainString(), "\nEEE\nEEE")
	{
		lc := cellAt(tm, point.Active.At(0, 0))
		expectEq(t, lc.Cell.ContentTag(), page.ContentBgRGB)
		expectEq(t, rgbOf(lc.Cell), color.RGB{R: 0xFF, G: 0, B: 0})
	}
}

// zig: terminal/Terminal.zig: Terminal: saveCursor position
func TestSaveCursorPosition(t *testing.T) {
	tm := newTerm(t, 10, 5)
	tm.SetCursorPos(1, 5)
	tm.put('A')
	tm.SaveCursor()
	tm.SetCursorPos(1, 1)
	tm.put('B')
	tm.RestoreCursor()
	tm.put('X')
	expectEq(t, tm.PlainString(), "B   AX")
}

// zig: terminal/Terminal.zig: Terminal: saveCursor pending wrap state
func TestSaveCursorPendingWrapState(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.SetCursorPos(1, 5)
	tm.put('A')
	tm.SaveCursor()
	tm.SetCursorPos(1, 1)
	tm.put('B')
	tm.RestoreCursor()
	tm.put('X')
	expectEq(t, tm.PlainString(), "B   A\nX")
}

// zig: terminal/Terminal.zig: Terminal: saveCursor origin mode
func TestSaveCursorOriginMode(t *testing.T) {
	tm := newTerm(t, 10, 5)
	tm.Modes.Set(mode.Origin, true)
	tm.SaveCursor()
	tm.Modes.Set(mode.EnableLeftAndRightMargin, true)
	tm.SetLeftAndRightMargin(3, 5)
	tm.SetTopAndBottomMargin(2, 4)
	tm.RestoreCursor()
	tm.put('X')
	expectEq(t, tm.PlainString(), "X")
}

// zig: terminal/Terminal.zig: Terminal: saveCursor resize
func TestSaveCursorResize(t *testing.T) {
	tm := newTerm(t, 10, 5)
	tm.SetCursorPos(1, 10)
	tm.SaveCursor()
	noErr(t, tm.Resize(Resize{Cols: 5, Rows: 5}))
	tm.RestoreCursor()
	tm.put('X')
	expectEq(t, tm.PlainString(), "    X")
}

// zig: terminal/Terminal.zig: Terminal: saveCursor protected pen
func TestSaveCursorProtectedPen(t *testing.T) {
	tm := newTerm(t, 10, 5)
	tm.SetProtectedMode(ansi.ProtectedISO)
	expect(t, tm.cursor().Protected)
	tm.SetCursorPos(1, 10)
	tm.SaveCursor()
	tm.SetProtectedMode(ansi.ProtectedOff)
	expect(t, !tm.cursor().Protected)
	tm.RestoreCursor()
	expect(t, tm.cursor().Protected)
}

// zig: terminal/Terminal.zig: Terminal: saveCursor doesn't modify hyperlink state
func TestSaveCursorDoesnTModifyHyperlinkState(t *testing.T) {
	tm := newTerm(t, 3, 3)
	noErr(t, tm.Screen().StartHyperlink("http://example.com", "", false))
	id := tm.cursor().HyperlinkID
	tm.SaveCursor()
	expectEq(t, tm.cursor().HyperlinkID, id)
	tm.RestoreCursor()
	expectEq(t, tm.cursor().HyperlinkID, id)
}

// zig: terminal/Terminal.zig: Terminal: setProtectedMode
func TestSetProtectedMode(t *testing.T) {
	tm := newTerm(t, 3, 3)
	expect(t, !tm.cursor().Protected)
	tm.SetProtectedMode(ansi.ProtectedOff)
	expect(t, !tm.cursor().Protected)
	tm.SetProtectedMode(ansi.ProtectedISO)
	expect(t, tm.cursor().Protected)
	tm.SetProtectedMode(ansi.ProtectedDEC)
	expect(t, tm.cursor().Protected)
	tm.SetProtectedMode(ansi.ProtectedOff)
	expect(t, !tm.cursor().Protected)
}

// zig: terminal/Terminal.zig: Terminal: blank bit with colored blank cells
func TestBlankBitWithColoredBlankCells(t *testing.T) {
	tm := newTerm(t, 5, 3)
	tm.EraseDisplay(ansi.EraseDisplayComplete, false)
	expect(t, activeRow(tm, 0).Blank())
	// Erasing part of a row with a background color writes colored
	// cells, so the row is no longer blank.
	noErr(t, tm.SetAttribute(sgr.Attribute{Kind: sgr.DirectColorBg, RGB: color.RGB{R: 0xFF, G: 0, B: 0}}))
	tm.SetCursorPos(1, 2)
	tm.EraseChars(2)
	expect(t, !activeRow(tm, 0).Blank())
	// Erasing a whole row with a background color doesn't make it blank.
	tm.SetCursorPos(2, 1)
	tm.EraseLine(ansi.EraseLineComplete, false)
	expect(t, !activeRow(tm, 1).Blank())
	// Erasing it again with no background color does.
	noErr(t, tm.SetAttribute(sgr.Attribute{Kind: sgr.Unset}))
	tm.EraseLine(ansi.EraseLineComplete, false)
	expect(t, activeRow(tm, 1).Blank())
	noErr(t, tm.cursor().Page().VerifyIntegrity())
}

// zig: terminal/Terminal.zig: Terminal: blank bit moves with rows
func TestBlankBitMovesWithRows(t *testing.T) {
	tm := newTerm(t, 5, 5)
	// Every row is blank except the one with text.
	tm.EraseDisplay(ansi.EraseDisplayComplete, false)
	tm.SetCursorPos(3, 1)
	tm.put('A')
	// Scrolling a region moves the text up a row.
	tm.SetTopAndBottomMargin(2, 4)
	tm.SetCursorPos(4, 1)
	tm.Index()
	expect(t, !activeRow(tm, 1).Blank())
	expect(t, activeRow(tm, 0).Blank())
	// Inserting and deleting lines move it down and back up.
	tm.SetTopAndBottomMargin(0, 0)
	tm.SetCursorPos(1, 1)
	tm.InsertLines(1)
	expect(t, !activeRow(tm, 2).Blank())
	tm.DeleteLines(1)
	expect(t, !activeRow(tm, 1).Blank())
	expect(t, activeRow(tm, 0).Blank())
	expect(t, activeRow(tm, 2).Blank())
	noErr(t, tm.cursor().Page().VerifyIntegrity())
}

// zig: terminal/Terminal.zig: Terminal: semantic prompt
func TestSemanticPrompt(t *testing.T) {
	tm := newTerm(t, 10, 5)
	// Prompt
	tm.SemanticPrompt(osc.SemanticPrompt{Action: osc.FreshLineNewPrompt})
	tm.each("hello")
	expectEq(t, tm.cursor().Y, 0)
	expectEq(t, tm.cursor().X, 5)
	{
		lc := cellAt(tm, point.Active.At(tm.cursor().X-1, tm.cursor().Y))
		expectEq(t, lc.Cell.SemanticContent(), page.SemanticPromptContent)
		expectEq(t, lc.Row.SemanticPrompt(), page.PromptPrimary)
	}
	// Start input but end it on EOL
	tm.SemanticPrompt(osc.SemanticPrompt{Action: osc.EndPromptStartInputTerminateEOL})
	tm.CarriageReturn()
	tm.Linefeed()
	// Write some output
	expectEq(t, tm.cursor().Y, 1)
	expectEq(t, tm.cursor().X, 0)
	tm.each("world")
	{
		lc := cellAt(tm, point.Active.At(tm.cursor().X-1, tm.cursor().Y))
		expectEq(t, lc.Cell.SemanticContent(), page.SemanticOutput)
		expectEq(t, lc.Row.SemanticPrompt(), page.PromptNone)
	}
}

// zig: terminal/Terminal.zig: Terminal: semantic prompt continuations
func TestSemanticPromptContinuations(t *testing.T) {
	tm := newTerm(t, 10, 5)
	// Prompt
	tm.SemanticPrompt(osc.SemanticPrompt{Action: osc.FreshLineNewPrompt})
	tm.each("hello")
	expectEq(t, tm.cursor().Y, 0)
	expectEq(t, tm.cursor().X, 5)
	{
		lc := cellAt(tm, point.Active.At(tm.cursor().X-1, tm.cursor().Y))
		expectEq(t, lc.Cell.SemanticContent(), page.SemanticPromptContent)
		expectEq(t, lc.Row.SemanticPrompt(), page.PromptPrimary)
	}
	// Start input but end it on EOL
	tm.CarriageReturn()
	tm.Linefeed()
	tm.SemanticPrompt(osc.SemanticPrompt{Action: osc.PromptStart, Options: "k=c"})
	// Write some output
	expectEq(t, tm.cursor().Y, 1)
	expectEq(t, tm.cursor().X, 0)
	tm.each("world")
	{
		lc := cellAt(tm, point.Active.At(tm.cursor().X-1, tm.cursor().Y))
		expectEq(t, lc.Cell.SemanticContent(), page.SemanticPromptContent)
		expectEq(t, lc.Row.SemanticPrompt(), page.PromptContinuation)
	}
}

// zig: terminal/Terminal.zig: Terminal: OSC133C at x=0 on prompt row clears prompt mark
func TestOSC133CAtX0OnPromptRowClearsPromptMark(t *testing.T) {
	// This tests the second Fish heuristic: when Fish emits a newline
	// then immediately sends OSC133C (start output) at column 0, we
	// should clear the prompt continuation mark we just set.
	tm := newTerm(t, 10, 5)
	// Start a prompt
	tm.SemanticPrompt(osc.SemanticPrompt{Action: osc.PromptStart})
	tm.each("$ echo \\")
	// Simulate Fish behavior: newline first (which marks next row as prompt)
	tm.CarriageReturn()
	tm.Linefeed()
	// Verify the new row is marked as prompt continuation
	expectEq(t, cellAt(tm, point.Active.At(0, 1)).Row.SemanticPrompt(), page.PromptContinuation)
	// Now Fish sends OSC133C at column 0 (cursor is still at x=0)
	expectEq(t, tm.cursor().X, 0)
	tm.SemanticPrompt(osc.SemanticPrompt{Action: osc.EndInputStartOutput})
	// The prompt continuation should be cleared
	expectEq(t, cellAt(tm, point.Active.At(0, 1)).Row.SemanticPrompt(), page.PromptNone)
}

// zig: terminal/Terminal.zig: Terminal: OSC133C at x>0 on prompt row does not clear prompt mark
func TestOSC133CAtX0OnPromptRowDoesNotClearPromptMark(t *testing.T) {
	// If we're not at column 0, we shouldn't clear the prompt mark
	tm := newTerm(t, 10, 5)
	// Start a prompt on a row
	tm.SemanticPrompt(osc.SemanticPrompt{Action: osc.PromptStart})
	tm.each("$ ")
	// Move to a new line and mark it as prompt continuation manually
	tm.CarriageReturn()
	tm.Linefeed()
	tm.SemanticPrompt(osc.SemanticPrompt{Action: osc.PromptStart, Options: "k=c"})
	tm.each("> ")
	// Verify the row is marked as prompt continuation
	expectEq(t, cellAt(tm, point.Active.At(0, 1)).Row.SemanticPrompt(), page.PromptContinuation)
	// Now send OSC133C but cursor is NOT at column 0
	expect(t, tm.cursor().X > 0)
	tm.SemanticPrompt(osc.SemanticPrompt{Action: osc.EndInputStartOutput})
	// The prompt continuation should NOT be cleared (we're not at x=0)
	expectEq(t, cellAt(tm, point.Active.At(0, 1)).Row.SemanticPrompt(), page.PromptContinuation)
}

// zig: terminal/Terminal.zig: Terminal: multiple newlines in prompt mode marks all rows
func TestMultipleNewlinesInPromptModeMarksAllRows(t *testing.T) {
	// Multiple newlines should each mark their row as prompt continuation
	tm := newTerm(t, 10, 5)
	// Start a prompt
	tm.SemanticPrompt(osc.SemanticPrompt{Action: osc.PromptStart})
	tm.each("line1")
	// Multiple newlines
	tm.CarriageReturn()
	tm.Linefeed()
	tm.each("line2")
	tm.CarriageReturn()
	tm.Linefeed()
	tm.each("line3")
	// First row should be prompt
	expectEq(t, cellAt(tm, point.Active.At(0, 0)).Row.SemanticPrompt(), page.PromptPrimary)
	// Second and third rows should be prompt continuation
	expectEq(t, cellAt(tm, point.Active.At(0, 1)).Row.SemanticPrompt(), page.PromptContinuation)
	expectEq(t, cellAt(tm, point.Active.At(0, 2)).Row.SemanticPrompt(), page.PromptContinuation)
}

// zig: terminal/Terminal.zig: Terminal: OSC133A click_events=1 sets click to click_events
func TestOSC133AClickEvents1SetsClickToClickEvents(t *testing.T) {
	tm := newTerm(t, 10, 5)
	// Verify default state is none
	expectEq(t, tm.Screen().SemanticPrompt.Click, screen.SemanticClick{})
	// OSC 133;A with click_events=1
	tm.SemanticPrompt(osc.SemanticPrompt{Action: osc.FreshLineNewPrompt, Options: "click_events=1"})
	expectEq(t, tm.Screen().SemanticPrompt.Click, screen.SemanticClick{Kind: screen.ClickEvents, Events: osc.ClickAbsolute})
}

// zig: terminal/Terminal.zig: Terminal: OSC133A click_events=2 sets click to click_events (relative)
func TestOSC133AClickEvents2SetsClickToClickEventsRelative(t *testing.T) {
	tm := newTerm(t, 10, 5)
	// Verify default state is none
	expectEq(t, tm.Screen().SemanticPrompt.Click, screen.SemanticClick{})
	// OSC 133;A with click_events=2
	tm.SemanticPrompt(osc.SemanticPrompt{Action: osc.FreshLineNewPrompt, Options: "click_events=2"})
	expectEq(t, tm.Screen().SemanticPrompt.Click, screen.SemanticClick{Kind: screen.ClickEvents, Events: osc.ClickRelative})
}

// zig: terminal/Terminal.zig: Terminal: OSC133A click_events=0 does not set click_events
func TestOSC133AClickEvents0DoesNotSetClickEvents(t *testing.T) {
	tm := newTerm(t, 10, 5)
	// OSC 133;A with click_events=0
	tm.SemanticPrompt(osc.SemanticPrompt{Action: osc.FreshLineNewPrompt, Options: "click_events=0"})
	// Should remain none since click_events=0 doesn't activate anything
	expectEq(t, tm.Screen().SemanticPrompt.Click, screen.SemanticClick{})
}

// zig: terminal/Terminal.zig: Terminal: OSC133A cl option sets click to cl value
func TestOSC133AClOptionSetsClickToClValue(t *testing.T) {
	tm := newTerm(t, 10, 5)
	// OSC 133;A with cl=m (multiple)
	tm.SemanticPrompt(osc.SemanticPrompt{Action: osc.FreshLineNewPrompt, Options: "cl=m"})
	expectEq(t, tm.Screen().SemanticPrompt.Click, screen.SemanticClick{Kind: screen.ClickKeys, Keys: osc.ClickMultiple})
}

// zig: terminal/Terminal.zig: Terminal: OSC133A cl=line sets click to line
func TestOSC133AClLineSetsClickToLine(t *testing.T) {
	tm := newTerm(t, 10, 5)
	tm.SemanticPrompt(osc.SemanticPrompt{Action: osc.FreshLineNewPrompt, Options: "cl=line"})
	expectEq(t, tm.Screen().SemanticPrompt.Click, screen.SemanticClick{Kind: screen.ClickKeys, Keys: osc.ClickLine})
}

// zig: terminal/Terminal.zig: Terminal: OSC133A click_events=1 takes priority over cl
func TestOSC133AClickEvents1TakesPriorityOverCl(t *testing.T) {
	tm := newTerm(t, 10, 5)
	// OSC 133;A with both click_events=1 and cl=m
	tm.SemanticPrompt(osc.SemanticPrompt{Action: osc.FreshLineNewPrompt, Options: "click_events=1;cl=m"})
	// click_events should take priority
	expectEq(t, tm.Screen().SemanticPrompt.Click, screen.SemanticClick{Kind: screen.ClickEvents, Events: osc.ClickAbsolute})
}

// zig: terminal/Terminal.zig: Terminal: OSC133A click_events=0 falls back to cl
func TestOSC133AClickEvents0FallsBackToCl(t *testing.T) {
	tm := newTerm(t, 10, 5)
	// OSC 133;A with click_events=0 and cl=v
	tm.SemanticPrompt(osc.SemanticPrompt{Action: osc.FreshLineNewPrompt, Options: "click_events=0;cl=v"})
	// Should fall back to cl since click_events is disabled
	expectEq(t, tm.Screen().SemanticPrompt.Click, screen.SemanticClick{Kind: screen.ClickKeys, Keys: osc.ClickConservativeVertical})
}

// zig: terminal/Terminal.zig: Terminal: OSC133A no click options leaves click as none
func TestOSC133ANoClickOptionsLeavesClickAsNone(t *testing.T) {
	tm := newTerm(t, 10, 5)
	// OSC 133;A with no click-related options
	tm.SemanticPrompt(osc.SemanticPrompt{Action: osc.FreshLineNewPrompt, Options: "aid=123"})
	expectEq(t, tm.Screen().SemanticPrompt.Click, screen.SemanticClick{})
}

// zig: terminal/Terminal.zig: Terminal: fullReset with a non-empty pen
func TestFullResetWithANonEmptyPen(t *testing.T) {
	tm := newTerm(t, 80, 80)
	noErr(t, tm.SetAttribute(sgr.Attribute{Kind: sgr.DirectColorFg, RGB: color.RGB{R: 0xFF, G: 0, B: 0x7F}}))
	noErr(t, tm.SetAttribute(sgr.Attribute{Kind: sgr.DirectColorBg, RGB: color.RGB{R: 0xFF, G: 0, B: 0x7F}}))
	tm.cursor().SemanticContent = page.SemanticInput
	tm.FullReset()
	expect(t, cellAt(tm, point.Active.At(tm.cursor().X, tm.cursor().Y)).Cell.StyleID() == 0)
	expectEq(t, tm.cursor().StyleID, 0)
	expectEq(t, tm.cursor().SemanticContent, page.SemanticOutput)
}

// zig: terminal/Terminal.zig: Terminal: fullReset hyperlink
func TestFullResetHyperlink(t *testing.T) {
	tm := newTerm(t, 80, 80)
	noErr(t, tm.Screen().StartHyperlink("http://example.com", "", false))
	tm.FullReset()
	expectEq(t, tm.cursor().HyperlinkID, 0)
}

// zig: terminal/Terminal.zig: Terminal: fullReset origin mode
func TestFullResetOriginMode(t *testing.T) {
	tm := newTerm(t, 10, 10)
	tm.SetCursorPos(3, 5)
	tm.Modes.Set(mode.Origin, true)
	tm.FullReset()
	// Origin mode should be reset and the cursor should be moved
	expectEq(t, tm.cursor().Y, 0)
	expectEq(t, tm.cursor().X, 0)
	expect(t, !tm.Modes.Get(mode.Origin))
}

// zig: terminal/Terminal.zig: Terminal: fullReset status display
func TestFullResetStatusDisplay(t *testing.T) {
	tm := newTerm(t, 10, 10)
	tm.StatusDisplay = ansi.StatusDisplayStatusLine
	tm.FullReset()
	expect(t, tm.StatusDisplay == ansi.StatusDisplayMain)
}

// zig: terminal/Terminal.zig: Terminal: softReset modes
func TestSoftResetModes(t *testing.T) {
	tm := newTerm(t, 10, 10)
	tm.Modes.Set(mode.Insert, true)
	tm.Modes.Set(mode.Origin, true)
	tm.Modes.Set(mode.Wraparound, false)
	tm.Modes.Set(mode.ReverseWrap, true)
	tm.Modes.Set(mode.CursorVisible, false)
	tm.Modes.Set(mode.CursorKeys, true)
	tm.Modes.Set(mode.KeypadKeys, true)
	tm.Modes.Set(mode.BracketedPaste, true)
	tm.SoftReset()
	expect(t, !tm.Modes.Get(mode.Insert))
	expect(t, !tm.Modes.Get(mode.Origin))
	expect(t, tm.Modes.Get(mode.Wraparound))
	expect(t, !tm.Modes.Get(mode.ReverseWrap))
	expect(t, tm.Modes.Get(mode.CursorVisible))
	expect(t, !tm.Modes.Get(mode.CursorKeys))
	expect(t, !tm.Modes.Get(mode.KeypadKeys))
	// Modes DECSTR doesn't cover are left alone.
	expect(t, tm.Modes.Get(mode.BracketedPaste))
}

// zig: terminal/Terminal.zig: Terminal: softReset pen, protection, and charsets
func TestSoftResetPenProtectionAndCharsets(t *testing.T) {
	tm := newTerm(t, 10, 10)
	noErr(t, tm.SetAttribute(sgr.Attribute{Kind: sgr.Bold}))
	tm.SetProtectedMode(ansi.ProtectedDEC)
	tm.ConfigureCharset(charset.G0, charset.DECSpecial)
	tm.SoftReset()
	expectEq(t, tm.cursor().StyleID, 0)
	expect(t, !tm.cursor().Protected)
	expectEq(t, tm.Screen().Charset.Charsets[charset.G0], charset.UTF8)
}

// zig: terminal/Terminal.zig: Terminal: resize less cols with wide char then print
func TestResizeLessColsWithWideCharThenPrint(t *testing.T) {
	tm := newTerm(t, 3, 3)
	tm.put('x')
	tm.put('😀')
	noErr(t, tm.Resize(Resize{Cols: 2, Rows: 3}))
	tm.SetCursorPos(1, 2)
	tm.put('😀')
}

// zig: terminal/Terminal.zig: Terminal: resize with wraparound off
func TestResizeWithWraparoundOff(t *testing.T) {
	cols := 4
	rows := 2
	tm := newTerm(t, cols, rows)
	tm.Modes.Set(mode.Wraparound, false)
	tm.put('0')
	tm.put('1')
	tm.put('2')
	tm.put('3')
	new_cols := 2
	noErr(t, tm.Resize(Resize{Cols: new_cols, Rows: rows}))
	expectEq(t, tm.PlainString(), "01")
}

// zig: terminal/Terminal.zig: Terminal: resize with wraparound on
func TestResizeWithWraparoundOn(t *testing.T) {
	cols := 4
	rows := 2
	tm := newTerm(t, cols, rows)
	tm.Modes.Set(mode.Wraparound, true)
	tm.put('0')
	tm.put('1')
	tm.put('2')
	tm.put('3')
	new_cols := 2
	noErr(t, tm.Resize(Resize{Cols: new_cols, Rows: rows}))
	expectEq(t, tm.PlainString(), "01\n23")
}

// zig: terminal/Terminal.zig: Terminal: resize with high unique style per cell
func TestResizeWithHighUniqueStylePerCell(t *testing.T) {
	tm := newTerm(t, 30, 30)
	for y := range tm.Rows {
		for x := range tm.Cols {
			tm.SetCursorPos(y, x)
			noErr(t, tm.SetAttribute(sgr.Attribute{Kind: sgr.DirectColorBg, RGB: color.RGB{R: uint8(x), G: uint8(y), B: 0}}))
			tm.put('x')
		}
	}
	noErr(t, tm.Resize(Resize{Cols: 60, Rows: 30}))
}

// zig: terminal/Terminal.zig: Terminal: DECCOLM without DEC mode 40
func TestDECCOLMWithoutDECMode40(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.Modes.Set(mode.Columns132, true)
	noErr(t, tm.Deccolm(true))
	expectEq(t, tm.Cols, 5)
	expectEq(t, tm.Rows, 5)
	expect(t, !tm.Modes.Get(mode.Columns132))
}

// zig: terminal/Terminal.zig: Terminal: DECCOLM unset
func TestDECCOLMUnset(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.Modes.Set(mode.EnableMode3, true)
	noErr(t, tm.Deccolm(false))
	expectEq(t, tm.Cols, 80)
	expectEq(t, tm.Rows, 5)
}

// zig: terminal/Terminal.zig: Terminal: DECCOLM resets pending wrap
func TestDECCOLMResetsPendingWrap(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.each("ABCDE")
	expect(t, tm.cursor().PendingWrap)
	tm.Modes.Set(mode.EnableMode3, true)
	noErr(t, tm.Deccolm(false))
	expectEq(t, tm.Cols, 80)
	expectEq(t, tm.Rows, 5)
	expect(t, !tm.cursor().PendingWrap)
}

// zig: terminal/Terminal.zig: Terminal: DECCOLM preserves SGR bg
func TestDECCOLMPreservesSGRBg(t *testing.T) {
	tm := newTerm(t, 5, 5)
	noErr(t, tm.SetAttribute(sgr.Attribute{Kind: sgr.DirectColorBg, RGB: color.RGB{R: 0xFF, G: 0, B: 0}}))
	tm.Modes.Set(mode.EnableMode3, true)
	noErr(t, tm.Deccolm(false))
	{
		lc := cellAt(tm, point.Active.At(0, 0))
		expectEq(t, lc.Cell.ContentTag(), page.ContentBgRGB)
		expectEq(t, rgbOf(lc.Cell), color.RGB{R: 0xFF, G: 0, B: 0})
	}
}

// zig: terminal/Terminal.zig: Terminal: mode 47 alt screen plain
func TestMode47AltScreenPlain(t *testing.T) {
	tm := newTerm(t, 5, 5)
	// Print on primary screen
	tm.str("1A")
	// Go to alt screen with mode 47
	tm.SwitchScreenMode(Switch47, true)
	expectEq(t, tm.Screens.ActiveKey(), screen.Alternate)
	// Screen should be empty
	expectEq(t, tm.PlainString(), "")
	// Print on alt screen. This should be off center because
	// we copy the cursor over from the primary screen
	tm.str("2B")
	expectEq(t, tm.PlainString(), "  2B")
	// Go back to primary
	tm.SwitchScreenMode(Switch47, false)
	expectEq(t, tm.Screens.ActiveKey(), screen.Primary)
	// Primary screen should still have the original content
	expectEq(t, tm.PlainString(), "1A")
	// Go back to alt screen with mode 47
	tm.SwitchScreenMode(Switch47, true)
	expectEq(t, tm.Screens.ActiveKey(), screen.Alternate)
	// Screen should retain content
	expectEq(t, tm.PlainString(), "  2B")
}

// zig: terminal/Terminal.zig: Terminal: mode 1047 alt screen plain
func TestMode1047AltScreenPlain(t *testing.T) {
	tm := newTerm(t, 5, 5)
	// Print on primary screen
	tm.str("1A")
	// Go to alt screen with mode 47
	tm.SwitchScreenMode(Switch1047, true)
	expectEq(t, tm.Screens.ActiveKey(), screen.Alternate)
	// Screen should be empty
	expectEq(t, tm.PlainString(), "")
	// Print on alt screen. This should be off center because
	// we copy the cursor over from the primary screen
	tm.str("2B")
	expectEq(t, tm.PlainString(), "  2B")
	// Go back to primary
	tm.SwitchScreenMode(Switch1047, false)
	expectEq(t, tm.Screens.ActiveKey(), screen.Primary)
	// Primary screen should still have the original content
	expectEq(t, tm.PlainString(), "1A")
	// Go back to alt screen with mode 1047
	tm.SwitchScreenMode(Switch1047, true)
	expectEq(t, tm.Screens.ActiveKey(), screen.Alternate)
	// Screen should be empty
	expectEq(t, tm.PlainString(), "")
}

// zig: terminal/Terminal.zig: Terminal: mode 1049 alt screen plain
func TestMode1049AltScreenPlain(t *testing.T) {
	tm := newTerm(t, 5, 5)
	// Print on primary screen
	tm.str("1A")
	// Go to alt screen with mode 47
	tm.SwitchScreenMode(Switch1049, true)
	expectEq(t, tm.Screens.ActiveKey(), screen.Alternate)
	// Screen should be empty
	expectEq(t, tm.PlainString(), "")
	// Print on alt screen. This should be off center because
	// we copy the cursor over from the primary screen
	tm.str("2B")
	expectEq(t, tm.PlainString(), "  2B")
	// Go back to primary
	tm.SwitchScreenMode(Switch1049, false)
	expectEq(t, tm.Screens.ActiveKey(), screen.Primary)
	// Primary screen should still have the original content
	expectEq(t, tm.PlainString(), "1A")
	// Write, our cursor should be restored back.
	tm.str("C")
	expectEq(t, tm.PlainString(), "1AC")
	// Go back to alt screen with mode 1049
	tm.SwitchScreenMode(Switch1049, true)
	expectEq(t, tm.Screens.ActiveKey(), screen.Alternate)
	// Screen should be empty
	expectEq(t, tm.PlainString(), "")
}
