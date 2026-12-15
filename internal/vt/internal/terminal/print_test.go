package terminal

import (
	"testing"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/charset"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/color"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/mode"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/osc"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/page"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/point"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/sgr"
)

// zig: terminal/Terminal.zig: Terminal: input with no control characters
func TestInputWithNoControlCharacters(t *testing.T) {
	tm := newTerm(t, 40, 40)
	// Basic grid writing
	tm.each("hello")
	expectEq(t, tm.cursor().Y, 0)
	expectEq(t, tm.cursor().X, 5)
	expectEq(t, tm.PlainString(), "hello")
	// The first row should be dirty
	expect(t, isDirty(tm, point.Screen.At(5, 0)))
	expect(t, !isDirty(tm, point.Screen.At(5, 1)))
}

// zig: terminal/Terminal.zig: Terminal: input with basic wraparound
func TestInputWithBasicWraparound(t *testing.T) {
	tm := newTerm(t, 5, 40)
	// Basic grid writing
	tm.each("helloworldabc12")
	expectEq(t, tm.cursor().Y, 2)
	expectEq(t, tm.cursor().X, 4)
	expect(t, tm.cursor().PendingWrap)
	expectEq(t, tm.PlainString(), "hello\nworld\nabc12")
}

// zig: terminal/Terminal.zig: Terminal: input with basic wraparound dirty
func TestInputWithBasicWraparoundDirty(t *testing.T) {
	tm := newTerm(t, 5, 40)
	tm.each("hello")
	expect(t, isDirty(tm, point.Screen.At(4, 0)))
	tm.Screen().Pages.ClearDirty()
	tm.put('w')
	// Old row is dirty because cursor moved from there
	expect(t, isDirty(tm, point.Screen.At(4, 0)))
	expect(t, isDirty(tm, point.Screen.At(0, 1)))
}

// zig: terminal/Terminal.zig: Terminal: input that forces scroll
func TestInputThatForcesScroll(t *testing.T) {
	tm := newTerm(t, 1, 5)
	// Basic grid writing
	tm.each("abcdef")
	expectEq(t, tm.cursor().Y, 4)
	expectEq(t, tm.cursor().X, 0)
	expectEq(t, tm.PlainString(), "b\nc\nd\ne\nf")
}

// zig: terminal/Terminal.zig: Terminal: input unique style per cell
func TestInputUniqueStylePerCell(t *testing.T) {
	tm := newTerm(t, 30, 30)
	for y := range tm.Rows {
		for x := range tm.Cols {
			tm.SetCursorPos(y, x)
			noErr(t, tm.SetAttribute(sgr.Attribute{Kind: sgr.DirectColorBg, RGB: color.RGB{R: uint8(x), G: uint8(y), B: 0}}))
			tm.put('x')
		}
	}
}

// zig: terminal/Terminal.zig: Terminal: zero-width character at start
func TestZeroWidthCharacterAtStart(t *testing.T) {
	tm := newTerm(t, 80, 80)
	// This used to crash the terminal. This is not allowed so we should
	// just ignore it.
	tm.put(0x200D)
	expectEq(t, tm.cursor().Y, 0)
	expectEq(t, tm.cursor().X, 0)
	// Should not be dirty since we changed nothing.
	expect(t, !isDirty(tm, point.Screen.At(0, 0)))
}

// zig: terminal/Terminal.zig: Terminal: zero-width character attaches to pending wrap cell
func TestZeroWidthCharacterAttachesToPendingWrapCell(t *testing.T) {
	tm := newTerm(t, 2, 2)
	// Disable grapheme clustering to exercise the fallback path.
	tm.Modes.Set(mode.GraphemeCluster, false)
	tm.put('x')
	tm.put('å')
	tm.put(0x0332)
	expectEq(t, tm.PlainString(), "xå̲")
}

// zig: terminal/Terminal.zig: Terminal: print single very long line
func TestPrintSingleVeryLongLine(t *testing.T) {
	tm := newTerm(t, 5, 5)
	// This would crash for issue 1400. So the assertion here is
	// that we simply do not crash.
	for range 1000 {
		tm.put('x')
	}
}

// zig: terminal/Terminal.zig: Terminal: print wide char
func TestPrintWideChar(t *testing.T) {
	tm := newTerm(t, 80, 80)
	tm.put(0x1F600)
	expectEq(t, tm.cursor().Y, 0)
	expectEq(t, tm.cursor().X, 2)
	{
		lc := cellAt(tm, point.Screen.At(0, 0))
		expectEq(t, lc.Cell.Codepoint(), 0x1F600)
		expectEq(t, lc.Cell.Wide(), page.WideChar)
	}
	expectEq(t, cellAt(tm, point.Screen.At(1, 0)).Cell.Wide(), page.SpacerTail)
	expect(t, isDirty(tm, point.Screen.At(0, 0)))
}

// zig: terminal/Terminal.zig: Terminal: print wide char at edge creates spacer head
func TestPrintWideCharAtEdgeCreatesSpacerHead(t *testing.T) {
	tm := newTerm(t, 10, 10)
	tm.SetCursorPos(1, 10)
	tm.put(0x1F600)
	expectEq(t, tm.cursor().Y, 1)
	expectEq(t, tm.cursor().X, 2)
	expectEq(t, cellAt(tm, point.Screen.At(9, 0)).Cell.Wide(), page.SpacerHead)
	{
		lc := cellAt(tm, point.Screen.At(0, 1))
		expectEq(t, lc.Cell.Codepoint(), 0x1F600)
		expectEq(t, lc.Cell.Wide(), page.WideChar)
	}
	expectEq(t, cellAt(tm, point.Screen.At(1, 1)).Cell.Wide(), page.SpacerTail)
	// Our first row just had a spacer head added which does not affect
	// rendering so only the place where the wide char was printed
	// should be marked.
	// BUT old row is dirty because cursor moved from there
	expect(t, isDirty(tm, point.Screen.At(0, 0)))
	expect(t, isDirty(tm, point.Screen.At(0, 1)))
}

// zig: terminal/Terminal.zig: Terminal: print wide char with 1-column width
func TestPrintWideCharWith1ColumnWidth(t *testing.T) {
	tm := newTerm(t, 1, 2)
	tm.put('😀')
	// This prints a space so we should be dirty.
	expect(t, isDirty(tm, point.Screen.At(0, 0)))
}

// zig: terminal/Terminal.zig: Terminal: print wide char in single-width terminal
func TestPrintWideCharInSingleWidthTerminal(t *testing.T) {
	tm := newTerm(t, 1, 80)
	tm.put(0x1F600)
	expectEq(t, tm.cursor().Y, 0)
	expectEq(t, tm.cursor().X, 0)
	expect(t, tm.cursor().PendingWrap)
	{
		lc := cellAt(tm, point.Screen.At(0, 0))
		expectEq(t, lc.Cell.Codepoint(), 0)
		expectEq(t, lc.Cell.Wide(), page.Narrow)
	}
	expect(t, isDirty(tm, point.Screen.At(0, 0)))
}

// zig: terminal/Terminal.zig: Terminal: print over wide char at 0,0
func TestPrintOverWideCharAt00(t *testing.T) {
	tm := newTerm(t, 80, 80)
	tm.put(0x1F600)
	tm.SetCursorPos(0, 0)
	tm.put('A')
	expectEq(t, tm.cursor().Y, 0)
	expectEq(t, tm.cursor().X, 1)
	{
		lc := cellAt(tm, point.Screen.At(0, 0))
		expectEq(t, lc.Cell.Codepoint(), 'A')
		expectEq(t, lc.Cell.Wide(), page.Narrow)
	}
	{
		lc := cellAt(tm, point.Screen.At(1, 0))
		expectEq(t, lc.Cell.Codepoint(), 0)
		expectEq(t, lc.Cell.Wide(), page.Narrow)
	}
	expect(t, isDirty(tm, point.Screen.At(0, 0)))
	expect(t, !isDirty(tm, point.Screen.At(0, 1)))
}

// zig: terminal/Terminal.zig: Terminal: print over wide char at col 0 corrupts previous row
func TestPrintOverWideCharAtCol0CorruptsPreviousRow(t *testing.T) {
	// Crash found by AFL++ fuzzer (afl-out/stream/default/crashes/id:000002).
	//
	// printCell, when overwriting a wide cell with a narrow cell at x<=1
	// and y>0, sets the last cell of the previous row to .narrow — even
	// when that cell is a .spacer_tail rather than a .spacer_head. This
	// orphans the .wide cell at cols-2.
	tm := newTerm(t, 10, 3)
	// Fill rows 0 and 1 with wide chars (5 per row on a 10-col terminal).
	for range 10 {
		tm.put(0x4E2D)
	}
	// Move cursor to row 1, col 0 (on top of a wide char) and print a
	// narrow character. This triggers printCell's .wide branch which
	// corrupts row 0's last cell: col 9 changes from .spacer_tail to
	// .narrow, orphaning the .wide at col 8.
	tm.SetCursorPos(2, 1)
	tm.put('A')
	// Row 1, col 0 should be narrow (we just overwrote the wide char).
	expectEq(t, cellAt(tm, point.Screen.At(0, 1)).Cell.Wide(), page.Narrow)
	// Row 0, col 8 should still be .wide (the last wide char on the row).
	expectEq(t, cellAt(tm, point.Screen.At(8, 0)).Cell.Wide(), page.WideChar)
	// Row 0, col 9 must remain .spacer_tail to pair with the .wide at col 8.
	expectEq(t, cellAt(tm, point.Screen.At(9, 0)).Cell.Wide(), page.SpacerTail)
}

// zig: terminal/Terminal.zig: Terminal: print over wide spacer tail
func TestPrintOverWideSpacerTail(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.put('橋')
	tm.SetCursorPos(1, 2)
	tm.put('X')
	{
		lc := cellAt(tm, point.Screen.At(0, 0))
		expectEq(t, lc.Cell.Codepoint(), 0)
		expectEq(t, lc.Cell.Wide(), page.Narrow)
	}
	{
		lc := cellAt(tm, point.Screen.At(1, 0))
		expectEq(t, lc.Cell.Codepoint(), 'X')
		expectEq(t, lc.Cell.Wide(), page.Narrow)
	}
	expectEq(t, tm.PlainString(), " X")
	expect(t, isDirty(tm, point.Screen.At(0, 0)))
}

