// Ported from Ghostty src/terminal/Terminal.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package terminal

import (
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/ansi"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/charset"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/mode"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/page"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/screen"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/unicode"
)

// PrintString prints text. Newlines also return to the first column.
func (t *Terminal) PrintString(s string) error {
	for _, r := range s {
		if r == '\n' {
			t.CarriageReturn()
			t.Linefeed()
		} else if err := t.Print(uint32(r)); err != nil {
			return err
		}
	}
	return nil
}

// PrintRepeat prints the last character again. 0 is the same as 1.
func (t *Terminal) PrintRepeat(n int) error {
	if t.PreviousChar == 0 {
		return nil
	}
	n = max(n, 1)
	cps := make([]uint32, min(n, 4096))
	for i := range cps {
		cps[i] = t.PreviousChar
	}
	for n > 0 {
		k := min(n, len(cps))
		if err := t.PrintSlice(cps[:k]); err != nil {
			return err
		}
		n -= k
	}
	return nil
}

// PrintSlice is the same as [Terminal.Print] for each codepoint, and faster.
// There must be no C0 control characters.
func (t *Terminal) PrintSlice(cps []uint32) error { return printSlice(t, cps) }

// PrintASCII is [Terminal.PrintSlice] for bytes from 0x20 to 0x7F.
func (t *Terminal) PrintASCII(b []byte) error { return printSlice(t, b) }

func printSlice[C byte | uint32](t *Terminal, cps []C) error {
	s := t.Screen()
	if t.StatusDisplay != ansi.StatusDisplayMain ||
		t.Modes.Get(mode.Insert) ||
		!t.Modes.Get(mode.Wraparound) ||
		s.Charset.HasSingleShift {
		for _, cp := range cps {
			if err := t.Print(uint32(cp)); err != nil {
				return err
			}
		}
		return nil
	}

	b := newBatch(t)
	// A hyperlink can only end inside of the slice, if it does not fit.
	for len(cps) > 0 {
		n := printBatch(&b, cps)
		if n == 0 {
			if err := t.Print(uint32(cps[0])); err != nil {
				return err
			}
			cps = cps[1:]
			continue
		}

		// Continue with the next width. In text with many widths a batch for
		// each would be slow.
		if wide, ok := any(cps).([]uint32); ok && n < len(cps) {
			if prev, ok := b.transition(wide[n-1], wide[n]); ok {
				n += b.mixed(wide[n:], prev)
			}
		}
		cps = cps[n:]
	}
	return nil
}

// batch prints many characters by writing cells directly.
type batch struct {
	t *Terminal
	s *screen.Screen

	cluster bool // the mode GraphemeCluster
	unicode bool // characters above 0xFF are possible
	table   *[256]uint16
}

func newBatch(t *Terminal) batch {
	s := t.Screen()
	b := batch{t: t, s: s, cluster: t.Modes.Get(mode.GraphemeCluster)}
	// A left margin is an obstacle for clusters, because print looks at the
	// cell to the left of it after wrapping. Other character sets are mapped
	// after the width is determined.
	switch cs := s.Charset.Charsets[s.Charset.GL]; cs {
	case charset.UTF8, charset.ASCII:
		b.unicode = !b.cluster || t.Region.Left == 0
	default:
		b.table = cs.Table()
	}
	return b
}

// printBatch prints a prefix of the codepoints. It returns how many. If there
// are none, the first one must be printed with [Terminal.Print]: it has no
// width, belongs to a cluster, or has to clean up cells.
func printBatch[C byte | uint32](b *batch, cps []C) int {
	// Characters up to 0xFF are narrow and never belong to a cluster.
	cp := uint32(cps[0])
	if cp <= 0xFF {
		if cp < 0x10 {
			return 0
		}
		return fill(b, cps, 1)
	}
	if !b.unicode || cp == page.KittyPlaceholder {
		return 0
	}

	// The first one can belong to the cell before it. Others are after one
	// that was just printed.
	if c := &b.s.Cursor; b.cluster && c.PendingWrap {
		return 0
	} else if b.cluster && c.X != 0 {
		prev := b.s.CursorCellLeft(1)
		if prev.Wide() == page.SpacerTail {
			prev = b.s.CursorCellLeft(2)
		}
		if prev.Codepoint() != 0 {
			if prev.HasGrapheme() || !isBreak(prev.Codepoint(), cp) {
				return 0
			}
		}
	}

	if w := int(unicode.Width(cp)); w > 0 {
		return fill(b, cps, w)
	}
	return 0
}

