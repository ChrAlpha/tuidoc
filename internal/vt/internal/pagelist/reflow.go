// Ported from Ghostty src/terminal/PageList.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package pagelist

import (
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/page"
)

// reflowCursor is where rows are written to when the number of columns
// changes.
type reflowCursor struct {
	list *List

	x, y        int
	pendingWrap bool
	node        *Node
	page        *page.Page // of node

	// newRows are line breaks that are written before the next row that is not
	// blank, so that blank rows at the end are not written.
	newRows int

	// totalRows is the number of rows of the new pages.
	totalRows int

	// style is the last style that was copied, because cells with the same
	// style come in runs. It is only valid for the current page.
	style struct {
		src      *page.Page
		from, to page.StyleID
	}

	// capacity is the capacity of new pages for a source page.
	capacity struct {
		src *page.Page
		cap page.Capacity
	}
}

func newReflowCursor(l *List, n *Node) *reflowCursor {
	c := &reflowCursor{list: l}
	c.init(n)
	c.totalRows = n.Rows()
	return c
}

// init moves the cursor to the start of a page.
func (c *reflowCursor) init(n *Node) {
	*c = reflowCursor{list: c.list, node: n, page: n.Page()}
}

func (c *reflowCursor) cols() int { return int(c.page.Size.Cols) }

func (c *reflowCursor) row() *page.Row { return c.page.Row(c.y) }

// reflowRow writes a row. cursorPin is the tracked pin of the cursor or nil.
func (c *reflowCursor) reflowRow(row Pin, cursorPin *Pin) {
	src := row.Node.Page()
	srcRow := src.Row(row.Y)
	cells := src.Cells(srcRow)
	prompt := srcRow.SemanticPrompt()

	// Trim blank cells at the end. A row with a prompt mark has a meaning even
	// if it is blank.
	end := len(cells)
	if !srcRow.Wrap() {
		for end > 0 && cells[end-1].IsEmpty() {
			end--
		}
		if end == 0 && prompt != page.PromptNone {
			end = 1
		}
	}

	hasPins := false
	dstX := c.x
	if c.newRows > 0 || c.pendingWrap {
		dstX = 0
	}
	for _, p := range c.list.tracked.pins {
		if p.Node != row.Node || p.Y != row.Y {
			continue
		}
		hasPins = true

		// Pins in the blank cells at the end move to the end of the new row at
		// most. The cells up to a pin are written, so that it moves with them.
		if p != cursorPin {
			if p.X >= end {
				p.X = min(p.X, c.cols()-1-dstX)
			}
			end = max(end, p.X+1)
		}
	}

	// The blank cells before the cursor are before the next write.
	if cursorPin != nil && cursorPin.Node == row.Node && cursorPin.Y == row.Y {
		end = max(end, cursorPin.X+1)
	}

	if end == 0 {
		// The row before already ends if this continues it.
		if !srcRow.WrapContinuation() {
			c.newRows++
		}
		return
	}

	c.writeNewRows(src)

	// A row has the prompt mark of the source row that starts it. A source row
	// that continues it only sets the mark if there is none, so that prompts
	// that start in the middle are found.
	if !srcRow.WrapContinuation() ||
		!c.pendingWrap && (c.x == 0 || c.row().SemanticPrompt() == page.PromptNone) {
		c.row().SetSemanticPrompt(prompt)
	}

	for x := 0; x < end; {
		if c.pendingWrap {
			c.row().SetWrap(true)
			c.scrollOrNewPage(src)
			r := c.row()
			r.SetSemanticPrompt(prompt)
			r.SetWrapContinuation(true)
			if prompt == page.PromptPrimary {
				// This is not the start.
				r.SetSemanticPrompt(page.PromptContinuation)
			}
		}

		if !hasPins {
			window := cells[x : x+min(end-x, c.cols()-c.x)]
			if n := runLength(window); n > 0 && c.copyRun(window[:n], src) {
				x += n
				continue
			}
		} else {
			c.takePins(row, x)
		}

		n, err := c.writeCell(src, srcRow, x)
		switch {
		case err == nil:
			if n == 2 && hasPins {
				c.takePins(row, x+1)
			}
			x += n
		case c.y == 0:
			// The page has only this row, so it can not be split. Accept an
			// incomplete cell.
			x++
			c.forward()
		default:
			// The page is at its maximum capacity. Continue with the row in a
			// new page, and write the cell again.
			c.moveLastRowToNewPage(src)
		}
	}

	if !srcRow.Wrap() {
		c.newRows++
	}
}

