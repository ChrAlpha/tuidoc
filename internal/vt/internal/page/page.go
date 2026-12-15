// Ported from Ghostty src/terminal/page.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

// Package page has the memory of a section of the screen: rows and cells, and
// the styles, graphemes, and hyperlinks they refer to.
package page

import (
	"errors"
	"math"
)

// SlowChecks enables checks of the integrity of a page after every change. It
// is set by tests and must not be changed while pages are in use.
var SlowChecks = false

// KittyPlaceholder is the codepoint of the virtual placeholders of the Kitty
// graphics protocol.
const KittyPlaceholder = 0x10EEEE

// Errors of changes of a page. The page has to be replaced by one with more
// capacity in the part the error names, or rebuilt with the same capacity if
// it needs a rehash.
var (
	ErrStyleSetOutOfMemory      = errors.New("page: style set is full")
	ErrStyleSetNeedsRehash      = errors.New("page: style set needs rehash")
	ErrStringAllocOutOfMemory   = errors.New("page: strings are full")
	ErrHyperlinkSetOutOfMemory  = errors.New("page: hyperlink set is full")
	ErrHyperlinkSetNeedsRehash  = errors.New("page: hyperlink set needs rehash")
	ErrHyperlinkMapOutOfMemory  = errors.New("page: hyperlink map is full")
	ErrGraphemeMapOutOfMemory   = errors.New("page: grapheme map is full")
	ErrGraphemeAllocOutOfMemory = errors.New("page: graphemes are full")
)

// Page is a section of a screen. It has a fixed capacity.
//
// No part of it contains pointers, so that the garbage collector does not scan
// the cells.
type Page struct {
	// rows are in order, from top to bottom.
	rows []Row

	// cells are not in the order of the rows: a row has the index of its first
	// cell.
	cells []Cell

	// Dirty is set by operations that make all rows dirty. If it is not set,
	// there may still be dirty rows.
	Dirty bool

	// Size can be smaller than the capacity.
	Size Size

	// Styles are the styles in use.
	Styles StyleSet

	// Hyperlinks are the hyperlinks in use.
	Hyperlinks HyperlinkSet

	strings      chunkAlloc[byte]
	graphemes    chunkAlloc[uint32]
	graphemeMap  hashMap[span]        // by index of the cell
	hyperlinkMap hashMap[HyperlinkID] // by index of the cell

	capacity    Capacity
	totalSize   int
	pauseChecks int
}

// New returns a page with the size of its capacity, which must have at least
// one row.
func New(c Capacity) *Page {
	p := new(Page)
	p.init(c)
	return p
}

// Recycle makes the page equal to a new one with another capacity. It keeps
// the memory that is large enough, so this is cheaper than New if the pages
// are similar.
func (p *Page) Recycle(c Capacity) { p.init(c) }

func (p *Page) init(c Capacity) {
	assert(c.Rows > 0)
	l := NewLayout(c)
	*p = Page{
		rows:         zeroed(p.rows, int(c.Rows)),
		cells:        zeroed(p.cells, int(c.Cols)*int(c.Rows)),
		Styles:       StyleSet{recycleSet(p.Styles.Set, l.meta.styles)},
		Hyperlinks:   recycleSet(p.Hyperlinks, l.meta.hyperlinkSet),
		strings:      recycleChunkAlloc(p.strings, l.meta.stringAlloc, stringChunk),
		graphemes:    recycleChunkAlloc(p.graphemes, l.meta.graphemeAlloc, graphemeChunkLen),
		graphemeMap:  recycleHashMap(p.graphemeMap, l.meta.graphemeMap),
		hyperlinkMap: recycleHashMap(p.hyperlinkMap, l.meta.hyperlinkMap),
		Size:         Size{c.Cols, c.Rows},
		capacity:     c,
		totalSize:    l.TotalSize,
	}
	p.initRows()
}

func (p *Page) initRows() {
	for y := range p.rows {
		p.rows[y] = Row(y * int(p.capacity.Cols))
	}
}

// Reinit resets the page to the state after New.
func (p *Page) Reinit() { p.init(p.capacity) }

// Capacity returns the capacity.
func (p *Page) Capacity() Capacity { return p.capacity }

// TotalSize returns the memory of the page in bytes, see [Layout].
func (p *Page) TotalSize() int { return p.totalSize }

// Clone returns a copy.
func (p *Page) Clone() *Page {
	c := *p
	c.rows = append([]Row(nil), p.rows...)
	c.cells = append([]Cell(nil), p.cells...)
	c.Styles = StyleSet{p.Styles.clone()}
	c.Hyperlinks = p.Hyperlinks.clone()
	c.strings = p.strings.clone()
	c.graphemes = p.graphemes.clone()
	c.graphemeMap = p.graphemeMap.clone()
	c.hyperlinkMap = p.hyperlinkMap.clone()
	return &c
}

// Row returns a row.
func (p *Page) Row(y int) *Row {
	assert(y < int(p.Size.Rows))
	return &p.rows[y]
}