// isBreak reports whether two characters are in different clusters, if the first
// one is the start of a cluster.
func isBreak(a, b uint32) bool {
	var st unicode.BreakState
	return unicode.IsGraphemeBreak(unicode.Lookup(a).GraphemeBreak(), unicode.Lookup(b).GraphemeBreak(), &st)
}

// run returns how many of the first codepoints have the width. The first one
// does.
func run[C byte | uint32](b *batch, cps []C, width int) int {
	for i := 1; i < len(cps); i++ {
		cp := uint32(cps[i])
		switch {
		case cp >= 0x10 && cp <= 0xFF && width == 1:
		case cp > 0xFF && b.unicode && cp != page.KittyPlaceholder && int(unicode.Width(cp)) == width &&
			(!b.cluster || isBreak(uint32(cps[i-1]), cp)):
		default:
			return i
		}
	}
	return len(cps)
}

// row is the part of a row from the cursor to the limit.
type row struct {
	pg    *page.Page
	row   *page.Row
	left  int // the column of the cursor
	cells []page.Cell

	style    page.StyleID
	link     page.HyperlinkID
	template page.Cell // a cell without a codepoint
}

// right returns the column after the last one for the cursor. The cursor can be
// to the right of the region.
func (t *Terminal) right() int {
	if t.cursor().X > t.Region.Right {
		return t.Cols
	}
	return t.Region.Right + 1
}

// begin returns the row of the cursor. It is valid until the cursor moves to
// another row. The style and the link have other numbers in other pages.
func (b *batch) begin() row {
	c := &b.s.Cursor
	pg := c.Page()
	r := row{pg: pg, row: pg.Row(c.Pin.Y), left: c.X, style: c.StyleID, link: c.HyperlinkID}
	r.cells = pg.Cells(r.row)[c.X:b.t.right()]
	r.template.SetStyleID(r.style)
	r.template.SetProtected(c.Protected)
	r.template.SetHyperlink(r.link != 0)
	r.template.SetSemanticContent(c.SemanticContent)
	return r
}

// simple is the pattern of cells that only need a new codepoint: they have our
// style, and no graphemes, links, or wide characters.
func (r *row) simple() page.Cell {
	var c page.Cell
	c.SetStyleID(r.style)
	return c
}

func (r *row) written() {
	r.row.MarkWritten()
	if r.style != 0 {
		r.row.SetStyled(true)
	}
}

// addLinks adds the links of cells. The flag is in the template.
func (r *row) addLinks(n int) {
	if r.link != 0 {
		r.pg.SetHyperlinkRun(r.row, r.left, r.left+n, r.link)
	}
}

// swapStyle moves the references of n cells from an old style.
func (r *row) swapStyle(old page.StyleID, n int) {
	if old == r.style {
		return
	}
	if old != 0 {
		r.pg.Styles.ReleaseMultiple(old, uint16(n))
	}
	if r.style != 0 {
		r.pg.Styles.UseMultiple(r.style, uint16(n))
	}
}

// edge writes the cell at the end of a row that is too short for a wide
// character, and wraps. The style of the cell already has its reference.
func (b *batch) edge(r *row) {
	c := r.template
	if r.left+len(r.cells) == b.t.Cols {
		r.row.SetWrap(true)
		c.SetWide(page.SpacerHead)
	}
	r.written()
	r.cells[0] = c
	r.addLinks(1)
	b.t.printWrap()
}

// advance moves the cursor after n cells were written.
func (b *batch) advance(r *row, n int) {
	if n == len(r.cells) {
		b.s.CursorRight(n - 1)
		b.s.Cursor.PendingWrap = true
	} else {
		b.s.CursorRight(n)
	}
}

// store writes narrow cells.
func store[C byte | uint32](cells []page.Cell, cps []C, template page.Cell, table *[256]uint16) {
	cps = cps[:len(cells)]
	if table != nil {
		for i := range cells {
			cells[i] = template | page.NewCell(uint32(table[cps[i]]))
		}
		return
	}
	for i := range cells {
		cells[i] = template | page.NewCell(uint32(cps[i]))
	}
}

