// Ported from Ghostty src/terminal/page.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package page

import (
	"math"
	"testing"
)

// zig: terminal/page.zig: Mask
func TestMask(t *testing.T) {
	m := MaskCellTagStyle
	plain := NewCell('A')
	styled, styled2, other := NewCell('B'), NewCell('C'), NewCell('D')
	styled.SetStyleID(5)
	styled2.SetStyleID(5)
	other.SetStyleID(6)
	expected := m.Pattern(styled)

	// Match: plain cells only.
	ok(t, m.Match(plain, plain, plain, plain))
	ok(t, m.Match(plain))
	ok(t, !m.Match(plain, plain, styled, plain))
	ok(t, !m.Match(styled))

	// Eql: other fields may vary.
	ok(t, m.Eql([]Cell{styled, styled2, styled, styled2}, expected))
	ok(t, m.Eql([]Cell{styled2}, expected))
	ok(t, !m.Eql([]Cell{styled, other, styled, styled2}, expected))
	ok(t, !m.Eql([]Cell{other}, expected))

	// EqlPrefix
	eq(t, m.EqlPrefix([]Cell{styled, styled2, other, styled}, expected), 2)
	eq(t, m.EqlPrefix([]Cell{styled, styled2, styled, styled}, expected), 4)

	// EqlEnd, across groups.
	cells := make([]Cell, 11)
	for i := range cells {
		cells[i] = styled2
	}
	eq(t, m.EqlEnd(cells, 0, expected), 11)
	eq(t, m.EqlEnd(cells, 3, expected), 11)
	eq(t, m.EqlEnd(cells, 11, expected), 11)
	cells[6] = other
	eq(t, m.EqlEnd(cells, 0, expected), 6)
	eq(t, m.EqlEnd(cells, 6, expected), 6)
	cells[9] = plain
	eq(t, m.EqlEnd(cells, 7, expected), 9)
	cells[6], cells[9], cells[10] = styled2, styled2, other
	eq(t, m.EqlEnd(cells, 3, expected), 10)

	// EqlEnd: every length, start, and position of the first value that does
	// not match, for a style and for a plain run.
	for _, c := range []struct{ a, b, stop, expected Cell }{
		{styled, styled2, other, expected},
		{styled, styled2, plain, expected},
		{plain, NewCell('Z'), styled, 0},
	} {
		var buf [15]Cell
		for n := range len(buf) + 1 {
			for stop := range n + 1 {
				for j := range n {
					switch {
					case j == stop:
						buf[j] = c.stop
					case j%2 == 0:
						buf[j] = c.a
					default:
						buf[j] = c.b
					}
				}
				for i := range n + 1 {
					want := n
					if stop >= i {
						want = stop
					}
					eq(t, m.EqlEnd(buf[:n], i, c.expected), want)
				}
			}
		}
	}

	// Strip: ignore the fields of the mask.
	styledOther := NewCell('B')
	styledOther.SetStyleID(6)
	eq(t, m.Strip(styled), m.Strip(styledOther))
	ok(t, m.Strip(styled) != m.Strip(styled2))

	// EqlAny
	ok(t, !m.EqlAny([]Cell{plain, plain, plain, plain}, expected))
	ok(t, m.EqlAny([]Cell{plain, plain, styled, plain}, expected))
	ok(t, m.EqlAny([]Cell{plain, plain, styled2, plain}, expected))
}

// zig: terminal/page.zig: Mask nested field path
func TestMaskCodepoint(t *testing.T) {
	m := MaskCellCodepoint
	a, b, c := NewCell('A'), NewCell('A'), NewCell('C')
	b.SetStyleID(5)
	b.SetWide(WideChar)

	expected := m.Pattern(a)
	ok(t, m.Eql([]Cell{b}, expected))
	ok(t, !m.Eql([]Cell{c}, expected))

	// Exactly the bits of the codepoint.
	eq(t, m.bits, Cell(1<<21-1)<<2)

	ok(t, m.Eql([]Cell{a, b, a, b}, expected))
	ok(t, m.EqlAny([]Cell{a, b, a, b}, expected))
	ok(t, !m.Eql([]Cell{a, c, a, b}, expected))
	ok(t, m.EqlAny([]Cell{a, c, a, b}, expected))
	ok(t, !m.EqlAny([]Cell{c, c, c, c}, expected))
}

// zig: terminal/page.zig: Page.layout can take a maxed capacity
func TestLayoutMaxed(t *testing.T) {
	l := NewLayout(Capacity{
		Cols: math.MaxUint16, Rows: math.MaxUint16, Styles: math.MaxUint16,
		HyperlinkBytes: math.MaxUint16, HyperlinkCells: math.MaxUint16,
		GraphemeBytes: math.MaxUint32, StringBytes: math.MaxUint32,
	})
	ok(t, l.TotalSize > math.MaxUint16*math.MaxUint16*8+2*math.MaxUint32)
}

// zig: terminal/page.zig: Cell is zero by default
func TestCellZero(t *testing.T) {
	c := NewCell(0)
	eq(t, uint64(c), 0)
	eq(t, c.SemanticContent(), SemanticOutput)
}

// zig: terminal/page.zig: Cell hasTextAny and isEmptyAll match the per-cell checks
func TestCellBulkChecks(t *testing.T) {
	with := func(c Cell, f func(*Cell)) Cell {
		f(&c)
		return c
	}
	cases := []Cell{
		0,
		with(0, func(c *Cell) { c.SetStyleID(7) }), // styled but empty
		NewCell('A'),
		with(NewCell('A'), func(c *Cell) { c.SetWide(WideChar) }),
		with(NewCell('e'), func(c *Cell) { c.SetContentTag(ContentGrapheme) }),
		with(0, func(c *Cell) { c.SetContentTag(ContentGrapheme) }), // no codepoint
		with(0, func(c *Cell) { c.SetWide(SpacerTail) }),            // not empty, no text
		with(0, func(c *Cell) { c.SetWide(SpacerHead) }),            // not empty, no text
		NewBgPaletteCell(0),            // color bits all zero
		NewBgRGBCell(0xFF, 0xFF, 0xFF), //
		with(0, func(c *Cell) { c.SetProtected(true); c.SetHyperlink(true) }),
	}

	ok(t, !HasTextAny(nil))
	ok(t, IsEmptyAll(nil))

	var row [19]Cell
	for n := 1; n <= len(row); n++ {
		for i := range n {
			for j := range n {
				for _, a := range cases {
					for _, b := range cases {
						clear(row[:n])
						row[i], row[j] = a, b
						text, empty := false, true
						for _, c := range row[:n] {
							text = text || c.HasText()
							empty = empty && c.IsEmpty()
						}
						eq(t, HasTextAny(row[:n]), text)
						eq(t, IsEmptyAll(row[:n]), empty)
					}
				}
			}
		}
	}
}

