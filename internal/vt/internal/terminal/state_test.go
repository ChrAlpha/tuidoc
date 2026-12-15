package terminal

import (
	_ "embed"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/ansi"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/charset"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/color"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/kitty"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/mode"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/page"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/pagelist"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/point"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/screen"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/sgr"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/unicode"
)

func set(t *testing.T, tm *Terminal, kinds ...sgr.Kind) {
	t.Helper()
	for _, k := range kinds {
		noErr(t, tm.SetAttribute(sgr.Attribute{Kind: k}))
	}
}

// limitsOf returns the limits of the scrollback.
func limitsOf(s *screen.Screen) [2]int {
	bytes, lines := s.Pages.Limits()
	return [2]int{bytes, lines}
}

func countPages(l *pagelist.List) int {
	n := 0
	for p := l.First(); p != nil; p = p.Next() {
		n++
	}
	return n
}

// linefeeds scrolls by n rows.
func linefeeds(tm *Terminal, n int) {
	for range n {
		tm.Linefeed()
	}
}

// zig: terminal/Terminal.zig: Terminal forwards optional scrollback limits
func TestForwardsOptionalScrollbackLimits(t *testing.T) {
	o := DefaultOptions(80, 24)
	o.MaxScrollbackBytes, o.MaxScrollbackLines = nil, ptr(123)
	tm := newTermOpts(t, o)
	expectEq(t, limitsOf(tm.Screen()), [2]int{math.MaxInt, 123})
}

// Instead of the sizes of pages, it compares their number.
//
// zig: terminal/Terminal.zig: Terminal setScrollbackMaxBytes
func TestSetScrollbackMaxBytes(t *testing.T) {
	tm := newTermScrollback(t, 80, 3, -1)
	p := tm.Screens.Get(screen.Primary)
	rows := int(p.Pages.First().Capacity().Rows)
	linefeeds(tm, 4*rows)

	old := countPages(p.Pages)
	tm.SetScrollbackMaxBytes(ptr(1))
	expectEq(t, limitsOf(p)[0], 1)
	expect(t, countPages(p.Pages) < old)
	expect(t, countPages(p.Pages) <= 2)
	expect(t, !p.NoScrollback())

	// 0 disables it.
	tm.SetScrollbackMaxBytes(ptr(0))
	expectEq(t, limitsOf(p)[0], 0)
	expect(t, p.NoScrollback())
	expectEq(t, p.Pages.TotalRows(), p.Pages.Rows())
	expectEq(t, p.Pages.Viewport(), pagelist.ViewportActive)
	linefeeds(tm, rows)
	expectEq(t, p.Pages.TotalRows(), p.Pages.Rows())

	tm.SetScrollbackMaxBytes(nil)
	expectEq(t, limitsOf(p)[0], math.MaxInt)
	expect(t, !p.NoScrollback())
	linefeeds(tm, rows)
	expect(t, p.Pages.TotalRows() > p.Pages.Rows())
}

// zig: terminal/Terminal.zig: Terminal setScrollbackMaxLines
func TestSetScrollbackMaxLines(t *testing.T) {
	tm := newTermScrollback(t, 80, 3, -1)
	l := tm.Screens.Get(screen.Primary).Pages
	rows := int(l.First().Capacity().Rows)
	linefeeds(tm, 4*rows)

	old := l.TotalRows()
	tm.SetScrollbackMaxLines(&rows)
	expectEq(t, limitsOf(tm.Screen())[1], rows)
	expect(t, l.TotalRows() < old)
	expect(t, l.TotalRows()-l.Rows() <= rows)

	limited := l.TotalRows()
	tm.SetScrollbackMaxLines(nil)
	expectEq(t, limitsOf(tm.Screen())[1], math.MaxInt)
	expectEq(t, l.TotalRows(), limited)
	linefeeds(tm, 3*rows)
	expect(t, l.TotalRows()-l.Rows() > rows)
}

// zig: terminal/Terminal.zig: Terminal: linefeed on single row screen prunes cursor page
func TestLinefeedOnSingleRowScreenPrunesCursorPage(t *testing.T) {
	// With a single row, the page of the cursor can be removed before the
	// cursor is on the new row.
	tm := newTerm(t, 3, 1)
	tm.SetScrollbackMaxLines(ptr(0))

	// Wrapping text with links wider leads to a page with more rows than the
	// limit.
	s := tm.Screen()
	set(t, tm, sgr.Bold)
	noErr(t, s.StartHyperlink("http://example.com", "", false))
	for range 103 {
		tm.put('a')
	}
	noErr(t, tm.Resize(Resize{Cols: 80, Rows: 1}))
	node := s.Cursor.Pin.Node
	expect(t, node == s.Pages.First())
	std, ok := page.StdCapacity.AdjustCols(80)
	expect(t, ok)
	expect(t, node.Capacity().Rows > std.Rows)

	x := s.Cursor.X
	linefeeds(tm, int(node.Capacity().Rows)-node.Rows()+1)
	expectEq(t, s.Pages.TotalRows(), 1)
	expectEq(t, s.Cursor.X, x)
	expect(t, !s.Cursor.Pin.Garbage)

	// The style and the link are in the new page.
	tm.put('b')
	lc := cellAt(tm, point.Active.At(x, 0))
	expectEq(t, lc.Cell.Codepoint(), 'b')
	expect(t, lc.Style().Flags&page.Bold != 0)
	expect(t, lc.Cell.Hyperlink())
	expectEq(t, lc.Node.Page().Hyperlink(linkOf(lc)).URI, "http://example.com")
}

// zig: terminal/Terminal.zig: Terminal setScrollback only affects primary screen
func TestSetScrollbackOnlyAffectsPrimaryScreen(t *testing.T) {
	tm := newTerm(t, 80, 3)
	tm.SwitchScreen(screen.Alternate)
	p, alt := tm.Screens.Get(screen.Primary), tm.Screens.Get(screen.Alternate)
	tm.SetScrollbackMaxBytes(ptr(123))
	tm.SetScrollbackMaxLines(ptr(456))
	expectEq(t, limitsOf(p), [2]int{123, 456})
	expect(t, !p.NoScrollback())
	expectEq(t, limitsOf(alt), [2]int{0, math.MaxInt})
	expect(t, alt.NoScrollback())
	expect(t, tm.Screen() == alt)
}

