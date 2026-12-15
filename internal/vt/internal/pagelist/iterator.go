// Ported from Ghostty src/terminal/PageList.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package pagelist

import (
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/page"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/point"
)

// Direction is the direction of an iterator.
type Direction uint8

// Directions.
const (
	RightDown Direction = iota
	LeftUp
)

// PageIterator iterates over the pages of a range of rows.
type PageIterator struct {
	row       Pin // without a node at the end
	limit     Pin // without a node if there is no limit
	count     int // the number of rows, or 0 if there is no limit
	direction Direction
}

// Chunk is a range of rows in one page. End is exclusive.
type Chunk struct {
	Node       *Node
	Start, End int
}

// Rows returns the rows, see [Pin.RowAndCell].
func (c Chunk) Rows() []page.Row { return c.Node.Page().Rows()[c.Start:c.End] }

// FullPage reports whether the chunk is all rows of the page.
func (c Chunk) FullPage() bool { return c.Start == 0 && c.End == c.Node.Rows() }

// Overlaps reports whether the chunks have a row in common.
func (c Chunk) Overlaps(o Chunk) bool {
	return c.Node == o.Node && c.End > o.Start && c.Start < o.End
}

// Next returns the next chunk.
func (it *PageIterator) Next() (_ Chunk, ok bool) {
	row := it.row
	if row.Node == nil {
		return Chunk{}, false
	}
	if it.direction == LeftUp {
		return it.nextUp(row)
	}
	return it.nextDown(row)
}

func (it *PageIterator) nextDown(row Pin) (_ Chunk, ok bool) {
	if it.count > 0 {
		n := min(row.Node.Rows()-row.Y, it.count)
		it.count -= n
		it.row = Pin{}
		if it.count > 0 {
			it.row, _ = row.Down(n)
		}
		return Chunk{row.Node, row.Y, row.Y + n}, true
	}

	if it.limit.Node != row.Node {
		it.row = Pin{Node: row.Node.next}
		return Chunk{row.Node, row.Y, row.Node.Rows()}, true
	}
	it.row = Pin{}
	if row.Y > it.limit.Y {
		return Chunk{}, false
	}
	return Chunk{row.Node, row.Y, it.limit.Y + 1}, true
}

func (it *PageIterator) nextUp(row Pin) (_ Chunk, ok bool) {
	if it.count > 0 {
		n := min(row.Y+1, it.count)
		it.count -= n
		it.row = Pin{}
		if it.count > 0 {
			it.row, _ = row.Up(n)
		}
		return Chunk{row.Node, row.Y + 1 - n, row.Y + 1}, true
	}

	if it.limit.Node != row.Node {
		it.row = Pin{Node: row.Node.prev}
		if it.row.Node != nil {
			it.row.Y = it.row.Node.Rows() - 1
		}
		return Chunk{row.Node, 0, row.Y + 1}, true
	}
	it.row = Pin{}
	if row.Y < it.limit.Y {
		return Chunk{}, false
	}
	return Chunk{row.Node, it.limit.Y, row.Y + 1}, true
}

// RowIterator iterates over rows.
type RowIterator struct {
	pages  PageIterator
	chunk  Chunk // without a node at the end
	offset int
}

// Next returns the next row. It looks ahead, so the page of the row may be
// removed after its last row.
func (it *RowIterator) Next() (_ Pin, ok bool) {
	chunk := it.chunk
	if chunk.Node == nil {
		return Pin{}, false
	}
	row := Pin{Node: chunk.Node, Y: it.offset}
	if it.pages.direction == RightDown {
		it.offset++
		if it.offset >= chunk.End {
			it.chunk, _ = it.pages.Next()
			it.offset = it.chunk.Start
		}
	} else {
		switch it.offset {
		case 0:
			it.chunk, _ = it.pages.Next()
			it.offset = it.chunk.End - 1
		case chunk.Start:
			it.chunk = Chunk{}
		default:
			it.offset--
		}
	}
	return row, true
}

// CellIterator iterates over cells.
type CellIterator struct {
	rows RowIterator
	cell Pin // without a node at the end
}

// Next returns the next cell.
func (it *CellIterator) Next() (_ Pin, ok bool) {
	cell := it.cell
	if cell.Node == nil {
		return Pin{}, false
	}
	if it.rows.pages.direction == RightDown {
		if cell.X+1 < cell.Node.Cols() {
			it.cell.X++
		} else {
			it.cell, _ = it.rows.Next()
		}
	} else {
		if cell.X > 0 {
			it.cell.X--
		} else if it.cell, ok = it.rows.Next(); ok {
			it.cell.X = it.cell.Node.Cols() - 1
		}
	}
	return cell, true
}

// PromptIterator iterates over the first rows of prompts.
type PromptIterator struct {
	current   Pin // without a node at the end
	limit     Pin // without a node if there is no limit
	direction Direction
}

// Next returns the first row of the next prompt.
func (it *PromptIterator) Next() (_ Pin, ok bool) {
	p := it.current
	if p.Node == nil {
		return Pin{}, false
	}
	if it.direction == LeftUp {
		return it.nextUp(p)
	}
	return it.nextDown(p)
}

func (it *PromptIterator) atLimit(p Pin) bool { return it.limit.Node != nil && it.limit.Eql(p) }