func adjustCols(t *testing.T, c Capacity, cols uint16) Capacity {
	t.Helper()
	a, fits := c.AdjustCols(cols)
	ok(t, fits)
	eq(t, a.Cols, cols)
	return a
}

// sameSize checks that c takes size bytes, and more with one more row.
func sameSize(t *testing.T, c Capacity, size int) {
	t.Helper()
	eq(t, NewLayout(c).TotalSize, size)
	c.Rows++
	ok(t, NewLayout(c).TotalSize > size)
}

// zig: terminal/page.zig: Page capacity adjust cols down
func TestAdjustColsDown(t *testing.T) {
	sameSize(t, adjustCols(t, StdCapacity, StdCapacity.Cols/2), NewLayout(StdCapacity).TotalSize)
}

// zig: terminal/page.zig: Page capacity adjust cols down to 1
func TestAdjustColsDownTo1(t *testing.T) {
	sameSize(t, adjustCols(t, StdCapacity, 1), NewLayout(StdCapacity).TotalSize)
}

// zig: terminal/page.zig: Page capacity adjust cols up
func TestAdjustColsUp(t *testing.T) {
	sameSize(t, adjustCols(t, StdCapacity, StdCapacity.Cols*2), NewLayout(StdCapacity).TotalSize)
}

// zig: terminal/page.zig: Page capacity adjust cols sweep
func TestAdjustColsSweep(t *testing.T) {
	c := StdCapacity
	size := NewLayout(c).TotalSize
	for cols := uint16(1); cols < StdCapacity.Cols*2; cols++ {
		c = adjustCols(t, c, cols)
		sameSize(t, c, size)
	}
}

// zig: terminal/page.zig: Page capacity adjust cols too high
func TestAdjustColsTooHigh(t *testing.T) {
	_, fits := StdCapacity.AdjustCols(math.MaxUint16)
	ok(t, !fits)
}

// zig: terminal/page.zig: Capacity maxCols basic
func TestMaxCols(t *testing.T) {
	cols, fits := StdCapacity.MaxCols()
	ok(t, fits)
	ok(t, cols >= StdCapacity.Cols)
	ok(t, adjustCols(t, StdCapacity, cols).Rows >= 1)
	_, fits = StdCapacity.AdjustCols(cols + 1)
	ok(t, !fits)
}

// zig: terminal/page.zig: Capacity maxCols preserves total size
func TestMaxColsSize(t *testing.T) {
	cols, _ := StdCapacity.MaxCols()
	eq(t, NewLayout(adjustCols(t, StdCapacity, cols)).TotalSize, NewLayout(StdCapacity).TotalSize)
}

// zig: terminal/page.zig: Capacity maxCols with 1 row exactly
func TestMaxColsOneRow(t *testing.T) {
	cols, _ := StdCapacity.MaxCols()
	eq(t, adjustCols(t, StdCapacity, cols).Rows, 1)
}

// zig: terminal/page.zig: Capacity adjust clamps rows to CellCountInt
func TestAdjustColsClampsRows(t *testing.T) {
	c := NewCapacity(math.MaxUint16, 4)
	c.Styles, c.GraphemeBytes, c.HyperlinkBytes, c.StringBytes = 0, 0, 0, 0
	a := adjustCols(t, c, 1)
	eq(t, a.Rows, math.MaxUint16)
	ok(t, NewLayout(a).TotalSize <= NewLayout(c).TotalSize)
}

// zig: terminal/page.zig: Capacity fitRows
func TestFitRows(t *testing.T) {
	c := StdCapacity
	size := NewLayout(c).TotalSize

	// The same size fits at least the same rows, and not one more.
	same, fits := c.FitRows(size)
	ok(t, fits)
	ok(t, same.Rows >= c.Rows)
	ok(t, NewLayout(same).TotalSize <= size)
	same.Rows++
	ok(t, NewLayout(same).TotalSize > size)

	// Half the size fits fewer rows and keeps everything else.
	half, fits := c.FitRows(size / 2)
	ok(t, fits)
	ok(t, half.Rows < c.Rows)
	ok(t, NewLayout(half).TotalSize <= size/2)
	half.Rows = c.Rows
	eq(t, half, c)

	// No room for even one row.
	_, fits = c.FitRows(0)
	ok(t, !fits)
	_, fits = c.FitRows(newMetaLayout(c).totalSize)
	ok(t, !fits)
}

// newPage returns a page with room for 8 styles.
func newPage(cols, rows uint16) *Page {
	c := NewCapacity(cols, rows)
	c.Styles = 8
	return New(c)
}

func linkCapacity(cols, rows uint16) Capacity {
	c := NewCapacity(cols, rows)
	c.Styles = 8
	c.HyperlinkBytes = 32 * hyperlinkItemSize
	c.StringBytes = 512
	return c
}

func implicit(id uint32, uri string) Hyperlink { return Hyperlink{Implicit: id, URI: uri} }

func insert(t *testing.T, p *Page, link Hyperlink) HyperlinkID {
	t.Helper()
	return must[HyperlinkID](t)(p.InsertHyperlink(link))
}

// put sets a cell with a codepoint.
func put(p *Page, x, y int, cp uint32) (*Row, *Cell) {
	row, cell := p.RowAndCell(x, y)
	*cell = NewCell(cp)
	return row, cell
}

// content is the codepoint bits of a cell.
func content(p *Page, x, y int) uint32 {
	_, cell := p.RowAndCell(x, y)
	return uint32(*cell & cellCodepointMask >> cellContentShift)
}