// zig: terminal/Terminal.zig: Terminal: resize rejects zero dimensions before mutation
func TestResizeRejectsZeroDimensionsBeforeMutation(t *testing.T) {
	tm := newTerm(t, 10, 5)
	tm.WidthPx, tm.HeightPx = 100, 100
	tm.Flags.Dirty.Clear = false
	expectErr(t, tm.Resize(Resize{0, 5, &CellSize{9, 18}}), ErrInvalidSize)
	expectErr(t, tm.Resize(Resize{10, 0, &CellSize{9, 18}}), ErrInvalidSize)
	expectEq(t, tm.Cols, 10)
	expectEq(t, tm.Rows, 5)
	expectEq(t, tm.WidthPx, 100)
	expectEq(t, tm.HeightPx, 100)
	expect(t, !tm.Flags.Dirty.Clear)
}

// zig: terminal/Terminal.zig: Terminal: init rejects zero dimensions
func TestInitRejectsZeroDimensions(t *testing.T) {
	for _, size := range [][2]int{{0, 5}, {10, 0}} {
		_, err := New(DefaultOptions(size[0], size[1]))
		expectErr(t, err, ErrInvalidSize)
	}
}

// zig: terminal/Terminal.zig: Terminal: resize pixel dimensions saturate
func TestResizePixelDimensionsSaturate(t *testing.T) {
	tm := newTerm(t, 2, 3)
	noErr(t, tm.Resize(Resize{2, 3, &CellSize{math.MaxUint32, math.MaxUint32}}))
	expectEq(t, tm.WidthPx, uint32(math.MaxUint32))
	expectEq(t, tm.HeightPx, uint32(math.MaxUint32))
}

//go:embed testdata/glitch.txt
var glitch string

// zig: terminal/Terminal.zig: Terminal: input glitch text
func TestInputGlitchText(t *testing.T) {
	tm := newTerm(t, 30, 30)
	first := func() uint32 { return tm.Screen().Pages.First().Capacity().GraphemeBytes }
	old := first()
	for first() == old {
		tm.str(glitch)
	}
	expect(t, first() > old)
}

// zig: terminal/Terminal.zig: Terminal: caps zero-width codepoints attached to one cell
func TestCapsZeroWidthCodepointsAttachedToOneCell(t *testing.T) {
	tm := newTerm(t, 2, 2)
	tm.Modes.Set(mode.GraphemeCluster, false)
	tm.put('A')
	old := tm.cursor().Pin.Node.Capacity().GraphemeBytes
	for range page.GraphemeMaxLen * 4 {
		tm.put(0x0301)
	}
	lc := cellAt(tm, point.Screen.At(0, 0))
	expectEq(t, len(graphemeOf(lc)), page.GraphemeMaxLen)
	expectEq(t, lc.Node.Capacity().GraphemeBytes, old)
}

// zig: terminal/Terminal.zig: Terminal: graphemeWidth parity
func TestGraphemeWidthParity(t *testing.T) {
	for _, cps := range [][]uint32{
		{0x2764, 0xFE0F},
		{'x', 0xFE0F, 0xFE0F},
		{0x231A, 0xFE0E, 0xFE0F},
		{0x1F3F4, 0x200D, 0x2620, 0xFE0F},
		{0x1F468, 0x200D, 0x1F469, 0x200D, 0x1F467},
		{0x23, 0xFE0F, 0x20E3},
		{'1', 0x20E3},
		{0x1F44B, 0x1F3FF},
		{0x261D, 0x1F3FB},
		{0x1F575, 0x1F3FB, 0x200D, 0x2642, 0xFE0F},
		{0x1F1E6, 0x1F1E7, 0x1F1E8},
		{'a', 'b'},
		{0x0301, 0x0302},
	} {
		tm := newTerm(t, 80, 5)
		tm.Modes.Set(mode.GraphemeCluster, true)
		want := 0
		for rest := cps; len(rest) > 0; {
			n, width := unicode.GraphemeWidth(rest)
			expect(t, n > 0)
			rest = rest[n:]
			want += int(width)
		}
		tm.put(cps...)
		expectEq(t, tm.cursor().Y, 0)
		expectEq(t, tm.cursor().X, want)
	}
}

// zig: terminal/Terminal.zig: Terminal: Fitzpatrick skin tone widens a narrow base like VS16
func TestFitzpatrickSkinToneWidensANarrowBaseLikeVS16(t *testing.T) {
	// All emoji that accept a skin tone and are text by default.
	bases := []uint32{0x261D, 0x26F9, 0x270C, 0x270D, 0x1F3CB, 0x1F3CC, 0x1F574, 0x1F575, 0x1F590}

	// With 3 columns, and the base in each of them.
	for _, c := range []struct {
		x            int
		wraparound   bool
		baseX, baseY int
		wide         bool
		x2, y2       int
		pending      bool
	}{
		{0, true, 0, 0, true, 2, 0, false},
		{0, false, 0, 0, true, 2, 0, false},
		{1, true, 1, 0, true, 2, 0, true},
		{1, false, 1, 0, true, 2, 0, true},
		{2, true, 0, 1, true, 2, 1, false},
		{2, false, 2, 0, false, 2, 0, true},
	} {
		for _, base := range bases {
			for _, second := range []uint32{0xFE0F, 0x1F3FB, 0x1F3FC, 0x1F3FD, 0x1F3FE, 0x1F3FF} {
				tm := newTerm(t, 3, 5)
				tm.Modes.Set(mode.GraphemeCluster, true)
				tm.Modes.Set(mode.Wraparound, c.wraparound)
				tm.SetCursorPos(1, c.x+1)
				tm.put(base, second)
				expectEq(t, tm.cursor().X, c.x2)
				expectEq(t, tm.cursor().Y, c.y2)
				expectEq(t, tm.cursor().PendingWrap, c.pending)

				lc := cellAt(tm, point.Screen.At(c.baseX, c.baseY))
				expectEq(t, lc.Cell.Codepoint(), base)
				if !c.wide {
					expectEq(t, lc.Cell.Wide(), page.Narrow)
					expect(t, !lc.Cell.HasGrapheme())
					continue
				}
				expectEq(t, lc.Cell.Wide(), page.WideChar)
				expectSlice(t, graphemeOf(lc), []uint32{second})
				expectEq(t, cellAt(tm, point.Screen.At(c.baseX+1, c.baseY)).Cell.Wide(), page.SpacerTail)
				if c.baseY == 1 {
					expectEq(t, cellAt(tm, point.Screen.At(2, 0)).Cell.Wide(), page.SpacerHead)
				}
			}
		}
	}
}