// Rows returns all rows.
func (p *Page) Rows() []Row { return p.rows[:p.Size.Rows] }

// Cells returns the cells of a row.
func (p *Page) Cells(row *Row) []Cell {
	start := int(row.cells())
	return p.cells[start : start+int(p.Size.Cols) : start+int(p.Size.Cols)]
}

// Cell returns a cell of a row.
func (p *Page) Cell(row *Row, x int) *Cell {
	assert(x < int(p.Size.Cols))
	return &p.cells[int(row.cells())+x]
}

// RowAndCell returns a row and a cell of it.
func (p *Page) RowAndCell(x, y int) (*Row, *Cell) {
	row := p.Row(y)
	return row, p.Cell(row, x)
}

// PauseIntegrityChecks pauses the checks for operations that leave the page
// inconsistent until they end. Calls can be nested.
func (p *Page) PauseIntegrityChecks(v bool) {
	if v {
		p.pauseChecks++
	} else {
		p.pauseChecks--
	}
}

// AssertIntegrity panics if SlowChecks is set and the page is inconsistent.
func (p *Page) AssertIntegrity() {
	if SlowChecks {
		if err := p.VerifyIntegrity(); err != nil {
			panic(err)
		}
	}
}

// Errors of [Page.VerifyIntegrity].
var (
	ErrZeroRowCount              = errors.New("page: zero row count")
	ErrZeroColCount              = errors.New("page: zero column count")
	ErrUnmarkedGraphemeRow       = errors.New("page: grapheme data but row not marked")
	ErrMissingGraphemeData       = errors.New("page: grapheme data missing")
	ErrInvalidGraphemeCount      = errors.New("page: grapheme count mismatch")
	ErrUnmarkedGraphemeCell      = errors.New("page: cell not marked as grapheme")
	ErrUnmarkedStyleRow          = errors.New("page: row not marked as styled")
	ErrMismatchedStyleRef        = errors.New("page: style reference count mismatch")
	ErrMissingHyperlinkData      = errors.New("page: hyperlink data missing")
	ErrMismatchedHyperlinkRef    = errors.New("page: hyperlink reference count mismatch")
	ErrUnmarkedHyperlinkCell     = errors.New("page: cell not marked as hyperlink")
	ErrUnmarkedHyperlinkRow      = errors.New("page: row not marked as hyperlink")
	ErrInvalidSpacerTailLocation = errors.New("page: invalid spacer tail location")
	ErrInvalidSpacerHeadLocation = errors.New("page: invalid spacer head location")
	ErrUnwrappedSpacerHead       = errors.New("page: spacer head not wrapped")
	ErrBlankRowHasContent        = errors.New("page: blank row has content")
)

// VerifyIntegrity checks that the page is consistent. It is slow.
//
// Reference counts and graphemes may be higher than what is seen, because some
// fast paths trim rows without clearing data.
func (p *Page) VerifyIntegrity() error {
	if p.pauseChecks > 0 {
		return nil
	}
	if p.Size.Rows == 0 {
		return ErrZeroRowCount
	}
	if p.Size.Cols == 0 {
		return ErrZeroColCount
	}

	graphemesSeen := 0
	stylesSeen := map[StyleID]int{}
	hyperlinksSeen := map[HyperlinkID]int{}

	for y := range p.Rows() {
		row := &p.rows[y]
		cells := p.Cells(row)
		graphemesStart := graphemesSeen

		if row.Blank() {
			if row.ManagedMemory() {
				return ErrBlankRowHasContent
			}
			for _, c := range cells {
				if !c.IsZero() {
					return ErrBlankRowHasContent
				}
			}
		}

		// Most rows are plain, and then there is nothing to check.
		var or Cell
		for _, c := range cells {
			or |= c
		}
		const special = cellTagMask | cellStyleMask | cellWideMask | cellHyperlinkBit
		if or&special == 0 && p.graphemeMap.count() == 0 && p.hyperlinkMap.count() == 0 {
			continue
		}

		for x, cell := range cells {
			idx := row.cells() + uint32(x)
			if cell.HasGrapheme() {
				if p.graphemeMap.get(idx) == nil {
					return ErrMissingGraphemeData
				}
				graphemesSeen++
			} else if p.graphemeMap.get(idx) != nil {
				return ErrUnmarkedGraphemeCell
			}

			if id := cell.StyleID(); id != 0 {
				p.Styles.Get(id)
				if !row.Styled() {
					return ErrUnmarkedStyleRow
				}
				stylesSeen[id]++
			}

			link := p.hyperlinkMap.get(idx)
			if cell.Hyperlink() {
				if link == nil {
					return ErrMissingHyperlinkData
				}
				if !row.Hyperlink() {
					return ErrUnmarkedHyperlinkRow
				}
				hyperlinksSeen[*link]++
				p.Hyperlinks.Get(*link)
			} else if link != nil {
				return ErrUnmarkedHyperlinkCell
			}

			switch cell.Wide() {
			case SpacerTail:
				if x == 0 || cells[x-1].Wide() != WideChar {
					return ErrInvalidSpacerTailLocation
				}
			case SpacerHead:
				if x != len(cells)-1 {
					return ErrInvalidSpacerHeadLocation
				}
				if !row.Wrap() {
					return ErrUnwrappedSpacerHead
				}
			}
		}

		if graphemesSeen > graphemesStart && !row.Grapheme() {
			return ErrUnmarkedGraphemeRow
		}
	}

	if graphemesSeen > p.GraphemeCount() {
		return ErrInvalidGraphemeCount
	}
	for id, n := range stylesSeen {
		if int(p.Styles.RefCount(id)) < n {
			return ErrMismatchedStyleRef
		}
	}
	for id, n := range hyperlinksSeen {
		if int(p.Hyperlinks.RefCount(id)) < n {
			return ErrMismatchedHyperlinkRef
		}
	}
	return nil
}