// zig: terminal/Terminal.zig: Terminal: print over wide char with bold
func TestPrintOverWideCharWithBold(t *testing.T) {
	tm := newTerm(t, 80, 80)
	noErr(t, tm.SetAttribute(sgr.Attribute{Kind: sgr.Bold}))
	tm.put(0x1F600)
	// verify we have styles in our style map
	expectEq(t, tm.cursor().Page().Styles.Count(), 1)
	// Go back and overwrite with no style
	tm.SetCursorPos(0, 0)
	noErr(t, tm.SetAttribute(sgr.Attribute{Kind: sgr.Unset}))
	tm.put('A')
	// verify our style is gone
	expectEq(t, tm.cursor().Page().Styles.Count(), 0)
	expect(t, isDirty(tm, point.Screen.At(0, 0)))
}

// zig: terminal/Terminal.zig: Terminal: print over wide char with bg color
func TestPrintOverWideCharWithBgColor(t *testing.T) {
	tm := newTerm(t, 80, 80)
	noErr(t, tm.SetAttribute(sgr.Attribute{Kind: sgr.DirectColorBg, RGB: color.RGB{R: 0xFF, G: 0, B: 0}}))
	tm.put(0x1F600)
	// verify we have styles in our style map
	expectEq(t, tm.cursor().Page().Styles.Count(), 1)
	// Go back and overwrite with no style
	tm.SetCursorPos(0, 0)
	noErr(t, tm.SetAttribute(sgr.Attribute{Kind: sgr.Unset}))
	tm.put('A')
	// verify our style is gone
	expectEq(t, tm.cursor().Page().Styles.Count(), 0)
	expect(t, isDirty(tm, point.Screen.At(0, 0)))
}

// zig: terminal/Terminal.zig: Terminal: print multicodepoint grapheme, disabled mode 2027
func TestPrintMulticodepointGraphemeDisabledMode2027(t *testing.T) {
	tm := newTerm(t, 80, 80)
	// https://github.com/mitchellh/ghostty/issues/289
	// This is: 👨‍👩‍👧 (which may or may not render correctly)
	tm.put(0x1F468)
	tm.put(0x200D)
	tm.put(0x1F469)
	tm.put(0x200D)
	tm.put(0x1F467)
	// We should have 6 cells taken up
	expectEq(t, tm.cursor().Y, 0)
	expectEq(t, tm.cursor().X, 6)
	// Assert various properties about our screen to verify
	// we have all expected cells.
	{
		lc := cellAt(tm, point.Screen.At(0, 0))
		expectEq(t, lc.Cell.Codepoint(), 0x1F468)
		expect(t, lc.Cell.HasGrapheme())
		expectEq(t, lc.Cell.Wide(), page.WideChar)
		expectEq(t, len(graphemeOf(lc)), 1)
	}
	{
		lc := cellAt(tm, point.Screen.At(1, 0))
		expectEq(t, lc.Cell.Codepoint(), 0)
		expect(t, !lc.Cell.HasGrapheme())
		expectEq(t, lc.Cell.Wide(), page.SpacerTail)
		expect(t, graphemeOf(lc) == nil)
	}
	{
		lc := cellAt(tm, point.Screen.At(2, 0))
		expectEq(t, lc.Cell.Codepoint(), 0x1F469)
		expect(t, lc.Cell.HasGrapheme())
		expectEq(t, lc.Cell.Wide(), page.WideChar)
		expectEq(t, len(graphemeOf(lc)), 1)
	}
	{
		lc := cellAt(tm, point.Screen.At(3, 0))
		expectEq(t, lc.Cell.Codepoint(), 0)
		expect(t, !lc.Cell.HasGrapheme())
		expectEq(t, lc.Cell.Wide(), page.SpacerTail)
		expect(t, graphemeOf(lc) == nil)
	}
	{
		lc := cellAt(tm, point.Screen.At(4, 0))
		expectEq(t, lc.Cell.Codepoint(), 0x1F467)
		expect(t, !lc.Cell.HasGrapheme())
		expectEq(t, lc.Cell.Wide(), page.WideChar)
		expect(t, graphemeOf(lc) == nil)
	}
	{
		lc := cellAt(tm, point.Screen.At(5, 0))
		expectEq(t, lc.Cell.Codepoint(), 0)
		expect(t, !lc.Cell.HasGrapheme())
		expectEq(t, lc.Cell.Wide(), page.SpacerTail)
		expect(t, graphemeOf(lc) == nil)
	}
	expect(t, isDirty(tm, point.Screen.At(0, 0)))
}

// zig: terminal/Terminal.zig: Terminal: VS16 doesn't make character with 2027 disabled
func TestVS16DoesnTMakeCharacterWith2027Disabled(t *testing.T) {
	tm := newTerm(t, 5, 5)
	// Disable grapheme clustering
	tm.Modes.Set(mode.GraphemeCluster, false)
	tm.put(0x2764)
	tm.put(0xFE0F)
	expectEq(t, tm.PlainString(), "❤️")
	{
		lc := cellAt(tm, point.Screen.At(0, 0))
		expectEq(t, lc.Cell.Codepoint(), 0x2764)
		expect(t, lc.Cell.HasGrapheme())
		expectEq(t, lc.Cell.Wide(), page.Narrow)
		expectEq(t, len(graphemeOf(lc)), 1)
	}
}

// zig: terminal/Terminal.zig: Terminal: print invalid VS16 non-grapheme
func TestPrintInvalidVS16NonGrapheme(t *testing.T) {
	tm := newTerm(t, 80, 80)
	// https://github.com/mitchellh/ghostty/issues/1482
	tm.put('x')
	tm.put(0xFE0F)
	// We should have 1 narrow cell.
	expectEq(t, tm.cursor().Y, 0)
	expectEq(t, tm.cursor().X, 1)
	// Assert various properties about our screen to verify
	// we have all expected cells.
	{
		lc := cellAt(tm, point.Screen.At(0, 0))
		expectEq(t, lc.Cell.Codepoint(), 'x')
		expect(t, !lc.Cell.HasGrapheme())
		expectEq(t, lc.Cell.Wide(), page.Narrow)
	}
	expectEq(t, cellAt(tm, point.Screen.At(1, 0)).Cell.Codepoint(), 0)
}

// zig: terminal/Terminal.zig: Terminal: print multicodepoint grapheme, mode 2027
func TestPrintMulticodepointGraphemeMode2027(t *testing.T) {
	tm := newTerm(t, 80, 80)
	// Enable grapheme clustering
	tm.Modes.Set(mode.GraphemeCluster, true)
	// https://github.com/mitchellh/ghostty/issues/289
	// This is: 👨‍👩‍👧 (which may or may not render correctly)
	tm.put(0x1F468)
	tm.put(0x200D)
	tm.put(0x1F469)
	tm.put(0x200D)
	tm.put(0x1F467)
	// We should have 2 cells taken up. It is one character but "wide".
	expectEq(t, tm.cursor().Y, 0)
	expectEq(t, tm.cursor().X, 2)
	// Row should be dirty
	expect(t, isDirty(tm, point.Screen.At(0, 0)))
	// Assert various properties about our screen to verify
	// we have all expected cells.
	{
		lc := cellAt(tm, point.Screen.At(0, 0))
		expectEq(t, lc.Cell.Codepoint(), 0x1F468)
		expect(t, lc.Cell.HasGrapheme())
		expectEq(t, lc.Cell.Wide(), page.WideChar)
		expectEq(t, len(graphemeOf(lc)), 4)
	}
	{
		lc := cellAt(tm, point.Screen.At(1, 0))
		expectEq(t, lc.Cell.Codepoint(), 0)
		expect(t, !lc.Cell.HasGrapheme())
		expectEq(t, lc.Cell.Wide(), page.SpacerTail)
	}
}

// zig: terminal/Terminal.zig: Terminal: Fitzpatrick skin tone next valid base
func TestFitzpatrickSkinToneNextValidBase(t *testing.T) {
	tm := newTerm(t, 80, 80)
	// Enable grapheme clustering
	tm.Modes.Set(mode.GraphemeCluster, true)
	// This is: "👋🏿" (waving hand with dark skin tone)
	tm.put(0x1F44B)
	tm.put(0x1F3FF)
	// The skin tone should combine with the base emoji into a single grapheme cluster,
	// taking 2 cells (wide character).
	expectEq(t, tm.cursor().Y, 0)
	expectEq(t, tm.cursor().X, 2)
	// Row should be dirty
	expect(t, isDirty(tm, point.Screen.At(0, 0)))
	// The base emoji should be in cell 0 with the skin tone as a grapheme
	{
		lc := cellAt(tm, point.Screen.At(0, 0))
		expectEq(t, lc.Cell.Codepoint(), 0x1F44B)
		expect(t, lc.Cell.HasGrapheme())
		expectEq(t, lc.Cell.Wide(), page.WideChar)
	}
}

// zig: terminal/Terminal.zig: Terminal: Fitzpatrick skin tone next to non-base
func TestFitzpatrickSkinToneNextToNonBase(t *testing.T) {
	tm := newTerm(t, 80, 80)
	// Enable grapheme clustering
	tm.Modes.Set(mode.GraphemeCluster, true)
	// This is: "🏿" (which may not render correctly in your editor!)
	tm.put(0x22)
	tm.put(0x1F3FF)
	tm.put(0x22)
	// We should have 4 cells taken up. Importantly, the skin tone
	// should not join with the quotes.
	expectEq(t, tm.cursor().Y, 0)
	expectEq(t, tm.cursor().X, 4)
	// Row should be dirty
	expect(t, isDirty(tm, point.Screen.At(0, 0)))
	// Assert various properties about our screen to verify
	// we have all expected cells.
	{
		lc := cellAt(tm, point.Screen.At(0, 0))
		expectEq(t, lc.Cell.Codepoint(), 0x22)
		expect(t, !lc.Cell.HasGrapheme())
		expectEq(t, lc.Cell.Wide(), page.Narrow)
	}
	{
		lc := cellAt(tm, point.Screen.At(1, 0))
		expectEq(t, lc.Cell.Codepoint(), 0x1F3FF)
		expect(t, !lc.Cell.HasGrapheme())
		expectEq(t, lc.Cell.Wide(), page.WideChar)
	}
	{
		lc := cellAt(tm, point.Screen.At(3, 0))
		expectEq(t, lc.Cell.Codepoint(), 0x22)
		expect(t, !lc.Cell.HasGrapheme())
		expectEq(t, lc.Cell.Wide(), page.Narrow)
	}
}

