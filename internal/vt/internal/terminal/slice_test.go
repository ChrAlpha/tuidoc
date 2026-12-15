package terminal

import (
	"math/rand/v2"
	"testing"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/ansi"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/charset"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/color"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/mode"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/page"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/point"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/sgr"
)

// fast prints only the first batch and returns how many it printed.
func fast(tm *Terminal, cps ...uint32) int {
	b := newBatch(tm)
	return printBatch(&b, cps)
}

func sameCursor(t *testing.T, a, b *Terminal) {
	t.Helper()
	expectEq(t, b.cursor().X, a.cursor().X)
	expectEq(t, b.cursor().Y, a.cursor().Y)
	expectEq(t, b.cursor().PendingWrap, a.cursor().PendingWrap)
	expectEq(t, b.PreviousChar, a.PreviousChar)
}

// sameRows compares the rows of the active area without managed memory.
func sameRows(t *testing.T, a, b *Terminal) {
	t.Helper()
	for y := range a.Rows {
		p1 := must(a.Screen().Pages.Pin(point.Active.At(0, y)))
		p2 := must(b.Screen().Pages.Pin(point.Active.At(0, y)))
		expectEq(t, p2.Row().Wrap(), p1.Row().Wrap())
		expectEq(t, p2.Row().WrapContinuation(), p1.Row().WrapContinuation())
		expectSlice(t, p2.Cells(), p1.Cells())
	}
}

// sameLinks compares all cells and links, also in the scrollback, with the
// reference counts, the flags of the rows, and the integrity of the pages.
func sameLinks(t *testing.T, a, b *Terminal) {
	t.Helper()
	pages1, pages2 := a.Screen().Pages, b.Screen().Pages
	y := 0
	for ; ; y++ {
		p1, ok := pages1.Pin(point.Screen.At(0, y))
		if !ok {
			break
		}
		p2 := must(pages2.Pin(point.Screen.At(0, y)))
		expectEq(t, p2.Row().Hyperlink(), p1.Row().Hyperlink())
		expectSlice(t, p2.Cells(), p1.Cells())
		for x := range p1.Cells() {
			id1, ok1 := p1.Node.Page().LookupHyperlink(p1.Row(), x)
			id2, ok2 := p2.Node.Page().LookupHyperlink(p2.Row(), x)
			expectEq(t, ok2, ok1)
			if !ok1 {
				continue
			}
			l1, l2 := p1.Node.Page().Hyperlink(id1), p2.Node.Page().Hyperlink(id2)
			expectEq(t, l2.URI, l1.URI)
			expectEq(t, l2.Explicit, l1.Explicit)
			expectEq(t, p2.Node.Page().Hyperlinks.RefCount(id2), p1.Node.Page().Hyperlinks.RefCount(id1))
		}
	}
	_, ok := pages2.Pin(point.Screen.At(0, y))
	expect(t, !ok)

	n2 := pages2.First()
	for n1 := pages1.First(); n1 != nil; n1 = n1.Next() {
		noErr(t, n1.Page().VerifyIntegrity())
		noErr(t, n2.Page().VerifyIntegrity())
		expectEq(t, n2.Page().HyperlinkCapacity(), n1.Page().HyperlinkCapacity())
		n2 = n2.Next()
	}
	expect(t, n2 == nil)
}

// testLinked prints with both ways after a setup.
func testLinked(t *testing.T, o Options, setup func(*Terminal), cps []uint32) {
	t.Helper()
	t1, t2 := newTermOpts(t, o), newTermOpts(t, o)
	setup(t1)
	setup(t2)
	t1.put(cps...)
	noErr(t, t2.PrintSlice(cps))
	sameCursor(t, t1, t2)
	sameLinks(t, t1, t2)
}

