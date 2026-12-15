// Ported from Ghostty src/terminal/PageList.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package pagelist

import (
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/page"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/point"
)

// Resize are the options of [List.Resize].
type Resize struct {
	// Cols and Rows are the new size. 0 means that it does not change.
	Cols, Rows int

	// NoReflow truncates rows instead of wrapping them again.
	NoReflow bool

	// Cursor is the position of the cursor in the active area, which has an
	// influence on the result.
	Cursor *ResizeCursor

	// KeepScrollback prevents that rows move from the scrollback back into the
	// active area: rows that are added are blank, and the top of the active
	// area stays at the same content. A wrapped line that is partly in the
	// active area may still unwrap into it.
	//
	// This is for PTYs that have their own screen buffer without scrollback,
	// such as ConPTY.
	KeepScrollback bool

	// Blank are rows that the caller is about to clear, such as a prompt that
	// the shell draws again. Each becomes one blank row that ends its line and
	// keeps its prompt mark and tracked pins, because the shell moves the
	// cursor up by the number of rows that the prompt had.
	//
	// They do not change if there is no reflow, so the caller has to clear
	// them in any case.
	Blank *ResizeBlank
}

// ResizeCursor is the position of the cursor.
type ResizeCursor struct {
	X, Y int

	// Pin is the tracked pin of the cursor. If it is set, blank cells before
	// it are kept.
	Pin *Pin
}

// ResizeBlank are the rows to blank.
type ResizeBlank struct {
	// Start is a tracked pin in the first row.
	Start *Pin

	// ToBottom includes all rows below.
	ToBottom bool
}

// Resize changes the size of the active area.
func (l *List) Resize(o Resize) {
	defer l.AssertIntegrity()
	assert(o.Cols >= 0 && o.Rows >= 0)

	// It is too easy to get this wrong otherwise.
	l.viewportPinRowOffset = unknownOffset

	cols, rows := o.Cols, o.Rows
	if cols == 0 {
		cols = l.cols
	}
	if rows == 0 {
		rows = l.rows
	}

	// The active area can need more than the limits.
	l.limits.resize(cols, rows)

	switch {
	case o.NoReflow || cols == l.cols:
		l.resizeWithoutReflow(cols, rows, o)

	case cols > l.cols:
		// Unwrap before rows are added.
		l.resizeCols(cols, o)
		l.resizeWithoutReflow(cols, rows, o)

	default:
		oldTop := l.totalRows - l.rows
		l.resizeWithoutReflow(l.cols, rows, o)

		// This does not move content, only the top of the active area, so the
		// cursor moves by the opposite amount.
		if o.Cursor != nil {
			c := *o.Cursor
			if y, top := oldTop+c.Y, l.totalRows-l.rows; y >= top {
				c.Y = y - top
			}
			o.Cursor = &c
		}
		l.resizeCols(cols, o)
	}

	if !o.NoReflow {
		l.fixupResizedViewport()
	}

	// There can be more history than before.
	l.enforce(limitLines, reclaim)
}

// fixupResizedViewport follows the active area if the pin of the viewport is
// in it now.
func (l *List) fixupResizedViewport() {
	if l.viewport == ViewportPin && l.pinIsActive(*l.viewportPin) {
		l.viewport = ViewportActive
	}
}