func appendGrapheme(t *testing.T, p *Page, x, y int, cps ...uint32) {
	t.Helper()
	for _, cp := range cps {
		noErr(t, p.AppendGrapheme(p.Row(y), x, cp))
	}
}

func hasGrapheme(p *Page, x, y int) bool {
	_, cell := p.RowAndCell(x, y)
	return cell.HasGrapheme()
}

// zig: terminal/page.zig: Page usage
func TestUsage(t *testing.T) {
	p := newPage(10, 10)
	empty := p.Usage()
	eq(t, empty.Styles, Amount{0, p.Styles.layout.cap})
	eq(t, empty.GraphemeBytes, Amount{0, p.graphemes.capacity() * 4})
	eq(t, empty.StringBytes.Used, 0)
	eq(t, empty.HyperlinkSet.Used, 0)
	eq(t, empty.HyperlinkMap.Used, 0)

	// One style.
	must[StyleID](t)(p.Styles.Add(Style{Flags: Bold}))
	eq(t, p.Usage().Styles.Used, 1)

	// One hyperlink on one cell.
	id := insert(t, p, implicit(0, "https://example.com"))
	row, _ := put(p, 0, 0, 'X')
	p.Hyperlinks.Use(id)
	noErr(t, p.SetHyperlink(row, 0, id))
	linked := p.Usage()
	ok(t, linked.StringBytes.Used > 0)
	eq(t, linked.HyperlinkSet, Amount{1, p.Hyperlinks.layout.cap})
	eq(t, linked.HyperlinkMap, Amount{1, p.HyperlinkCapacity()})

	// The same link on half the capacity of the map.
	half := p.HyperlinkCapacity() / 2
	for i := 1; i < half; i++ {
		x, y := i%int(p.Size.Cols), i/int(p.Size.Cols)
		row, _ := put(p, x, y, 'X')
		p.Hyperlinks.Use(id)
		noErr(t, p.SetHyperlink(row, x, id))
	}
	eq(t, p.Usage().HyperlinkMap.Used, half)
	eq(t, p.Usage().HyperlinkSet.Used, 1)
}

// zig: terminal/page.zig: Page init
func TestNew(t *testing.T) {
	c := NewCapacity(120, 80)
	c.Styles = 32
	p := New(c)
	eq(t, p.Size, Size{120, 80})
	noErr(t, p.VerifyIntegrity())
}

// numbered returns a page with the row in column 1.
func numbered(first uint32) *Page {
	p := newPage(10, 10)
	for y := range 10 {
		put(p, 1, y, first+uint32(y))
	}
	return p
}

func numberedEq(t *testing.T, p *Page, first uint32) {
	t.Helper()
	for y := range 10 {
		eq(t, content(p, 1, y), first+uint32(y))
	}
}

// zig: terminal/page.zig: Page read and write cells
func TestReadWrite(t *testing.T) { numberedEq(t, numbered(0), 0) }

// zig: terminal/page.zig: Page appendGrapheme small
func TestAppendGraphemeSmall(t *testing.T) {
	p := newPage(10, 10)
	row, cell := put(p, 0, 0, 0x09)

	appendGrapheme(t, p, 0, 0, 0x0A)
	ok(t, row.Grapheme())
	ok(t, cell.HasGrapheme())
	slicesEq(t, p.LookupGrapheme(row, 0), 0x0A)

	appendGrapheme(t, p, 0, 0, 0x0B)
	ok(t, row.Grapheme())
	ok(t, cell.HasGrapheme())
	slicesEq(t, p.LookupGrapheme(row, 0), 0x0A, 0x0B)

	p.ClearGrapheme(row, 0)
	p.UpdateRowGraphemeFlag(row)
	ok(t, !row.Grapheme())
	ok(t, !cell.HasGrapheme())
}

func sequence(first uint32, n int) []uint32 {
	s := make([]uint32, n)
	for i := range s {
		s[i] = first + uint32(i)
	}
	return s
}

// zig: terminal/page.zig: Page appendGrapheme larger than chunk
func TestAppendGraphemeLarge(t *testing.T) {
	p := newPage(10, 10)
	row, _ := put(p, 0, 0, 0x09)
	cps := sequence(0x0A, graphemeChunkLen*10)
	appendGrapheme(t, p, 0, 0, cps...)
	slicesEq(t, p.LookupGrapheme(row, 0), cps...)
}

// zig: terminal/page.zig: Page appendGrapheme caps codepoints per cell
func TestAppendGraphemeCap(t *testing.T) {
	p := newPage(10, 10)
	row, _ := put(p, 0, 0, 'A')
	cps := sequence(0x300, GraphemeMaxLen+16)
	appendGrapheme(t, p, 0, 0, cps...)
	slicesEq(t, p.LookupGrapheme(row, 0), cps[:GraphemeMaxLen]...)
}

// zig: terminal/page.zig: Page setGraphemes caps codepoints per cell
func TestSetGraphemesCap(t *testing.T) {
	p := newPage(10, 10)
	row, _ := put(p, 0, 0, 'A')
	noErr(t, p.SetGraphemes(row, 0, sequence(0x300, GraphemeMaxLen+16)))
	eq(t, len(p.LookupGrapheme(row, 0)), GraphemeMaxLen)
}

// zig: terminal/page.zig: Page clearGrapheme not all cells
func TestClearGraphemeNotAll(t *testing.T) {
	p := newPage(10, 10)
	row, _ := put(p, 0, 0, 0x09)
	put(p, 1, 0, 0x09)
	appendGrapheme(t, p, 0, 0, 0x0A)
	appendGrapheme(t, p, 1, 0, 0x0A)

	p.ClearGrapheme(row, 0)
	p.UpdateRowGraphemeFlag(row)
	ok(t, row.Grapheme())
	ok(t, !hasGrapheme(p, 0, 0))
	ok(t, hasGrapheme(p, 1, 0))
}

