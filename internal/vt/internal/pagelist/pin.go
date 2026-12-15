// Ported from Ghostty src/terminal/PageList.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package pagelist

import (
	"math"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/page"
)

// Pin is a position in a list: a page, and a row and column of it. It stays
// valid when the screen scrolls, but not if rows or pages change, unless it is
// tracked, see [List.TrackPin].
type Pin struct {
	Node *Node
	Y, X int

	// Garbage is set for tracked pins if what they pointed to is gone, and
	// there is no sensible new position. They still point somewhere.
	Garbage bool
}

// RowAndCell returns the row and the cell to change them. They must not be
// kept: the memory of a page can be replaced by any change of the list.
func (p Pin) RowAndCell() (*page.Row, *page.Cell) { return p.Node.Page().RowAndCell(p.X, p.Y) }

// Row returns the row, see [Pin.RowAndCell].
func (p Pin) Row() *page.Row { return p.Node.Page().Row(p.Y) }

// Cell returns the cell, see [Pin.RowAndCell].
func (p Pin) Cell() *page.Cell {
	_, c := p.RowAndCell()
	return c
}

// Cells returns the cells of the row, see [Pin.RowAndCell].
func (p Pin) Cells() []page.Cell {
	pg := p.Node.Page()
	return pg.Cells(pg.Row(p.Y))
}

// ReadRow returns a copy of the row.
func (p Pin) ReadRow() page.Row { return *p.Node.Page().Row(p.Y) }

// ReadCell returns a copy of the cell.
func (p Pin) ReadCell() page.Cell {
	_, c := p.Node.Page().RowAndCell(p.X, p.Y)
	return *c
}

// CellsLeft returns the cells up to and including the one of the pin.
func (p Pin) CellsLeft() []page.Cell { return p.Cells()[:p.X+1] }

// CellsRight returns the cells from the one of the pin.
func (p Pin) CellsRight() []page.Cell { return p.Cells()[p.X:] }

// Grapheme returns the codepoints of the cell after the first.
func (p Pin) Grapheme() []uint32 {
	pg := p.Node.Page()
	return pg.LookupGrapheme(pg.Row(p.Y), p.X)
}

// Style returns the style of a cell in the page of the pin.
func (p Pin) Style(c page.Cell) page.Style { return styleOf(p.Node.Page(), c) }

func styleOf(pg *page.Page, c page.Cell) page.Style {
	id := c.StyleID()
	if id == 0 {
		return page.Style{}
	}
	return *pg.Styles.Get(id)
}

// Dirty reports whether the page or the row is dirty.
func (p Pin) Dirty() bool {
	pg := p.Node.Page()
	return pg.Dirty || pg.Row(p.Y).Dirty()
}

// MarkDirty marks the row as dirty.
func (p Pin) MarkDirty() { p.Row().SetDirty(true) }

// Eql reports whether the positions are equal.
func (p Pin) Eql(o Pin) bool { return p.Node == o.Node && p.Y == o.Y && p.X == o.X }

// Before reports whether p is before o. This traverses the pages.
func (p Pin) Before(o Pin) bool {
	if p.Node == o.Node {
		if p.Y != o.Y {
			return p.Y < o.Y
		}
		return p.X < o.X
	}
	for n := p.Node.next; n != nil; n = n.next {
		if n == o.Node {
			return true
		}
	}
	return false
}

// Between reports whether p is between top and bottom, inclusive. top must not
// be after bottom.
func (p Pin) Between(top, bottom Pin) bool {
	if page.SlowChecks {
		assert(top.Eql(bottom) || top.Before(bottom))
	}

	if p.Node == top.Node {
		if p.Y < top.Y {
			return false
		}
		if p.Y > top.Y {
			// If the bottom is on another page, the rest of the top page is
			// in the range.
			return p.Node != bottom.Node || p.Y <= bottom.Y
		}
		if p.X < top.X {
			return false
		}
	}
	if p.Node == bottom.Node {
		if p.Y != bottom.Y {
			return p.Y < bottom.Y
		}
		return p.X <= bottom.X
	}

	if top.Node == bottom.Node {
		return false
	}
	for n := top.Node.next; n != nil && n != bottom.Node; n = n.next {
		if n == p.Node {
			return true
		}
	}
	return false
}

// Left moves the pin n columns to the left, which must be in the row.
func (p Pin) Left(n int) Pin {
	assert(n <= p.X)
	p.X -= n
	return p
}

// Right moves the pin n columns to the right, which must be in the row.
func (p Pin) Right(n int) Pin {
	assert(n < p.Node.Cols()-p.X)
	p.X += n
	return p
}

// LeftClamp moves the pin n columns to the left, at most to the start of the
// row.
func (p Pin) LeftClamp(n int) Pin {
	p.X = max(p.X-n, 0)
	return p
}