// ExactRowCapacity returns the capacity that is needed to store the rows from
// yStart to yEnd, which must be at least one.
func (p *Page) ExactRowCapacity(yStart, yEnd int) Capacity {
	assert(yStart < yEnd)
	assert(yEnd <= int(p.Size.Rows))

	var ids idSet
	graphemeBytes, stringBytes, hyperlinkCells := 0, 0, 0

	rows := p.rows[yStart:yEnd]
	for y := range rows {
		row := &rows[y]
		for x, cell := range p.Cells(row) {
			if id := cell.StyleID(); id != 0 {
				ids.add(id)
			}
			if cell.HasGrapheme() {
				if s := p.graphemeMap.get(row.cells() + uint32(x)); s != nil {
					graphemeBytes += bytesRequired(int(s.n), 4, graphemeChunk)
				}
			}
		}
	}
	styles := setCapacityForCount(ids.n)

	ids = idSet{}
	for y := range rows {
		row := &rows[y]
		for x, cell := range p.Cells(row) {
			if !cell.Hyperlink() {
				continue
			}
			hyperlinkCells++
			id := p.hyperlinkMap.get(row.cells() + uint32(x))
			if id == nil || !ids.add(*id) {
				continue
			}
			e := p.Hyperlinks.Get(*id)
			stringBytes += bytesRequired(int(e.uri.n), 1, stringChunk)
			if e.explicit {
				stringBytes += bytesRequired(int(e.id.n), 1, stringChunk)
			}
		}
	}
	hyperlinkBytes := HyperlinkBytesForCount(ids.n)

	// Everything is at most the capacity of this page, except that a map can
	// hold more linked cells than its field says. The rounding gives the
	// resulting map room for what is clamped away here.
	assert(styles <= math.MaxUint16 && hyperlinkBytes <= math.MaxUint16)
	return Capacity{
		Cols:           p.Size.Cols,
		Rows:           uint16(yEnd - yStart),
		Styles:         uint16(styles),
		HyperlinkBytes: uint16(hyperlinkBytes),
		HyperlinkCells: uint16(min(hyperlinkCells, math.MaxUint16)),
		GraphemeBytes:  uint32(graphemeBytes),
		StringBytes:    uint32(stringBytes),
	}
}

type idSet struct {
	bits [1 << 10]uint64
	n    int
}

// add reports whether the ID was not in the set.
func (s *idSet) add(id uint16) bool {
	bit := uint64(1) << (id % 64)
	if s.bits[id/64]&bit != 0 {
		return false
	}
	s.bits[id/64] |= bit
	s.n++
	return true
}

// CloneFrom copies the rows from yStart to yEnd of another page to the start
// of this one. They must fit. Columns that do not fit are cut off.
func (p *Page) CloneFrom(other *Page, yStart, yEnd int) error {
	assert(yStart <= yEnd)
	assert(yEnd <= int(other.Size.Rows))
	assert(yEnd-yStart <= int(p.Size.Rows))

	p.PauseIntegrityChecks(true)
	for i := range yEnd - yStart {
		if err := p.CloneRowFrom(other, &p.rows[i], &other.rows[yStart+i]); err != nil {
			p.PauseIntegrityChecks(false)
			return err
		}
	}
	p.PauseIntegrityChecks(false)
	p.AssertIntegrity()
	return nil
}

// CloneRowFrom copies a row of another page.
func (p *Page) CloneRowFrom(other *Page, dst, src *Row) error {
	return p.ClonePartialRowFrom(other, dst, src, 0, int(p.Size.Cols))
}