// takePins moves the tracked pins of a source cell to the cursor.
func (c *reflowCursor) takePins(row Pin, x int) {
	for _, p := range c.list.tracked.pins {
		if p.Node == row.Node && p.Y == row.Y && p.X == x {
			p.Node, p.Y, p.X = c.node, c.y, c.x
		}
	}
}

// writeNewRows writes the line breaks before a row of a page that is not
// blank.
func (c *reflowCursor) writeNewRows(src *page.Page) {
	for ; c.newRows > 0; c.newRows-- {
		c.scrollOrNewPage(src)
	}
}

// reflowBlankRow writes a blank row instead of a row, see [Resize.Blank].
func (c *reflowCursor) reflowBlankRow(row Pin) {
	src := row.Node.Page()
	prompt := src.Row(row.Y).SemanticPrompt()

	// If the row continues one that is not blank, that one ends here.
	if c.newRows == 0 && (c.x > 0 || c.pendingWrap) {
		c.newRows = 1
	}

	if prompt != page.PromptNone || c.list.hasPins(row.Node, row.Y) {
		c.writeNewRows(src)
		c.row().SetSemanticPrompt(prompt)

		// Blank cells before the cursor are not kept, because they could wrap
		// the row.
		for _, p := range c.list.tracked.pins {
			if p.Node == row.Node && p.Y == row.Y {
				p.Node, p.Y, p.X = c.node, c.y, min(p.X, c.cols()-1)
			}
		}
	}
	c.newRows++
}

// newPageCapacity returns the capacity of a new page for rows of a page. It
// has as much of everything but the grid.
func (c *reflowCursor) newPageCapacity(src *page.Page) page.Capacity {
	if c.capacity.src != src {
		c.capacity.src = src
		// If the source is not a standard page, do not use a massive number
		// of rows.
		c.capacity.cap = src.Capacity()
		c.capacity.cap.Rows = min(src.Size.Rows, page.StdCapacity.Rows)
		if a, ok := src.Capacity().AdjustCols(c.page.Size.Cols); ok {
			c.capacity.cap = a
		} else {
			c.capacity.cap.Cols = c.page.Size.Cols
		}
	}
	return c.capacity.cap
}

// canRun reports whether a cell can be copied without further handling.
func canRun(c page.Cell) bool {
	switch c.ContentTag() {
	case page.ContentCodepoint:
		// The placeholder has a flag in the row.
		return c.Wide() == page.Narrow && !c.Hyperlink() && c.Codepoint() != page.KittyPlaceholder
	case page.ContentGrapheme:
		return false
	}
	// The terminal makes these with no style or hyperlink, but the page allows
	// them (see writeCell).
	return !c.HasStyling() && !c.Hyperlink()
}

// runLength returns the number of cells at the start that copyRun can copy.
// They have the same style and are narrow or complete wide characters.
func runLength(cells []page.Cell) int {
	if len(cells) == 0 {
		return 0
	}
	first := cells[0]
	text := first.ContentTag() == page.ContentCodepoint
	if !canRun(first) && !(text && first.Wide() == page.WideChar && !first.Hyperlink()) {
		return 0
	}

	pattern := func(w page.Wide) page.Cell {
		c := first
		c.SetWide(w)
		return page.MaskCellRun.Pattern(c)
	}
	narrow, wide, tail := pattern(page.Narrow), pattern(page.WideChar), pattern(page.SpacerTail)

	n := 0
	for n < len(cells) {
		switch page.MaskCellRun.Pattern(cells[n]) {
		case narrow:
			// Other content than text can not be a placeholder, its bits are
			// a color.
			if text && cells[n].Codepoint() == page.KittyPlaceholder {
				return n
			}
			n++
		case wide:
			if n+1 == len(cells) || page.MaskCellRun.Pattern(cells[n+1]) != tail {
				return n
			}
			n += 2
		default:
			return n
		}
	}
	return n
}