// fill prints codepoints of one width. The first one has to be checked.
func fill[C byte | uint32](b *batch, cps []C, width int) int {
	t, s := b.t, b.s
	total := run(b, cps, width)
	defer s.AssertIntegrity()

	linked := s.Cursor.HyperlinkID != 0
	printed := 0
	for printed < total {
		if s.Cursor.PendingWrap {
			t.printWrap()
		}

		// Print has a special case for a region with one column.
		if width == 2 && t.right()-t.Region.Left <= 1 {
			break
		}

		r := b.begin()
		if linked && r.link == 0 {
			break // it did not fit into the next page
		}
		simple := r.simple()
		mask := page.MaskCellRun

		if width == 2 && len(r.cells) == 1 {
			if mask.Pattern(r.cells[0]) != simple || linked && r.pg.HyperlinkCellsFree() == 0 {
				break
			}
			b.edge(&r)
			continue
		}

		// Links have a limited capacity. Print increases it.
		count := min(len(r.cells)/width, total-printed)
		if linked {
			count = min(count, r.pg.HyperlinkCellsFree()/width)
			if count == 0 {
				break
			}
		}
		n := count * width
		cells := r.cells[:n]
		in := cps[printed : printed+count]

		k := 0
		for k < n {
			// Simple cells.
			end := n
			if k == 0 && r.row.Blank() {
				r.swapStyle(0, n)
			} else {
				end = mask.EqlEnd(cells, k, simple)
			}
			if width == 1 {
				store(cells[k:end], in[k:end], r.template, b.table)
				k = end
			} else {
				for ; k+2 <= end; k += 2 {
					storeWide(cells[k:k+2], uint32(in[k/2]), r.template)
				}
			}
			if k >= n {
				break
			}

			// Cells with another style, as if text is drawn over.
			old := cells[k].StyleID()
			if width == 1 {
				var other page.Cell
				other.SetStyleID(old)
				if mask.Pattern(cells[k]) == other {
					end := mask.EqlEnd(cells, k+1, other)
					r.swapStyle(old, end-k)
					store(cells[k:end], in[k:end], r.template, b.table)
					k = end
					continue
				}
			}

			// Cells with a background color. Others need to be cleaned up.
			if needsCleanup(cells[k : k+width]) {
				break
			}
			for _, c := range cells[k : k+width] {
				r.swapStyle(c.StyleID(), 1)
			}
			if width == 1 {
				store(cells[k:k+1], in[k:k+1], r.template, b.table)
			} else {
				storeWide(cells[k:k+2], uint32(in[k/2]), r.template)
			}
			k += width
		}

		if k > 0 {
			r.written()
			r.addLinks(k)
			t.PreviousChar = uint32(in[k/width-1])
			printed += k / width
			b.advance(&r, k)
		}
		if k < n {
			break
		}
	}
	return printed
}

func storeWide(cells []page.Cell, cp uint32, template page.Cell) {
	cells[0] = template | page.NewCell(cp)
	cells[0].SetWide(page.WideChar)
	cells[1] = template
	cells[1].SetWide(page.SpacerTail)
}

func needsCleanup(cells []page.Cell) bool {
	for _, c := range cells {
		if c.Wide() != page.Narrow || c.HasGrapheme() || c.Hyperlink() {
			return true
		}
	}
	return false
}

// props returns the width and the grapheme break property of a codepoint. Up to
// 0xFF all are narrow.
func props(cp uint32) (width int, p unicode.Properties) {
	p = unicode.Lookup(cp)
	if cp <= 0xFF {
		return 1, p
	}
	return int(p.Width()), p
}

// transition reports whether [batch.mixed] can continue with a codepoint after a
// batch that ended with prev. The batch ended because the codepoint has another
// width, so prev was written as one codepoint to a new cell.
func (b *batch) transition(prev, cp uint32) (_ lastChar, ok bool) {
	if !b.unicode || cp < 0x10 || cp == page.KittyPlaceholder {
		return lastChar{}, false
	}
	pw, pp := props(prev)
	w, _ := props(cp)
	if w == 0 || w == pw || b.cluster && cp > 0xFF && !isBreak(prev, cp) {
		return lastChar{}, false
	}
	return lastChar{pw, pp}, true
}

// lastChar is the last character that was written.
type lastChar struct {
	width int
	props unicode.Properties
}