// zig: terminal/Terminal.zig: Terminal: VS16 widening when the spacer tail grows the page
func TestVS16WideningWhenTheSpacerTailGrowsThePage(t *testing.T) {
	tm := newTerm(t, 20, 10)
	tm.Modes.Set(mode.GraphemeCluster, true)
	noErr(t, tm.Screen().StartHyperlink("http://example.com", "", false))
	for tm.cursor().Page().HyperlinkCellsFree() > 1 {
		tm.put('x')
	}

	// The last entry is for the character. The spacer needs a larger page.
	x, y := tm.cursor().X, tm.cursor().Y
	old := tm.cursor().Pin.Node.Capacity()
	tm.put('#', 0xFE0F)
	expect(t, tm.cursor().Pin.Node.Capacity() != old)
	lc := cellAt(tm, point.Active.At(x, y))
	expectEq(t, lc.Cell.Codepoint(), '#')
	expectEq(t, lc.Cell.Wide(), page.WideChar)
	expectSlice(t, graphemeOf(lc), []uint32{0xFE0F})
	expectEq(t, cellAt(tm, point.Active.At(x+1, y)).Cell.Wide(), page.SpacerTail)
}

// zig: terminal/Terminal.zig: Terminal: grapheme transfer when widening scrolls a single row
func TestGraphemeTransferWhenWideningScrollsASingleRow(t *testing.T) {
	for _, alternate := range []bool{false, true} {
		for _, margins := range []bool{false, true} {
			tm := newTerm(t, 5, 1)
			tm.Modes.Set(mode.GraphemeCluster, true)
			if alternate {
				tm.SwitchScreen(screen.Alternate)
			}
			// A grapheme in the scrollback must not change.
			tm.SetCursorPos(1, 5)
			tm.put('a', 0x0301)
			tm.Index()
			x := 0
			if margins {
				tm.Modes.Set(mode.EnableLeftAndRightMargin, true)
				tm.SetLeftAndRightMargin(3, 0)
				x = 2
			}
			tm.SetCursorPos(1, 5)
			tm.put(0x2764, 0x200D, 0x1F44D)

			base := cellAt(tm, point.Active.At(x, 0))
			expectEq(t, base.Cell.Codepoint(), 0x2764)
			expectSlice(t, graphemeOf(base), []uint32{0x200D, 0x1F44D})
			if !alternate {
				history := cellAt(tm, point.Screen.At(4, 0))
				expectEq(t, history.Cell.Codepoint(), 'a')
				expectSlice(t, graphemeOf(history), []uint32{0x0301})
			}
		}
	}
}

// zig: terminal/Terminal.zig: Terminal: grapheme transfer when widening wraps to a page without grapheme capacity
func TestGraphemeTransferWhenWideningWrapsToAPageWithoutGraphemeCapacity(t *testing.T) {
	rows, cols := int(page.StdCapacity.Rows), int(page.StdCapacity.Cols)
	tm := newTerm(t, cols, rows)
	tm.Modes.Set(mode.GraphemeCluster, true)

	// The last row is on the second page, which has no room for graphemes.
	l := tm.Screen().Pages
	tm.CursorDown(rows - 1)
	for range int(l.First().Capacity().Rows) + 1 - rows {
		tm.Index()
	}
	expect(t, l.First() != l.Last())
	expect(t, l.Compact(l.Last()) != nil)
	expectEq(t, l.Last().Capacity().GraphemeBytes, 0)

	tm.SetCursorPos(rows-1, cols)
	tm.put(0x2764, 0x200D, 0x1F44D)
	expect(t, l.Last().Capacity().GraphemeBytes > 0)
	base := cellAt(tm, point.Active.At(0, rows-1))
	expect(t, base.Node == l.Last())
	expectEq(t, base.Cell.Wide(), page.WideChar)
	expectEq(t, base.Cell.Codepoint(), 0x2764)
	expectSlice(t, graphemeOf(base), []uint32{0x200D, 0x1F44D})
}

// zig: terminal/Terminal.zig: Terminal: print Devanagari grapheme should be wide on next page
func TestPrintDevanagariGraphemeShouldBeWideOnNextPage(t *testing.T) {
	rows, cols := int(page.StdCapacity.Rows), int(page.StdCapacity.Cols)
	tm := newTerm(t, cols, rows)
	tm.Modes.Set(mode.GraphemeCluster, true)
	tm.CursorDown(rows - 1)
	for range int(tm.Screen().Pages.First().Capacity().Rows) - rows {
		tm.Index()
	}
	tm.CursorRight(cols - 1)
	expectEq(t, tm.cursor().X, cols-1)
	expectEq(t, tm.cursor().Y, rows-1)

	tm.put(0x0915, 0x094D, 0x200D)
	expectEq(t, tm.cursor().X, cols-1)
	expect(t, tm.cursor().PendingWrap)

	// This one makes it wide.
	tm.put(0x0937)
	expectEq(t, tm.cursor().Y, rows-1)
	expectEq(t, tm.cursor().X, 2)
	expect(t, !tm.cursor().PendingWrap)

	lc := cellAt(tm, point.Active.At(cols-1, rows-2))
	expectEq(t, lc.Cell.Codepoint(), 0)
	expect(t, !lc.Cell.HasGrapheme())
	expectEq(t, lc.Cell.Wide(), page.SpacerHead)

	lc = cellAt(tm, point.Active.At(0, rows-1))
	expectEq(t, lc.Cell.Codepoint(), 0x0915)
	expectSlice(t, graphemeOf(lc), []uint32{0x094D, 0x200D, 0x0937})
	expectEq(t, lc.Cell.Wide(), page.WideChar)
	expectEq(t, cellAt(tm, point.Active.At(1, rows-1)).Cell.Wide(), page.SpacerTail)
}