// copyRun copies cells, see runLength, which must fit in the row. It returns
// false and does nothing if the page has no room for the style.
func (c *reflowCursor) copyRun(cells []page.Cell, src *page.Page) bool {
	assert(!c.pendingWrap)
	n := len(cells)
	assert(n >= 1 && n <= c.cols()-c.x)

	id := cells[0].StyleID()
	dst := id
	if id != 0 {
		refs := n
		if c.style.src == src && c.style.from == id {
			dst = c.style.to
		} else {
			var err error
			if dst, err = c.page.Styles.AddWithID(*src.Styles.Get(id), id); err != nil {
				return false
			}
			c.style.src, c.style.from, c.style.to = src, id, dst
			refs-- // AddWithID took one
		}
		if refs > 0 {
			c.page.Styles.UseMultiple(dst, uint16(refs))
		}
	}

	row := c.row()
	dstCells := c.page.Cells(row)[c.x : c.x+n]
	copy(dstCells, cells)
	if dst != id {
		for i := range dstCells {
			dstCells[i].SetStyleID(dst)
		}
	}
	if dst != 0 {
		row.SetStyled(true)
	}

	c.x += n
	if c.x == c.cols() {
		c.x--
		c.pendingWrap = true
	}
	return true
}

// writeCell writes a cell of a source row and returns the number of source
// cells that were written: 2 if the next one must be skipped, and 0 if it must
// be called again.
//
// It returns [ErrOutOfSpace] if the capacity of the page can not be increased.
// The cell may be incomplete then, but it is valid.
func (c *reflowCursor) writeCell(src *page.Page, srcRow *page.Row, x int) (int, error) {
	cell := *src.Cell(srcRow, x)
	row, dst := c.page.RowAndCell(c.x, c.y)

	switch cell.ContentTag() {
	case page.ContentBgPalette, page.ContentBgRGB:
		// The terminal makes these with no style, hyperlink or width, so they
		// are copied as they are. One that has any of those, which the page
		// allows, goes the way of text below and keeps its color.
		if !cell.HasStyling() && !cell.Hyperlink() && cell.Wide() == page.Narrow {
			*dst = cell
			c.forward()
			return 1, nil
		}
	}

	switch cell.Wide() {
	case page.Narrow:
		*dst = cell

	case page.WideChar:
		if c.cols() == 1 {
			// Wide characters become empty.
			dst.SetCodepoint(0)
			dst.SetWide(page.Narrow)
			c.forward()
			return 2, nil
		}
		if c.x == c.cols()-1 {
			// It does not fit in the row. This sets the pending wrap.
			*dst = 0
			dst.SetWide(page.SpacerHead)
			c.forward()
			return 0, nil
		}
		*dst = cell

	case page.SpacerTail:
		if c.cols() == 1 {
			return 1, nil
		}
		*dst = cell

	case page.SpacerHead:
		// If one is needed, it is written with the wide character.
		return 1, nil
	}

	// These are set below. The row can be copied before that.
	if cell.HasGrapheme() {
		dst.SetContentTag(page.ContentCodepoint)
	}
	dst.SetHyperlink(false)
	dst.SetStyleID(0)
	if cell.Codepoint() == page.KittyPlaceholder {
		row.SetKittyVirtualPlaceholder(true)
	}

	if cell.HasGrapheme() {
		if err := c.writeGrapheme(src.LookupGrapheme(srcRow, x)); err != nil {
			return 0, err
		}
	}
	if cell.Hyperlink() {
		id, ok := src.LookupHyperlink(srcRow, x)
		assert(ok)
		if err := c.writeHyperlink(src, id); err != nil {
			return 0, err
		}
	}
	if cell.HasStyling() {
		if err := c.writeStyle(src, cell.StyleID()); err != nil {
			return 0, err
		}
	}
	c.forward()
	return 1, nil
}

// impossible is for errors that can not happen, because there was enough room
// before. The cell loses some of its content.
func impossible(err error) {
	if page.SlowChecks {
		panic("pagelist: reflow: " + err.Error())
	}
}

func (c *reflowCursor) writeGrapheme(cps []uint32) error {
	if c.page.GraphemeCount() >= c.page.GraphemeCapacity() {
		if err := c.increaseCapacity(GraphemeBytes); err != nil {
			return err
		}
	}
	for !c.page.GraphemesFit(len(cps)) {
		if err := c.increaseCapacity(GraphemeBytes); err != nil {
			return err
		}
	}

	row, cell := c.page.RowAndCell(c.x, c.y)
	if err := c.page.SetGraphemes(row, c.x, cps); err != nil {
		impossible(err)
		cell.SetCodepoint(0xFFFD)
	}
	return nil
}