// zig: terminal/page.zig: Page clearCells full row clears kitty placeholder flag
func TestClearCellsPlaceholder(t *testing.T) {
	p := newPage(10, 10)
	row, _ := put(p, 0, 0, KittyPlaceholder)
	row.SetKittyVirtualPlaceholder(true)
	p.ClearCells(row, 0, int(p.Size.Cols), 0)
	ok(t, !row.KittyVirtualPlaceholder())
}

// cloneIsolated checks that changes of p do not change c.
func cloneIsolated(t *testing.T, p, c *Page) {
	t.Helper()
	numberedEq(t, c, 0)
	for y := range 10 {
		put(p, 1, y, 0)
	}
	numberedEq(t, c, 0)
	for y := range 10 {
		eq(t, content(p, 1, y), 0)
	}
}

// zig: terminal/page.zig: Page clone
func TestClone(t *testing.T) {
	p := numbered(0)
	c := p.Clone()
	eq(t, c.Capacity(), p.Capacity())
	cloneIsolated(t, p, c)
}

// zig: terminal/page.zig: Page clone graphemes
func TestCloneGraphemes(t *testing.T) {
	p := newPage(10, 10)
	put(p, 0, 0, 0x09)
	appendGrapheme(t, p, 0, 0, 0x0A, 0x0B)

	c := p.Clone()
	ok(t, c.Row(0).Grapheme())
	ok(t, hasGrapheme(c, 0, 0))
	slicesEq(t, c.LookupGrapheme(c.Row(0), 0), 0x0A, 0x0B)
}

// styledRow returns a page with a bold row, with references for the cells and
// one more.
func styledRow(t *testing.T) (*Page, StyleID) {
	t.Helper()
	p := newPage(10, 10)
	id := must[StyleID](t)(p.Styles.Add(Style{Flags: Bold}))
	for x := range 10 {
		row, cell := put(p, x, 0, uint32(x+1))
		row.SetStyled(true)
		cell.SetStyleID(id)
		p.Styles.Use(id)
	}
	return p, id
}

// The source reads from the original after the clone.
//
// zig: terminal/page.zig: Page clone styles
func TestCloneStyles(t *testing.T) {
	p, id := styledRow(t)
	c := p.Clone()
	for x := range 10 {
		row, cell := c.RowAndCell(x, 0)
		ok(t, row.Styled())
		eq(t, cell.StyleID(), id)
	}
	eq(t, *c.Styles.Get(id), Style{Flags: Bold})
}

// zig: terminal/page.zig: Page cloneFrom
func TestCloneFrom(t *testing.T) {
	p, c := numbered(0), newPage(10, 10)
	noErr(t, c.CloneFrom(p, 0, 10))
	cloneIsolated(t, p, c)
}

// zig: terminal/page.zig: Page cloneFrom shrink columns
func TestCloneFromShrink(t *testing.T) {
	p, c := numbered(0), newPage(5, 10)
	noErr(t, c.CloneFrom(p, 0, 10))
	eq(t, c.Size.Cols, 5)
	numberedEq(t, c, 0)
}

// zig: terminal/page.zig: Page cloneFrom partial
func TestCloneFromPartial(t *testing.T) {
	p, c := numbered(0), newPage(10, 10)
	noErr(t, c.CloneFrom(p, 0, 5))
	for y := range 10 {
		want := uint32(y)
		if y >= 5 {
			want = 0
		}
		eq(t, content(c, 1, y), want)
	}
}

// zig: terminal/page.zig: Page cloneFrom hyperlinks exact capacity
func TestCloneFromHyperlinksExact(t *testing.T) {
	p := New(NewCapacity(50, 50))
	n := p.HyperlinkCapacity()
	ok(t, n <= 50*50)
	id := insert(t, p, implicit(0, "https://example.com"))
fill:
	for x := range 50 {
		for y := range 50 {
			row, _ := put(p, x, y, 42)
			noErr(t, p.SetHyperlink(row, x, id))
			p.Hyperlinks.Use(id)
			if p.HyperlinkCount() == n {
				break fill
			}
		}
	}
	eq(t, p.HyperlinkCount(), p.HyperlinkCapacity())

	c := New(p.Capacity())
	noErr(t, c.CloneFrom(p, 0, 50))
	eq(t, c.HyperlinkCount(), p.HyperlinkCount())
}

// zig: terminal/page.zig: Page insertHyperlink reclaims dead IDs once IDs run out
func TestInsertHyperlinkReclaims(t *testing.T) {
	c := NewCapacity(20, 1)
	c.HyperlinkBytes = 16 * hyperlinkItemSize
	c.StringBytes = 1024
	p := New(c)
	row := p.Row(0)

	link := func(prefix, domain string, x int) Hyperlink {
		d := string([]byte{'0' + byte(x/10), '0' + byte(x%10)})
		return Hyperlink{Explicit: true, ID: prefix + d, URI: "https://example." + domain + "/" + d}
	}

	// Hand out every ID. Every link has the same two lengths of strings.
	n := p.Hyperlinks.layout.cap - 1
	var ids [32]HyperlinkID
	for x := range n {
		ids[x] = insert(t, p, link("a", "com", x))
		noErr(t, p.SetHyperlink(row, x, ids[x]))
	}
	eq(t, int(p.Hyperlinks.nextID), n+1)
	linkBytes := p.strings.used() / n

	// Clear the even cells. The last one keeps its link, so that it is not
	// trimmed.
	for x := 0; x < n; x += 2 {
		p.ClearHyperlink(row, x)
	}
	used := p.strings.used()

	// New links reuse dead IDs, and free the strings. Stop before 90%.
	for x := 0; x < 8; x += 2 {
		l := link("b", "org", x)
		id := insert(t, p, l)
		noErr(t, p.SetHyperlink(row, x, id))
		eq(t, p.Hyperlink(id), l)
		ok(t, p.strings.used() <= used)
	}
	ok(t, p.strings.used() >= p.Hyperlinks.Count()*linkBytes)

	// The others are the same.
	for x := 1; x < n; x += 2 {
		id, found := p.LookupHyperlink(row, x)
		ok(t, found)
		eq(t, id, ids[x])
		eq(t, p.Hyperlink(id), link("a", "com", x))
	}
}