// zig: terminal/Terminal.zig: Terminal: print writes to bottom if scrolled
func TestPrintWritesToBottomIfScrolled(t *testing.T) {
	tm := newTerm(t, 5, 2)
	tm.each("hello")
	tm.SetCursorPos(0, 0)
	for range 3 {
		tm.Index()
	}
	expectEq(t, tm.PlainString(), "")
	tm.ScrollTop()
	expectEq(t, tm.PlainString(), "hello")
	tm.put('A')
	tm.ScrollBottom()
	expectEq(t, tm.PlainString(), "\nA")
	expect(t, isDirty(tm, point.Active.At(tm.cursor().X, tm.cursor().Y)))
}

// zig: terminal/Terminal.zig: Terminal: overwrite hyperlink
func TestOverwriteHyperlink(t *testing.T) {
	tm := newTerm(t, 80, 80)
	noErr(t, tm.Screen().StartHyperlink("http://one.example.com", "", false))
	tm.str("123")
	tm.SetCursorPos(1, 1)
	tm.Screen().EndHyperlink()
	tm.str("456")
	for x := range 3 {
		lc := cellAt(tm, point.Screen.At(x, 0))
		expect(t, !lc.Row.Hyperlink())
		expect(t, !lc.Cell.Hyperlink())
		expectEq(t, linkOf(lc), 0)
		expectEq(t, lc.Node.Page().Hyperlinks.Count(), 0)
	}
	expect(t, isDirty(tm, point.Screen.At(0, 0)))
}

// zig: terminal/Terminal.zig: Terminal: scrollClear across pages keeps cursor hyperlink refs page-local
func TestScrollClearAcrossPagesKeepsCursorHyperlinkRefsPageLocal(t *testing.T) {
	// The repeated character fills a page, the link starts in the second one,
	// and the cursor moves to the first one before the screen is cleared. The
	// 8-bit control character ends the OSC, and is in the URI before that.
	tm := newTerm(t, 200, 50)
	feed(tm, "A\x1b[48111b\x1b]8;;\x93\x1b[11A\x1b[22JB\x1b]8;;\x1b")

	for n := tm.Screen().Pages.First(); n != nil; n = n.Next() {
		pg := n.Page()
		holders := map[page.HyperlinkID]int{}
		for y := range pg.Rows() {
			row := pg.Row(y)
			for x := range pg.Cells(row) {
				if id, ok := pg.LookupHyperlink(row, x); ok {
					holders[id]++
				}
			}
		}
		for id, held := range holders {
			expect(t, int(pg.Hyperlinks.RefCount(id)) >= held)
		}
	}
	if id := tm.cursor().HyperlinkID; id != 0 {
		expect(t, tm.cursor().Page().Hyperlinks.RefCount(id) > 0)
	}
}

// denseRow is a terminal with rows 0 to 2 and 3 to 4 on different pages, and a
// row with 10 links.
func denseRow(t *testing.T, y int, rows map[int]string) (*Terminal, *pagelist.List) {
	tm := newTermScrollback(t, 10, 5, 1024)
	l := tm.Screen().Pages
	linefeeds(tm, int(l.First().Capacity().Rows)+1)
	expect(t, l.First() != l.Last())
	expectEq(t, l.Last().Rows(), 2)
	for y, s := range rows {
		tm.SetCursorPos(y+1, 1)
		tm.str(s)
	}
	tm.SetCursorPos(y+1, 1)
	for i := range 10 {
		noErr(t, tm.Screen().StartHyperlink(fmt.Sprint("http://example.com/", i), "", false))
		tm.put('A' + uint32(i))
		tm.Screen().EndHyperlink()
	}
	return tm, l
}

func checkDenseRow(t *testing.T, tm *Terminal, y int) {
	t.Helper()
	for x := range 10 {
		lc := cellAt(tm, point.Active.At(x, y))
		expect(t, lc.Cell.Hyperlink())
		expectEq(t, lc.Node.Page().Hyperlink(linkOf(lc)).URI, fmt.Sprint("http://example.com/", x))
	}
}

// zig: terminal/Terminal.zig: Terminal: insertLines hyperlink-dense row crosses page boundary
func TestInsertLinesHyperlinkDenseRowCrossesPageBoundary(t *testing.T) {
	tm, l := denseRow(t, 2, map[int]string{0: "0", 1: "1", 3: "3", 4: "4"})
	p := must(l.Pin(point.Active.At(0, 2)))
	expect(t, p.Node == l.First())
	expectEq(t, p.Y, p.Node.Rows()-1)
	expect(t, l.Last().Page().Hyperlinks.Cap() < 10)

	tm.SetCursorPos(1, 1)
	tm.InsertLines(1)
	expectEq(t, tm.PlainString(), "\n0\n1\nABCDEFGHIJ\n3")
	expect(t, l.Last().Page().Hyperlinks.Cap() >= 10)
	checkDenseRow(t, tm, 3)
}