// zig: terminal/Terminal.zig: Terminal: printSliceAscii matches printSlice
func TestPrintSliceAsciiMatchesPrintSlice(t *testing.T) {
	// Printable ASCII including DEL, long enough to wrap and scroll.
	var bytes [53]byte
	var cps [53]uint32
	for i := range bytes {
		bytes[i] = byte(0x20 + i*7%0x60)
		cps[i] = uint32(bytes[i])
	}
	for setup := range 3 {
		t1, t2 := newTerm(t, 10, 4), newTerm(t, 10, 4)
		for _, tm := range []*Terminal{t1, t2} {
			switch setup {
			case 1:
				// A row with another style and a wide character.
				noErr(t, tm.SetAttribute(sgr.Attribute{Kind: sgr.Bold}))
				tm.each("abc")
				tm.put(0x4E00)
				tm.each("defgh")
				noErr(t, tm.SetAttribute(sgr.Attribute{Kind: sgr.Unset}))
				tm.SetCursorPos(1, 2)
			case 2:
				tm.each("0123456789")
				expect(t, tm.cursor().PendingWrap)
			}
		}
		noErr(t, t1.PrintSlice(cps[:]))
		noErr(t, t2.PrintASCII(bytes[:]))
		sameCursor(t, t1, t2)
		sameRows(t, t1, t2)
		for y := range 4 {
			expectEq(t, *activeRow(t2, y), *activeRow(t1, y))
		}
	}
}

// zig: terminal/Terminal.zig: Terminal: printSlice charset batched fill
func TestPrintSliceCharsetBatchedFill(t *testing.T) {
	tm := newTerm(t, 5, 2)
	tm.ConfigureCharset(charset.G1, charset.DECSpecial)
	tm.InvokeCharset(charset.GL, charset.G1, false)
	tm.Modes.Set(mode.GraphemeCluster, true)

	// Cells with only a background use another path.
	noErr(t, tm.SetAttribute(sgr.Attribute{Kind: sgr.Bg8, Index: uint8(color.Red)}))
	tm.EraseDisplay(ansi.EraseDisplayComplete, false)
	cps := []uint32{'l', 'q', 'q', 'q', 'k', 'm', 'q', 'q', 'q', 'j'}
	for _, k := range []sgr.Kind{sgr.Unset, sgr.Unset, sgr.Bold, sgr.Bold, sgr.Unset} {
		tm.SetCursorPos(1, 1)
		noErr(t, tm.SetAttribute(sgr.Attribute{Kind: k}))
		expectEq(t, fast(tm, cps...), len(cps))
		expectEq(t, tm.PlainString(), "┌───┐\n└───┘")
		expectEq(t, tm.PreviousChar, 'j')
		expect(t, tm.cursor().PendingWrap)
		for y := range 2 {
			for x := range 5 {
				expectEq(t, cellAt(tm, point.Active.At(x, y)).Cell.StyleID(), tm.cursor().StyleID)
			}
		}
		noErr(t, tm.cursor().Page().VerifyIntegrity())
	}
}

// zig: terminal/Terminal.zig: Terminal: printSlice charset matches scalar printing
func TestPrintSliceCharsetMatchesScalarPrinting(t *testing.T) {
	for _, set := range []charset.Charset{charset.DECSpecial, charset.British} {
		for _, cluster := range []bool{false, true} {
			scalar, batched := newTerm(t, 17, 4), newTerm(t, 17, 4)
			for _, tm := range []*Terminal{scalar, batched} {
				tm.ConfigureCharset(charset.G0, set)
				tm.Modes.Set(mode.GraphemeCluster, cluster)
			}
			bytes := make([]uint32, 0xF0)
			for i := range bytes {
				bytes[i] = 0x10 + uint32(i)
			}
			mixed := []uint32{0x100, 'q', 0x301, 'x', 0x4E00, '#', 0xFE0F, 0x1F600, 'j'}
			for _, cps := range [][]uint32{bytes, mixed} {
				scalar.put(cps...)
				noErr(t, batched.PrintSlice(cps))
				expectEq(t, dump(batched, point.Screen, false), dump(scalar, point.Screen, false))
				sameCursor(t, scalar, batched)
			}
		}
	}
}