// resizeCols changes the number of columns with reflow.
func (l *List) resizeCols(cols int, o Resize) {
	assert(cols != l.cols)

	// The active area is the last rows, so if the text needs another number of
	// rows it moves over the content.
	var activeTop *Pin
	if o.KeepScrollback {
		activeTop = l.TrackPin(l.TopLeft(point.Active))
		defer l.UntrackPin(activeTop)
	}

	// Try to keep the number of rows below the cursor. Otherwise, if the
	// screen was cleared with ScrollClear, scrollback would move into the
	// active area. If lines wrap more than before, there can be less rows, so
	// that their content does not move into the scrollback.
	var cursor *Pin
	remaining, oldWrapped := 0, 0
	if o.Cursor != nil {
		p, ok := Pin{}, true
		if o.Cursor.Pin != nil {
			p = *o.Cursor.Pin
		} else {
			p, ok = l.Pin(point.Active.At(o.Cursor.X, o.Cursor.Y))
		}
		if ok {
			// Less rows can have moved the cursor above the active area.
			if top := l.TopLeft(point.Active); !p.Before(top) {
				oldWrapped = countWrapped(p, top)
			}
			remaining = max(0, l.rows-(o.Cursor.Y+1))
			if cursor = o.Cursor.Pin; cursor == nil {
				cursor = l.TrackPin(p)
				defer l.UntrackPin(cursor)
			}
		}
	}

	// Set this after the pin of the cursor is resolved, and before pages are
	// made.
	l.cols = cols

	first := l.pages.first.Page()
	n := l.createPage(adjustCols(first.Capacity(), cols, int(first.Size.Rows)))
	n.page.Size.Rows = 1

	// From here on, the old pages are only in the iterator.
	it := l.RowIterator(RightDown, point.Screen.At(0, 0), nil)
	l.pages = nodeList{first: n, last: n}
	l.reflow(&it, n, cursor, o.Blank)

	// Enough rows may have been unwrapped that there are too few. Until the
	// last Grow, the list has less rows than the active area, so a viewport
	// pin, which is in the active area then, has too few rows below it. Grow
	// checks that, so the checks wait until the viewport follows the active
	// area, as in growActiveRows.
	l.PauseIntegrityChecks(true)
	for l.totalRows < l.rows {
		l.Grow()
	}

	// The calls of Grow below require that the viewport is valid.
	l.fixupResizedViewport()
	l.PauseIntegrityChecks(false)

	if activeTop != nil {
		// Add blank rows until the old top of the active area is at the top
		// again. There is nothing to do if it is in the scrollback.
		if pt, ok := l.PointFromPin(point.Active, *activeTop); ok {
			for range pt.Y {
				l.Grow()
			}
		}
		return
	}

	if cursor == nil {
		return
	}
	pt, ok := l.PointFromPin(point.Active, *cursor)
	if !ok {
		return
	}
	wrapped := countWrapped(*cursor, l.TopLeft(point.Active))
	required := max(0, remaining-max(0, wrapped-oldWrapped))
	required -= max(0, l.rows-(pt.Y+1))
	for range max(0, required) {
		l.Grow()
	}
}

// countWrapped returns the number of rows from top to a pin that continue the
// row before.
func countWrapped(p, top Pin) int {
	n := 0
	it := p.RowIterator(LeftUp, top)
	for row, ok := it.Next(); ok; row, ok = it.Next() {
		if row.Row().WrapContinuation() {
			n++
		}
	}
	return n
}

// reflow writes rows of old pages, which it destroys, to new pages that start
// with n.
func (l *List) reflow(it *RowIterator, n *Node, cursor *Pin, blank *ResizeBlank) {
	c := newReflowCursor(l, n)

	// Check for the start of the blank rows before reflowing, which moves the
	// pin.
	blanking, beforeBlank := false, blank != nil
	for row, ok := it.Next(); ok; row, ok = it.Next() {
		if beforeBlank && blank.Start.Node == row.Node && blank.Start.Y == row.Y {
			blanking, beforeBlank = true, false
		}
		if blanking {
			c.reflowBlankRow(row)
			blanking = blank.ToBottom
		} else {
			c.reflowRow(row, cursor)
		}

		// The page is done. Use its memory for the next new page.
		if old := row.Node; row.Y == old.Rows()-1 {
			if l.recycleNode == nil && old.pooled {
				old.prev, old.next = nil, nil
				l.recycleNode = old
			} else {
				l.destroyNode(old, reclaim)
			}
		}
	}
	if old := l.recycleNode; old != nil {
		l.recycleNode = nil
		l.destroyNode(old, reclaim)
	}
	l.totalRows = c.totalRows
}

// resizeWithoutReflow changes the size and truncates rows.
func (l *List) resizeWithoutReflow(cols, rows int, o Resize) {
	// Change the columns first: it can free memory, so that Grow does not
	// prune.
	totalRows := l.totalRows
	switch {
	case cols < l.cols:
		l.shrinkCols(cols)
	case cols > l.cols:
		it := l.PageIterator(RightDown, point.Screen.At(0, 0), nil)
		for chunk, ok := it.Next(); ok; chunk, ok = it.Next() {
			l.growPageCols(l.cols, cols, chunk.Node)
		}
		l.cols = cols
	}
	assert(l.totalRows == totalRows)

	switch {
	case rows < l.rows:
		// Prefer to trim blank rows over making history. This is what
		// Terminal.app does.
		l.totalRows -= l.trimTrailingBlankRows(l.rows - rows)
		l.rows = rows

	case rows > l.rows:
		l.growActiveRows(rows, o)
	}
	if page.SlowChecks {
		assert(l.countRows() >= l.rows)
	}
}

// countRows counts the rows of all pages.
func (l *List) countRows() int {
	rows := 0
	for n := l.pages.first; n != nil; n = n.next {
		rows += n.Rows()
	}
	return rows
}