func (it *PromptIterator) nextDown(p Pin) (_ Pin, ok bool) {
	it.current = Pin{}
	for ok = true; ok; p, ok = p.Down(1) {
		atLimit := it.atLimit(p)
		if p.ReadRow().SemanticPrompt() == page.PromptNone {
			if atLimit {
				break
			}
			continue
		}

		// A continuation also counts as the start, because the prompt may have
		// been pruned.
		if atLimit {
			return p.Left(p.X), true
		}

		// Skip the continuation.
		for next, ok := p.Down(1); ok; next, ok = next.Down(1) {
			if next.ReadRow().SemanticPrompt() != page.PromptContinuation {
				it.current = next
				break
			}
			if it.atLimit(next) {
				break
			}
		}
		return p.Left(p.X), true
	}
	return Pin{}, false
}

func (it *PromptIterator) nextUp(p Pin) (_ Pin, ok bool) {
	it.current = Pin{}
	for ok = true; ok; p, ok = p.Up(1) {
		atLimit := it.atLimit(p)
		switch p.ReadRow().SemanticPrompt() {
		case page.PromptNone:
			if atLimit {
				return Pin{}, false
			}

		case page.PromptPrimary:
			if !atLimit {
				it.current, _ = p.Up(1)
			}
			return p.Left(p.X), true

		case page.PromptContinuation:
			if atLimit {
				return p.Left(p.X), true
			}

			// Look for the start of the prompt or a row without a prompt, for
			// programs that behave badly and scrollback that was cut off.
			end := p
			for prior, ok := p.Up(1); ok; prior, ok = prior.Up(1) {
				if it.atLimit(prior) {
					break
				}
				switch prior.ReadRow().SemanticPrompt() {
				case page.PromptNone:
					it.current = prior
					return end.Left(end.X), true
				case page.PromptPrimary:
					it.current, _ = prior.Up(1)
					return prior.Left(prior.X), true
				}
				end = prior
			}
			return p.Left(p.X), true
		}
	}
	return Pin{}, false
}

// PageIterator returns an iterator from the pin to limit, inclusive. The zero
// Pin is no limit.
func (p Pin) PageIterator(d Direction, limit Pin) PageIterator {
	if page.SlowChecks && limit.Node != nil {
		if d == RightDown {
			assert(p.Eql(limit) || p.Before(limit))
		} else {
			assert(p.Eql(limit) || limit.Before(p))
		}
	}
	return PageIterator{row: p, limit: limit, direction: d}
}

// RowIterator returns an iterator from the pin to limit, inclusive. The zero
// Pin is no limit.
func (p Pin) RowIterator(d Direction, limit Pin) RowIterator {
	it := RowIterator{pages: p.PageIterator(d, limit)}
	chunk, ok := it.pages.Next()
	if !ok {
		return it
	}
	it.chunk = chunk
	it.offset = chunk.Start
	if d == LeftUp {
		it.offset = chunk.End - 1
	}
	return it
}

// CellIterator returns an iterator from the pin to the end of the row of
// limit. The zero Pin is no limit.
func (p Pin) CellIterator(d Direction, limit Pin) CellIterator {
	it := CellIterator{rows: p.RowIterator(d, limit)}
	if cell, ok := it.rows.Next(); ok {
		cell.X = p.X
		it.cell = cell
	}
	return it
}

// PromptIterator returns an iterator from the pin to limit, inclusive. The
// zero Pin is no limit.
func (p Pin) PromptIterator(d Direction, limit Pin) PromptIterator {
	return PromptIterator{current: p, limit: limit, direction: d}
}

// iteratorPins returns the start and the limit for an iterator between points.
// ok is false if the part of the screen does not exist.
func (l *List) iteratorPins(d Direction, top point.Point, bottom *point.Point) (from, to Pin, ok bool) {
	from = l.mustPin(top)
	if bottom != nil {
		to = l.mustPin(*bottom)
	} else if to, ok = l.BottomRight(top.Tag); !ok {
		return Pin{}, Pin{}, false
	}
	if d == LeftUp {
		from, to = to, from
	}
	return from, to, true
}

func (l *List) mustPin(pt point.Point) Pin {
	p, ok := l.Pin(pt)
	if !ok {
		panic("pagelist: point is outside of the screen")
	}
	return p
}

// PageIterator returns an iterator over the pages between two points,
// inclusive. They must be in the screen and have the same tag. If bottom is
// nil, it is the end of that part of the screen.
func (l *List) PageIterator(d Direction, top point.Point, bottom *point.Point) PageIterator {
	from, to, ok := l.iteratorPins(d, top, bottom)
	if !ok {
		return PageIterator{}
	}
	return from.PageIterator(d, to)
}

// RowIterator is like PageIterator and iterates over rows.
func (l *List) RowIterator(d Direction, top point.Point, bottom *point.Point) RowIterator {
	from, to, ok := l.iteratorPins(d, top, bottom)
	if !ok {
		return RowIterator{}
	}
	return from.RowIterator(d, to)
}

// CellIterator is like PageIterator and iterates over cells.
func (l *List) CellIterator(d Direction, top point.Point, bottom *point.Point) CellIterator {
	from, to, ok := l.iteratorPins(d, top, bottom)
	if !ok {
		return CellIterator{}
	}
	return from.CellIterator(d, to)
}

// PromptIterator is like PageIterator and iterates over prompts.
func (l *List) PromptIterator(d Direction, top point.Point, bottom *point.Point) PromptIterator {
	from, to, ok := l.iteratorPins(d, top, bottom)
	if !ok {
		return PromptIterator{}
	}
	return from.PromptIterator(d, to)
}