// zig: terminal/Terminal.zig: Terminal: deleteLines hyperlink-dense row crosses page boundary
func TestDeleteLinesHyperlinkDenseRowCrossesPageBoundary(t *testing.T) {
	tm, l := denseRow(t, 3, map[int]string{0: "0", 1: "1", 2: "2", 4: "4"})
	p := must(l.Pin(point.Active.At(0, 3)))
	expect(t, p.Node == l.Last())
	expectEq(t, p.Y, 0)
	expect(t, l.First().Page().Hyperlinks.Cap() < 10)

	tm.SetCursorPos(1, 1)
	tm.DeleteLines(1)
	expectEq(t, tm.PlainString(), "1\n2\nABCDEFGHIJ\n4")
	expect(t, l.First().Page().Hyperlinks.Cap() >= 10)
	checkDenseRow(t, tm, 2)
}

// zig: terminal/Terminal.zig: Terminal: scrollUp simple
func TestScrollUpSimple(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.str("ABC\nDEF\nGHI")
	tm.SetCursorPos(2, 2)
	x, y := tm.cursor().X, tm.cursor().Y
	before := tm.Screen().Pages.TopLeft(point.Viewport)
	tm.ScrollUp(1)
	expectEq(t, tm.cursor().X, x)
	expectEq(t, tm.cursor().Y, y)
	expect(t, !before.Eql(tm.Screen().Pages.TopLeft(point.Viewport)))
	expectEq(t, tm.PlainString(), "DEF\nGHI")
}

// zig: terminal/Terminal.zig: Terminal: saveCursor
func TestSaveCursor(t *testing.T) {
	tm := newTerm(t, 3, 3)
	set(t, tm, sgr.Bold)
	tm.Screen().Charset.GR = charset.G3
	tm.Modes.Set(mode.Origin, true)
	tm.SaveCursor()
	tm.Screen().Charset.GR = charset.G0
	set(t, tm, sgr.Unset)
	tm.Modes.Set(mode.Origin, false)
	tm.RestoreCursor()
	expect(t, tm.cursor().Style.Flags&page.Bold != 0)
	expectEq(t, tm.Screen().Charset.GR, charset.G3)
	expect(t, tm.Modes.Get(mode.Origin))
}

// zig: terminal/Terminal.zig: Terminal: restoreCursor uses default style on OutOfSpace
func TestRestoreCursorUsesDefaultStyleOnOutOfSpace(t *testing.T) {
	// A single row can not be split.
	tm := newTerm(t, 10, 1)
	set(t, tm, sgr.Bold)
	tm.SaveCursor()
	set(t, tm, sgr.Unset)
	expect(t, tm.cursor().Style.Flags&page.Bold == 0)

	for tm.cursor().Pin.Node.Capacity().Styles < math.MaxUint16 {
		if _, err := tm.Screen().IncreaseCapacity(tm.cursor().Pin.Node, pagelist.Styles); err != nil {
			break
		}
	}
	pg := tm.cursor().Page()
	expectEq(t, pg.Capacity().Styles, math.MaxUint16)
	pg.PauseIntegrityChecks(true)
	for n := 1; n < pg.Styles.Cap(); n++ {
		c := color.RGB{R: uint8(n), G: uint8(n >> 8), B: uint8(n >> 16)}
		if _, err := pg.Styles.Add(page.Style{Bg: page.RGBColor(c)}); err != nil {
			break
		}
	}
	pg.PauseIntegrityChecks(false)

	tm.RestoreCursor()
	expect(t, tm.cursor().Style.Flags&page.Bold == 0)
	expectEq(t, tm.cursor().StyleID, 0)
}

// zig: terminal/Terminal.zig: Terminal: eraseDisplay complete then wide char at right edge
func TestEraseDisplayCompleteThenWideCharAtRightEdge(t *testing.T) {
	// A spacer head makes a blank row not blank.
	tm := newTerm(t, 5, 5)
	verify := func() { noErr(t, tm.cursor().Page().VerifyIntegrity()) }
	tm.EraseDisplay(ansi.EraseDisplayComplete, false)
	tm.SetCursorPos(1, 5)
	tm.put(0x6F22)
	verify()
	tm.EraseDisplay(ansi.EraseDisplayComplete, false)
	verify()
	expectEq(t, cellAt(tm, point.Active.At(4, 0)).Cell.Wide(), page.Narrow)

	// Also if a character becomes wide.
	tm.SetCursorPos(1, 5)
	tm.put(0x263A, 0xFE0F)
	verify()
	tm.EraseDisplay(ansi.EraseDisplayComplete, false)
	verify()
}

// zig: terminal/Terminal.zig: Terminal: eraseLine on a blank row keeps it blank
func TestEraseLineOnABlankRowKeepsItBlank(t *testing.T) {
	for e, resetsWrap := range map[ansi.EraseLine]bool{
		ansi.EraseLineRight:    true,
		ansi.EraseLineLeft:     false,
		ansi.EraseLineComplete: true,
	} {
		tm := newTerm(t, 5, 3)
		tm.EraseDisplay(ansi.EraseDisplayComplete, false)
		activeRow(tm, 1).SetWrap(true)
		tm.SetCursorPos(2, 3)
		tm.cursor().PendingWrap = true
		tm.Screen().Pages.ClearDirty()

		tm.EraseLine(e, false)
		expect(t, activeRow(tm, 1).Blank())
		expect(t, isDirty(tm, point.Active.At(0, 1)))
		expect(t, !tm.cursor().PendingWrap)
		expectEq(t, activeRow(tm, 1).Wrap(), !resetsWrap)
		expect(t, !isDirty(tm, point.Active.At(0, 0)))
		expect(t, !isDirty(tm, point.Active.At(0, 2)))
		noErr(t, tm.cursor().Page().VerifyIntegrity())

		// The test sets the flag without the one of the next row.
		activeRow(tm, 1).SetWrap(false)
	}
}