func (l *List) shrinkCols(cols int) {
	for n := l.pages.first; n != nil; n = n.next {
		pg := n.Page()
		rows := pg.Rows()
		for y := range rows {
			start := cols
			// If the cut splits a wide character, clear its first half.
			if pg.Cell(&rows[y], cols-1).Wide() == page.WideChar {
				start--
			}
			pg.ClearCells(&rows[y], start, l.cols, 0)
		}
		pg.Size.Cols = uint16(cols)
		pg.AssertIntegrity()
	}
	for _, p := range l.tracked.pins {
		p.X = min(p.X, cols-1)
	}
	l.cols = cols
}

// growActiveRows makes the active area larger.
func (l *List) growActiveRows(rows int, o Resize) {
	// The rows are too few for the active area until the end.
	l.PauseIntegrityChecks(true)
	defer l.PauseIntegrityChecks(false)

	// If the cursor is not at the bottom, keep its position and do not move
	// scrollback into the active area.
	pull := !o.KeepScrollback && (o.Cursor == nil || o.Cursor.Y >= l.rows-1)

	// Set this before Grow, so that it does not prune pages that the active
	// area needs.
	delta := rows - l.rows
	l.rows = rows
	if !pull {
		for range delta {
			l.Grow()
		}
		return
	}
	for l.totalRows < rows {
		l.Grow()
	}
	l.fixupResizedViewport()
}

// growPageCols makes a page wider.
func (l *List) growPageCols(oldCols, cols int, n *Node) {
	assert(cols > oldCols)
	pg := n.Page()

	// There can be room if the page was wider before. A spacer head in the
	// last column would be in the middle then, which copying handles.
	rows := pg.Rows()
	if int(pg.Capacity().Cols) >= cols {
		spacer := false
		for y := range rows {
			if pg.Cell(&rows[y], oldCols-1).Wide() == page.SpacerHead {
				spacer = true
				break
			}
		}
		if !spacer {
			pg.Size.Cols = uint16(cols)
			return
		}
	}

	c := adjustCols(pg.Capacity(), cols, len(rows))
	copied := 0

	// Wider pages have less rows, so this leaves a partial page behind for
	// each page. Fill the one of the previous page first.
	if prev := n.prev; prev != nil && prev.Rows() < prev.rowsCap() {
		dst := prev.Page()
		start := prev.Rows()
		rest := min(prev.rowsCap()-start, len(rows))
		copied = copyRows(dst, pg, 0, rest)
		l.moveRowPins(n, 0, copied, prev, start)
	}

	for copied < len(rows) {
		target := l.createPage(c)
		start := copied
		copied += copyRows(target.page, pg, start, min(int(c.Rows), len(rows)-start))
		// A capacity with less rows has enough of everything else.
		assert(copied > start)
		l.pages.insertBefore(n, target)
		l.moveRowPins(n, start, copied, target, 0)
	}

	l.pages.remove(n)
	l.destroyNode(n, reclaim)
}

// copyRows appends n rows of a page from y to another page, and returns the
// number of rows that fit.
func copyRows(dst, src *page.Page, y, n int) int {
	defer dst.AssertIntegrity()
	dst.PauseIntegrityChecks(true)
	defer dst.PauseIntegrityChecks(false)
	for i := range n {
		dst.Size.Rows++
		row := dst.Row(int(dst.Size.Rows) - 1)
		if dst.CloneRowFrom(src, row, src.Row(y+i)) != nil {
			// The row is not in use, so it must be in the default state.
			dst.ResetRow(row)
			dst.Size.Rows--
			return i
		}
	}
	return n
}

// trimTrailingBlankRows removes up to n rows without text from the end and
// returns the number of them. It does not update totalRows.
func (l *List) trimTrailingBlankRows(n int) int {
	trimmed := 0
	var invalidated *Node
	bottom, _ := l.BottomRight(point.Screen)
	it := bottom.RowIterator(LeftUp, Pin{})
	for row, ok := it.Next(); ok && trimmed < n; row, ok = it.Next() {
		if !row.Row().Blank() && page.HasTextAny(row.Cells()) {
			break
		}

		// A row with a tracked pin is important in some way.
		if l.hasPins(row.Node, row.Y) {
			break
		}

		node := row.Node
		if node.Rows() > 1 && invalidated != node {
			l.InvalidateNodeLayout(node)
			invalidated = node
		}

		// The row can have metadata and background colors.
		pg := node.Page()
		pg.ResetRow(row.Row())
		pg.Size.Rows--
		if pg.Size.Rows == 0 {
			l.erasePage(node, reclaim)
		} else {
			pg.AssertIntegrity()
		}
		trimmed++
	}
	return trimmed
}