// zig: terminal/Terminal.zig: Terminal: multicodepoint grapheme marks dirty on every codepoint
func TestMulticodepointGraphemeMarksDirtyOnEveryCodepoint(t *testing.T) {
	tm := newTerm(t, 80, 80)
	// Enable grapheme clustering
	tm.Modes.Set(mode.GraphemeCluster, true)
	// https://github.com/mitchellh/ghostty/issues/289
	// This is: 👨‍👩‍👧 (which may or may not render correctly)
	tm.put(0x1F468)
	expect(t, isDirty(tm, point.Screen.At(0, 0)))
	tm.Screen().Pages.ClearDirty()
	tm.put(0x200D)
	expect(t, isDirty(tm, point.Screen.At(0, 0)))
	tm.Screen().Pages.ClearDirty()
	tm.put(0x1F469)
	expect(t, isDirty(tm, point.Screen.At(0, 0)))
	tm.Screen().Pages.ClearDirty()
	tm.put(0x200D)
	expect(t, isDirty(tm, point.Screen.At(0, 0)))
	tm.Screen().Pages.ClearDirty()
	tm.put(0x1F467)
	expect(t, isDirty(tm, point.Screen.At(0, 0)))
	// We should have 2 cells taken up. It is one character but "wide".
	expectEq(t, tm.cursor().Y, 0)
	expectEq(t, tm.cursor().X, 2)
}

// zig: terminal/Terminal.zig: Terminal: VS15 to make narrow character
func TestVS15ToMakeNarrowCharacter(t *testing.T) {
	tm := newTerm(t, 5, 5)
	// Enable grapheme clustering
	tm.Modes.Set(mode.GraphemeCluster, true)
	tm.put(0x2614)
	expect(t, isDirty(tm, point.Screen.At(0, 0)))
	tm.Screen().Pages.ClearDirty()
	// We should have 2 cells taken up. It is one character but "wide".
	expectEq(t, tm.cursor().Y, 0)
	expectEq(t, tm.cursor().X, 2)
	tm.put(0xFE0E)
	expect(t, isDirty(tm, point.Screen.At(0, 0)))
	tm.Screen().Pages.ClearDirty()
	// VS15 should send us back a cell since our char is no longer wide.
	expectEq(t, tm.cursor().Y, 0)
	expectEq(t, tm.cursor().X, 1)
	expectEq(t, tm.PlainString(), "☔︎")
	{
		lc := cellAt(tm, point.Screen.At(0, 0))
		expectEq(t, lc.Cell.Codepoint(), 0x2614)
		expect(t, lc.Cell.HasGrapheme())
		expectEq(t, lc.Cell.Wide(), page.Narrow)
		expectEq(t, len(graphemeOf(lc)), 1)
	}
}

// zig: terminal/Terminal.zig: Terminal: VS15 on already narrow emoji
func TestVS15OnAlreadyNarrowEmoji(t *testing.T) {
	tm := newTerm(t, 5, 5)
	// Enable grapheme clustering
	tm.Modes.Set(mode.GraphemeCluster, true)
	tm.put(0x26C8)
	expect(t, isDirty(tm, point.Screen.At(0, 0)))
	tm.Screen().Pages.ClearDirty()
	tm.put(0xFE0E)
	expect(t, isDirty(tm, point.Screen.At(0, 0)))
	tm.Screen().Pages.ClearDirty()
	// Character takes up one cell
	expectEq(t, tm.cursor().Y, 0)
	expectEq(t, tm.cursor().X, 1)
	expectEq(t, tm.PlainString(), "⛈︎")
	{
		lc := cellAt(tm, point.Screen.At(0, 0))
		expectEq(t, lc.Cell.Codepoint(), 0x26C8)
		expect(t, lc.Cell.HasGrapheme())
		expectEq(t, lc.Cell.Wide(), page.Narrow)
		expectEq(t, len(graphemeOf(lc)), 1)
	}
}

// zig: terminal/Terminal.zig: Terminal: print invalid VS15 following emoji is wide
func TestPrintInvalidVS15FollowingEmojiIsWide(t *testing.T) {
	tm := newTerm(t, 80, 80)
	// Enable grapheme clustering
	tm.Modes.Set(mode.GraphemeCluster, true)
	tm.put('\U0001f9e0')
	tm.put(0xFE0E)
	// We should have 2 cells taken up. It is one character but "wide".
	expectEq(t, tm.cursor().Y, 0)
	expectEq(t, tm.cursor().X, 2)
	// Assert various properties about our screen to verify
	// we have all expected cells.
	{
		lc := cellAt(tm, point.Screen.At(0, 0))
		expectEq(t, lc.Cell.Codepoint(), '\U0001f9e0')
		expect(t, !lc.Cell.HasGrapheme())
		expectEq(t, lc.Cell.Wide(), page.WideChar)
	}
	{
		lc := cellAt(tm, point.Screen.At(1, 0))
		expectEq(t, lc.Cell.Codepoint(), 0)
		expectEq(t, lc.Cell.Wide(), page.SpacerTail)
	}
}

// zig: terminal/Terminal.zig: Terminal: print invalid VS15 in emoji ZWJ sequence
func TestPrintInvalidVS15InEmojiZWJSequence(t *testing.T) {
	tm := newTerm(t, 80, 80)
	// Enable grapheme clustering
	tm.Modes.Set(mode.GraphemeCluster, true)
	tm.put('\U0001f469')
	tm.put(0xFE0E)
	tm.put('\U0000200d')
	tm.put('\U0001f466')
	// We should have 2 cells taken up. It is one character but "wide".
	expectEq(t, tm.cursor().Y, 0)
	expectEq(t, tm.cursor().X, 2)
	// Assert various properties about our screen to verify
	// we have all expected cells.
	{
		lc := cellAt(tm, point.Screen.At(0, 0))
		expectEq(t, lc.Cell.Codepoint(), '\U0001f469')
		expect(t, lc.Cell.HasGrapheme())
		expectSlice(t, graphemeOf(lc), []uint32{'\U0000200d', '\U0001f466'})
		expectEq(t, lc.Cell.Wide(), page.WideChar)
	}
	{
		lc := cellAt(tm, point.Screen.At(1, 0))
		expectEq(t, lc.Cell.Codepoint(), 0)
		expectEq(t, lc.Cell.Wide(), page.SpacerTail)
	}
}

// zig: terminal/Terminal.zig: Terminal: VS15 to make narrow character with pending wrap
func TestVS15ToMakeNarrowCharacterWithPendingWrap(t *testing.T) {
	tm := newTerm(t, 4, 5)
	// Enable grapheme clustering
	tm.Modes.Set(mode.GraphemeCluster, true)
	expect(t, tm.Modes.Get(mode.Wraparound))
	tm.put(0x1F34B)
	tm.put(0x2614)
	expect(t, isDirty(tm, point.Screen.At(0, 0)))
	tm.Screen().Pages.ClearDirty()
	// We only move to the end of the line because we're in a pending wrap
	// state.
	expectEq(t, tm.cursor().Y, 0)
	expectEq(t, tm.cursor().X, 3)
	expect(t, tm.cursor().PendingWrap)
	tm.put(0xFE0E)
	expect(t, isDirty(tm, point.Screen.At(0, 0)))
	tm.Screen().Pages.ClearDirty()
	// VS15 should clear the pending wrap state
	expectEq(t, tm.cursor().Y, 0)
	expectEq(t, tm.cursor().X, 3)
	expect(t, !tm.cursor().PendingWrap)
	expectEq(t, tm.PlainString(), "🍋☔︎")
	{
		lc := cellAt(tm, point.Screen.At(2, 0))
		expectEq(t, lc.Cell.Codepoint(), 0x2614)
		expect(t, lc.Cell.HasGrapheme())
		expectEq(t, lc.Cell.Wide(), page.Narrow)
		expectEq(t, len(graphemeOf(lc)), 1)
	}
	// VS15 should not affect the previous grapheme
	{
		lemon_cell := cellAt(tm, point.Screen.At(0, 0)).Cell
		expectEq(t, lemon_cell.Codepoint(), 0x1F34B)
		expectEq(t, lemon_cell.Wide(), page.WideChar)
		spacer_cell := cellAt(tm, point.Screen.At(1, 0)).Cell
		expectEq(t, spacer_cell.Codepoint(), 0)
		expectEq(t, spacer_cell.Wide(), page.SpacerTail)
	}
}

// zig: terminal/Terminal.zig: Terminal: VS15 narrows wide cell under cursor with wraparound disabled
func TestVS15NarrowsWideCellUnderCursorWithWraparoundDisabled(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.Modes.Set(mode.GraphemeCluster, true)
	tm.Modes.Set(mode.Wraparound, false)
	// First create a wide cell spanning columns 4 and 5.
	tm.SetCursorPos(1, 4)
	tm.put(0x2614)
	// Make column 4 the right margin and put the cursor on the wide base.
	// With wraparound disabled, grapheme lookup selects the cell under the
	// cursor when it has content.
	tm.Modes.Set(mode.EnableLeftAndRightMargin, true)
	tm.SetLeftAndRightMargin(1, 4)
	tm.SetCursorPos(1, 4)
	tm.put(0xFE0E)
	expectEq(t, tm.cursor().X, 3)
	expect(t, !tm.cursor().PendingWrap)
	base := cellAt(tm, point.Screen.At(3, 0)).Cell
	expectEq(t, base.Wide(), page.Narrow)
	expect(t, base.HasGrapheme())
	tail := cellAt(tm, point.Screen.At(4, 0)).Cell
	expectEq(t, tail.Wide(), page.Narrow)
}

// zig: terminal/Terminal.zig: Terminal: VS15 narrows wide cell under restored pending cursor
func TestVS15NarrowsWideCellUnderRestoredPendingCursor(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.Modes.Set(mode.GraphemeCluster, true)
	tm.Modes.Set(mode.EnableLeftAndRightMargin, true)
	tm.SetLeftAndRightMargin(1, 4)
	// Save a pending-wrap cursor at column 4.
	tm.SetCursorPos(1, 4)
	tm.put('X')
	expect(t, tm.cursor().PendingWrap)
	tm.SaveCursor()
	// Widen the margin and replace that cell with a wide character.
	tm.SetLeftAndRightMargin(1, 5)
	tm.SetCursorPos(1, 4)
	tm.put(0x2614)
	// Restoring also restores pending_wrap, so grapheme lookup selects the
	// wide base under the cursor rather than its spacer tail.
	tm.RestoreCursor()
	expect(t, tm.cursor().PendingWrap)
	tm.put(0xFE0E)
	expectEq(t, tm.cursor().X, 4)
	expect(t, !tm.cursor().PendingWrap)
	base := cellAt(tm, point.Screen.At(3, 0)).Cell
	expectEq(t, base.Wide(), page.Narrow)
	expect(t, base.HasGrapheme())
	tail := cellAt(tm, point.Screen.At(4, 0)).Cell
	expectEq(t, tail.Wide(), page.Narrow)
}