// There is no default other than true and false, which the source sets with
// null.
//
// zig: terminal/Terminal.zig: Terminal: cursor defaults update current default cursor
func TestCursorDefaultsUpdateCurrentDefaultCursor(t *testing.T) {
	o := DefaultOptions(10, 10)
	o.DefaultCursorShape, o.DefaultCursorBlink = screen.CursorBar, true
	tm := newTermOpts(t, o)
	expect(t, tm.Cursor.IsDefault)
	expectEq(t, tm.cursor().Shape, screen.CursorBar)
	expect(t, tm.Modes.Get(mode.CursorBlinking))

	tm.SetDefaultCursorShape(screen.CursorUnderline)
	tm.SetDefaultCursorBlink(false)
	expect(t, tm.Cursor.IsDefault)
	expectEq(t, tm.cursor().Shape, screen.CursorUnderline)
	expect(t, !tm.Modes.Get(mode.CursorBlinking))

	tm.SetDefaultCursorBlink(true)
	expect(t, tm.Modes.Get(mode.CursorBlinking))
}

// zig: terminal/Terminal.zig: Terminal: fullReset clears alt screen kitty keyboard state
func TestFullResetClearsAltScreenKittyKeyboardState(t *testing.T) {
	tm := newTerm(t, 10, 10)
	tm.SwitchScreenMode(Switch1049, true)
	tm.Screen().KittyKeyboard.Push(kitty.AllFlags &^ kitty.ReportEvents)
	tm.SwitchScreenMode(Switch1049, false)
	tm.FullReset()
	expect(t, tm.Screens.Get(screen.Alternate) == nil)
}

// zig: terminal/Terminal.zig: Terminal: fullReset default modes
func TestFullResetDefaultModes(t *testing.T) {
	s := mode.NewState()
	s.SetDefault(mode.GraphemeCluster, true)
	o := DefaultOptions(10, 10)
	o.Modes = &s.Default
	tm := newTermOpts(t, o)
	expect(t, tm.Modes.Get(mode.GraphemeCluster))
	tm.FullReset()
	expect(t, tm.Modes.Get(mode.GraphemeCluster))
}

// zig: terminal/Terminal.zig: Terminal: fullReset tracked pins
func TestFullResetTrackedPins(t *testing.T) {
	tm := newTerm(t, 80, 80)
	p := tm.Screen().Pages.TrackPin(*tm.cursor().Pin)
	tm.FullReset()
	expect(t, tm.Screen().Pages.PinIsValid(*p))
}

// zig: terminal/Terminal.zig: Terminal: softReset status display and checksum
func TestSoftResetStatusDisplay(t *testing.T) {
	tm := newTerm(t, 10, 10)
	tm.StatusDisplay = ansi.StatusDisplayStatusLine
	tm.SoftReset()
	expectEq(t, tm.StatusDisplay, ansi.StatusDisplayMain)
}

// zig: terminal/Terminal.zig: Terminal: softReset palette
func TestSoftResetPalette(t *testing.T) {
	tm := newTerm(t, 10, 10)
	tm.SoftReset()
	expect(t, !tm.Flags.Dirty.Palette)

	p := tm.Colors.Palette
	p.Set(1, color.RGB{R: 0xFF})
	p.Set(200, color.RGB{R: 0xFF})
	tm.SoftReset()
	expect(t, tm.Flags.Dirty.Palette)
	m := p.Mask()
	expectEq(t, m.Count(), 0)
	expectEq(t, p.Current[1], color.Default[1])
	expectEq(t, p.Current[200], color.Default[200])
}

// zig: terminal/Terminal.zig: Terminal: resize less cols without reflow cutting wide char tail
func TestResizeLessColsWithoutReflowCuttingWideCharTail(t *testing.T) {
	tm := newTerm(t, 3, 1)
	tm.put('a', '一')
	tm.Modes.Set(mode.Wraparound, false)
	noErr(t, tm.Resize(Resize{Cols: 2, Rows: 1}))
	expect(t, cellAt(tm, point.Active.At(1, 0)).Cell.IsEmpty())
}

// zig: terminal/Terminal.zig: Terminal: resize with left and right margin set
func TestResizeWithLeftAndRightMarginSet(t *testing.T) {
	tm := newTerm(t, 70, 23)
	tm.Modes.Set(mode.EnableLeftAndRightMargin, true)
	tm.put('0')
	tm.Modes.Set(mode.EnableMode3, true)
	noErr(t, tm.Resize(Resize{Cols: 70, Rows: 23}))
	tm.SetLeftAndRightMargin(2, 0)
	noErr(t, tm.PrintRepeat(1850))
	tm.Modes.Restore(mode.EnableMode3)
	noErr(t, tm.Resize(Resize{Cols: 70, Rows: 23}))
}

// zig: terminal/Terminal.zig: Terminal: resize prompt redraw clears prompts that reflow splits or joins
func TestResizePromptRedrawClearsPromptsThatReflowSplitsOrJoins(t *testing.T) {
	const (
		// The first line is as wide as the screen.
		twoLine = "out\r\n\x1b]133;A;cl=line\x07LLLLLLLLLLLLLLLLLLLR\r\n\x1b]133;P;k=s\x07> \x1b]133;B\x07ls"
		oneLine = "out\r\n\x1b]133;A;cl=line\x07user@host ~/d $ \x1b]133;B\x07echo"
		// Bash draws only the last line again. The input can wrap.
		bash        = "out\r\n\x1b]133;A;redraw=last;cl=line\x07first\r\n\x1b]133;P;k=s\x07abcdefghij"
		bashWrapped = bash + "klmno"
	)

	// What the shell does not draw again is kept. The prompt keeps its rows,
	// because the shell moves up by as many.
	for _, c := range []struct {
		input       string
		cols, cols2 int
		text        string
		x, y        int
	}{
		{twoLine, 20, 15, "out", 4, 2},
		{twoLine, 20, 25, "out", 4, 2},
		{oneLine, 30, 8, "out", 7, 1},
		{oneLine, 30, 40, "out", 20, 1},
		{bash, 12, 6, "out\nfirst", 5, 2},
		{bashWrapped, 12, 20, "out\nfirst\nabcdefghijkl", 3, 3},
		{bashWrapped, 12, 6, "out\nfirst\nabcdef\nghijkl", 3, 3},
	} {
		tm := newTerm(t, c.cols, 6)
		feed(tm, c.input)
		noErr(t, tm.Resize(Resize{Cols: c.cols2, Rows: 6}))
		expectEq(t, dump(tm, point.Screen, false), c.text)
		expectEq(t, tm.cursor().X, c.x)
		expectEq(t, tm.cursor().Y, c.y)
	}
}