func (c *reflowCursor) writeHyperlink(src *page.Page, id page.HyperlinkID) error {
	if c.page.HyperlinkCount() >= c.page.HyperlinkCapacity() {
		if err := c.increaseCapacity(HyperlinkCells); err != nil {
			return err
		}
	}

	if err := c.fitHyperlinkStrings(src, id); err != nil {
		return err
	}
	dst, err := c.page.AddHyperlinkFrom(src, id)
	if err != nil {
		d := HyperlinkBytes
		if err == page.ErrHyperlinkSetNeedsRehash {
			d = Rehash
		}
		if err := c.increaseCapacity(d); err != nil {
			return err
		}
		// The page is another one.
		if err := c.fitHyperlinkStrings(src, id); err != nil {
			return err
		}
		if dst, err = c.page.AddHyperlinkFrom(src, id); err != nil {
			impossible(err)
			return nil
		}
	}

	row, cell := c.page.RowAndCell(c.x, c.y)
	if err := c.page.SetHyperlink(row, c.x, dst); err != nil {
		impossible(err)
		c.page.Hyperlinks.Release(dst)
		cell.SetHyperlink(false)
	}
	return nil
}

func (c *reflowCursor) fitHyperlinkStrings(src *page.Page, id page.HyperlinkID) error {
	for !c.page.HyperlinkStringsFit(src, id) {
		if err := c.increaseCapacity(StringBytes); err != nil {
			return err
		}
	}
	return nil
}

func (c *reflowCursor) writeStyle(src *page.Page, id page.StyleID) error {
	var dst page.StyleID
	if c.style.src == src && c.style.from == id {
		// A cell before this one has a reference, so it is alive.
		dst = c.style.to
		c.page.Styles.Use(dst)
	} else {
		style := *src.Styles.Get(id)
		var err error
		if dst, err = c.page.Styles.AddWithID(style, id); err != nil {
			d := Styles
			if err == page.ErrNeedsRehash {
				d = Rehash
			}
			if err := c.increaseCapacity(d); err != nil {
				return err
			}
			if dst, err = c.page.Styles.AddWithID(style, id); err != nil {
				impossible(err)
				return nil
			}
		}
		c.style.src, c.style.from, c.style.to = src, id, dst
	}

	row, cell := c.page.RowAndCell(c.x, c.y)
	row.SetStyled(true)
	cell.SetStyleID(dst)
	return nil
}

// moveLastRowToNewPage moves the row of the cursor, which must be the last of
// the page, to a new page with the capacity for a source page.
func (c *reflowCursor) moveLastRowToNewPage(src *page.Page) {
	assert(c.y == int(c.page.Size.Rows)-1)
	assert(!c.pendingWrap)
	node, pg, x, y, total := c.node, c.page, c.x, c.y, c.totalRows

	c.newPage(src)
	c.x = x
	c.totalRows = total // it only moves

	row := pg.Row(y)
	if err := c.page.CloneRowFrom(pg, c.row(), row); err != nil {
		panic("pagelist: moving a row: " + err.Error())
	}
	c.list.moveRowPins(node, y, y+1, c.node, 0)

	pg.ResetRow(row)
	pg.Size.Rows--
	if pg.Size.Rows == 0 {
		c.list.pages.remove(node)
		c.list.destroyNode(node, reclaim)
	}
}

func (c *reflowCursor) increaseCapacity(d Dimension) error {
	// The total number of rows is not correct while rows are reflowed.
	c.list.PauseIntegrityChecks(true)
	n, err := c.list.IncreaseCapacity(c.node, d)
	c.list.PauseIntegrityChecks(false)
	if err != nil {
		return err
	}
	x, y, total := c.x, c.y, c.totalRows
	c.init(n)
	c.x, c.y, c.totalRows = x, y, total
	return nil
}

// forward moves the cursor to the next column, or sets the pending wrap.
func (c *reflowCursor) forward() {
	if c.x == c.cols()-1 {
		c.pendingWrap = true
	} else {
		c.x++
	}
}

// newPage moves the cursor to a new page with one row and the capacity for a
// source page.
func (c *reflowCursor) newPage(src *page.Page) {
	newRows := c.newRows
	n := c.list.createPage(c.newPageCapacity(src))
	n.page.Size.Rows = 1
	c.list.pages.insertAfter(c.node, n)
	c.init(n)
	c.newRows = newRows
}

// scrollOrNewPage moves the cursor to a new row, in a new page if there is no
// room.
func (c *reflowCursor) scrollOrNewPage(src *page.Page) {
	total := c.totalRows + 1
	if c.y == int(c.page.Capacity().Rows)-1 {
		c.newPage(src)
	} else {
		assert(c.y == int(c.page.Size.Rows)-1)
		c.page.Size.Rows++
		c.y++
		c.x = 0
		c.pendingWrap = false
	}
	c.totalRows = total
}