// zig: terminal/page.zig: Page cloneFrom graphemes
func TestCloneFromGraphemes(t *testing.T) {
	p, c := numbered(1), newPage(10, 10)
	for y := range 10 {
		appendGrapheme(t, p, 1, y, 0x0A)
	}
	noErr(t, c.CloneFrom(p, 0, 10))
	check := func() {
		t.Helper()
		numberedEq(t, c, 1)
		for y := range 10 {
			ok(t, c.Row(y).Grapheme())
			ok(t, hasGrapheme(c, 1, y))
			slicesEq(t, c.LookupGrapheme(c.Row(y), 1), 0x0A)
		}
	}
	check()
	for y := range 10 {
		p.ClearGrapheme(p.Row(y), 1)
		p.UpdateRowGraphemeFlag(p.Row(y))
		put(p, 1, y, 0)
	}
	check()
	for y := range 10 {
		eq(t, content(p, 1, y), 0)
	}
}

// zig: terminal/page.zig: Page cloneFrom frees dst graphemes
func TestCloneFromFreesGraphemes(t *testing.T) {
	p, c := numbered(1), numbered(1)
	for y := range 10 {
		appendGrapheme(t, c, 1, y, 0x0A)
	}
	noErr(t, c.CloneFrom(p, 0, 10))
	numberedEq(t, c, 1)
	for y := range 10 {
		ok(t, !c.Row(y).Grapheme())
		ok(t, !hasGrapheme(c, 1, y))
	}
	eq(t, c.GraphemeCount(), 0)
}

// counted returns a page with x + 1 in the first row.
func counted(p *Page) *Page {
	for x := range int(p.Size.Cols) {
		put(p, x, 0, uint32(x+1))
	}
	return p
}

// partialEq checks a row that got the cells from 2 to end of counted.
func partialEq(t *testing.T, p *Page, y, end int, other uint32) {
	t.Helper()
	for x := range int(p.Size.Cols) {
		want := other
		if x >= 2 && x < end {
			want = uint32(x + 1)
		}
		eq(t, content(p, x, y), want)
	}
}

// zig: terminal/page.zig: Page cloneRowFrom partial
func TestClonePartial(t *testing.T) {
	p, c := counted(newPage(10, 10)), newPage(10, 10)
	noErr(t, c.ClonePartialRowFrom(p, c.Row(0), p.Row(0), 2, 8))
	partialEq(t, c, 0, 8, 0)
}

// zig: terminal/page.zig: Page cloneRowFrom partial grapheme in non-copied source region
func TestClonePartialGraphemeSource(t *testing.T) {
	p, c := counted(newPage(10, 10)), newPage(10, 10)
	appendGrapheme(t, p, 0, 0, 0x0A)
	appendGrapheme(t, p, 9, 0, 0x0A)
	eq(t, p.GraphemeCount(), 2)
	noErr(t, c.ClonePartialRowFrom(p, c.Row(0), p.Row(0), 2, 8))
	partialEq(t, c, 0, 8, 0)
	for x := range 10 {
		ok(t, !hasGrapheme(c, x, 0))
	}
	ok(t, !c.Row(0).Grapheme())
	eq(t, c.GraphemeCount(), 0)
}

// zig: terminal/page.zig: Page cloneRowFrom partial grapheme in non-copied dest region
func TestClonePartialGraphemeDest(t *testing.T) {
	p, c := counted(newPage(10, 10)), newPage(10, 10)
	eq(t, p.GraphemeCount(), 0)
	for x := range 10 {
		put(c, x, 0, 0xBB)
	}
	appendGrapheme(t, c, 0, 0, 0x0A)
	appendGrapheme(t, c, 9, 0, 0x0A)
	noErr(t, c.ClonePartialRowFrom(p, c.Row(0), p.Row(0), 2, 8))
	partialEq(t, c, 0, 8, 0xBB)
	ok(t, c.Row(0).Grapheme())
	eq(t, c.GraphemeCount(), 2)
}

// linkedPage returns counted with a hyperlink in column 7.
func linkedPage(t *testing.T) *Page {
	t.Helper()
	p := counted(New(NewCapacity(10, 10)))
	id := must[HyperlinkID](t)(p.Hyperlinks.add(HyperlinkEntry{}, p.hyperlinkContext()))
	noErr(t, p.SetHyperlink(p.Row(0), 7, id))
	eq(t, p.HyperlinkCount(), 1)
	return p
}

// zig: terminal/page.zig: Page cloneRowFrom partial hyperlink in same page copy
func TestClonePartialHyperlinkCopy(t *testing.T) {
	p := linkedPage(t)
	noErr(t, p.ClonePartialRowFrom(p, p.Row(1), p.Row(0), 2, 8))
	partialEq(t, p, 1, 8, 0)
	row, cell := p.RowAndCell(7, 1)
	ok(t, row.Hyperlink())
	ok(t, cell.Hyperlink())
	eq(t, p.HyperlinkCount(), 2)
}

// zig: terminal/page.zig: Page cloneRowFrom partial hyperlink in same page omit
func TestClonePartialHyperlinkOmit(t *testing.T) {
	p := linkedPage(t)
	noErr(t, p.ClonePartialRowFrom(p, p.Row(1), p.Row(0), 2, 6))
	partialEq(t, p, 1, 6, 0)
	row, cell := p.RowAndCell(7, 1)
	ok(t, !row.Hyperlink())
	ok(t, !cell.Hyperlink())
	eq(t, p.HyperlinkCount(), 1)
}

func countedEq(t *testing.T, p *Page, y int) {
	t.Helper()
	for x := range int(p.Size.Cols) {
		eq(t, content(p, x, y), uint32(x+1))
	}
}

func emptyRow(t *testing.T, p *Page, y int) {
	t.Helper()
	for x := range int(p.Size.Cols) {
		eq(t, content(p, x, y), 0)
	}
}

// zig: terminal/page.zig: Page moveCells text-only
func TestMoveCells(t *testing.T) {
	p := counted(newPage(10, 10))
	p.MoveCells(p.Row(0), 0, p.Row(1), 0, 10)
	countedEq(t, p, 1)
	emptyRow(t, p, 0)
}

