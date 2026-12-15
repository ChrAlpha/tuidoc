// Ported from Ghostty src/terminal/PageList.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package pagelist

import (
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/page"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/point"
)

// rotateOnce moves the first row to the end.
func rotateOnce(rows []page.Row) {
	first := rows[0]
	copy(rows, rows[1:])
	rows[len(rows)-1] = first
}

// cloneRowGrowCapacity copies a row of another page to a row of a node, and
// increases the capacity as needed. The node can be replaced by another one.
func (l *List) cloneRowGrowCapacity(n *Node, y int, src *page.Page, row *page.Row) {
	assert(src != n.Page())
	for {
		pg := n.Page()
		err := pg.CloneRowFrom(src, pg.Row(y), row)
		if err == nil {
			return
		}

		// Rows were already rotated, so there is no way back.
		if n, err = l.IncreaseCapacity(n, DimensionForError(err)); err != nil {
			panic("pagelist: cloning a row: " + err.Error())
		}
	}
}

// EraseRow removes a row. The rows below move up, and the last one is blank.
// The size of pages does not change.
func (l *List) EraseRow(pt point.Point) {
	defer l.AssertIntegrity()
	pn := l.mustPin(pt)
	node := pn.Node
	pg := node.Page()
	rows := pg.Rows()

	l.InvalidateNodeLayout(node)
	rotateOnce(rows[pn.Y:])
	for _, p := range l.tracked.pins {
		if p.Node == node && p.Y > pn.Y {
			p.Y--
		}
	}
	l.fixupViewport(1)

	// More than needed, but faster than marking the rows.
	pg.Dirty = true

	for next := node.next; next != nil; next = node.next {
		// The first row of the next page replaces the last one of this page,
		// which is the one that was rotated:
		//
		//	0 -.      1       1       1
		//	1  |      2       2       2
		//	2  |      3       3       3
		//	3 <'      0 <.    4       4
		//	---       --- |   ---     ---
		//	4         4 -'    4 -.    5
		//	5         5       5  |    6
		//	6         6       6  |    7
		//	7         7       7 <'    4
		nextPage := next.Page()
		nextRows := nextPage.Rows()
		l.cloneRowGrowCapacity(node, node.Rows()-1, nextPage, &nextRows[0])

		node, pg, rows = next, nextPage, nextRows
		l.InvalidateNodeLayout(node)
		rotateOnce(rows)
		pg.Dirty = true
		l.shiftPinsUp(node, len(rows)-1)
	}

	pg.ResetRow(&rows[len(rows)-1])
}

// shiftPinsUp moves the tracked pins of the rows of a node up to and including
// last up by one row. The ones of the first row move to the previous page.
func (l *List) shiftPinsUp(n *Node, last int) {
	for _, p := range l.tracked.pins {
		if p.Node != n || p.Y > last {
			continue
		}
		if p.Y == 0 {
			p.Node = n.prev
			p.Y = p.Node.Rows() - 1
		} else {
			p.Y--
		}
	}
}

// EraseRowBounded removes a row like [List.EraseRow], but only limit rows
// below it move up.
func (l *List) EraseRowBounded(pt point.Point, limit int) {
	defer l.AssertIntegrity()
	pn := l.mustPin(pt)
	node := pn.Node
	pg := node.Page()
	rows := pg.Rows()

	// shiftOffset updates the offset of the viewport, if it is cached and
	// cond is true for its pin.
	shiftOffset := func(cond func(p *Pin) bool) {
		if l.viewport == ViewportPin && l.viewportPinRowOffset != unknownOffset &&
			l.viewportPin.Node == node && cond(l.viewportPin) {
			l.viewportPinRowOffset--
		}
	}

	last := len(rows) - 1
	bounded := len(rows)-pn.Y > limit
	l.InvalidateNodeLayout(node)
	if bounded {
		last = pn.Y + limit
		pg.ResetRow(&rows[pn.Y])
	}
	rotateOnce(rows[pn.Y : last+1])
	pg.Dirty = true
	shiftOffset(func(p *Pin) bool { return p.Y >= pn.Y && p.Y <= last && p.Y > 0 })
	for _, p := range l.tracked.pins {
		if p.Node != node || p.Y < pn.Y || p.Y > last {
			continue
		}
		if p.Y == 0 {
			p.X = 0
		} else {
			p.Y--
		}
	}
	if bounded {
		return
	}

	shifted := len(rows) - pn.Y
	for next := node.next; next != nil; next = node.next {
		nextPage := next.Page()
		nextRows := nextPage.Rows()
		l.cloneRowGrowCapacity(node, node.Rows()-1, nextPage, &nextRows[0])

		node, pg, rows = next, nextPage, nextRows
		last = len(rows) - 1
		rest := limit - shifted
		bounded = len(rows) > rest
		l.InvalidateNodeLayout(node)
		if bounded {
			last = rest
			pg.ResetRow(&rows[0])
		}
		rotateOnce(rows[:last+1])
		pg.Dirty = true
		shiftOffset(func(p *Pin) bool { return p.Y <= last })
		l.shiftPinsUp(node, last)
		if bounded {
			return
		}
		shifted += len(rows)
	}

	// There are less rows than the limit.
	pg.ResetRow(&rows[len(rows)-1])
}