// The source has random numbers of its own, so the cases are different.
func testDifferential(t *testing.T, r *rand.Rand, alphabet []uint32, ops, cols, rows int) {
	t.Helper()
	t1, t2 := newTerm(t, cols, rows), newTerm(t, cols, rows)
	both := func(f func(*Terminal)) {
		f(t1)
		f(t2)
	}
	between := func(a, b int) int { return a + r.IntN(b-a+1) }
	flag := func() bool { return r.IntN(2) == 0 }

	for range ops {
		switch op := r.IntN(22); op {
		default:
			cps := make([]uint32, between(1, 64))
			for i := range cps {
				cps[i] = alphabet[r.IntN(len(alphabet))]
			}
			t1.put(cps...)
			for len(cps) > 0 {
				n := between(1, len(cps))
				noErr(t, t2.PrintSlice(cps[:n]))
				cps = cps[n:]
			}
		case 10:
			both(func(tm *Terminal) {
				tm.CarriageReturn()
				tm.Linefeed()
			})
		case 11:
			row, col := between(1, rows), between(1, cols)
			both(func(tm *Terminal) { tm.SetCursorPos(row, col) })
		case 12:
			a := []sgr.Attribute{
				{Kind: sgr.Unset},
				{Kind: sgr.Bold},
				{Kind: sgr.DirectColorFg, RGB: color.RGB{R: uint8(r.Uint32()), G: uint8(r.Uint32()), B: uint8(r.Uint32())}},
				{Kind: sgr.Fg8, Index: uint8(color.Red)},
			}[r.IntN(4)]
			both(func(tm *Terminal) { noErr(t, tm.SetAttribute(a)) })
		case 13, 14, 15:
			v := flag()
			m := []mode.Mode{mode.Insert, mode.Wraparound, mode.GraphemeCluster}[op-13]
			both(func(tm *Terminal) { tm.Modes.Set(m, v) })
		case 16:
			// Sometimes the margins have only room for a wide character.
			left := between(1, cols/2)
			right := left + 1
			if flag() {
				right = between(cols/2, cols)
			}
			both(func(tm *Terminal) {
				tm.Modes.Set(mode.EnableLeftAndRightMargin, true)
				tm.SetLeftAndRightMargin(left, right)
			})
		case 17:
			both(func(tm *Terminal) { tm.SetLeftAndRightMargin(0, 0) })
		case 18:
			uri := []string{
				"http://example.com",
				"http://example.com/a",
				"http://example.org/a/much/longer/path?with=a&query",
			}[r.IntN(3)]
			id := ""
			if flag() {
				id = "x"
			}
			both(func(tm *Terminal) { noErr(t, tm.Screen().StartHyperlink(uri, id, id != "")) })
		case 19:
			both(func(tm *Terminal) { tm.Screen().EndHyperlink() })
		case 20:
			set := charset.Charset(r.IntN(int(charset.DECSpecial) + 1))
			both(func(tm *Terminal) { tm.ConfigureCharset(charset.G0, set) })
		case 21:
			// Outside of the margins.
			left, right := t1.Region.Left+1, t1.Region.Right+1
			row, col := between(1, rows), between(1, cols)
			if right < cols && (left == 1 || flag()) {
				col = between(right+1, cols)
			} else if left > 1 {
				col = between(1, left-1)
			}
			both(func(tm *Terminal) { tm.SetCursorPos(row, col) })
		}

		expectEq(t, t2.cursor().X, t1.cursor().X)
		expectEq(t, t2.cursor().Y, t1.cursor().Y)
		expectEq(t, t2.cursor().PendingWrap, t1.cursor().PendingWrap)
		sameRows(t, t1, t2)
		sameLinks(t, t1, t2)
		expectEq(t, dump(t2, point.Screen, false), dump(t1, point.Screen, false))
	}
	noErr(t, t1.cursor().Page().VerifyIntegrity())
	noErr(t, t2.cursor().Page().VerifyIntegrity())
}