// zig: terminal/Terminal.zig: Terminal: VS16 to make wide character on next line
func TestVS16ToMakeWideCharacterOnNextLine(t *testing.T) {
	tm := newTerm(t, 3, 5)
	// Enable grapheme clustering
	tm.Modes.Set(mode.GraphemeCluster, true)
	tm.CursorRight(2)
	tm.put('#')
	expectEq(t, tm.cursor().X, 2)
	expect(t, tm.cursor().PendingWrap)
	expect(t, isDirty(tm, point.Screen.At(2, 0)))
	tm.Screen().Pages.ClearDirty()
	tm.put(0xFE0F)
	expect(t, isDirty(tm, point.Screen.At(2, 0)))
	tm.Screen().Pages.ClearDirty()
	expectEq(t, tm.cursor().Y, 1)
	expectEq(t, tm.cursor().X, 2)
	expect(t, !tm.cursor().PendingWrap)
	{
		// Previous cell turns into spacer_head
		lc := cellAt(tm, point.Screen.At(2, 0))
		expectEq(t, lc.Cell.Codepoint(), 0)
		expect(t, !lc.Cell.HasGrapheme())
		expectEq(t, lc.Cell.Wide(), page.SpacerHead)
	}
	{
		// '#' cell is wide
		lc := cellAt(tm, point.Screen.At(0, 1))
		expectEq(t, lc.Cell.Codepoint(), '#')
		expect(t, lc.Cell.HasGrapheme())
		expectSlice(t, graphemeOf(lc), []uint32{0xFE0F})
		expectEq(t, lc.Cell.Wide(), page.WideChar)
	}
	{
		// spacer_tail
		lc := cellAt(tm, point.Screen.At(1, 1))
		expectEq(t, lc.Cell.Codepoint(), 0)
		expect(t, !lc.Cell.HasGrapheme())
		expectEq(t, lc.Cell.Wide(), page.SpacerTail)
	}
}

// zig: terminal/Terminal.zig: Terminal: VS16 to make wide character on next line with hyperlink
func TestVS16ToMakeWideCharacterOnNextLineWithHyperlink(t *testing.T) {
	// Regression test for the crash fixed in print's grapheme `.wide` path:
	// writing a spacer_head at the screen edge before row.wrap was set.
	tm := newTerm(t, 3, 5)
	// Enable grapheme clustering and activate a hyperlink so printCell
	// calls cursorSetHyperlink (which runs page integrity checks).
	tm.Modes.Set(mode.GraphemeCluster, true)
	noErr(t, tm.Screen().StartHyperlink("http://example.com", "", false))
	tm.CursorRight(2)
	tm.put('#')
	expectEq(t, tm.cursor().X, 2)
	expect(t, tm.cursor().PendingWrap)
	// Without the fix, this panicked with UnwrappedSpacerHead.
	tm.put(0xFE0F)
	expectEq(t, tm.cursor().Y, 1)
	expectEq(t, tm.cursor().X, 2)
	expect(t, !tm.cursor().PendingWrap)
	{
		// Previous cell turns into spacer_head and remains hyperlinked.
		lc := cellAt(tm, point.Screen.At(2, 0))
		expectEq(t, lc.Cell.Codepoint(), 0)
		expectEq(t, lc.Cell.Wide(), page.SpacerHead)
		expect(t, lc.Cell.Hyperlink())
		expect(t, lc.Row.Wrap())
	}
	{
		// '#' cell is now wide and still hyperlinked.
		lc := cellAt(tm, point.Screen.At(0, 1))
		expectEq(t, lc.Cell.Codepoint(), '#')
		expect(t, lc.Cell.HasGrapheme())
		expectSlice(t, graphemeOf(lc), []uint32{0xFE0F})
		expectEq(t, lc.Cell.Wide(), page.WideChar)
		expect(t, lc.Cell.Hyperlink())
	}
	{
		// spacer_tail inherits hyperlink as part of the same grapheme cell.
		lc := cellAt(tm, point.Screen.At(1, 1))
		expectEq(t, lc.Cell.Codepoint(), 0)
		expectEq(t, lc.Cell.Wide(), page.SpacerTail)
		expect(t, lc.Cell.Hyperlink())
	}
}

// zig: terminal/Terminal.zig: Terminal: grapheme transfer when widening wraps to the next line
func TestGraphemeTransferWhenWideningWrapsToTheNextLine(t *testing.T) {
	// Covers print's grapheme `.wide` path where the previous cell already
	// holds grapheme data and has to be moved to the wrapped row.
	tm := newTerm(t, 3, 5)
	tm.Modes.Set(mode.GraphemeCluster, true)
	tm.CursorRight(2)
	// A narrow emoji, then ZWJ, then a second emoji. The ZWJ attaches
	// without changing the width, so the cell has grapheme data by the time
	// the second emoji widens it.
	tm.put(0x263A)
	tm.put(0x200D)
	tm.put(0x2764)
	{
		// The old cell becomes a spacer head on the wrapped row.
		lc := cellAt(tm, point.Screen.At(2, 0))
		expectEq(t, lc.Cell.Wide(), page.SpacerHead)
		expect(t, lc.Row.Wrap())
	}
	{
		// The grapheme moved with the base codepoint.
		lc := cellAt(tm, point.Screen.At(0, 1))
		expectEq(t, lc.Cell.Codepoint(), 0x263A)
		expectEq(t, lc.Cell.Wide(), page.WideChar)
		expectSlice(t, graphemeOf(lc), []uint32{0x200D, 0x2764})
	}
	expectEq(t, cellAt(tm, point.Screen.At(1, 1)).Cell.Wide(), page.SpacerTail)
}

// zig: terminal/Terminal.zig: Terminal: grapheme transfer when widening wraps below the scroll region
func TestGraphemeTransferWhenWideningWrapsBelowTheScrollRegion(t *testing.T) {
	tm := newTerm(t, 3, 3)
	tm.Modes.Set(mode.GraphemeCluster, true)
	tm.SetTopAndBottomMargin(1, 2)
	tm.SetCursorPos(3, 3)
	tm.put(0x2764)
	tm.put(0x200D)
	tm.put(0x1F44D)
	base := cellAt(tm, point.Active.At(0, 2))
	expectEq(t, base.Cell.Codepoint(), 0x2764)
	expectSlice(t, graphemeOf(base), []uint32{0x200D, 0x1F44D})
}

// zig: terminal/Terminal.zig: Terminal: VS16 to make wide character with pending wrap
func TestVS16ToMakeWideCharacterWithPendingWrap(t *testing.T) {
	tm := newTerm(t, 3, 5)
	// Enable grapheme clustering
	tm.Modes.Set(mode.GraphemeCluster, true)
	tm.CursorRight(1)
	tm.put('#')
	expectEq(t, tm.cursor().X, 2)
	expect(t, !tm.cursor().PendingWrap)
	tm.put(0xFE0F)
	expectEq(t, tm.cursor().X, 2)
	expectEq(t, tm.cursor().Y, 0)
	expect(t, tm.cursor().PendingWrap)
	{
		// '#' cell is wide
		lc := cellAt(tm, point.Screen.At(1, 0))
		expectEq(t, lc.Cell.Codepoint(), '#')
		expect(t, lc.Cell.HasGrapheme())
		expectSlice(t, graphemeOf(lc), []uint32{0xFE0F})
		expectEq(t, lc.Cell.Wide(), page.WideChar)
	}
	{
		// spacer_tail
		lc := cellAt(tm, point.Screen.At(2, 0))
		expectEq(t, lc.Cell.Codepoint(), 0)
		expect(t, !lc.Cell.HasGrapheme())
		expectEq(t, lc.Cell.Wide(), page.SpacerTail)
	}
}

// zig: terminal/Terminal.zig: Terminal: VS16 to make wide character with mode 2027
func TestVS16ToMakeWideCharacterWithMode2027(t *testing.T) {
	tm := newTerm(t, 5, 5)
	// Enable grapheme clustering
	tm.Modes.Set(mode.GraphemeCluster, true)
	tm.put(0x2764)
	expect(t, isDirty(tm, point.Screen.At(0, 0)))
	tm.Screen().Pages.ClearDirty()
	tm.put(0xFE0F)
	expect(t, isDirty(tm, point.Screen.At(0, 0)))
	tm.Screen().Pages.ClearDirty()
	expectEq(t, tm.PlainString(), "❤️")
	{
		lc := cellAt(tm, point.Screen.At(0, 0))
		expectEq(t, lc.Cell.Codepoint(), 0x2764)
		expect(t, lc.Cell.HasGrapheme())
		expectEq(t, lc.Cell.Wide(), page.WideChar)
		expectEq(t, len(graphemeOf(lc)), 1)
	}
}

// zig: terminal/Terminal.zig: Terminal: VS16 repeated with mode 2027
func TestVS16RepeatedWithMode2027(t *testing.T) {
	tm := newTerm(t, 5, 5)
	// Enable grapheme clustering
	tm.Modes.Set(mode.GraphemeCluster, true)
	tm.put(0x2764)
	tm.put(0xFE0F)
	tm.put(0x2764)
	tm.put(0xFE0F)
	expect(t, isDirty(tm, point.Screen.At(0, 0)))
	expectEq(t, tm.PlainString(), "❤️❤️")
	{
		lc := cellAt(tm, point.Screen.At(0, 0))
		expectEq(t, lc.Cell.Codepoint(), 0x2764)
		expect(t, lc.Cell.HasGrapheme())
		expectEq(t, lc.Cell.Wide(), page.WideChar)
		expectEq(t, len(graphemeOf(lc)), 1)
	}
	{
		lc := cellAt(tm, point.Screen.At(2, 0))
		expectEq(t, lc.Cell.Codepoint(), 0x2764)
		expect(t, lc.Cell.HasGrapheme())
		expectEq(t, lc.Cell.Wide(), page.WideChar)
		expectEq(t, len(graphemeOf(lc)), 1)
	}
}

// zig: terminal/Terminal.zig: Terminal: print invalid VS16 grapheme
func TestPrintInvalidVS16Grapheme(t *testing.T) {
	tm := newTerm(t, 80, 80)
	// Enable grapheme clustering
	tm.Modes.Set(mode.GraphemeCluster, true)
	// https://github.com/mitchellh/ghostty/issues/1482
	tm.put('x')
	tm.put(0xFE0F)
	// We should have 1 cells taken up, and narrow.
	expectEq(t, tm.cursor().Y, 0)
	expectEq(t, tm.cursor().X, 1)
	// Assert various properties about our screen to verify
	// we have all expected cells.
	{
		lc := cellAt(tm, point.Screen.At(0, 0))
		expectEq(t, lc.Cell.Codepoint(), 'x')
		expect(t, !lc.Cell.HasGrapheme())
		expectEq(t, lc.Cell.Wide(), page.Narrow)
	}
	{
		lc := cellAt(tm, point.Screen.At(1, 0))
		expectEq(t, lc.Cell.Codepoint(), 0)
		expectEq(t, lc.Cell.Wide(), page.Narrow)
	}
}