// mixed prints codepoints of both widths. It stops at what [Terminal.Print] has
// to print, and after many of the same width, which fill prints faster. It
// returns how many it printed. The first one has to be checked by
// [batch.transition].
func (b *batch) mixed(cps []uint32, prev lastChar) int {
	t, s := b.t, b.s
	assert(b.table == nil)
	defer s.AssertIntegrity()

	linked := s.Cursor.HyperlinkID != 0
	p, same := 0, 0
	for p < len(cps) {
		// Rows end after the next codepoint was checked, so it wraps.
		if s.Cursor.PendingWrap {
			t.printWrap()
		}
		if t.right()-t.Region.Left <= 1 {
			break
		}
		r := b.begin()
		if linked && r.link == 0 || linked && r.pg.HyperlinkCellsFree() < len(r.cells) {
			break
		}

		var stop mixedStop
		start, k := p, 0
		p, k, stop = b.mixedRow(&r, cps, p, &prev, &same)
		if p > start {
			r.written()
			r.addLinks(k)
			t.PreviousChar = cps[p-1]
			b.advance(&r, k)
		}
		switch stop {
		case mixedEdge:
			// It is the cell of the cursor.
			r = b.begin()
			r.swapStyle(r.cells[0].StyleID(), 1)
			b.edge(&r)
		case mixedDone:
			return p
		}
	}
	return p
}

type mixedStop uint8

const (
	mixedRowFull mixedStop = iota
	mixedEdge              // a wide character and one simple cell is left
	mixedDone
)

// mixedMax is the number of characters of the same width after which mixed
// stops.
const mixedMax = 32

// mixedRow writes to a row. It returns the index of the next codepoint and the
// number of cells.
func (b *batch) mixedRow(r *row, cps []uint32, p int, prev *lastChar, same *int) (_, k int, _ mixedStop) {
	mask := page.MaskCellRun
	for ; p < len(cps); p++ {
		cp := cps[p]
		w, pr := props(cp)

		// Check it before the end of the row: only then a wrap is certain.
		if cp < 0x10 || w == 0 || cp == page.KittyPlaceholder {
			return p, k, mixedDone
		}
		if b.cluster && cp > 0xFF {
			var st unicode.BreakState
			if !unicode.IsGraphemeBreak(prev.props.GraphemeBreak(), pr.GraphemeBreak(), &st) {
				return p, k, mixedDone
			}
		}

		if k+w > len(r.cells) {
			if k == len(r.cells) {
				return p, k, mixedRowFull
			}
			if v := mask.Pattern(r.cells[k]); v != 0 && v != r.simple() {
				return p, k, mixedDone
			}
			return p, k, mixedEdge
		}

		// The cells can have any style, but otherwise they must be simple.
		cells := r.cells[k : k+w]
		for _, c := range cells {
			var plain page.Cell
			plain.SetStyleID(c.StyleID())
			if mask.Pattern(c) != plain {
				return p, k, mixedDone
			}
		}
		for _, c := range cells {
			r.swapStyle(c.StyleID(), 1)
		}
		if w == 1 {
			cells[0] = r.template | page.NewCell(cp)
		} else {
			storeWide(cells, cp, r.template)
		}
		k += w

		if w == prev.width {
			*same++
		} else {
			*same = 0
		}
		*prev = lastChar{w, pr}
		if *same >= mixedMax {
			return p + 1, k, mixedDone
		}
	}
	return p, k, mixedDone
}

// Print prints a codepoint, which must not be a C0 control character.
func (t *Terminal) Print(c uint32) error {
	if t.StatusDisplay != ansi.StatusDisplayMain {
		return nil
	}
	s := t.Screen()
	cur := &s.Cursor
	defer func() { t.Screen().AssertIntegrity() }()

	// A single shift is for this character, even if it attaches to another one.
	slot := s.Charset.GL
	if s.Charset.HasSingleShift {
		slot = s.Charset.SingleShift
		s.Charset.HasSingleShift = false
	}
	set := s.Charset.Charsets[slot]

	if c > 255 && t.Modes.Get(mode.GraphemeCluster) && cur.X > 0 {
		if done, err := t.printCluster(c); done {
			return err
		}
	}

	width := 1
	if c > 0xFF {
		width = int(unicode.Width(c))
	}
	assert(width <= 2)
	if width == 0 {
		return t.printZeroWidth(c)
	}
	t.PreviousChar = c

	// Wrapping moves the cursor into the margins.
	right := t.right()
	wrap := func() {
		t.printWrap()
		right = t.Region.Right + 1
	}
	if cur.PendingWrap {
		if t.Modes.Get(mode.Wraparound) {
			wrap()
		} else {
			cur.PendingWrap = false // as xterm
		}
	}

	if t.Modes.Get(mode.Insert) && cur.X+width < t.Cols {
		t.InsertBlanks(width)
	}

	switch {
	case width == 1:
		t.printCell(c, page.Narrow, set)
	case right-t.Region.Left > 1:
		if cur.X == right-1 {
			// Like xterm, print nothing without wrapping.
			if !t.Modes.Get(mode.Wraparound) {
				return nil
			}
			t.writeEdge(right)
			wrap()
		}
		t.printCell(c, page.WideChar, set)
		s.CursorRight(1)
		t.writeCell(0, page.SpacerTail)
	default:
		// There is no room for a wide character.
		t.writeCell(0, page.Narrow)
	}

	if cur.X == right-1 {
		cur.PendingWrap = true
		return nil
	}
	s.CursorRight(1)
	return nil
}