// zig: terminal/Terminal.zig: Terminal: resize prompt redraw keeps the previous prompt when reflow joins rows
func TestResizePromptRedrawKeepsThePreviousPromptWhenReflowJoinsRows(t *testing.T) {
	// Two prompts that wrapped, with an empty command between them.
	tm := newTerm(t, 10, 8)
	feed(tm, "out\r\n\x1b]133;A;cl=line\x07P1-abcdefghijk$ \x1b]133;B\x07\r\n\x1b]133;D;0\x07"+
		"\x1b]133;A;cl=line\x07P2-abcdefghijk$ \x1b]133;B\x07ls")
	noErr(t, tm.Resize(Resize{Cols: 30, Rows: 8}))
	expectEq(t, tm.PlainString(), "out\nP1-abcdefghijk$ ")
	for y, m := range []page.SemanticPrompt{page.PromptNone, page.PromptPrimary, page.PromptPrimary} {
		expectEq(t, must(tm.Screen().Pages.Pin(point.Screen.At(0, y))).Row().SemanticPrompt(), m)
	}
}

// zig: terminal/Terminal.zig: Terminal: resize prompt redraw doesn't pile up prompts when zsh redraws
func TestResizePromptRedrawDoesntPileUpPromptsWhenZshRedraws(t *testing.T) {
	// After a resize zsh moves up by the rows of the prompt and draws it again.
	tm := newTerm(t, 80, 10)
	s := newStream(tm)
	for i, cols := range []int{80, 60, 80, 60, 80, 100, 80, 40, 80} {
		in := "out\r\n"
		if i > 0 {
			noErr(t, tm.Resize(Resize{Cols: cols, Rows: 10}))
			in = "\r\r\x1b[A\x1b[J"
		}
		in += "\x1b]133;A;cl=line\x07LEFT" + strings.Repeat(" ", cols-len("LEFTRIGHT")) +
			"RIGHT\r\n\x1b]133;P;k=s\x07> \x1b]133;B\x07ls"
		s.NextSlice([]byte(in))
		expectEq(t, strings.Count(tm.PlainString(), "out"), 1)
		expectEq(t, strings.Count(tm.PlainString(), "LEFT"), 1)
		expectEq(t, tm.cursor().Y, 2)
	}
}

// zig: terminal/Terminal.zig: Terminal: resize with high unique style per cell with wrapping
func TestResizeWithHighUniqueStylePerCellWithWrapping(t *testing.T) {
	tm := newTerm(t, 30, 30)
	for i := range 30 * 30 {
		c := color.RGB{R: uint8(i >> 8), G: uint8(i)}
		noErr(t, tm.SetAttribute(sgr.Attribute{Kind: sgr.DirectColorBg, RGB: c}))
		tm.put('x')
	}
	noErr(t, tm.Resize(Resize{Cols: 60, Rows: 30}))
}

// zig: terminal/Terminal.zig: Terminal: resize pending wrap live and saved cursors
func TestResizePendingWrapLiveAndSavedCursors(t *testing.T) {
	for _, c := range []struct {
		text    string
		cols    int
		pending bool
		want    string
	}{
		{"ABCD", 6, false, "ABCDX"},
		{"ABCD", 3, false, "ABC\nDX"},
		{"ABCD", 2, true, "AB\nCD\nX"},
		{"ABCD", 4, true, "ABCD\nX"},
		{"ABCDEFGH", 6, false, "ABCDEF\nGHX"},
		{"AB界", 6, false, "AB界X"},
		{"ABC", 6, false, "ABCX"},
	} {
		for _, restore := range []bool{false, true} {
			tm := newTerm(t, 4, 5)
			tm.str(c.text)
			if restore {
				tm.SaveCursor()
			}
			noErr(t, tm.Resize(Resize{Cols: c.cols, Rows: 6}))
			if restore {
				tm.RestoreCursor()
			}
			expectEq(t, tm.cursor().PendingWrap, c.pending)
			tm.put('X')
			expectEq(t, tm.PlainString(), c.want)
		}
	}
}

// twoPages puts the active rows 0 to 2 and 3 to 4 on different pages.
func twoPages(t *testing.T) (*Terminal, *pagelist.List) {
	tm := newTermScrollback(t, 10, 5, 1024)
	l := tm.Screen().Pages
	linefeeds(tm, int(l.First().Capacity().Rows)+1)
	node := func(y int) *pagelist.Node { return must(l.Pin(point.Active.At(0, y))).Node }
	expect(t, node(2) != node(3))
	expect(t, node(3) == node(4))
	return tm, l
}

// zig: terminal/Terminal.zig: Terminal: insertLines and deleteLines in margins keep semantic prompt
func TestInsertLinesAndDeleteLinesInMarginsKeepSemanticPrompt(t *testing.T) {
	// The first margins leave the prompt where it is, the others move it.
	for _, c := range []struct {
		seq, margins string
		prompt, y    int
	}{
		{"\x1b[L", "\x1b[3;10s", 3, 3},
		{"\x1b[L", "\x1b[1;8s", 2, 3},
		{"\x1b[M", "\x1b[3;10s", 2, 2},
		{"\x1b[M", "\x1b[1;8s", 3, 2},
	} {
		for _, cross := range []bool{false, true} {
			tm := newTermScrollback(t, 10, 5, 1024)
			if cross {
				tm, _ = twoPages(t)
			}
			s := newStream(tm)
			s.NextSlice(fmt.Appendf(nil, "\x1b[%d;1H\x1b]133;A\x07$ \x1b]133;C\x07", c.prompt+1))
			s.NextSlice([]byte("\x1b[?69h" + c.margins + "\x1b[3;3H" + c.seq))
			lc := cellAt(tm, point.Active.At(0, c.y))
			expectEq(t, lc.Cell.SemanticContent(), page.SemanticPromptContent)
			expectEq(t, lc.Row.SemanticPrompt(), page.PromptPrimary)
		}
	}
}