// EraseHistory removes the history up to a point, inclusive, or all of it.
func (l *List) EraseHistory(bottom *point.Point) {
	l.eraseRows(point.History.At(0, 0), bottom)
}

// EraseActive removes the rows of the active area up to y, inclusive. Blank
// rows are added at the end.
func (l *List) EraseActive(y int) {
	assert(y < l.rows)
	bottom := point.Active.At(0, y)
	l.eraseRows(point.Active.At(0, 0), &bottom)
}

// eraseRows removes rows from the start or the end of the list.
func (l *List) eraseRows(top point.Point, bottom *point.Point) {
	defer l.AssertIntegrity()

	// What pins in the history point to is gone.
	discard := top.Tag == point.History

	erased := 0
	it := l.PageIterator(RightDown, top, bottom)
	for chunk, ok := it.Next(); ok; chunk, ok = it.Next() {
		n := chunk.Node
		if chunk.FullPage() {
			if n.next == nil && n.prev == nil {
				// The only page can not be removed. It gets rows again below.
				l.InvalidateNodeLayout(n)
				pg := n.Page()
				erased += int(pg.Size.Rows)
				pg.Reinit()
				pg.Size.Rows = 0
				break
			}
			erased += n.Rows()
			if discard {
				for _, p := range l.tracked.pins {
					if p.Node == n {
						p.Garbage = true
					}
				}
			}
			l.erasePage(n, reclaim)
			continue
		}

		// Move the rows that stay. This swaps only the headers.
		l.InvalidateNodeLayout(n)
		pg := n.Page()
		assert(chunk.Start == 0)
		rows := pg.Rows()
		rest := len(rows) - chunk.End
		for y := range rest {
			rows[y], rows[y+chunk.End] = rows[y+chunk.End], rows[y]
			rows[y].SetDirty(true)
		}
		for y := rest; y < len(rows); y++ {
			pg.ResetRow(&rows[y])
		}

		for _, p := range l.tracked.pins {
			if p.Node != n {
				continue
			}
			if p.Y >= chunk.End {
				p.Y -= chunk.End
				continue
			}
			p.X, p.Y = 0, 0
			if discard {
				p.Garbage = true
			}
		}
		pg.Size.Rows = uint16(rest)
		erased += chunk.End
		pg.AssertIntegrity()
	}

	l.totalRows -= erased
	if top.Tag == point.Active {
		for range erased {
			l.Grow()
		}
	}
	l.fixupViewport(erased)
}

// erasePage removes the first or the last page, which must not be the only
// one. It does not update totalRows. Tracked pins move to the page before or
// after it.
func (l *List) erasePage(n *Node, mode destroyMode) {
	assert((n.prev == nil) != (n.next == nil))
	to := n.prev
	if to == nil {
		to = n.next
	}
	for _, p := range l.tracked.pins {
		if p.Node == n {
			p.Node = to
			p.X, p.Y = 0, 0
		}
	}
	l.pages.remove(n)
	l.destroyNode(n, mode)
}

// RotateRowsUp moves the rows of a node from top+1 to bottom up by one, with
// their pins, and the row at top to bottom. That row becomes blank and must
// already be cleared. The pin keep does not move. The page is dirty after it.
//
// This is the part of Screen.cursorScrollRegionUp that changes the list. It is
// like [List.EraseRowBounded] within one page.
func (l *List) RotateRowsUp(node *Node, top, bottom int, keep *Pin) {
	pg := node.Page()
	l.InvalidateNodeLayout(node)
	rows := pg.Rows()[top : bottom+1]
	rows[0].Reset()
	rotateOnce(rows)
	pg.Dirty = true

	if l.viewport == ViewportPin && l.viewportPinRowOffset != unknownOffset {
		p := l.viewportPin
		if p.Node == node && p.Y >= top && p.Y <= bottom && p.Y != 0 {
			l.viewportPinRowOffset--
		}
	}

	for _, p := range l.tracked.pins {
		if p.Node != node || p == keep || p.Y < top || p.Y > bottom {
			continue
		}
		if p.Y == 0 {
			p.X = 0
		} else {
			p.Y--
		}
	}
}

// RotateRowsDown moves the rows of a node from top down by one, and the last
// row to top. Pins do not move. The page is dirty after it.
func (l *List) RotateRowsDown(node *Node, top int) {
	l.InvalidateNodeLayout(node)
	pg := node.Page()
	rows := pg.Rows()[top:]
	last := rows[len(rows)-1]
	copy(rows[1:], rows)
	rows[0] = last
	pg.Dirty = true
}