// writeEdge writes the last cell before the limit, if the next character is too
// wide for it. A spacer head is only for the edge of the screen.
func (t *Terminal) writeEdge(right int) {
	if right < t.Cols {
		t.writeCell(0, page.Narrow)
		return
	}
	// A spacer head is only valid in a wrapped row.
	t.cursor().Row().SetWrap(true)
	t.writeCell(0, page.SpacerHead)
}

// printCluster adds a character to the cluster before it. done is false if it is
// not a part of it.
func (t *Terminal) printCluster(c uint32) (done bool, _ error) {
	s := t.Screen()
	cur := &s.Cursor
	right := t.right()

	// left is the distance to the cell of the cluster. With a pending wrap it
	// is the cell of the cursor. Without wrapping there is no pending wrap, and
	// the cursor can be before or after the last cell.
	left := 1
	if t.Modes.Get(mode.Wraparound) {
		if cur.PendingWrap {
			left = 0
		}
	} else if cur.X == right-1 && cur.Cell().Codepoint() != 0 {
		left = 0
	}
	if s.CursorCellLeft(left).Wide() == page.SpacerTail {
		left++
	}

	prev := s.CursorCellLeft(left)
	if prev.Codepoint() == 0 {
		return false, nil
	}

	// Characters without a width are added to cells without the mode, so there
	// can be more than one cluster in a cell.
	last := prev.Codepoint()
	var st unicode.BreakState
	if prev.HasGrapheme() {
		for _, cp := range cur.Page().LookupGrapheme(cur.Row(), cur.X-left) {
			unicode.IsGraphemeBreak(unicode.Lookup(last).GraphemeBreak(), unicode.Lookup(cp).GraphemeBreak(), &st)
			last = cp
		}
	}
	if unicode.IsGraphemeBreak(unicode.Lookup(last).GraphemeBreak(), unicode.Lookup(c).GraphemeBreak(), &st) {
		return false, nil
	}

	// x is the column of the cell in the row of the cursor.
	x := cur.X - left
	switch unicode.GraphemeWidthEffect(last, c) {
	case unicode.WidthIgnore:
		return true, nil

	case unicode.WidthWide:
		if prev.Wide() == page.WideChar {
			break
		}
		s.CursorLeft(left)
		if cur.X == right-1 {
			// Move it to the next row.
			if !t.Modes.Get(mode.Wraparound) {
				return true, nil
			}
			cp := prev.Codepoint()
			var cps []uint32
			if prev.HasGrapheme() {
				cps = append(cps, cur.Page().LookupGrapheme(cur.Row(), x)...)
			}
			t.writeEdge(right)
			t.printWrap()
			right = t.Region.Right + 1
			t.writeCell(cp, page.WideChar)
			if len(cps) > 0 {
				if err := s.SetGraphemes(cur.X, cps); err != nil {
					return true, err
				}
			}
			x = cur.X
		} else {
			prev.SetWide(page.WideChar)
		}

		s.CursorRight(1)
		t.writeCell(0, page.SpacerTail)
		if cur.X == right-1 {
			cur.PendingWrap = true
		} else {
			s.CursorRight(1)
		}

	case unicode.WidthNarrow:
		if prev.Wide() != page.WideChar {
			break
		}
		prev.SetWide(page.Narrow)
		if x < t.Cols-1 {
			cur.Page().Cell(cur.Row(), x+1).SetWide(page.Narrow)
		}
		// Usually this moves the cursor back. But after the cursor was restored
		// or the margins changed, it can be at the cell itself.
		cur.PendingWrap = false
		s.CursorHorizontalAbsolute(min(x+1, right-1))
	}

	s.CursorMarkDirty()
	return true, s.AppendGrapheme(x, c)
}