// zig: terminal/Terminal.zig: Terminal: printSlice with hyperlink takes the fast path
func TestPrintSliceWithHyperlinkTakesTheFastPath(t *testing.T) {
	tm := newTerm(t, 20, 3)
	noErr(t, tm.Screen().StartHyperlink("http://example.com", "", false))
	expectEq(t, fast(tm, 'a', 'b', 'c', 'd', 'e', 'f', 'g', 'h', 'i', 'j'), 10)

	// One reference for each cell, and one for the cursor.
	pg := tm.cursor().Page()
	expectEq(t, pg.HyperlinkCount(), 10)
	expectEq(t, pg.Hyperlinks.RefCount(tm.cursor().HyperlinkID), 11)
	noErr(t, pg.VerifyIntegrity())
}

// zig: terminal/Terminal.zig: Terminal: printSlice with hyperlink matches print
func TestPrintSliceWithHyperlinkMatchesPrint(t *testing.T) {
	link := func(tm *Terminal) { noErr(t, tm.Screen().StartHyperlink("http://example.com", "", false)) }
	styledLink := func(tm *Terminal) {
		noErr(t, tm.SetAttribute(sgr.Attribute{Kind: sgr.Bold}))
		noErr(t, tm.Screen().StartHyperlink("http://example.com", "id", true))
	}
	narrow := []uint32{'h', 'e', 'l', 'l', 'o', ' ', 'w', 'o', 'r', 'l', 'd', '!', 'a', 'b', 'c'}
	wide := []uint32{0x4E00, 0x4E8C, 0x4E09, 0x56DB, 0x6F22, 0x5B57, 0x3042, 0x30A2}
	mixed := []uint32{0x4E00, ' ', 0x4E8C, '1', '2', 0x4E09, ' ', 0x56DB, 'a', 0x6F22, 0x5B57, ' '}
	for _, setup := range []func(*Terminal){link, styledLink} {
		for _, cps := range [][]uint32{narrow, wide, mixed} {
			// With 7 columns there are also spacer heads.
			testLinked(t, DefaultOptions(7, 3), setup, cps)
			testLinked(t, DefaultOptions(80, 3), setup, cps)
		}
	}
}

// narrowText, wideText, and mixedText are n characters.
func narrowText(n int) []uint32 {
	cps := make([]uint32, n)
	for i := range cps {
		cps[i] = 'a' + uint32(i%26)
	}
	return cps
}

func wideText(n int) []uint32 {
	cps := make([]uint32, n)
	for i := range cps {
		cps[i] = 0x4E00 + uint32(i%512)
	}
	return cps
}

func mixedText(n int) []uint32 {
	cps := wideText(n)
	for i := 2; i < n; i += 3 {
		cps[i] = ' '
	}
	return cps
}

// zig: terminal/Terminal.zig: Terminal: printSlice with hyperlink map full mid-run
func TestPrintSliceWithHyperlinkMapFullMidRun(t *testing.T) {
	// What fits is written, print increases the capacity, and the rest is also
	// linked.
	for _, free := range []int{0, 1, 2, 3, 7} {
		setup := func(tm *Terminal) {
			noErr(t, tm.Screen().StartHyperlink("http://example.com/filler", "", false))
			for tm.cursor().Page().HyperlinkCellsFree() > free {
				tm.put('x')
			}
			tm.SetCursorPos(1, 1)
			noErr(t, tm.Screen().StartHyperlink("http://example.com", "", false))
		}
		for _, cps := range [][]uint32{narrowText(100), wideText(50), mixedText(80)} {
			testLinked(t, DefaultOptions(30, 10), setup, cps)
		}
	}
}

// fillPage fills the page of the cursor with rows.
func fillPage(tm *Terminal) {
	tm.SetCursorPos(tm.Rows, 1)
	for pg := tm.cursor().Page(); pg.Size.Rows < pg.Capacity().Rows; pg = tm.cursor().Page() {
		tm.Linefeed()
	}
}