// ClonePartialRowFrom copies the cells from xStart to xEnd of a row of another
// page, which may be the same page.
func (p *Page) ClonePartialRowFrom(other *Page, dst, src *Row, xStart, xEnd int) error {
	p.PauseIntegrityChecks(true)
	defer func() {
		p.PauseIntegrityChecks(false)
		p.AssertIntegrity()
	}()

	xEnd = min(xEnd, int(p.Size.Cols), int(other.Size.Cols))
	assert(xStart <= xEnd)
	otherCells := other.Cells(src)[xStart:xEnd]
	cells := p.Cells(dst)[xStart:xEnd]

	if dst.ManagedMemory() {
		p.ClearCells(dst, xStart, xEnd, 0)
	}

	// Copy the metadata, but keep our cells.
	row := *src
	if xEnd-xStart < int(p.Size.Cols) {
		const keep = rowWrapBit | rowWrapContinuationBit | rowManagedMask
		row = row&^keep | *dst&keep

		// Blank only if both parts are.
		row.SetBlank(dst.Blank() && src.Blank())
		row.SetDirty(src.Dirty() || dst.Dirty())

		// This may overestimate, which is not a problem.
		row.SetKittyVirtualPlaceholder(dst.KittyVirtualPlaceholder() || src.KittyVirtualPlaceholder())
		row.SetSemanticPrompt(dst.SemanticPrompt().Combine(src.SemanticPrompt()))
	}
	*dst = row&^rowCellsMask | *dst&rowCellsMask

	if !src.ManagedMemory() {
		if SlowChecks {
			for _, c := range otherCells {
				assert(!c.HasGrapheme())
				assert(!c.Hyperlink())
				assert(c.StyleID() == 0)
			}
		}
		copy(cells, otherCells)
	} else {
		for i, c := range otherCells {
			if err := p.cloneCell(other, dst, &cells[i], c,
				dst.cells()+uint32(xStart+i), src.cells()+uint32(xStart+i)); err != nil {
				return err
			}
		}
	}

	// If the number of columns grows, the spacer head is not at the end.
	if p.Size.Cols > other.Size.Cols {
		last := &cells[other.Size.Cols-1]
		if last.Wide() == SpacerHead {
			last.SetWide(Narrow)
		}
	}
	return nil
}

// cloneCell copies a cell with its managed memory.
func (p *Page) cloneCell(other *Page, row *Row, dst *Cell, src Cell, dstIdx, srcIdx uint32) error {
	*dst = src

	// Reset the markers of managed memory, so that the page is consistent if
	// this returns an error.
	dst.SetHyperlink(false)
	dst.SetStyleID(0)
	if dst.HasGrapheme() {
		dst.SetContentTag(ContentCodepoint)
	}

	if src.HasGrapheme() {
		cps := other.graphemes.slice(*other.graphemeMap.get(srcIdx))
		if err := p.setGraphemes(row, dst, dstIdx, cps); err != nil {
			return err
		}
	}

	if src.Hyperlink() {
		id := *other.hyperlinkMap.get(srcIdx)
		if other == p {
			p.Hyperlinks.Use(id)
		} else {
			var err error
			if id, err = p.cloneHyperlink(other, id); err != nil {
				return err
			}
		}
		if err := p.setHyperlink(row, dst, dstIdx, id); err != nil {
			return err
		}
	}

	if id := src.StyleID(); id != 0 {
		row.SetStyled(true)
		if other == p {
			dst.SetStyleID(id)
			p.Styles.Use(id)
		} else {
			id, err := p.Styles.AddWithID(*other.Styles.Get(id), id)
			switch err {
			case nil:
			case ErrNeedsRehash:
				return ErrStyleSetNeedsRehash
			default:
				return ErrStyleSetOutOfMemory
			}
			dst.SetStyleID(id)
		}
	}

	if src.Codepoint() == KittyPlaceholder {
		row.SetKittyVirtualPlaceholder(true)
	}
	return nil
}

// cloneHyperlink adds a hyperlink of another page and takes a reference. It
// also makes sure that there is room for a cell.
func (p *Page) cloneHyperlink(other *Page, id HyperlinkID) (HyperlinkID, error) {
	if p.HyperlinkCount() >= p.HyperlinkCapacity() {
		return 0, ErrHyperlinkMapOutOfMemory
	}

	link := *other.Hyperlinks.Get(id)
	if existing := p.Hyperlinks.lookup(link, hyperlinkContext{page: p, src: other}); existing != 0 {
		p.Hyperlinks.Use(existing)
		return existing, nil
	}

	dup, ok := link.dupe(other, p)
	if !ok {
		return 0, ErrStringAllocOutOfMemory
	}

	// Prefer the same ID.
	id, err := p.Hyperlinks.addWithID(dup, id, p.hyperlinkContext())
	switch err {
	case nil:
		return id, nil
	case ErrNeedsRehash:
		return 0, ErrHyperlinkSetNeedsRehash
	}
	return 0, ErrHyperlinkSetOutOfMemory
}

// HyperlinkStringsFit reports whether the strings of a hyperlink of another
// page can be copied to this one. The URI and the ID are allocated separately,
// so this can be false even if there is room for their total.
func (p *Page) HyperlinkStringsFit(other *Page, id HyperlinkID) bool {
	e := other.Hyperlinks.Get(id)
	uri, ok := p.strings.alloc(int(e.uri.n))
	if !ok {
		return false
	}
	defer p.strings.free(uri)
	if e.explicit {
		s, ok := p.strings.alloc(int(e.id.n))
		if !ok {
			return false
		}
		p.strings.free(s)
	}
	return true
}

