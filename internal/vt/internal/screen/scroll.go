// Ported from Ghostty src/terminal/Screen.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package screen

import (
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/page"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/pagelist"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/point"
)

// CursorDownScroll scrolls the active area by one row and keeps the cursor in
// the last row, where it must be.
func (s *Screen) CursorDownScroll() {
	assert(s.Cursor.Y == s.Pages.Rows()-1)
	defer s.AssertIntegrity()

	c := &s.Cursor
	switch {
	case s.noScrollback && s.Pages.Rows() == 1:
		pg, row := c.Page(), c.Row()
		s.ClearCells(pg, row, 0, int(pg.Size.Cols))
		row.Reset()

	case s.noScrollback:
		// EraseRow moves the pin of the cursor up, but the cursor stays. The
		// page stays the same, so this does not need changePin. EraseRow marks
		// the rows as dirty.
		old := *c.Pin
		s.Pages.EraseRow(point.Active.At(0, 0))
		*c.Pin = old

	default:
		old := *c.Pin
		s.Pages.Grow()

		if c.Pin.Node != old.Node {
			// The page of the cursor was pruned, with its style and its link.
			// This is only possible with one row: otherwise the old row is
			// still in the active area. The pin was moved to the top left of
			// the next page as garbage, which is the right row.
			p := *c.Pin
			p.X = c.X
			p.Garbage = false
			s.checkScrolled(p)
			*c.Pin = p
			s.pageReplaced()
		} else {
			p := must(c.Pin.Down(1))
			s.checkScrolled(p)
			if p.Node == c.Pin.Node {
				s.CursorMarkDirty()
				*c.Pin = p
			} else {
				s.changePin(p)
			}
		}

		// The new row is always empty. If it is marked so, printing does not
		// have to look at its cells.
		c.Row().MarkCleared()
	}

	s.cursorRowFillBackground()
}

// checkScrolled checks that a pin is at the position of the cursor.
func (s *Screen) checkScrolled(p pagelist.Pin) {
	if page.SlowChecks {
		pt := must(s.Pages.PointFromPin(point.Active, p))
		assert(pt.X == s.Cursor.X)
		assert(pt.Y == s.Cursor.Y)
	}
}

// CursorScrollAbove scrolls the rows up to the cursor. The rows below stay.
//
// Moving these rows would mean to move the whole scrollback. Instead it adds a
// row at the end, and moves the rows below the cursor down.
func (s *Screen) CursorScrollAbove() {
	// The cursor changes the row, and so how the text of the old row is drawn.
	s.CursorMarkDirty()

	c := &s.Cursor
	if c.Y == s.Pages.Rows()-1 {
		s.CursorDownScroll()
		return
	}
	defer s.AssertIntegrity()

	old := *c.Pin
	fresh := s.Pages.Grow()
	if fresh == nil && c.Pin.Node == s.Pages.Last() {
		// All rows to move are in one page, and the style and the link of the
		// cursor stay there.
		assert(old.Node == c.Pin.Node)
		*c.Pin = must(c.Pin.Down(1))
		s.Pages.RotateRowsDown(c.Pin.Node, c.Pin.Y)
	} else {
		s.cursorScrollAboveRotate(fresh)
	}
	s.cursorRowFillBackground()
}

// cursorScrollAboveRotate moves the rows below the cursor down, over several
// pages. fresh is the last page if it is new. For example:
//
//	     +----------+ = page 0
//	 ... :          :
//	    +-------------+ active
//	4302 |1A        | | 0
//	4303 |2B        | | 1
//	     :^         : :   cursor
//	4304 |3C        | | 2
//	     +----------+ :
//	     +----------+ : = page 1
//	   0 |4D        | | 3
//	   1 |5E        | | 4
//	     +----------+ :
//	    +-------------+
func (s *Screen) cursorScrollAboveRotate(fresh *pagelist.Node) {
	assert(fresh == nil || fresh == s.Pages.Last())

	c := &s.Cursor
	s.changePin(must(c.Pin.Down(1)))

	// In each page after the cursor, move the rows down and copy the last row
	// of the page before to the top.
	n := s.Pages.Last()
	for n != c.Pin.Node {
		prev := n.Prev()
		if n != fresh { // which has one row
			s.Pages.RotateRowsDown(n, 0)
		}
		pg := prev.Page()
		n = s.ClonePartialRowGrowCapacity(n, 0, pg, pg.Row(prev.Rows()-1), 0, s.Pages.Cols())
		n.Page().Dirty = true
		n = prev
	}

	// The last row of the page of the cursor was copied. Use it for the row of
	// the cursor, without its metadata.
	s.Pages.RotateRowsDown(n, c.Pin.Y)
	pg, row := c.Page(), c.Row()
	s.ClearCells(pg, row, 0, int(pg.Size.Cols))
	row.Reset()
}