// zig: terminal/Terminal.zig: Terminal: printSlice with hyperlink onto a new page mid-slice
func TestPrintSliceWithHyperlinkOntoANewPageMidSlice(t *testing.T) {
	// The link has another ID in the new page, because the first one has more
	// links.
	setup := func(tm *Terminal) {
		for _, uri := range []string{"http://a", "http://b", "http://c"} {
			noErr(t, tm.Screen().StartHyperlink(uri, "", false))
			tm.put('x')
		}
		fillPage(tm)
	}
	const cols = 200
	for _, scrollback := range []int{10_000, 10_000_000} {
		o := DefaultOptions(cols, 3)
		o.MaxScrollbackBytes = &scrollback
		for _, cps := range [][]uint32{narrowText(cols*5 + 7), mixedText(cols*4 + 7)} {
			testLinked(t, o, setup, cps)

			tm := newTermOpts(t, o)
			setup(tm)
			node := tm.cursor().Pin.Node
			serial := node.Serial()
			noErr(t, tm.PrintSlice(cps))
			now := tm.cursor().Pin.Node
			expect(t, now != node || now.Serial() != serial)
		}
	}
}

// zig: terminal/Terminal.zig: Terminal: printSlice over linked cells matches print
func TestPrintSliceOverLinkedCellsMatchesPrint(t *testing.T) {
	// With the same link, another one, and none.
	linked := func(tm *Terminal) {
		noErr(t, tm.Screen().StartHyperlink("http://example.com", "", false))
		for range 12 {
			tm.put('o')
		}
		tm.put(0x4E00)
		tm.SetCursorPos(1, 3)
	}
	other := func(tm *Terminal) {
		linked(tm)
		noErr(t, tm.Screen().StartHyperlink("http://example.org", "", false))
	}
	none := func(tm *Terminal) {
		linked(tm)
		tm.Screen().EndHyperlink()
	}
	mixed := []uint32{'a', 0x4E8C, 'b', 0x4E09, 0x56DB, ' ', 'c', 0x6F22, 'd', 'e', 'f', 'g'}
	for _, setup := range []func(*Terminal){linked, other, none} {
		for _, cps := range [][]uint32{narrowText(17), mixed} {
			testLinked(t, DefaultOptions(15, 3), setup, cps)
		}
	}
}

// Characters that are interesting: combining marks, wide ones, emoji, and
// variation selectors.
var sliceAlphabet = []uint32{
	'a', 'b', 'Z', '0', ' ', 0x10, 0x1F, 0x7F,
	'é',
	0xFF, 0x301, 0x4E00, 0x4E01, 0x1F600, 0x200D, 0xFE0F, 'x',
	'y', 0x1F9D1, 0x0308, 0xAD, 0x3042, 0xAC00, 'q', 'r',
	's', 't', 'u', 'v', 'w', '1', '2', 0x1F1E6,
	0x1F1E7, 0x1100, 0x1161, 0x11A8, 0x200C, 0x0430, 0x03B1,
}

// Mostly wide characters with narrow ones between them. Some form clusters with
// different widths.
var sliceAlphabetCJK = []uint32{
	0x4E00, 0x4E8C, 0x4E09, 0x56DB, 0x6F22, 0x5B57, 0x3042, 0x30A2,
	0xAC00, 0xFF21, 0x3001, 0x4E00, 0x6587, 0x8A9E, ' ', ' ',
	' ', ' ', '1', '2', '.', ',', 0x0430, 0x301,
	0x1F1E6, 0x1F1E7, 0xFE0F, 0x1F600, 0x261D, 0x1F3FB, 0x0903, 0x0600,
}