// AddHyperlinkFrom copies a hyperlink of another page and takes a reference.
// Unlike when cells are copied, this needs room for the strings even if the
// hyperlink is already present.
func (p *Page) AddHyperlinkFrom(other *Page, id HyperlinkID) (HyperlinkID, error) {
	dup, ok := other.Hyperlinks.Get(id).dupe(other, p)
	if !ok {
		return 0, ErrStringAllocOutOfMemory
	}
	added, err := p.Hyperlinks.addWithID(dup, id, p.hyperlinkContext())
	switch err {
	case nil:
		return added, nil
	case ErrNeedsRehash:
		err = ErrHyperlinkSetNeedsRehash
	default:
		err = ErrHyperlinkSetOutOfMemory
	}
	dup.free(p)
	return 0, err
}

// GraphemesFit reports whether there is room for the n codepoints after the
// first of a cell, not counting the entry of the cell.
func (p *Page) GraphemesFit(n int) bool {
	s, ok := p.graphemes.alloc(n)
	if ok {
		p.graphemes.free(s)
	}
	return ok
}

func (p *Page) hyperlinkContext() hyperlinkContext { return hyperlinkContext{page: p, src: p} }

// MoveCells moves n cells from one row to another. The source is cleared.
func (p *Page) MoveCells(src *Row, srcLeft int, dst *Row, dstLeft, n int) {
	defer p.AssertIntegrity()

	srcCells := p.Cells(src)[srcLeft : srcLeft+n]
	dstCells := p.Cells(dst)[dstLeft : dstLeft+n]

	p.ClearCells(dst, dstLeft, dstLeft+n, 0)

	// The source may have content.
	dst.SetBlank(false)

	// A partial move keeps the other cells, so the mark must cover both.
	if n == int(p.Size.Cols) {
		dst.SetSemanticPrompt(src.SemanticPrompt())
	} else {
		dst.SetSemanticPrompt(dst.SemanticPrompt().Combine(src.SemanticPrompt()))
	}

	// Styles are by ID, so a copy keeps the reference counts. Graphemes and
	// hyperlinks are by cell.
	if !src.Grapheme() && !src.Hyperlink() && !src.KittyVirtualPlaceholder() {
		copy(dstCells, srcCells)
	} else {
		for i := range srcCells {
			s, d := &srcCells[i], &dstCells[i]
			sIdx := src.cells() + uint32(srcLeft+i)
			dIdx := dst.cells() + uint32(dstLeft+i)
			*d = *s
			if s.HasGrapheme() {
				p.moveGrapheme(sIdx, dIdx)
				s.SetContentTag(ContentCodepoint)
				dst.SetGrapheme(true)
			}
			if s.Hyperlink() {
				p.moveHyperlink(sIdx, dIdx)
				dst.SetHyperlink(true)
			}
			if s.Codepoint() == KittyPlaceholder {
				dst.SetKittyVirtualPlaceholder(true)
			}
		}
	}

	if !dst.Styled() {
		for _, c := range dstCells {
			if c.HasStyling() {
				dst.SetStyled(true)
				break
			}
		}
	}

	// The content was moved, so it must not be released.
	clear(srcCells)
	if n == int(p.Size.Cols) {
		src.SetGrapheme(false)
		src.SetHyperlink(false)
		src.SetStyled(false)
		src.SetKittyVirtualPlaceholder(false)
	}
}

// SwapCells swaps two cells of a row.
func (p *Page) SwapCells(row *Row, src, dst int) {
	defer p.AssertIntegrity()

	s, d := p.Cell(row, src), p.Cell(row, dst)
	sIdx, dIdx := row.cells()+uint32(src), row.cells()+uint32(dst)

	switch {
	case s.HasGrapheme() && d.HasGrapheme():
		a, b := p.graphemeMap.get(sIdx), p.graphemeMap.get(dIdx)
		*a, *b = *b, *a
	case s.HasGrapheme():
		p.moveGrapheme(sIdx, dIdx)
	case d.HasGrapheme():
		p.moveGrapheme(dIdx, sIdx)
	}

	switch {
	case s.Hyperlink() && d.Hyperlink():
		a, b := p.hyperlinkMap.get(sIdx), p.hyperlinkMap.get(dIdx)
		*a, *b = *b, *a
	case s.Hyperlink():
		p.moveHyperlink(sIdx, dIdx)
	case d.Hyperlink():
		p.moveHyperlink(dIdx, sIdx)
	}

	// The reference counts and flags of the row stay the same.
	*s, *d = *d, *s
}