// zig: terminal/Terminal.zig: Terminal: insertLines in margins keeps kitty placeholder flag
func TestInsertLinesInMarginsKeepsKittyPlaceholderFlag(t *testing.T) {
	tm, _ := twoPages(t)
	check := func(y int) {
		t.Helper()
		lc := cellAt(tm, point.Active.At(0, y))
		expectEq(t, lc.Cell.Codepoint(), page.KittyPlaceholder)
		expect(t, lc.Row.KittyVirtualPlaceholder())
	}
	s := newStream(tm)
	s.NextSlice([]byte("\x1b[4;1H\x1b[38;5;1m\U0010EEEE\x1b[m"))

	// Between pages, with the placeholder outside of the margins.
	s.NextSlice([]byte("\x1b[?69h\x1b[3;10s\x1b[3;3H\x1b[L"))
	check(3)

	// In one page it is moved, which needs the flag.
	s.NextSlice([]byte("\x1b[1;4s\x1b[4;1H\x1b[L"))
	check(4)
}

// zig: terminal/Terminal.zig: Terminal: insertLines and deleteLines soft wrap state
func TestInsertLinesAndDeleteLinesSoftWrapState(t *testing.T) {
	// Four lines that wrap. The rows are w if they wrap, c if they continue
	// one, or b for both.
	const fill = "\x1b[Haaaaaaaaaaaaa\r\nbbbbbbbbbbbbb\r\nccccccccccccc\r\nddddddddddddd"
	for _, c := range [][2]string{
		{"", "wcwcwcwc"},

		// Rows that move together keep their state.
		{"\x1b[3;1H\x1b[L", "wc.wcwc."},
		{"\x1b[3;1H\x1b[3L", "wc...wc."},
		{"\x1b[3;1H\x1b[99L", "wc......"},
		{"\x1b[3;1H\x1b[2M", "wcwcwc.."},
		{"\x1b[3;1H\x1b[99M", "wc......"},

		// Inserting in a pair.
		{"\x1b[2;1H\x1b[L", "...wcwc."},
		{"\x1b[3;6r\x1b[4;1H\x1b[L", "wc....wc"},

		// Deleting one row of a pair.
		{"\x1b[3;1H\x1b[M", "wc.wcwc."},
		{"\x1b[2;1H\x1b[M", ".wcwcwc."},
		{"\x1b[4;1H\x1b[2M", "wc..wc.."},
		{"\x1b[3;6r\x1b[4;1H\x1b[M", "wc.wc.wc"},

		// A region with whole pairs.
		{"\x1b[3;6r\x1b[3;1H\x1b[L", "wc.wc.wc"},
		{"\x1b[3;6r\x1b[3;1H\x1b[M", "wc.wc.wc"},

		// A region that splits pairs.
		{"\x1b[2;5r\x1b[2;1H\x1b[L", "...wc.wc"},
		{"\x1b[2;5r\x1b[2;1H\x1b[M", ".wc...wc"},

		// Scrolling.
		{"\x1b[2;5r\x1b[S", ".wc...wc"},
		{"\x1b[2;5r\x1b[T", "...wc.wc"},
		{"\x1b[2;5r\x1b[2;1H\x1bM", "...wc.wc"},

		// With margins only cells move, as in xterm.
		{"\x1b[?69h\x1b[3;8s\x1b[3;3H\x1b[L", "wcwcwcwc"},
		{"\x1b[?69h\x1b[3;8s\x1b[3;3H\x1b[M", "wcwcwcwc"},
	} {
		tm := newTerm(t, 10, 8)
		feed(tm, fill+c[0])
		got := ""
		for y := range 8 {
			switch row := activeRow(tm, y); {
			case row.Wrap() && row.WrapContinuation():
				got += "b"
			case row.Wrap():
				got += "w"
			case row.WrapContinuation():
				got += "c"
			default:
				got += "."
			}
		}
		expectEq(t, got, c[1])
	}
}

// zig: terminal/Terminal.zig: Terminal: insertLines and deleteLines keep soft wraps across a page boundary
func TestInsertLinesAndDeleteLinesKeepSoftWrapsAcrossAPageBoundary(t *testing.T) {
	// The second of three pairs is on both pages.
	tm := newTermScrollback(t, 5, 7, 1024*1024)
	l := tm.Screen().Pages
	linefeeds(tm, int(l.First().Capacity().Rows)-3)
	tm.str("aaaaaAA\nbbbbbBB\ncccccCC")
	expect(t, must(l.Pin(point.Active.At(0, 3))).Node != must(l.Pin(point.Active.At(0, 4))).Node)

	check := func(wraps ...int) {
		t.Helper()
		for y := range 7 {
			wrap, continuation := false, false
			for _, w := range wraps {
				wrap = wrap || y == w
				continuation = continuation || y == w+1
			}
			expectEq(t, activeRow(tm, y).Wrap(), wrap)
			expectEq(t, activeRow(tm, y).WrapContinuation(), continuation)
		}
	}
	tm.SetCursorPos(2, 1)
	tm.InsertLines(1)
	expectEq(t, tm.PlainStringUnwrapped(), "\n\naaaaaAA\nbbbbbBB\nccccc")
	check(2, 4)
	tm.DeleteLines(1)
	expectEq(t, tm.PlainStringUnwrapped(), "\naaaaaAA\nbbbbbBB\nccccc")
	check(1, 3)
}