// zig: terminal/Terminal.zig: Terminal: print invalid VS16 with second char
func TestPrintInvalidVS16WithSecondChar(t *testing.T) {
	tm := newTerm(t, 80, 80)
	// Enable grapheme clustering
	tm.Modes.Set(mode.GraphemeCluster, true)
	// https://github.com/mitchellh/ghostty/issues/1482
	tm.put('x')
	tm.put(0xFE0F)
	tm.put('y')
	// We should have 2 cells taken up, from two separate narrow characters.
	expectEq(t, tm.cursor().Y, 0)
	expectEq(t, tm.cursor().X, 2)
	// Assert various properties about our screen to verify
	// we have all expected cells.
	{
		lc := cellAt(tm, point.Screen.At(0, 0))
		expectEq(t, lc.Cell.Codepoint(), 'x')
		expect(t, !lc.Cell.HasGrapheme())
		expectEq(t, lc.Cell.Wide(), page.Narrow)
	}
	{
		lc := cellAt(tm, point.Screen.At(1, 0))
		expectEq(t, lc.Cell.Codepoint(), 'y')
		expect(t, !lc.Cell.HasGrapheme())
		expectEq(t, lc.Cell.Wide(), page.Narrow)
	}
}

// zig: terminal/Terminal.zig: Terminal: print grapheme ò (o with nonspacing mark) should be narrow
func TestPrintGraphemeOOWithNonspacingMarkShouldBeNarrow(t *testing.T) {
	tm := newTerm(t, 5, 5)
	// Enable grapheme clustering
	tm.Modes.Set(mode.GraphemeCluster, true)
	tm.put('o')
	tm.put(0x0300)
	// We should have 1 cell taken up.
	expectEq(t, tm.cursor().Y, 0)
	expectEq(t, tm.cursor().X, 1)
	// Assert various properties about our screen to verify
	// we have all expected cells.
	{
		lc := cellAt(tm, point.Screen.At(0, 0))
		expectEq(t, lc.Cell.Codepoint(), 'o')
		expect(t, lc.Cell.HasGrapheme())
		expectSlice(t, graphemeOf(lc), []uint32{0x0300})
		expectEq(t, lc.Cell.Wide(), page.Narrow)
	}
}

// zig: terminal/Terminal.zig: Terminal: print Devanagari grapheme should be wide
func TestPrintDevanagariGraphemeShouldBeWide(t *testing.T) {
	tm := newTerm(t, 5, 5)
	// Enable grapheme clustering
	tm.Modes.Set(mode.GraphemeCluster, true)
	// क्‍ष
	tm.put(0x0915)
	tm.put(0x094D)
	tm.put(0x200D)
	tm.put(0x0937)
	// We should have 2 cells taken up. It is one character but "wide".
	expectEq(t, tm.cursor().Y, 0)
	expectEq(t, tm.cursor().X, 2)
	// Assert various properties about our screen to verify
	// we have all expected cells.
	{
		lc := cellAt(tm, point.Screen.At(0, 0))
		expectEq(t, lc.Cell.Codepoint(), 0x0915)
		expect(t, lc.Cell.HasGrapheme())
		expectSlice(t, graphemeOf(lc), []uint32{0x094D, 0x200D, 0x0937})
		expectEq(t, lc.Cell.Wide(), page.WideChar)
	}
	expectEq(t, cellAt(tm, point.Screen.At(1, 0)).Cell.Wide(), page.SpacerTail)
}

// zig: terminal/Terminal.zig: Terminal: print Devanagari grapheme should be wide on next line
func TestPrintDevanagariGraphemeShouldBeWideOnNextLine(t *testing.T) {
	tm := newTerm(t, 3, 5)
	// Enable grapheme clustering
	tm.Modes.Set(mode.GraphemeCluster, true)
	tm.CursorRight(2)
	// क्‍ष
	tm.put(0x0915)
	tm.put(0x094D)
	tm.put(0x200D)
	expectEq(t, tm.cursor().X, 2)
	expect(t, tm.cursor().PendingWrap)
	// This one increases the width to wide
	tm.put(0x0937)
	// We should have 2 cells taken up. It is one character but "wide".
	expectEq(t, tm.cursor().Y, 1)
	expectEq(t, tm.cursor().X, 2)
	expect(t, !tm.cursor().PendingWrap)
	{
		// Previous cell turns into spacer_head
		lc := cellAt(tm, point.Screen.At(2, 0))
		expectEq(t, lc.Cell.Codepoint(), 0)
		expect(t, !lc.Cell.HasGrapheme())
		expectEq(t, lc.Cell.Wide(), page.SpacerHead)
	}
	{
		// Devanagari grapheme is wide
		lc := cellAt(tm, point.Screen.At(0, 1))
		expectEq(t, lc.Cell.Codepoint(), 0x0915)
		expect(t, lc.Cell.HasGrapheme())
		expectSlice(t, graphemeOf(lc), []uint32{0x094D, 0x200D, 0x0937})
		expectEq(t, lc.Cell.Wide(), page.WideChar)
	}
	expectEq(t, cellAt(tm, point.Screen.At(1, 1)).Cell.Wide(), page.SpacerTail)
}

// zig: terminal/Terminal.zig: Terminal: print invalid VS16 with second char (combining)
func TestPrintInvalidVS16WithSecondCharCombining(t *testing.T) {
	tm := newTerm(t, 80, 80)
	// Enable grapheme clustering
	tm.Modes.Set(mode.GraphemeCluster, true)
	// https://github.com/mitchellh/ghostty/issues/1482
	tm.put('n')
	tm.put(0xFE0F)
	tm.put(0x0303)
	// We should have 1 cells taken up, and narrow.
	expectEq(t, tm.cursor().Y, 0)
	expectEq(t, tm.cursor().X, 1)
	// Assert various properties about our screen to verify
	// we have all expected cells.
	{
		lc := cellAt(tm, point.Screen.At(0, 0))
		expectEq(t, lc.Cell.Codepoint(), 'n')
		expect(t, lc.Cell.HasGrapheme())
		expectSlice(t, graphemeOf(lc), []uint32{'\U00000303'})
		expectEq(t, lc.Cell.Wide(), page.Narrow)
	}
	{
		lc := cellAt(tm, point.Screen.At(1, 0))
		expectEq(t, lc.Cell.Codepoint(), 0)
		expectEq(t, lc.Cell.Wide(), page.Narrow)
	}
}

// zig: terminal/Terminal.zig: Terminal: overwrite grapheme should clear grapheme data
func TestOverwriteGraphemeShouldClearGraphemeData(t *testing.T) {
	tm := newTerm(t, 5, 5)
	// Enable grapheme clustering
	tm.Modes.Set(mode.GraphemeCluster, true)
	tm.put(0x26C8)
	tm.put(0xFE0E)
	expect(t, isDirty(tm, point.Screen.At(0, 0)))
	tm.Screen().Pages.ClearDirty()
	tm.SetCursorPos(1, 1)
	tm.put('A')
	expect(t, isDirty(tm, point.Screen.At(0, 0)))
	expectEq(t, tm.PlainString(), "A")
	{
		lc := cellAt(tm, point.Screen.At(0, 0))
		expectEq(t, lc.Cell.Codepoint(), 'A')
		expect(t, !lc.Cell.HasGrapheme())
		expectEq(t, lc.Cell.Wide(), page.Narrow)
	}
}

// zig: terminal/Terminal.zig: Terminal: overwrite multicodepoint grapheme clears grapheme data
func TestOverwriteMulticodepointGraphemeClearsGraphemeData(t *testing.T) {
	tm := newTerm(t, 10, 10)
	// Enable grapheme clustering
	tm.Modes.Set(mode.GraphemeCluster, true)
	// https://github.com/mitchellh/ghostty/issues/289
	// This is: 👨‍👩‍👧 (which may or may not render correctly)
	tm.put(0x1F468)
	tm.put(0x200D)
	tm.put(0x1F469)
	tm.put(0x200D)
	tm.put(0x1F467)
	// We should have 2 cells taken up. It is one character but "wide".
	expectEq(t, tm.cursor().Y, 0)
	expectEq(t, tm.cursor().X, 2)
	// We should have one cell with graphemes
	pg := tm.cursor().Page()
	expectEq(t, pg.GraphemeCount(), 1)
	// Move back and overwrite wide
	tm.SetCursorPos(1, 1)
	tm.Screen().Pages.ClearDirty()
	tm.put('X')
	expect(t, isDirty(tm, point.Screen.At(0, 0)))
	expectEq(t, tm.cursor().Y, 0)
	expectEq(t, tm.cursor().X, 1)
	expectEq(t, pg.GraphemeCount(), 0)
	expectEq(t, tm.PlainString(), "X")
}

// zig: terminal/Terminal.zig: Terminal: overwrite multicodepoint grapheme tail clears grapheme data
func TestOverwriteMulticodepointGraphemeTailClearsGraphemeData(t *testing.T) {
	tm := newTerm(t, 10, 10)
	// Enable grapheme clustering
	tm.Modes.Set(mode.GraphemeCluster, true)
	// https://github.com/mitchellh/ghostty/issues/289
	// This is: 👨‍👩‍👧 (which may or may not render correctly)
	tm.put(0x1F468)
	tm.put(0x200D)
	tm.put(0x1F469)
	tm.put(0x200D)
	tm.put(0x1F467)
	// We should have 2 cells taken up. It is one character but "wide".
	expectEq(t, tm.cursor().Y, 0)
	expectEq(t, tm.cursor().X, 2)
	// We should have one cell with graphemes
	pg := tm.cursor().Page()
	expectEq(t, pg.GraphemeCount(), 1)
	// Move back and overwrite wide
	tm.SetCursorPos(1, 2)
	tm.put('X')
	expectEq(t, tm.PlainString(), " X")
	expectEq(t, tm.cursor().Y, 0)
	expectEq(t, tm.cursor().X, 2)
	expectEq(t, pg.GraphemeCount(), 0)
}