// ClearCells sets the cells from left to end to blank, and releases their
// graphemes, hyperlinks, and styles. If the style is still needed, the caller
// has to hold a reference.
//
// It sets the blank flag of the row for a full row and a zero blank cell. A
// blank cell that is not zero clears it.
func (p *Page) ClearCells(row *Row, left, end int, blank Cell) {
	assert(left <= end && end <= int(p.Size.Cols))
	if left == end || blank.IsZero() && row.Blank() {
		return
	}

	p.PauseIntegrityChecks(true)
	defer func() {
		p.PauseIntegrityChecks(false)
		p.AssertIntegrity()
	}()

	cells := p.Cells(row)[left:end]
	full := len(cells) == int(p.Size.Cols)
	if row.ManagedMemory() {
		p.releaseCells(row, left, cells, full)
	}
	if full {
		row.SetKittyVirtualPlaceholder(false)
	}

	for i := range cells {
		cells[i] = blank
	}

	if full {
		row.SetBlank(blank.IsZero())
	} else if !blank.IsZero() {
		row.SetBlank(false)
	}
}

// releaseCells releases the managed memory of cells and updates the flags of
// the row.
func (p *Page) releaseCells(row *Row, left int, cells []Cell, full bool) {
	start := row.cells() + uint32(left)
	if row.Grapheme() {
		for i := range cells {
			if cells[i].HasGrapheme() {
				p.clearGrapheme(&cells[i], start+uint32(i))
			}
		}
		if full {
			row.SetGrapheme(false)
		} else {
			p.UpdateRowGraphemeFlag(row)
		}
	}

	if row.Hyperlink() {
		for i := range cells {
			if cells[i].Hyperlink() {
				p.clearHyperlink(&cells[i], start+uint32(i))
			}
		}
		if full {
			row.SetHyperlink(false)
		} else {
			p.UpdateRowHyperlinkFlag(row)
		}
	}

	if row.Styled() {
		// Styled cells come in runs with the same style.
		released := false
		for i := 0; i < len(cells); {
			id := cells[i].StyleID()
			j := MaskCellStyle.EqlEnd(cells, i+1, MaskCellStyle.Pattern(cells[i]))
			if id != 0 {
				p.Styles.ReleaseMultiple(id, uint16(j-i))
				released = true
			}
			i = j
		}

		// The cells keep their style IDs until they are filled, so a scan
		// would find the ones that were released. A later clear of unstyled
		// cells clears the flag.
		if full {
			row.SetStyled(false)
		} else if !released {
			p.UpdateRowStyledFlag(row)
		}
	}
}

// ResetRow resets a row as if it was never used. This must be used instead of
// ClearCells if the row is reused.
func (p *Page) ResetRow(row *Row) {
	p.ClearCells(row, 0, int(p.Size.Cols), 0)
	row.Reset()
	row.SetBlank(true)
}

// LookupHyperlink returns the hyperlink of a cell.
func (p *Page) LookupHyperlink(row *Row, x int) (_ HyperlinkID, ok bool) {
	id := p.hyperlinkMap.get(row.cells() + uint32(x))
	if id == nil {
		return 0, false
	}
	return *id, true
}

// Hyperlink returns a hyperlink, which must be alive.
func (p *Page) Hyperlink(id HyperlinkID) Hyperlink {
	e := p.Hyperlinks.Get(id)
	return Hyperlink{
		Explicit: e.explicit,
		ID:       string(p.strings.slice(e.id)),
		Implicit: e.implicit,
		URI:      string(p.strings.slice(e.uri)),
	}
}

// ClearHyperlink removes the hyperlink of a cell. Call UpdateRowHyperlinkFlag
// after clearing all hyperlinks in a row.
func (p *Page) ClearHyperlink(row *Row, x int) {
	p.clearHyperlink(p.Cell(row, x), row.cells()+uint32(x))
}

func (p *Page) clearHyperlink(cell *Cell, idx uint32) {
	defer p.AssertIntegrity()
	id, ok := p.hyperlinkMap.take(idx)
	if !ok {
		return
	}
	p.Hyperlinks.Release(id)
	cell.SetHyperlink(false)
}

// UpdateRowHyperlinkFlag clears the flag of the row if there are no
// hyperlinks.
func (p *Page) UpdateRowHyperlinkFlag(row *Row) {
	for _, c := range p.Cells(row) {
		if c.Hyperlink() {
			return
		}
	}
	row.SetHyperlink(false)
}

func (p *Page) addString(b []byte) (span, bool) {
	s, ok := p.strings.alloc(len(b))
	if ok {
		copy(p.strings.slice(s), b)
	}
	return s, ok
}

// StringFits reports whether there is room for a string of n bytes.
func (p *Page) StringFits(n int) bool {
	s, ok := p.strings.alloc(n)
	if ok {
		p.strings.free(s)
	}
	return ok
}