// CursorScrollRegionUp scrolls the rows from limit rows above the cursor to the
// cursor up by one, over the full width. The first one is lost, and the row of
// the cursor becomes blank. The cursor stays. limit must be at least 1.
func (s *Screen) CursorScrollRegionUp(limit int) {
	assert(limit >= 1)
	c := &s.Cursor
	assert(c.Y >= limit)
	defer s.AssertIntegrity()

	if c.Pin.Y >= limit {
		// The rows are in one page.
		top := c.Pin.Y - limit
		pg := c.Page()
		s.ClearCells(pg, pg.Row(top), 0, int(pg.Size.Cols))
		s.Pages.RotateRowsUp(c.Pin.Node, top, c.Pin.Y, c.Pin)
		return
	}

	// EraseRowBounded moves the pin of the cursor up, possibly to the previous
	// page, but the cursor stays. The page stays the same, so this does not
	// need changePin.
	old := *c.Pin
	s.Pages.EraseRowBounded(point.Active.At(0, c.Y-limit), limit)
	*c.Pin = old
	s.cursorRowFillBackground()
}

// cursorRowFillBackground fills the row of the cursor, which must be blank, with
// the background of the cursor.
func (s *Screen) cursorRowFillBackground() {
	if blank := s.BlankCell(); !blank.IsZero() {
		pg := s.Cursor.Page()
		pg.ClearCells(s.Cursor.Row(), 0, int(pg.Size.Cols), blank)
	}
}

// ScrollActive moves the viewport to the active area.
func (s *Screen) ScrollActive() { s.scroll(s.Pages.ScrollActive) }

// ScrollTop moves the viewport to the start of the scrollback.
func (s *Screen) ScrollTop() { s.scroll(s.Pages.ScrollTop) }

// ScrollPin moves the viewport to a row.
func (s *Screen) ScrollPin(p pagelist.Pin) { s.scroll(func() { s.Pages.ScrollPin(p) }) }

// ScrollRow moves the viewport to a row of the screen.
func (s *Screen) ScrollRow(n int) { s.scroll(func() { s.Pages.ScrollRow(n) }) }

// ScrollDeltaRow moves the viewport by rows.
func (s *Screen) ScrollDeltaRow(n int) { s.scroll(func() { s.Pages.ScrollDeltaRow(n) }) }

// ScrollDeltaPrompt moves the viewport by prompts.
func (s *Screen) ScrollDeltaPrompt(n int) { s.scroll(func() { s.Pages.ScrollDeltaPrompt(n) }) }

func (s *Screen) scroll(f func()) {
	defer s.AssertIntegrity()
	f()
}

// ScrollClear moves everything up to the last row with text into the scrollback.
// If the row of the cursor is still in the active area, the cursor stays in it,
// and otherwise it moves to the top left. It keeps its style and its link. The
// viewport does not change.
func (s *Screen) ScrollClear() {
	defer s.AssertIntegrity()

	// Adding rows can prune the page of the cursor, with its style and its
	// link. The pin is garbage then, but is at the right position.
	old := s.Cursor.Pin.Node
	s.Pages.ScrollClear()
	if s.Cursor.Pin.Node != old {
		s.Cursor.Pin.Garbage = false
		s.pageReplaced()
	} else {
		s.CursorReload()
	}
}

// Resize are the options of [Screen.Resize].
type Resize struct {
	Cols, Rows int

	// NoReflow truncates rows instead of wrapping them again.
	NoReflow bool

	// PromptRedraw is what a shell draws again if the cursor is in a prompt.
	// It is cleared.
	PromptRedraw PromptRedraw

	// KeepScrollback prevents that rows move from the scrollback back into the
	// active area, see [pagelist.Resize].
	KeepScrollback bool
}

// PromptRedraw is what a shell draws again after a resize.
type PromptRedraw uint8

const (
	// RedrawNothing keeps the prompt.
	RedrawNothing PromptRedraw = iota
	// RedrawLast is the row of the cursor.
	RedrawLast
	// RedrawPrompt is all rows of the prompt and everything below.
	RedrawPrompt
)