// zig: terminal/Terminal.zig: Terminal: print breaks valid grapheme cluster with Prepend + ASCII for speed
func TestPrintBreaksValidGraphemeClusterWithPrependASCIIForSpeed(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.Modes.Set(mode.GraphemeCluster, true)
	// Make sure we're not at cursor.X == 0 for the next char.
	tm.put('_')
	// U+0600 ARABIC NUMBER SIGN (Prepend)
	tm.put(0x0600)
	tm.put('1')
	// We should have 3 cells taken up, each narrow. Note that this is
	// **incorrect** grapheme break behavior, since a Prepend code point should
	// not break with the one following it per UAX #29 GB9b. However, as an
	// optimization we assume a grapheme break when c <= 255, and note that
	// this deviation only affects these very uncommon scenarios (e.g. the
	// Arabic number sign should precede Arabic-script digits).
	expectEq(t, tm.cursor().Y, 0)
	expectEq(t, tm.cursor().X, 3)
	// This is what we'd expect if we did break correctly:
	// try testing.expectEqual(@as(usize, 2), t.screens.active.cursor.X);
	// Assert various properties about our screen to verify
	// we have all expected cells.
	{
		lc := cellAt(tm, point.Screen.At(1, 0))
		expectEq(t, lc.Cell.Codepoint(), 0x0600)
		expect(t, !lc.Cell.HasGrapheme())
		// This is what we'd expect if we did break correctly:
		//try testing.expect(lc.Cell.hasGrapheme());
		//try testing.expectEqualSlices(u21, &.{'1'}, lc.node.page().lookupGrapheme(lc.Cell).?);
		expectEq(t, lc.Cell.Wide(), page.Narrow)
	}
	{
		lc := cellAt(tm, point.Screen.At(2, 0))
		expectEq(t, lc.Cell.Codepoint(), '1')
		// This is what we'd expect if we did break correctly:
		//try testing.expectEqual(@as(u21, 0), lc.Cell.content.codepoint.data);
		expect(t, !lc.Cell.HasGrapheme())
		expectEq(t, lc.Cell.Wide(), page.Narrow)
	}
}

// zig: terminal/Terminal.zig: Terminal: print charset
func TestPrintCharset(t *testing.T) {
	tm := newTerm(t, 80, 80)
	// G1 should have no effect
	tm.ConfigureCharset(charset.G1, charset.DECSpecial)
	tm.ConfigureCharset(charset.G2, charset.DECSpecial)
	tm.ConfigureCharset(charset.G3, charset.DECSpecial)
	// No dirty to configure charset
	expect(t, !isDirty(tm, point.Screen.At(0, 0)))
	// Basic grid writing
	tm.put('`')
	tm.ConfigureCharset(charset.G0, charset.UTF8)
	tm.put('`')
	tm.ConfigureCharset(charset.G0, charset.ASCII)
	tm.put('`')
	tm.ConfigureCharset(charset.G0, charset.DECSpecial)
	tm.put('`')
	expectEq(t, tm.PlainString(), "```◆")
	expect(t, isDirty(tm, point.Screen.At(0, 0)))
}

// zig: terminal/Terminal.zig: Terminal: print charset outside of ASCII
func TestPrintCharsetOutsideOfASCII(t *testing.T) {
	tm := newTerm(t, 80, 80)
	// G1 should have no effect
	tm.ConfigureCharset(charset.G1, charset.DECSpecial)
	tm.ConfigureCharset(charset.G2, charset.DECSpecial)
	tm.ConfigureCharset(charset.G3, charset.DECSpecial)
	// No dirty to configure charset
	expect(t, !isDirty(tm, point.Screen.At(0, 0)))
	// Basic grid writing
	tm.ConfigureCharset(charset.G0, charset.DECSpecial)
	tm.put('`')
	tm.put(0x1F600)
	expectEq(t, tm.PlainString(), "◆😀")
	expect(t, isDirty(tm, point.Screen.At(0, 0)))
}

// zig: terminal/Terminal.zig: Terminal: print wide codepoint in a charset prints it unmapped
func TestPrintWideCodepointInACharsetPrintsItUnmapped(t *testing.T) {
	tm := newTerm(t, 10, 2)
	// The charset has no such codepoint, so it prints as it is, two
	// columns wide, and the characters after it are mapped again.
	tm.ConfigureCharset(charset.G0, charset.DECSpecial)
	tm.put('`')
	tm.put(0x1F600)
	tm.put('a')
	expectEq(t, tm.cursor().X, 4)
	expectEq(t, cellAt(tm, point.Screen.At(1, 0)).Cell.Codepoint(), 0x1F600)
	expectEq(t, cellAt(tm, point.Screen.At(1, 0)).Cell.Wide(), page.WideChar)
	expectEq(t, tm.PlainString(), "◆😀▒")
}

// zig: terminal/Terminal.zig: Terminal: print single shift is used up by a combining character
func TestPrintSingleShiftIsUsedUpByACombiningCharacter(t *testing.T) {
	// As in xterm, the single shift applies to the combining mark, the next
	// character printed, whether or not it clusters with the one before.
	for _, cluster := range []bool{false, true} {
		tm := newTerm(t, 10, 2)
		tm.Modes.Set(mode.GraphemeCluster, cluster)
		tm.ConfigureCharset(charset.G2, charset.British)
		tm.put('#')
		tm.InvokeCharset(charset.GL, charset.G2, true)
		tm.put(0x0301)
		expect(t, !tm.Screen().Charset.HasSingleShift)
		tm.put('#')
		expectEq(t, tm.cursor().X, 2)
		expectEq(t, cellAt(tm, point.Screen.At(1, 0)).Cell.Codepoint(), '#')
	}
}

// zig: terminal/Terminal.zig: Terminal: VS16 moving a character to the next line keeps it unmapped
func TestVS16MovingACharacterToTheNextLineKeepsItUnmapped(t *testing.T) {
	tm := newTerm(t, 3, 5)
	// The '#' is printed with ASCII in the last column. VS16 widens it after
	// the British set (which maps '#' to '£') is selected, which moves it to
	// the next line: it is the same character, not one to map again.
	tm.Modes.Set(mode.GraphemeCluster, true)
	tm.CursorRight(2)
	tm.put('#')
	tm.ConfigureCharset(charset.G0, charset.British)
	tm.put(0xFE0F)
	expectEq(t, cellAt(tm, point.Screen.At(0, 1)).Cell.Codepoint(), '#')
	expectEq(t, cellAt(tm, point.Screen.At(0, 1)).Cell.Wide(), page.WideChar)
}

// zig: terminal/Terminal.zig: Terminal: print invoke charset
func TestPrintInvokeCharset(t *testing.T) {
	tm := newTerm(t, 80, 80)
	tm.ConfigureCharset(charset.G1, charset.DECSpecial)
	tm.put('`')
	// Invokecharset but should not mark dirty on its own
	tm.Screen().Pages.ClearDirty()
	tm.InvokeCharset(charset.GL, charset.G1, false)
	expect(t, !isDirty(tm, point.Screen.At(0, 0)))
	tm.put('`')
	expect(t, isDirty(tm, point.Screen.At(0, 0)))
	tm.put('`')
	tm.InvokeCharset(charset.GL, charset.G0, false)
	tm.put('`')
	expectEq(t, tm.PlainString(), "`◆◆`")
}

// zig: terminal/Terminal.zig: Terminal: print invoke charset single
func TestPrintInvokeCharsetSingle(t *testing.T) {
	tm := newTerm(t, 80, 80)
	tm.ConfigureCharset(charset.G1, charset.DECSpecial)
	// Basic grid writing
	tm.put('`')
	tm.InvokeCharset(charset.GL, charset.G1, true)
	tm.put('`')
	tm.put('`')
	expectEq(t, tm.PlainString(), "`◆`")
}

// zig: terminal/Terminal.zig: Terminal: print kitty unicode placeholder
func TestPrintKittyUnicodePlaceholder(t *testing.T) {
	tm := newTerm(t, 10, 10)
	tm.put(page.KittyPlaceholder)
	expectEq(t, tm.cursor().Y, 0)
	expectEq(t, tm.cursor().X, 1)
	{
		lc := cellAt(tm, point.Screen.At(0, 0))
		expectEq(t, lc.Cell.Codepoint(), page.KittyPlaceholder)
		expect(t, lc.Row.KittyVirtualPlaceholder())
	}
	expect(t, isDirty(tm, point.Screen.At(0, 0)))
}

// zig: terminal/Terminal.zig: Terminal: soft wrap
func TestSoftWrap(t *testing.T) {
	tm := newTerm(t, 3, 80)
	// Basic grid writing
	tm.each("hello")
	expectEq(t, tm.cursor().Y, 1)
	expectEq(t, tm.cursor().X, 2)
	expectEq(t, tm.PlainString(), "hel\nlo")
}

// zig: terminal/Terminal.zig: Terminal: soft wrap with semantic prompt
func TestSoftWrapWithSemanticPrompt(t *testing.T) {
	tm := newTerm(t, 3, 80)
	// Mark our prompt.
	tm.SemanticPrompt(osc.SemanticPrompt{Action: osc.PromptStart})
	// Should not make anything dirty on its own.
	expect(t, !isDirty(tm, point.Screen.At(0, 0)))
	// Write and wrap
	tm.each("hello")
	expectEq(t, cellAt(tm, point.Screen.At(0, 0)).Row.SemanticPrompt(), page.PromptPrimary)
	expectEq(t, cellAt(tm, point.Screen.At(0, 1)).Row.SemanticPrompt(), page.PromptContinuation)
}

// zig: terminal/Terminal.zig: Terminal: disabled wraparound with wide char and one space
func TestDisabledWraparoundWithWideCharAndOneSpace(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.Modes.Set(mode.Wraparound, false)
	// This puts our cursor at the end and there is NO SPACE for a
	// wide character.
	tm.str("AAAA")
	tm.Screen().Pages.ClearDirty()
	tm.put(0x1F6A8)
	expectEq(t, tm.cursor().Y, 0)
	expectEq(t, tm.cursor().X, 4)
	expectEq(t, tm.PlainString(), "AAAA")
	// Make sure we printed nothing
	{
		lc := cellAt(tm, point.Screen.At(4, 0))
		expectEq(t, lc.Cell.Codepoint(), 0)
		expectEq(t, lc.Cell.Wide(), page.Narrow)
	}
	// Should not be dirty since we didn't modify anything
	expect(t, !isDirty(tm, point.Screen.At(0, 0)))
}

// zig: terminal/Terminal.zig: Terminal: disabled wraparound with wide char and no space
func TestDisabledWraparoundWithWideCharAndNoSpace(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.Modes.Set(mode.Wraparound, false)
	// This puts our cursor at the end and there is NO SPACE for a
	// wide character.
	tm.str("AAAAA")
	tm.Screen().Pages.ClearDirty()
	tm.put(0x1F6A8)
	expectEq(t, tm.cursor().Y, 0)
	expectEq(t, tm.cursor().X, 4)
	expectEq(t, tm.PlainString(), "AAAAA")
	{
		lc := cellAt(tm, point.Screen.At(4, 0))
		expectEq(t, lc.Cell.Codepoint(), 'A')
		expectEq(t, lc.Cell.Wide(), page.Narrow)
	}
	// Should not be dirty since we didn't modify anything
	expect(t, !isDirty(tm, point.Screen.At(0, 0)))
}