// zig: terminal/page.zig: Page moveCells styled
func TestMoveCellsStyled(t *testing.T) {
	p, id := styledRow(t)
	p.Styles.Release(id)
	refs := p.Styles.RefCount(id)

	// Move the middle, like a scroll within left and right margins.
	src, dst := p.Row(0), p.Row(1)
	p.MoveCells(src, 2, dst, 2, 6)
	ok(t, dst.Styled())
	ok(t, src.Styled())
	eq(t, p.Styles.RefCount(id), refs)
	for x := range 10 {
		keep, empty := p.Cell(src, x), p.Cell(dst, x)
		if x >= 2 && x < 8 {
			keep, empty = empty, keep
		}
		eq(t, keep.Codepoint(), uint32(x+1))
		eq(t, keep.StyleID(), id)
		eq(t, empty.Codepoint(), 0)
		eq(t, empty.StyleID(), 0)
	}
	noErr(t, p.VerifyIntegrity())
}

// zig: terminal/page.zig: Page moveCells kitty placeholder
func TestMoveCellsPlaceholder(t *testing.T) {
	p := newPage(10, 10)
	src, _ := put(p, 3, 0, KittyPlaceholder)
	src.SetKittyVirtualPlaceholder(true)
	dst := p.Row(1)
	p.MoveCells(src, 0, dst, 0, 10)
	ok(t, dst.KittyVirtualPlaceholder())
	ok(t, !src.KittyVirtualPlaceholder())
}

func graphemeRow(t *testing.T) *Page {
	t.Helper()
	p := counted(newPage(10, 10))
	for x := range 10 {
		appendGrapheme(t, p, x, 0, 0x0A)
	}
	return p
}

// zig: terminal/page.zig: Page moveCells graphemes
func TestMoveCellsGraphemes(t *testing.T) {
	p := graphemeRow(t)
	n := p.GraphemeCount()
	p.MoveCells(p.Row(0), 0, p.Row(1), 0, 10)
	eq(t, p.GraphemeCount(), n)
	countedEq(t, p, 1)
	for x := range 10 {
		slicesEq(t, p.LookupGrapheme(p.Row(1), x), 0x0A)
	}
	emptyRow(t, p, 0)
}

// zig: terminal/page.zig: Page verifyIntegrity graphemes good
func TestVerifyGraphemes(t *testing.T) { noErr(t, graphemeRow(t).VerifyIntegrity()) }

// zig: terminal/page.zig: Page verifyIntegrity grapheme row not marked
func TestVerifyGraphemeRow(t *testing.T) {
	p := graphemeRow(t)
	p.Row(0).SetGrapheme(false)
	isErr(t, p.VerifyIntegrity(), ErrUnmarkedGraphemeRow)
}

// zig: terminal/page.zig: Page verifyIntegrity styles good
func TestVerifyStyles(t *testing.T) {
	p, id := styledRow(t)
	p.Styles.Release(id)
	noErr(t, p.VerifyIntegrity())
}

// zig: terminal/page.zig: Page verifyIntegrity styles ref count mismatch
func TestVerifyStylesMismatch(t *testing.T) {
	p, id := styledRow(t)
	p.Styles.Release(id)
	p.Styles.Release(id)
	isErr(t, p.VerifyIntegrity(), ErrMismatchedStyleRef)
}

// zig: terminal/page.zig: Page verifyIntegrity zero rows
func TestVerifyZeroRows(t *testing.T) {
	p := newPage(10, 10)
	p.Size.Rows = 0
	isErr(t, p.VerifyIntegrity(), ErrZeroRowCount)
}

// zig: terminal/page.zig: Page verifyIntegrity zero cols
func TestVerifyZeroCols(t *testing.T) {
	p := newPage(10, 10)
	p.Size.Cols = 0
	isErr(t, p.VerifyIntegrity(), ErrZeroColCount)
}

// zig: terminal/page.zig: Page verifyIntegrity blank row with content
func TestVerifyBlankRow(t *testing.T) {
	p := newPage(10, 10)
	p.Row(0).SetBlank(true)
	noErr(t, p.VerifyIntegrity())
	put(p, 3, 0, 'A')
	isErr(t, p.VerifyIntegrity(), ErrBlankRowHasContent)
}

// zig: terminal/page.zig: Page resetRow marks the row blank
func TestResetRow(t *testing.T) {
	p := newPage(10, 10)
	row, _ := put(p, 3, 0, 'A')
	row.SetWrap(true)
	p.ResetRow(row)
	ok(t, row.Blank())
	ok(t, row.Dirty())
	ok(t, !row.Wrap())

	row.Reset()
	ok(t, !row.Blank())
}

// zig: terminal/page.zig: Page moveCells clears blank on the destination row
func TestMoveCellsBlank(t *testing.T) {
	p := newPage(10, 10)
	src, _ := put(p, 0, 0, 'A')
	dst := p.Row(1)
	dst.SetBlank(true)
	p.MoveCells(src, 0, dst, 2, 3)
	ok(t, !dst.Blank())
	noErr(t, p.VerifyIntegrity())
}

// zig: terminal/page.zig: Page cloneRowFrom partial keeps blank only if both parts are blank
func TestClonePartialBlank(t *testing.T) {
	src, dst := newPage(10, 10), newPage(10, 10)
	clone := func(y int) {
		t.Helper()
		noErr(t, dst.ClonePartialRowFrom(src, dst.Row(y), src.Row(y), 2, 8))
	}

	// Both are blank.
	src.Row(0).SetBlank(true)
	dst.Row(0).SetBlank(true)
	clone(0)
	ok(t, dst.Row(0).Blank())

	// The copied part has content.
	put(src, 4, 1, 'A')
	dst.Row(1).SetBlank(true)
	clone(1)
	ok(t, !dst.Row(1).Blank())

	// The kept part may have content.
	src.Row(2).SetBlank(true)
	clone(2)
	ok(t, !dst.Row(2).Blank())
}