// InsertHyperlink adds a hyperlink and takes a reference. The strings must not
// be empty.
func (p *Page) InsertHyperlink(link Hyperlink) (HyperlinkID, error) {
	var ok bool
	e := HyperlinkEntry{explicit: link.Explicit, implicit: link.Implicit}
	if e.uri, ok = p.addString([]byte(link.URI)); !ok {
		return 0, ErrStringAllocOutOfMemory
	}
	if link.Explicit {
		e.implicit = 0
		if e.id, ok = p.addString([]byte(link.ID)); !ok {
			p.strings.free(e.uri)
			return 0, ErrStringAllocOutOfMemory
		}
	}

	id, err := p.Hyperlinks.add(e, p.hyperlinkContext())
	switch err {
	case nil:
		return id, nil
	case ErrNeedsRehash:
		err = ErrHyperlinkSetNeedsRehash
	default:
		err = ErrHyperlinkSetOutOfMemory
	}
	e.free(p)
	return 0, err
}

// SetHyperlink sets the hyperlink of a cell and releases the previous one. It
// does not take a reference.
func (p *Page) SetHyperlink(row *Row, x int, id HyperlinkID) error {
	return p.setHyperlink(row, p.Cell(row, x), row.cells()+uint32(x), id)
}

func (p *Page) setHyperlink(row *Row, cell *Cell, idx uint32, id HyperlinkID) error {
	defer p.AssertIntegrity()

	v, found := p.hyperlinkMap.getOrPut(idx)
	if v == nil {
		return ErrHyperlinkMapOutOfMemory
	}
	if found {
		// Also if it is the same one, because the caller does not know and
		// has taken a reference.
		p.Hyperlinks.Release(*v)
		if *v == id {
			// The flag of the cell can be unset, but not the one of the row:
			// printing clears the flag of the cell before writing it again.
			assert(row.Hyperlink())
			cell.SetHyperlink(true)
			return nil
		}
	}
	*v = id
	cell.SetHyperlink(true)
	row.SetHyperlink(true)
	return nil
}

// HyperlinkCellsFree returns the number of cells that can still get a
// hyperlink.
func (p *Page) HyperlinkCellsFree() int {
	return p.HyperlinkCapacity() - p.HyperlinkCount()
}

// SetHyperlinkRun sets the hyperlink of the cells from left to end and takes a
// reference for each. The cells must have their hyperlink flag set and no
// hyperlink, and there must be room for them.
func (p *Page) SetHyperlinkRun(row *Row, left, end int, id HyperlinkID) {
	defer p.AssertIntegrity()
	assert(end-left <= p.HyperlinkCellsFree())
	for x := left; x < end; x++ {
		p.hyperlinkMap.putNewAssumeCapacity(row.cells()+uint32(x), id)
	}
	row.SetHyperlink(true)
	p.Hyperlinks.UseMultiple(id, uint16(end-left))
}

// moveHyperlink moves the entry of a cell and does not change the flags.
func (p *Page) moveHyperlink(src, dst uint32) {
	id, ok := p.hyperlinkMap.take(src)
	assert(ok)
	p.hyperlinkMap.putNewAssumeCapacity(dst, id)
}

// HyperlinkCount returns the number of cells with a hyperlink.
func (p *Page) HyperlinkCount() int { return int(p.hyperlinkMap.count()) }

// HyperlinkCapacity returns the number of cells that can have a hyperlink.
func (p *Page) HyperlinkCapacity() int { return int(p.hyperlinkMap.maxLoad) }

// SetGraphemes sets the codepoints after the first of a cell that has only
// one. Codepoints beyond GraphemeMaxLen are ignored.
func (p *Page) SetGraphemes(row *Row, x int, cps []uint32) error {
	return p.setGraphemes(row, p.Cell(row, x), row.cells()+uint32(x), cps)
}

func (p *Page) setGraphemes(row *Row, cell *Cell, idx uint32, cps []uint32) error {
	defer p.AssertIntegrity()

	assert(cell.Codepoint() > 0)
	assert(cell.ContentTag() == ContentCodepoint)

	cps = cps[:min(len(cps), GraphemeMaxLen)]
	s, ok := p.graphemes.alloc(len(cps))
	if !ok {
		return ErrGraphemeAllocOutOfMemory
	}
	copy(p.graphemes.slice(s), cps)
	if !p.graphemeMap.putNew(idx, s) {
		p.graphemes.free(s)
		return ErrGraphemeMapOutOfMemory
	}
	cell.SetContentTag(ContentGrapheme)
	row.SetGrapheme(true)
	return nil
}