// zig: terminal/Terminal.zig: Terminal: disabled wraparound with wide grapheme and half space
func TestDisabledWraparoundWithWideGraphemeAndHalfSpace(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.Modes.Set(mode.GraphemeCluster, true)
	tm.Modes.Set(mode.Wraparound, false)
	// This puts our cursor at the end and there is NO SPACE for a
	// wide character.
	tm.str("AAAA")
	tm.put(0x2764)
	tm.Screen().Pages.ClearDirty()
	tm.put(0xFE0F)
	expectEq(t, tm.cursor().Y, 0)
	expectEq(t, tm.cursor().X, 4)
	expectEq(t, tm.PlainString(), "AAAA❤")
	{
		lc := cellAt(tm, point.Screen.At(4, 0))
		expectEq(t, lc.Cell.Codepoint(), '❤')
		expectEq(t, lc.Cell.Wide(), page.Narrow)
	}
	// Should not be dirty since we didn't modify anything
	expect(t, !isDirty(tm, point.Screen.At(0, 0)))
}

// zig: terminal/Terminal.zig: Terminal: print with wraparound disabled clears pending wrap after CBT
func TestPrintWithWraparoundDisabledClearsPendingWrapAfterCBT(t *testing.T) {
	for _, wrap_on_fill := range []bool{true, false} {
		tm := newTerm(t, 6, 2)
		tm.Modes.Set(mode.Wraparound, wrap_on_fill)
		tm.str("abcdef")
		tm.Modes.Set(mode.Wraparound, false)
		// CBT preserves pending wrap even though the cursor leaves the margin.
		tm.HorizontalTabBack()
		expect(t, tm.cursor().PendingWrap)
		tm.put('x')
		expect(t, !tm.cursor().PendingWrap)
		tm.Modes.Set(mode.Wraparound, true)
		tm.put('y')
		expectEq(t, tm.cursor().Y, 0)
		expectEq(t, tm.cursor().X, 2)
		expectEq(t, tm.PlainString(), "xycdef")
	}
}

// zig: terminal/Terminal.zig: Terminal: print right margin wrap
func TestPrintRightMarginWrap(t *testing.T) {
	tm := newTerm(t, 10, 5)
	tm.str("123456789")
	tm.Modes.Set(mode.EnableLeftAndRightMargin, true)
	tm.SetLeftAndRightMargin(3, 5)
	tm.SetCursorPos(1, 5)
	tm.str("XY")
	expectEq(t, tm.PlainString(), "1234X6789\n  Y")
	expect(t, !cellAt(tm, point.Active.At(0, 0)).Row.Wrap())
}

// zig: terminal/Terminal.zig: Terminal: print right margin wrap dirty tracking
func TestPrintRightMarginWrapDirtyTracking(t *testing.T) {
	tm := newTerm(t, 10, 5)
	tm.str("123456789")
	tm.Modes.Set(mode.EnableLeftAndRightMargin, true)
	tm.SetLeftAndRightMargin(3, 5)
	tm.SetCursorPos(1, 5)
	// Writing our X on the first line should mark only that line dirty.
	tm.Screen().Pages.ClearDirty()
	tm.put('X')
	expect(t, isDirty(tm, point.Screen.At(4, 0)))
	expect(t, !isDirty(tm, point.Screen.At(2, 1)))
	// Writing our Y should wrap. It marks both rows dirty because the
	// cursor moved.
	tm.Screen().Pages.ClearDirty()
	tm.put('Y')
	expect(t, isDirty(tm, point.Screen.At(4, 0)))
	expect(t, isDirty(tm, point.Screen.At(2, 1)))
	expectEq(t, tm.PlainString(), "1234X6789\n  Y")
}

// zig: terminal/Terminal.zig: Terminal: print right margin outside
func TestPrintRightMarginOutside(t *testing.T) {
	tm := newTerm(t, 10, 5)
	tm.str("123456789")
	tm.Modes.Set(mode.EnableLeftAndRightMargin, true)
	tm.SetLeftAndRightMargin(3, 5)
	tm.SetCursorPos(1, 6)
	tm.Screen().Pages.ClearDirty()
	tm.str("XY")
	expectEq(t, tm.PlainString(), "12345XY89")
	expect(t, isDirty(tm, point.Screen.At(5, 0)))
}

// zig: terminal/Terminal.zig: Terminal: print right margin outside wrap
func TestPrintRightMarginOutsideWrap(t *testing.T) {
	tm := newTerm(t, 10, 5)
	tm.str("123456789")
	tm.Modes.Set(mode.EnableLeftAndRightMargin, true)
	tm.SetLeftAndRightMargin(3, 5)
	tm.SetCursorPos(1, 10)
	tm.str("XY")
	expectEq(t, tm.PlainString(), "123456789X\n  Y")
}

// zig: terminal/Terminal.zig: Terminal: print wide after pending wrap from outside right margin
func TestPrintWideAfterPendingWrapFromOutsideRightMargin(t *testing.T) {
	// A cursor right of the right margin prints up to the screen edge,
	// but once it wraps to the left margin the right margin applies
	// again, so a wide char that fills the margin sets a pending wrap.
	tm := newTerm(t, 5, 3)
	tm.Modes.Set(mode.EnableLeftAndRightMargin, true)
	tm.SetLeftAndRightMargin(1, 2)
	tm.SetCursorPos(1, 4)
	tm.put(' ')
	tm.put(' ')
	expectEq(t, tm.cursor().X, 4)
	expect(t, tm.cursor().PendingWrap)
	tm.put(0x1F1E6)
	expectEq(t, tm.cursor().Y, 1)
	expectEq(t, tm.cursor().X, 1)
	expect(t, tm.cursor().PendingWrap)
	// The next char wraps within the margins.
	tm.put('X')
	expectEq(t, tm.cursor().Y, 2)
	expectEq(t, tm.cursor().X, 1)
	expectEq(t, tm.PlainString(), "     \n\U0001f1e6\nX")
}

// zig: terminal/Terminal.zig: Terminal: print narrow after pending wrap from outside right margin
func TestPrintNarrowAfterPendingWrapFromOutsideRightMargin(t *testing.T) {
	tm := newTerm(t, 5, 3)
	tm.Modes.Set(mode.EnableLeftAndRightMargin, true)
	tm.SetLeftAndRightMargin(1, 2)
	tm.SetCursorPos(1, 5)
	tm.put('A')
	expect(t, tm.cursor().PendingWrap)
	tm.put('B')
	expectEq(t, tm.cursor().Y, 1)
	expectEq(t, tm.cursor().X, 1)
	expect(t, !tm.cursor().PendingWrap)
	tm.put('C')
	expectEq(t, tm.cursor().X, 1)
	expect(t, tm.cursor().PendingWrap)
	tm.put('D')
	expectEq(t, tm.cursor().Y, 2)
	expectEq(t, tm.cursor().X, 1)
	expectEq(t, tm.PlainString(), "    A\nBC\nD")
}

// zig: terminal/Terminal.zig: Terminal: print wide wrapping from outside right margin lands on margin
func TestPrintWideWrappingFromOutsideRightMarginLandsOnMargin(t *testing.T) {
	// No pending wrap: the wide char doesn't fit in the last screen
	// column, so it wraps itself and fills the two-column margin.
	tm := newTerm(t, 5, 3)
	tm.Modes.Set(mode.EnableLeftAndRightMargin, true)
	tm.SetLeftAndRightMargin(1, 2)
	tm.SetCursorPos(1, 5)
	tm.put(0x1F1E6)
	expectEq(t, tm.cursor().Y, 1)
	expectEq(t, tm.cursor().X, 1)
	expect(t, tm.cursor().PendingWrap)
	{
		lc := cellAt(tm, point.Screen.At(4, 0))
		expectEq(t, lc.Cell.Wide(), page.SpacerHead)
		expect(t, lc.Row.Wrap())
	}
}

// zig: terminal/Terminal.zig: Terminal: print grapheme widened at outside right margin wraps onto margin
func TestPrintGraphemeWidenedAtOutsideRightMarginWrapsOntoMargin(t *testing.T) {
	// Mode 2027: VS16 widens a narrow emoji in the last screen column,
	// which must move to the next row and then fill the margin.
	tm := newTerm(t, 5, 3)
	tm.Modes.Set(mode.GraphemeCluster, true)
	tm.Modes.Set(mode.EnableLeftAndRightMargin, true)
	tm.SetLeftAndRightMargin(1, 2)
	tm.SetCursorPos(1, 5)
	tm.put(0x261D)
	expect(t, tm.cursor().PendingWrap)
	tm.put(0xFE0F)
	expectEq(t, tm.cursor().Y, 1)
	expectEq(t, tm.cursor().X, 1)
	expect(t, tm.cursor().PendingWrap)
	{
		lc := cellAt(tm, point.Screen.At(0, 1))
		expectEq(t, lc.Cell.Codepoint(), 0x261D)
		expectEq(t, lc.Cell.Wide(), page.WideChar)
	}
}

// zig: terminal/Terminal.zig: Terminal: print wide char at right margin does not create spacer head
func TestPrintWideCharAtRightMarginDoesNotCreateSpacerHead(t *testing.T) {
	tm := newTerm(t, 10, 10)
	tm.Modes.Set(mode.EnableLeftAndRightMargin, true)
	tm.SetLeftAndRightMargin(3, 5)
	tm.SetCursorPos(1, 5)
	tm.put(0x1F600)
	expectEq(t, tm.cursor().Y, 1)
	expectEq(t, tm.cursor().X, 4)
	// Both rows dirty because the cursor moved
	expect(t, isDirty(tm, point.Screen.At(4, 0)))
	expect(t, isDirty(tm, point.Screen.At(4, 1)))
	{
		lc := cellAt(tm, point.Screen.At(4, 0))
		expectEq(t, lc.Cell.Codepoint(), 0)
		expectEq(t, lc.Cell.Wide(), page.Narrow)
		expect(t, !lc.Row.Wrap())
	}
	{
		lc := cellAt(tm, point.Screen.At(2, 1))
		expectEq(t, lc.Cell.Codepoint(), 0x1F600)
		expectEq(t, lc.Cell.Wide(), page.WideChar)
	}
	expectEq(t, cellAt(tm, point.Screen.At(3, 1)).Cell.Wide(), page.SpacerTail)
}

// zig: terminal/Terminal.zig: Terminal: print with hyperlink
func TestPrintWithHyperlink(t *testing.T) {
	tm := newTerm(t, 80, 80)
	// Setup our hyperlink and print
	noErr(t, tm.Screen().StartHyperlink("http://example.com", "", false))
	tm.str("123456")
	// Verify all our cells have a hyperlink
	for x := range 6 {
		lc := cellAt(tm, point.Screen.At(x, 0))
		expect(t, lc.Row.Hyperlink())
		expect(t, lc.Cell.Hyperlink())
		expectEq(t, linkOf(lc), 1)
	}
	expect(t, isDirty(tm, point.Screen.At(0, 0)))
}