// zig: terminal/page.zig: Page cloneRowFrom partial keeps kitty placeholder flag
func TestClonePartialPlaceholder(t *testing.T) {
	src, dst := newPage(10, 10), newPage(10, 10)
	clone := func(y int) {
		t.Helper()
		noErr(t, dst.ClonePartialRowFrom(src, dst.Row(y), src.Row(y), 2, 8))
	}

	// In the kept part.
	row, _ := put(dst, 0, 0, KittyPlaceholder)
	row.SetKittyVirtualPlaceholder(true)
	clone(0)
	ok(t, dst.Row(0).KittyVirtualPlaceholder())
	eq(t, content(dst, 0, 0), KittyPlaceholder)

	// In the copied part.
	row, _ = put(src, 4, 1, KittyPlaceholder)
	row.SetKittyVirtualPlaceholder(true)
	clone(1)
	ok(t, dst.Row(1).KittyVirtualPlaceholder())

	// In none.
	clone(2)
	ok(t, !dst.Row(2).KittyVirtualPlaceholder())
	noErr(t, dst.VerifyIntegrity())
}

var promptCases = []struct{ dst, src, want SemanticPrompt }{
	{PromptNone, PromptNone, PromptNone},
	{PromptNone, PromptPrimary, PromptPrimary},
	{PromptNone, PromptContinuation, PromptContinuation},
	{PromptPrimary, PromptNone, PromptPrimary},
	{PromptPrimary, PromptPrimary, PromptPrimary},
	{PromptPrimary, PromptContinuation, PromptPrimary},
	{PromptContinuation, PromptNone, PromptContinuation},
	{PromptContinuation, PromptPrimary, PromptPrimary},
	{PromptContinuation, PromptContinuation, PromptContinuation},
}

// zig: terminal/page.zig: Page cloneRowFrom partial combines semantic prompt
func TestClonePartialPrompt(t *testing.T) {
	src, dst := newPage(10, 9), newPage(10, 9)
	for y, c := range promptCases {
		dst.Row(y).SetSemanticPrompt(c.dst)
		src.Row(y).SetSemanticPrompt(c.src)
		noErr(t, dst.ClonePartialRowFrom(src, dst.Row(y), src.Row(y), 2, 8))
		eq(t, dst.Row(y).SemanticPrompt(), c.want)
	}
}

// zig: terminal/page.zig: Page moveCells combines semantic prompt
func TestMoveCellsPrompt(t *testing.T) {
	p := newPage(10, 18)
	for i, c := range promptCases {
		src, dst := p.Row(i*2), p.Row(i*2+1)
		src.SetSemanticPrompt(c.src)
		dst.SetSemanticPrompt(c.dst)
		p.MoveCells(src, 2, dst, 2, 6)
		eq(t, dst.SemanticPrompt(), c.want)

		// A full row takes the mark of the source.
		src.SetSemanticPrompt(c.src)
		dst.SetSemanticPrompt(c.dst)
		p.MoveCells(src, 0, dst, 0, 10)
		eq(t, dst.SemanticPrompt(), c.src)
	}
}

// exactClone clones the first rows to a page with exactly their capacity.
func exactClone(t *testing.T, p *Page, rows int) *Page {
	t.Helper()
	c := New(p.ExactRowCapacity(0, rows))
	for y := range rows {
		noErr(t, c.CloneRowFrom(p, c.Row(y), p.Row(y)))
	}
	eq(t, c.ExactRowCapacity(0, rows), p.ExactRowCapacity(0, rows))
	return c
}

// zig: terminal/page.zig: Page exactRowCapacity empty rows
func TestExactEmpty(t *testing.T) {
	p := New(linkCapacity(10, 10))
	eq(t, p.ExactRowCapacity(0, 5), Capacity{Cols: 10, Rows: 5})
}

func setStyle(t *testing.T, p *Page, x, y int, s Style) {
	t.Helper()
	row, cell := p.RowAndCell(x, y)
	row.SetStyled(true)
	cell.SetStyleID(must[StyleID](t)(p.Styles.Add(s)))
}

// zig: terminal/page.zig: Page exactRowCapacity styles
func TestExactStyles(t *testing.T) {
	p := newPage(10, 10)
	styles := func(end int) int { return int(p.ExactRowCapacity(0, end).Styles) }
	eq(t, styles(5), 0)

	setStyle(t, p, 0, 0, Style{Flags: Bold})
	eq(t, styles(5), setCapacityForCount(1))

	// The same style again. The source takes no reference.
	p.Cell(p.Row(0), 1).SetStyleID(p.Cell(p.Row(0), 0).StyleID())
	eq(t, styles(5), setCapacityForCount(1))

	setStyle(t, p, 2, 0, Style{Flags: Italic})
	eq(t, styles(5), setCapacityForCount(2))
	ok(t, setCapacityForCount(2) > setCapacityForCount(1))

	// Outside of the rows.
	setStyle(t, p, 0, 7, Style{Flags: UnderlineFlags(1)})
	eq(t, styles(5), setCapacityForCount(2))
	eq(t, styles(10), setCapacityForCount(3))

	exactClone(t, p, 5)
}

// zig: terminal/page.zig: Page exactRowCapacity single style clone
func TestExactSingleStyle(t *testing.T) {
	p := newPage(10, 2)
	setStyle(t, p, 0, 0, Style{Flags: Bold})
	eq(t, int(p.ExactRowCapacity(0, 1).Styles), setCapacityForCount(1))
	c := exactClone(t, p, 1)
	_, cell := c.RowAndCell(0, 0)
	ok(t, cell.StyleID() != 0)
}

// zig: terminal/page.zig: Page exactRowCapacity styles max single row
func TestExactStylesMax(t *testing.T) {
	c := NewCapacity(math.MaxUint16, 1)
	c.Styles = math.MaxUint16
	p := New(c)
	row := p.Row(0)
	row.SetStyled(true)
	count := 0
	for x := range 1000 {
		id, err := p.Styles.Add(Style{Fg: rgb(uint8(x), uint8(x>>8), 0)})
		if err != nil {
			break
		}
		p.Cell(row, x).SetStyleID(id)
		count++
	}
	ok(t, count > 0)
	eq(t, int(p.ExactRowCapacity(0, 1).Styles), setCapacityForCount(count))
}