// AppendGrapheme appends a codepoint to a cell. Once the cell has
// GraphemeMaxLen of them, more are ignored.
//
// It returns [ErrOutOfMemory] if there is no room.
func (p *Page) AppendGrapheme(row *Row, x int, cp uint32) error {
	defer p.AssertIntegrity()

	cell := p.Cell(row, x)
	idx := row.cells() + uint32(x)
	if SlowChecks {
		assert(cell.Codepoint() != 0)
	}

	if !cell.HasGrapheme() {
		s, ok := p.graphemes.alloc(1)
		if !ok {
			return ErrOutOfMemory
		}
		p.graphemes.slice(s)[0] = cp
		if !p.graphemeMap.putNew(idx, s) {
			p.graphemes.free(s)
			return ErrOutOfMemory
		}
		cell.SetContentTag(ContentGrapheme)
		row.SetGrapheme(true)
		return nil
	}

	assert(row.Grapheme())
	s := p.graphemeMap.get(idx)

	// Input is untrusted. This bounds memory and prevents that the copies
	// become quadratic.
	if s.n >= GraphemeMaxLen {
		return nil
	}

	// There may be room in the last chunk.
	if s.n%graphemeChunkLen != 0 {
		s.n++
		p.graphemes.slice(*s)[s.n-1] = cp
		return nil
	}

	grown, ok := p.graphemes.alloc(int(s.n) + 1)
	if !ok {
		return ErrOutOfMemory
	}
	copy(p.graphemes.slice(grown), p.graphemes.slice(*s))
	p.graphemes.slice(grown)[s.n] = cp
	p.graphemes.free(*s)
	*s = grown
	return nil
}

// LookupGrapheme returns the codepoints of a cell after the first, or nil. The
// slice is only valid until the page changes.
func (p *Page) LookupGrapheme(row *Row, x int) []uint32 {
	s := p.graphemeMap.get(row.cells() + uint32(x))
	if s == nil {
		return nil
	}
	return p.graphemes.slice(*s)
}

// MoveGrapheme moves the codepoints after the first from one cell to another.
// It does not change the content tags.
func (p *Page) MoveGrapheme(srcRow *Row, srcX int, dstRow *Row, dstX int) {
	if SlowChecks {
		assert(p.Cell(srcRow, srcX).HasGrapheme())
		assert(!p.Cell(dstRow, dstX).HasGrapheme())
	}
	p.moveGrapheme(srcRow.cells()+uint32(srcX), dstRow.cells()+uint32(dstX))
}

func (p *Page) moveGrapheme(src, dst uint32) {
	s, ok := p.graphemeMap.take(src)
	assert(ok)
	p.graphemeMap.putNewAssumeCapacity(dst, s)
}

// ClearGrapheme removes the codepoints after the first of a cell, which must
// have some. Call UpdateRowGraphemeFlag after clearing all in a row.
func (p *Page) ClearGrapheme(row *Row, x int) {
	p.clearGrapheme(p.Cell(row, x), row.cells()+uint32(x))
}

func (p *Page) clearGrapheme(cell *Cell, idx uint32) {
	defer p.AssertIntegrity()
	if SlowChecks {
		assert(cell.HasGrapheme())
	}
	s, ok := p.graphemeMap.take(idx)
	assert(ok)
	p.graphemes.free(s)
	cell.SetContentTag(ContentCodepoint)
}

// UpdateRowGraphemeFlag clears the flag of the row if there are no graphemes.
func (p *Page) UpdateRowGraphemeFlag(row *Row) {
	for _, c := range p.Cells(row) {
		if c.HasGrapheme() {
			return
		}
	}
	row.SetGrapheme(false)
}

// GraphemeCount returns the number of cells with more than one codepoint.
func (p *Page) GraphemeCount() int { return int(p.graphemeMap.count()) }

// GraphemeCapacity returns the number of cells that can have more than one
// codepoint.
func (p *Page) GraphemeCapacity() int { return int(p.graphemeMap.capacity()) }

// UpdateRowStyledFlag clears the flag of the row if there are no styles.
func (p *Page) UpdateRowStyledFlag(row *Row) {
	if MaskCellStyle.Match(p.Cells(row)...) {
		row.SetStyled(false)
	}
}

// IsDirty reports whether the page or any of its rows is dirty.
func (p *Page) IsDirty() bool {
	if p.Dirty {
		return true
	}
	for _, r := range p.Rows() {
		if r.Dirty() {
			return true
		}
	}
	return false
}

// Amount is an amount in use and the amount available.
type Amount struct{ Used, Capacity int }

// Usage is how much managed memory a page uses.
type Usage struct {
	// Styles are unique styles. The capacity is not Capacity.Styles, which is
	// the size of the table of the set.
	Styles        Amount
	GraphemeBytes Amount
	StringBytes   Amount
	// HyperlinkSet are unique hyperlinks and HyperlinkMap linked cells.
	HyperlinkSet Amount
	HyperlinkMap Amount
}

// Usage returns how much managed memory the page uses. It does not scan the
// cells.
func (p *Page) Usage() Usage {
	return Usage{
		Styles:        Amount{p.Styles.Count(), p.Styles.Cap()},
		GraphemeBytes: Amount{p.graphemes.used() * 4, p.graphemes.capacity() * 4},
		StringBytes:   Amount{p.strings.used(), p.strings.capacity()},
		HyperlinkSet:  Amount{p.Hyperlinks.Count(), p.Hyperlinks.Cap()},
		HyperlinkMap:  Amount{p.HyperlinkCount(), p.HyperlinkCapacity()},
	}
}