// zig: terminal/Terminal.zig: Terminal: print over cell with same hyperlink
func TestPrintOverCellWithSameHyperlink(t *testing.T) {
	tm := newTerm(t, 80, 80)
	// Setup our hyperlink and print
	noErr(t, tm.Screen().StartHyperlink("http://example.com", "", false))
	tm.str("123456")
	tm.SetCursorPos(1, 1)
	tm.str("123456")
	// Verify all our cells have a hyperlink
	for x := range 6 {
		lc := cellAt(tm, point.Screen.At(x, 0))
		expect(t, lc.Row.Hyperlink())
		expect(t, lc.Cell.Hyperlink())
		expectEq(t, linkOf(lc), 1)
	}
	expect(t, isDirty(tm, point.Screen.At(0, 0)))
}

// zig: terminal/Terminal.zig: Terminal: print and end hyperlink
func TestPrintAndEndHyperlink(t *testing.T) {
	tm := newTerm(t, 80, 80)
	// Setup our hyperlink and print
	noErr(t, tm.Screen().StartHyperlink("http://example.com", "", false))
	tm.str("123")
	tm.Screen().EndHyperlink()
	tm.str("456")
	// Verify all our cells have a hyperlink
	for x := range 3 {
		lc := cellAt(tm, point.Screen.At(x, 0))
		expect(t, lc.Row.Hyperlink())
		expect(t, lc.Cell.Hyperlink())
		expectEq(t, linkOf(lc), 1)
	}
	for x := 3; x < 6; x++ {
		lc := cellAt(tm, point.Screen.At(x, 0))
		expect(t, lc.Row.Hyperlink())
		expect(t, !lc.Cell.Hyperlink())
	}
	expect(t, isDirty(tm, point.Screen.At(0, 0)))
}

// zig: terminal/Terminal.zig: Terminal: print and change hyperlink
func TestPrintAndChangeHyperlink(t *testing.T) {
	tm := newTerm(t, 80, 80)
	// Setup our hyperlink and print
	noErr(t, tm.Screen().StartHyperlink("http://one.example.com", "", false))
	tm.str("123")
	noErr(t, tm.Screen().StartHyperlink("http://two.example.com", "", false))
	tm.str("456")
	// Verify all our cells have a hyperlink
	for x := range 3 {
		lc := cellAt(tm, point.Screen.At(x, 0))
		expect(t, lc.Cell.Hyperlink())
		expectEq(t, linkOf(lc), 1)
	}
	for x := 3; x < 6; x++ {
		lc := cellAt(tm, point.Screen.At(x, 0))
		expect(t, lc.Cell.Hyperlink())
		expectEq(t, linkOf(lc), 2)
	}
	expect(t, isDirty(tm, point.Screen.At(0, 0)))
}

// zig: terminal/Terminal.zig: Terminal: print wide char at right edge with hyperlink
func TestPrintWideCharAtRightEdgeWithHyperlink(t *testing.T) {
	tm := newTerm(t, 10, 5)
	noErr(t, tm.Screen().StartHyperlink("http://example.com", "", false))
	// Move cursor to the last column (1-indexed)
	tm.SetCursorPos(1, 10)
	// Print a wide character; this will call writeCell(0, .spacer_head)
	// at the right edge before calling printWrap, triggering the
	// integrity violation.
	tm.put(0x4E2D)
	// Cursor wraps to row 2, after the wide char + spacer tail
	expectEq(t, tm.cursor().Y, 1)
	expectEq(t, tm.cursor().X, 2)
	// Row 0, col 9: spacer head with hyperlink
	{
		lc := cellAt(tm, point.Screen.At(9, 0))
		expectEq(t, lc.Cell.Wide(), page.SpacerHead)
		expect(t, lc.Cell.Hyperlink())
		expect(t, lc.Row.Wrap())
	}
	// Row 1, col 0: the wide char with hyperlink
	{
		lc := cellAt(tm, point.Screen.At(0, 1))
		expectEq(t, lc.Cell.Codepoint(), 0x4E2D)
		expectEq(t, lc.Cell.Wide(), page.WideChar)
		expect(t, lc.Cell.Hyperlink())
	}
	// Row 1, col 1: spacer tail with hyperlink
	{
		lc := cellAt(tm, point.Screen.At(1, 1))
		expectEq(t, lc.Cell.Wide(), page.SpacerTail)
		expect(t, lc.Cell.Hyperlink())
	}
}

// zig: terminal/Terminal.zig: Terminal: print with style marks the row as styled
func TestPrintWithStyleMarksTheRowAsStyled(t *testing.T) {
	tm := newTerm(t, 5, 5)
	noErr(t, tm.SetAttribute(sgr.Attribute{Kind: sgr.Bold}))
	tm.put('A')
	noErr(t, tm.SetAttribute(sgr.Attribute{Kind: sgr.Unset}))
	tm.put('B')
	expect(t, cellAt(tm, point.Screen.At(0, 0)).Row.Styled())
}

// zig: terminal/Terminal.zig: Terminal: insert mode with space
func TestInsertModeWithSpace(t *testing.T) {
	tm := newTerm(t, 10, 2)
	tm.each("hello")
	tm.SetCursorPos(1, 2)
	tm.Modes.Set(mode.Insert, true)
	tm.put('X')
	expectEq(t, tm.PlainString(), "hXello")
}

// zig: terminal/Terminal.zig: Terminal: insert mode doesn't wrap pushed characters
func TestInsertModeDoesnTWrapPushedCharacters(t *testing.T) {
	tm := newTerm(t, 5, 2)
	tm.each("hello")
	tm.SetCursorPos(1, 2)
	tm.Modes.Set(mode.Insert, true)
	tm.put('X')
	expectEq(t, tm.PlainString(), "hXell")
}

// zig: terminal/Terminal.zig: Terminal: insert mode does nothing at the end of the line
func TestInsertModeDoesNothingAtTheEndOfTheLine(t *testing.T) {
	tm := newTerm(t, 5, 2)
	tm.each("hello")
	tm.Modes.Set(mode.Insert, true)
	tm.put('X')
	expectEq(t, tm.PlainString(), "hello\nX")
}

// zig: terminal/Terminal.zig: Terminal: insert mode with wide characters
func TestInsertModeWithWideCharacters(t *testing.T) {
	tm := newTerm(t, 5, 2)
	tm.each("hello")
	tm.SetCursorPos(1, 2)
	tm.Modes.Set(mode.Insert, true)
	tm.put('😀')
	expectEq(t, tm.PlainString(), "h😀el")
}

// zig: terminal/Terminal.zig: Terminal: insert mode with wide characters at end
func TestInsertModeWithWideCharactersAtEnd(t *testing.T) {
	tm := newTerm(t, 5, 2)
	tm.each("well")
	tm.Modes.Set(mode.Insert, true)
	tm.put('😀')
	expectEq(t, tm.PlainString(), "well\n😀")
}

// zig: terminal/Terminal.zig: Terminal: insert mode pushing off wide character
func TestInsertModePushingOffWideCharacter(t *testing.T) {
	tm := newTerm(t, 5, 2)
	tm.each("123")
	tm.put('😀')
	tm.Modes.Set(mode.Insert, true)
	tm.SetCursorPos(1, 1)
	tm.put('X')
	expectEq(t, tm.PlainString(), "X123")
}

// zig: terminal/Terminal.zig: Terminal: printRepeat simple
func TestPrintRepeatSimple(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.str("A")
	noErr(t, tm.PrintRepeat(1))
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expectEq(t, tm.PlainString(), "AA")
}

// zig: terminal/Terminal.zig: Terminal: printRepeat wrap
func TestPrintRepeatWrap(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.str("    A")
	noErr(t, tm.PrintRepeat(1))
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expectEq(t, tm.PlainString(), "    A\nA")
}

// zig: terminal/Terminal.zig: Terminal: printRepeat no previous character
func TestPrintRepeatNoPreviousCharacter(t *testing.T) {
	tm := newTerm(t, 5, 5)
	noErr(t, tm.PrintRepeat(1))
	expect(t, !isDirty(tm, point.Active.At(0, 0)))
	expectEq(t, tm.PlainString(), "")
}

// zig: terminal/Terminal.zig: Terminal: printSlice simple ascii
func TestPrintSliceSimpleAscii(t *testing.T) {
	tm := newTerm(t, 10, 3)
	noErr(t, tm.PrintSlice([]uint32{'h', 'e', 'l', 'l', 'o'}))
	expectEq(t, tm.cursor().X, 5)
	expectEq(t, tm.PreviousChar, 'o')
	expect(t, isDirty(tm, point.Active.At(0, 0)))
	expectEq(t, tm.PlainString(), "hello")
}

// zig: terminal/Terminal.zig: Terminal: printSlice charset single shift and repeat
func TestPrintSliceCharsetSingleShiftAndRepeat(t *testing.T) {
	tm := newTerm(t, 10, 2)
	tm.ConfigureCharset(charset.G0, charset.DECSpecial)
	tm.ConfigureCharset(charset.G2, charset.British)
	tm.InvokeCharset(charset.GL, charset.G2, true)
	noErr(t, tm.PrintSlice([]uint32{'#', 'q'}))
	expect(t, !tm.Screen().Charset.HasSingleShift)
	noErr(t, tm.PrintRepeat(2))
	// REP uses the original byte with the current charset.
	tm.ConfigureCharset(charset.G0, charset.ASCII)
	noErr(t, tm.PrintRepeat(2))
	expectEq(t, tm.PlainString(), "£───qq")
}

// zig: terminal/Terminal.zig: Terminal: printSlice wraps and scrolls
func TestPrintSliceWrapsAndScrolls(t *testing.T) {
	tm := newTerm(t, 5, 2)
	// 12 chars: fills row 1 (5), row 2 (5), wraps+scrolls, 2 more.
	noErr(t, tm.PrintSlice([]uint32{'a', 'b', 'c', 'd', 'e', 'f', 'g', 'h', 'i', 'j', 'k', 'l'}))
	expectEq(t, tm.PlainString(), "fghij\nkl")
	expectEq(t, tm.cursor().X, 2)
	expect(t, !tm.cursor().PendingWrap)
}

// zig: terminal/Terminal.zig: Terminal: printSlice pending wrap state
func TestPrintSlicePendingWrapState(t *testing.T) {
	tm := newTerm(t, 5, 2)
	noErr(t, tm.PrintSlice([]uint32{'a', 'b', 'c', 'd', 'e'}))
	expectEq(t, tm.cursor().X, 4)
	expect(t, tm.cursor().PendingWrap)
	expectEq(t, tm.PlainString(), "abcde")
}