// RightClamp moves the pin n columns to the right, at most to the end of the
// row.
func (p Pin) RightClamp(n int) Pin {
	p.X = min(p.X+n, p.Node.Cols()-1)
	return p
}

// LeftWrap moves the pin n cells to the left and to the previous rows. ok is
// false if that is before the screen.
func (p Pin) LeftWrap(n int) (_ Pin, ok bool) {
	for n > p.X {
		n -= p.X + 1
		if p, ok = p.Up(1); !ok {
			return Pin{}, false
		}
		// The pages can have different widths.
		p.X = p.Node.Cols() - 1
	}
	p.X -= n
	return p, true
}

// RightWrap moves the pin n cells to the right and to the next rows. ok is
// false if that is after the screen.
func (p Pin) RightWrap(n int) (_ Pin, ok bool) {
	for {
		rest := p.Node.Cols() - p.X - 1
		if n <= rest {
			p.X += n
			return p, true
		}
		n -= rest + 1
		if p, ok = p.Down(1); !ok {
			return Pin{}, false
		}
		p.X = 0
	}
}

// Down moves the pin n rows down. ok is false if that is after the screen.
func (p Pin) Down(n int) (_ Pin, ok bool) {
	p, rest := p.DownOverflow(n)
	if rest > 0 {
		return Pin{}, false
	}
	return p, true
}

// Up moves the pin n rows up. ok is false if that is before the screen.
func (p Pin) Up(n int) (_ Pin, ok bool) {
	p, rest := p.UpOverflow(n)
	if rest > 0 {
		return Pin{}, false
	}
	return p, true
}

// DownOverflow moves the pin n rows down. If there are not that many, it
// returns the last row and the number of rows that are missing.
func (p Pin) DownOverflow(n int) (_ Pin, missing int) {
	below := p.Node.Rows() - (p.Y + 1)
	if n <= below {
		return Pin{Node: p.Node, Y: p.Y + n, X: p.X}, 0
	}
	node := p.Node
	for n -= below; ; n -= node.Rows() {
		if node.next == nil {
			return Pin{Node: node, Y: node.Rows() - 1, X: min(p.X, node.Cols()-1)}, n
		}
		node = node.next
		if n <= node.Rows() {
			return Pin{Node: node, Y: n - 1, X: min(p.X, node.Cols()-1)}, 0
		}
	}
}

// UpOverflow moves the pin n rows up. If there are not that many, it returns
// the first row and the number of rows that are missing.
func (p Pin) UpOverflow(n int) (_ Pin, missing int) {
	if n <= p.Y {
		return Pin{Node: p.Node, Y: p.Y - n, X: p.X}, 0
	}
	node := p.Node
	for n -= p.Y; ; n -= node.Rows() {
		if node.prev == nil {
			return Pin{Node: node, X: min(p.X, node.Cols()-1)}, n
		}
		node = node.prev
		if n <= node.Rows() {
			return Pin{Node: node, Y: node.Rows() - n, X: min(p.X, node.Cols()-1)}, 0
		}
	}
}

// abs returns the absolute value, or the highest value if there is none.
func abs(n int) int {
	if n == math.MinInt {
		return math.MaxInt
	}
	return max(n, -n)
}

// pinSet are the tracked pins. They are in the order in which they were added,
// except that the last one takes the place of one that is removed.
type pinSet struct {
	pins  []*Pin
	index map[*Pin]int
}

func (s *pinSet) add(p *Pin) {
	if s.index == nil {
		s.index = map[*Pin]int{}
	}
	s.index[p] = len(s.pins)
	s.pins = append(s.pins, p)
}

func (s *pinSet) remove(p *Pin) {
	i, ok := s.index[p]
	if !ok {
		return
	}
	last := len(s.pins) - 1
	moved := s.pins[last]
	s.pins[i] = moved
	s.index[moved] = i
	s.pins[last] = nil
	s.pins = s.pins[:last]
	delete(s.index, p)
}

// movePins moves all tracked pins of a node to another one.
func (l *List) movePins(from, to *Node) {
	for _, p := range l.tracked.pins {
		if p.Node == from {
			p.Node = to
		}
	}
}

// moveRowPins moves the tracked pins of the rows from start to end to another
// node, where the rows begin at y.
func (l *List) moveRowPins(from *Node, start, end int, to *Node, y int) {
	for _, p := range l.tracked.pins {
		if p.Node == from && p.Y >= start && p.Y < end {
			p.Node = to
			p.Y += y - start
		}
	}
}

// hasPins reports whether a row has tracked pins.
func (l *List) hasPins(node *Node, y int) bool {
	for _, p := range l.tracked.pins {
		if p.Node == node && p.Y == y {
			return true
		}
	}
	return false
}