// Resize changes the size of the screen. If the scrollback gets too large, it
// loses rows.
func (s *Screen) Resize(o Resize) {
	defer s.AssertIntegrity()
	c := &s.Cursor

	// Pins follow the contents if they are wrapped again.
	var savedPin *pagelist.Pin
	if sc := s.SavedCursor; sc != nil {
		if p, ok := s.Pages.Pin(point.Active.At(sc.X, sc.Y)); ok {
			savedPin = s.Pages.TrackPin(p)
			defer s.Pages.UntrackPin(savedPin)
		}
	}

	// The start of the prompt is found with the marks of rows, which wrapping
	// changes, so find it before.
	var promptPin *pagelist.Pin
	var blank *pagelist.ResizeBlank
	if p, ok := s.promptRedrawStart(o.PromptRedraw); ok {
		promptPin = s.Pages.TrackPin(p)
		defer s.Pages.UntrackPin(promptPin)
		blank = &pagelist.ResizeBlank{Start: promptPin, ToBottom: o.PromptRedraw == RedrawPrompt}
	}

	// The style and the link are in the page, which can be replaced. Remove
	// them, and add them again when it is clear in which page the cursor is.
	//
	// The source keeps other references to them while it resizes, so that it
	// can restore the cursor after an error. There are no errors here, but
	// without the references entries could be reused by the resize, and the
	// capacity that it needs would be different.
	node, serial := c.Pin.Node, c.Pin.Node.Serial()
	st, styleID := c.Style, c.StyleID
	link, linkID := c.Hyperlink, c.HyperlinkID
	pg := node.Page()
	if styleID != 0 {
		pg.Styles.Use(styleID)
	}
	if linkID != 0 {
		pg.Hyperlinks.Use(linkID)
	}

	c.Style = page.Style{}
	if s.ManualStyleUpdate() != nil {
		panic("screen: no room for the default style")
	}
	if linkID != 0 {
		c.Page().Hyperlinks.Release(linkID)
		c.HyperlinkID = 0
		c.Hyperlink = nil
	}

	s.Pages.Resize(pagelist.Resize{
		Cols:           o.Cols,
		Rows:           o.Rows,
		NoReflow:       o.NoReflow,
		Cursor:         &pagelist.ResizeCursor{X: c.X, Y: c.Y, Pin: c.Pin},
		KeepScrollback: o.KeepScrollback,
		Blank:          blank,
	})

	// The list always keeps a page of scrollback.
	if s.noScrollback {
		s.Pages.EraseHistory(nil)
	}
	s.CursorReload()

	// Erasing can make the pin garbage, but the cursor stays where it moved.
	c.Pin.Garbage = false

	// If the cursor is not in the last column anymore, the next character is in
	// the next one and does not wrap.
	if c.PendingWrap && c.X != o.Cols-1 {
		c.PendingWrap = false
		s.CursorRight(1)
	}

	// This is before the style is restored, so cells get the default style. If
	// rows were wrapped again, they are blank already.
	if promptPin != nil {
		s.clearPromptForRedraw(*promptPin, o.PromptRedraw)
	}

	c.Style = st
	if s.ManualStyleUpdate() != nil {
		c.Style = page.Style{}
		c.StyleID = 0
	}

	if savedPin != nil {
		sc := s.SavedCursor
		if pt, ok := s.Pages.PointFromPin(point.Active, *savedPin); ok {
			sc.X, sc.Y = pt.X, pt.Y
			if sc.PendingWrap && sc.X != o.Cols-1 {
				sc.PendingWrap = false
				sc.X++
			}
		} else {
			// It is not in the active area anymore. Nothing says where it
			// should be.
			sc.X, sc.Y, sc.PendingWrap = 0, 0, false
		}
	}

	if link != nil {
		_ = s.StartHyperlink(link.URI, link.ID, link.Explicit)
	}

	// If the page is still the same, it has the references from above. Nodes
	// are reused, so also compare the generation.
	same := c.Pin.Node == node && node.Serial() == serial
	if page.SlowChecks {
		assert(same == s.Pages.NodeIsValid(node, serial))
	}
	if same {
		pg := node.Page()
		if styleID != 0 {
			pg.Styles.Release(styleID)
		}
		if linkID != 0 {
			pg.Hyperlinks.Release(linkID)
		}
	}
}

// promptRedrawStart returns the first row that is drawn again. ok is false if
// the cursor is not in a prompt.
func (s *Screen) promptRedrawStart(r PromptRedraw) (_ pagelist.Pin, ok bool) {
	// This does not use the mark of the row: some shells do not mark the next
	// rows of input.
	if s.Cursor.SemanticContent == page.SemanticOutput {
		return pagelist.Pin{}, false
	}
	switch r {
	case RedrawLast:
		return s.Cursor.Pin.Left(s.Cursor.X), true
	case RedrawPrompt:
		it := s.Cursor.Pin.PromptIterator(pagelist.LeftUp, pagelist.Pin{})
		return it.Next()
	}
	return pagelist.Pin{}, false
}

// clearPromptForRedraw clears the rows that are drawn again. They are not
// removed, because the shell expects them.
func (s *Screen) clearPromptForRedraw(start pagelist.Pin, r PromptRedraw) {
	it := start.RowIterator(pagelist.RightDown, pagelist.Pin{})
	for p, ok := it.Next(); ok; p, ok = it.Next() {
		pg := p.Node.Page()
		s.ClearCells(pg, p.Row(), 0, int(pg.Size.Cols))
		if r == RedrawLast {
			return
		}
	}
}