// zig: terminal/page.zig: Page exactRowCapacity grapheme_bytes
func TestExactGraphemes(t *testing.T) {
	p := newPage(10, 10)
	size := func(end int) int { return int(p.ExactRowCapacity(0, end).GraphemeBytes) }
	eq(t, size(5), 0)

	put(p, 0, 0, 'a')
	appendGrapheme(t, p, 0, 0, 0x301)
	eq(t, size(5), graphemeChunk)

	put(p, 1, 0, 'e')
	appendGrapheme(t, p, 1, 0, 0x300)
	eq(t, size(5), graphemeChunk*2)

	// Three codepoints fit in one chunk.
	put(p, 2, 0, 'o')
	appendGrapheme(t, p, 2, 0, 0x301, 0x302, 0x303)
	eq(t, size(5), graphemeChunk*3)

	// Outside of the rows.
	put(p, 0, 7, 'x')
	appendGrapheme(t, p, 0, 7, 0x304)
	eq(t, size(5), graphemeChunk*3)
	eq(t, size(10), graphemeChunk*4)

	exactClone(t, p, 5)
}

// zig: terminal/page.zig: Page exactRowCapacity grapheme_bytes larger than chunk
func TestExactGraphemesLarge(t *testing.T) {
	p := newPage(10, 10)
	put(p, 0, 0, 'a')
	appendGrapheme(t, p, 0, 0, sequence(0x300, 6)...)
	eq(t, p.ExactRowCapacity(0, 1).GraphemeBytes, 32)
	exactClone(t, p, 1)
}

func addLink(t *testing.T, p *Page, x, y int, link Hyperlink) HyperlinkID {
	t.Helper()
	id := insert(t, p, link)
	noErr(t, p.SetHyperlink(p.Row(y), x, id))
	return id
}

// zig: terminal/page.zig: Page exactRowCapacity hyperlinks
func TestExactHyperlinks(t *testing.T) {
	p := New(linkCapacity(10, 10))
	check := func(end, links, chunks int) {
		t.Helper()
		c := p.ExactRowCapacity(0, end)
		eq(t, int(c.HyperlinkBytes), setCapacityForCount(links)*hyperlinkItemSize)
		eq(t, int(c.StringBytes), chunks*stringChunk)
	}
	check(5, 0, 0)

	id := addLink(t, p, 0, 0, implicit(1, "https://example.com"))
	check(5, 1, 1)

	// The same on another cell.
	p.Hyperlinks.Use(id)
	noErr(t, p.SetHyperlink(p.Row(0), 1, id))
	check(5, 1, 1)

	// Another one with an explicit ID.
	addLink(t, p, 2, 0, Hyperlink{Explicit: true, ID: "my-link-id", URI: "https://other.example.org/path"})
	check(5, 2, 3)

	// Outside of the rows.
	addLink(t, p, 0, 7, implicit(99, "https://outside.example.com"))
	check(5, 2, 3)
	check(10, 3, 4)

	exactClone(t, p, 5)
}

// zig: terminal/page.zig: Page exactRowCapacity single hyperlink clone
func TestExactSingleHyperlink(t *testing.T) {
	p := New(linkCapacity(10, 2))
	addLink(t, p, 0, 0, implicit(1, "https://example.com"))
	eq(t, int(p.ExactRowCapacity(0, 1).HyperlinkBytes), setCapacityForCount(1)*hyperlinkItemSize)
	c := exactClone(t, p, 1)
	_, cell := c.RowAndCell(0, 0)
	ok(t, cell.Hyperlink())
}

// zig: terminal/page.zig: Page exactRowCapacity hyperlink map capacity for many cells
func TestExactHyperlinkMap(t *testing.T) {
	p := New(linkCapacity(50, 2))
	id := addLink(t, p, 0, 0, implicit(1, "https://example.com"))
	for x := 1; x < 50; x++ {
		p.Hyperlinks.Use(id)
		noErr(t, p.SetHyperlink(p.Row(0), x, id))
	}
	c := p.ExactRowCapacity(0, 1)
	eq(t, c.HyperlinkCells, 50)
	eq(t, int(c.HyperlinkBytes), setCapacityForCount(1)*hyperlinkItemSize)
	clone := exactClone(t, p, 1)
	for x := range 50 {
		_, cell := clone.RowAndCell(x, 0)
		ok(t, cell.Hyperlink())
	}
}

// zig: terminal/page.zig: Page layout avoids double rounding hyperlink map capacity
func TestLayoutHyperlinkMap(t *testing.T) {
	c := NewCapacity(1, 1)
	c.HyperlinkCells = 48
	// 48 entries at a load of 80% need 60 slots, which are rounded to 64.
	eq(t, NewLayout(c).meta.hyperlinkMap.capacity, 64)
}

// zig: terminal/page.zig: Page layout sizes hyperlink map and set independently
func TestLayoutHyperlinks(t *testing.T) {
	capacity := func(items, cells uint16) Capacity {
		c := NewCapacity(10, 10)
		c.HyperlinkBytes = items * hyperlinkItemSize
		c.HyperlinkCells = cells
		return c
	}

	// Many linked cells with few links.
	p := New(capacity(2, 4000))
	ok(t, p.HyperlinkCapacity() >= 4000)
	ok(t, p.Hyperlinks.layout.cap <= 2)
	l := NewLayout(p.Capacity())
	ok(t, l.meta.hyperlinkSet.totalSize < l.meta.hyperlinkMap.totalSize)

	// Many links on few cells.
	p = New(capacity(512, 8))
	ok(t, p.Hyperlinks.layout.cap >= 400)
	ok(t, p.HyperlinkCapacity() >= 8)
	ok(t, p.HyperlinkCapacity() < 64)

	// The default: 64 entries need 80 slots, which are rounded to 128.
	eq(t, NewLayout(NewCapacity(1, 1)).meta.hyperlinkMap.capacity, 128)

	// One of both is zero.
	l = NewLayout(capacity(4, 0))
	eq(t, l.meta.hyperlinkMap.capacity, 0)
	ok(t, l.meta.hyperlinkSet.totalSize > 0)
	l = NewLayout(capacity(0, hyperlinkCellsDefault))
	eq(t, l.meta.hyperlinkMap.capacity, 128)
}