// zig: terminal/Terminal.zig: Terminal: printSlice differential fuzz vs print
func TestPrintSliceDifferentialFuzzVsPrint(t *testing.T) {
	r := rand.New(rand.NewPCG(0xC0FFEE, 0))
	testDifferential(t, r, sliceAlphabet, 250, 80, 24)
	testDifferential(t, r, sliceAlphabet, 250, 10, 4)
	testDifferential(t, r, sliceAlphabet, 250, 5, 2)
	testDifferential(t, r, sliceAlphabet, 200, 2, 2)
}

// zig: terminal/Terminal.zig: Terminal: printSlice differential fuzz vs print, CJK with spaces
func TestPrintSliceDifferentialFuzzVsPrintCJKWithSpaces(t *testing.T) {
	r := rand.New(rand.NewPCG(0xC1C1, 0))
	testDifferential(t, r, sliceAlphabetCJK, 250, 80, 24)
	testDifferential(t, r, sliceAlphabetCJK, 250, 11, 4)
	testDifferential(t, r, sliceAlphabetCJK, 250, 5, 2)
	testDifferential(t, r, sliceAlphabetCJK, 200, 3, 2)
}

// sliceCase is an input for both ways.
type sliceCase struct {
	cols    int
	cluster bool
	right   int // the right margin, if it is not 0
	col     int // the column of the cursor, from 1
	cps     []uint32
}

func (c sliceCase) test(t *testing.T) {
	t.Helper()
	t1, t2 := newTerm(t, c.cols, 3), newTerm(t, c.cols, 3)
	for _, tm := range []*Terminal{t1, t2} {
		tm.Modes.Set(mode.GraphemeCluster, c.cluster)
		if c.right != 0 {
			tm.Modes.Set(mode.EnableLeftAndRightMargin, true)
			tm.SetLeftAndRightMargin(1, c.right)
		}
		tm.SetCursorPos(1, c.col)
	}
	t1.put(c.cps...)
	noErr(t, t2.PrintSlice(c.cps))
	sameCursor(t, t1, t2)
	sameRows(t, t1, t2)
	expectEq(t, t2.PlainString(), t1.PlainString())
}

// zig: terminal/Terminal.zig: Terminal: printSlice wide, space, wide at the right edge
func TestPrintSliceWideSpaceWideAtTheRightEdge(t *testing.T) {
	// Each start column puts the second wide character at a different place
	// relative to the edge.
	cps := []uint32{0x4E00, ' ', 0x4E8C, ' ', 0x4E09}
	for _, right := range []int{0, 5} {
		for _, cluster := range []bool{false, true} {
			for col := 1; col < 7; col++ {
				sliceCase{7, cluster, right, col, cps}.test(t)
			}
		}
	}
}

// zig: terminal/Terminal.zig: Terminal: printSlice styled mixed width onto a new page mid-slice
func TestPrintSliceStyledMixedWidthOntoANewPageMidSlice(t *testing.T) {
	// The style has another ID in the new page, because the first one has more
	// styles.
	setup := func(tm *Terminal) {
		for _, a := range []sgr.Attribute{
			{Kind: sgr.Italic},
			{Kind: sgr.Faint},
			{Kind: sgr.Underline, Underline: sgr.UnderlineSingle},
		} {
			noErr(t, tm.SetAttribute(a))
			tm.put('y')
			noErr(t, tm.SetAttribute(sgr.Attribute{Kind: sgr.Unset}))
		}
		noErr(t, tm.SetAttribute(sgr.Attribute{Kind: sgr.Bold}))
		fillPage(tm)
	}
	const cols = 200
	cps := mixedText(cols*4 + 7)
	for _, scrollback := range []int{10_000, 10_000_000} {
		o := DefaultOptions(cols, 3)
		o.MaxScrollbackBytes = &scrollback
		t1, t2 := newTermOpts(t, o), newTermOpts(t, o)
		setup(t1)
		setup(t2)
		node := t2.cursor().Pin.Node
		serial := node.Serial()
		t1.put(cps...)
		noErr(t, t2.PrintSlice(cps))
		now := t2.cursor().Pin.Node
		expect(t, now != node || now.Serial() != serial)
		sameCursor(t, t1, t2)

		rows := len(cps)*3/2/cols + 2
		total := t1.Screen().Pages.TotalRows()
		expectEq(t, t2.Screen().Pages.TotalRows(), total)
		for y := total - rows; y < total; y++ {
			p1 := must(t1.Screen().Pages.Pin(point.Screen.At(0, y)))
			p2 := must(t2.Screen().Pages.Pin(point.Screen.At(0, y)))
			cells2 := p2.Cells()
			for x, c := range p1.Cells() {
				d := cells2[x]
				expectEq(t, page.MaskCellStyle.Strip(d), page.MaskCellStyle.Strip(c))
				expectEq(t, d.StyleID() == 0, c.StyleID() == 0)
				if c.StyleID() != 0 {
					expectEq(t, p2.Style(d), p1.Style(c))
					expect(t, p2.Style(d).Flags&page.Bold != 0)
				}
			}
		}
	}
}