// printZeroWidth adds a character without a width to the cell before it.
func (t *Terminal) printZeroWidth(c uint32) error {
	if t.Modes.Get(mode.GraphemeCluster) {
		return nil
	}
	s := t.Screen()
	left := 1
	if t.Modes.Get(mode.Wraparound) && s.Cursor.PendingWrap {
		left = 0
	}
	if s.Cursor.X == 0 && left == 1 {
		return nil
	}
	if s.CursorCellLeft(left).Wide() == page.SpacerTail {
		left++
	}
	prev := s.CursorCellLeft(left)
	if !prev.HasText() {
		return nil
	}
	if (c == 0xFE0F || c == 0xFE0E) &&
		unicode.Lookup(prev.Codepoint()).GraphemeBreak() != unicode.ExtendedPictographic {
		return nil
	}
	return s.AppendGrapheme(s.Cursor.X-left, c)
}

// printCell writes a character of a character set to the cell of the cursor.
func (t *Terminal) printCell(c uint32, w page.Wide, set charset.Charset) {
	// Like xterm, characters above 255 are not mapped.
	if set != charset.UTF8 && set != charset.ASCII && c <= 0xFF {
		c = uint32(set.Table()[c])
	}
	t.writeCell(c, w)
}

// writeCell writes the cell of the cursor.
func (t *Terminal) writeCell(c uint32, w page.Wide) {
	s := t.Screen()
	cur := &s.Cursor
	defer s.AssertIntegrity()

	pg := cur.Page()
	row := pg.Row(cur.Pin.Y)
	row.MarkWritten()
	cell := pg.Cell(row, cur.X)

	// Characters must not be split.
	if cell.Wide() != w {
		switch cell.Wide() {
		case page.WideChar:
			if cur.X >= t.Cols-1 {
				break
			}
			s.ClearCells(pg, row, cur.X+1, cur.X+2)
			t.clearSpacerHead()
		case page.SpacerTail:
			assert(cur.X > 0)
			cell.SetWide(page.Narrow) // so that integrity checks pass
			s.ClearCells(pg, row, cur.X-1, cur.X)
			t.clearSpacerHead()
		}
	}

	if cell.HasGrapheme() {
		pg.ClearGrapheme(row, cur.X)
		pg.UpdateRowGraphemeFlag(row)
	}

	old, linked := cell.StyleID(), cell.Hyperlink()
	if old != cur.StyleID && old != 0 {
		assert(row.Styled())
		pg.Styles.Release(old)
	}
	n := page.NewCell(c)
	n.SetStyleID(cur.StyleID)
	n.SetWide(w)
	n.SetProtected(cur.Protected)
	n.SetSemanticContent(cur.SemanticContent)
	*cell = n
	if old != cur.StyleID && cur.StyleID != 0 {
		pg.Styles.Use(cur.StyleID)
		row.SetStyled(true)
	}

	if c == page.KittyPlaceholder {
		row.SetKittyVirtualPlaceholder(true)
	}

	// Setting a link also removes the old one.
	if cur.HyperlinkID > 0 {
		if err := s.CursorSetHyperlink(); err != nil {
			// The page can have been replaced.
			assert(!cur.Cell().Hyperlink())
		}
	} else if linked {
		pg.ClearHyperlink(row, cur.X)
		pg.UpdateRowHyperlinkFlag(row)
	}
}

// clearSpacerHead removes the spacer head in the row before, if the wide
// character at the start of the row of the cursor is overwritten.
func (t *Terminal) clearSpacerHead() {
	s := t.Screen()
	if s.Cursor.Y > 0 && s.Cursor.X <= 1 {
		if c := s.CursorCellEndOfPrev(); c.Wide() == page.SpacerHead {
			c.SetWide(page.Narrow)
		}
	}
}

// printWrap moves the cursor to the next row.
func (t *Terminal) printWrap() {
	s := t.Screen()
	cur := &s.Cursor

	// Only at the edge of the screen, and not at the right margin.
	wrap := cur.X == t.Cols-1
	if wrap {
		cur.Row().SetWrap(true)
	}

	// The prompt continues in the next row.
	content, clearEOL := cur.SemanticContent, cur.SemanticContentClearEOL
	t.Index()
	s.CursorHorizontalAbsolute(t.Region.Left)
	cur.SemanticContent, cur.SemanticContentClearEOL = content, clearEOL
	if content == page.SemanticPromptContent {
		cur.Row().SetSemanticPrompt(page.PromptContinuation)
	}
	if wrap {
		cur.Row().SetWrapContinuation(true)
	}
	s.AssertIntegrity()
}