// zig: terminal/Terminal.zig: Terminal: printSlice width transition at a pending wrap
func TestPrintSliceWidthTransitionAtAPendingWrap(t *testing.T) {
	// The character after the row starts a new batch. Its break is checked
	// against the cell of the cursor.
	for _, right := range []int{0, 4} {
		for _, cluster := range []bool{false, true} {
			sliceCase{4, cluster, right, 1, []uint32{'a', 'b', 'c', 'd', 0x4E00, ' ', 0x4E8C}}.test(t)
			sliceCase{4, cluster, right, 1, []uint32{0x4E00, 0x4E8C, 'a', 0x4E09}}.test(t)
		}
	}
	tm := newTerm(t, 4, 2)
	tm.Modes.Set(mode.GraphemeCluster, true)
	noErr(t, tm.PrintSlice([]uint32{'a', 'b', 'c', 'd', 0x4E00}))
	expectEq(t, tm.PlainString(), "abcd\n一")
	expectEq(t, tm.cursor().X, 2)
}

// zig: terminal/Terminal.zig: Terminal: printSlice width transition without a grapheme break
func TestPrintSliceWidthTransitionWithoutAGraphemeBreak(t *testing.T) {
	// They form clusters although their widths are different: a skin tone, a
	// spacing mark, and a prepended character. Flags have one width.
	for _, cps := range [][]uint32{
		{'a', 0x261D, 0x1F3FB, 'b'},
		{' ', 0x4E00, 0x0903, 'b'},
		{'a', 0x0600, 0x4E00, 'b'},
		{'a', 0x1F1E6, 0x1F1E7, 'b'},
	} {
		for _, cluster := range []bool{false, true} {
			for col := 1; col < 4; col++ {
				sliceCase{5, cluster, 0, col, cps}.test(t)
			}
		}
	}
}

// zig: terminal/Terminal.zig: Terminal: printSlice grapheme cluster inside a run
func TestPrintSliceGraphemeClusterInsideARun(t *testing.T) {
	for _, cps := range [][]uint32{
		{0x4E00, 0x4E8C, 0x1F1E6, 0x1F1E7, 0x4E09},
		{0x4E00, 0x1F44D, 0x1F3FB, 0x4E8C},
		{'a', 0x0430, 0x0431, 0x0903, 'b'},
	} {
		for _, cluster := range []bool{false, true} {
			sliceCase{12, cluster, 0, 1, cps}.test(t)
		}
	}
}

// zig: terminal/Terminal.zig: Terminal: printSlice run ending on a kitty placeholder
func TestPrintSliceRunEndingOnAKittyPlaceholder(t *testing.T) {
	for _, cps := range [][]uint32{
		{0x4E00, 0x4E8C, page.KittyPlaceholder, 'a'},
		{'a', 'b', page.KittyPlaceholder, 0x4E00},
		{0x4E00, ' ', page.KittyPlaceholder},
	} {
		for _, cluster := range []bool{false, true} {
			sliceCase{6, cluster, 0, 1, cps}.test(t)
		}
	}
}
