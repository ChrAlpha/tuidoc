// Ported from Ghostty src/terminal/Screen.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package screen

import (
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/charset"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/page"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/pagelist"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/point"
)

// CursorStyle is how the cursor looks. Whether it blinks is a mode.
type CursorStyle uint8

// Cursor styles.
const (
	CursorBar       CursorStyle = iota // DECSCUSR 5 and 6
	CursorBlock                        // DECSCUSR 1 and 2
	CursorUnderline                    // DECSCUSR 3 and 4

	// CursorBlockHollow is a block with an empty center. It is reported as
	// CursorBlock.
	CursorBlockHollow
)

// Cursor is the position and the pen of the cursor.
//
// It has no pointers to the row and the cell, because the memory of a page can
// be replaced. Code that writes many cells gets them once with [Cursor.Page],
// and must get them again after anything that can replace memory, see
// docs/port.md of vtcore.
type Cursor struct {
	// X and Y are the position in the active area.
	X, Y int

	// Shape is how the cursor looks.
	Shape CursorStyle

	// PendingWrap is set in the last column. The next character wraps.
	PendingWrap bool

	// Protected is set on new characters.
	Protected bool

	// Style is the style of new characters. StyleID is its ID in the page of
	// the cursor. See [Screen.ManualStyleUpdate].
	Style   page.Style
	StyleID page.StyleID

	// HyperlinkID is the ID of the link in the page of the cursor. Hyperlink
	// is a copy of it, or nil if there is none.
	HyperlinkID page.HyperlinkID
	Hyperlink   *page.Hyperlink

	// HyperlinkImplicitID is the next ID of a link without an ID. It wraps
	// around, so IDs can repeat.
	HyperlinkImplicitID uint32

	// SemanticContent is set on new characters.
	SemanticContent         page.SemanticContent
	SemanticContentClearEOL bool

	// Pin is the tracked position.
	Pin *pagelist.Pin
}

// Page returns the page of the cursor.
func (c *Cursor) Page() *page.Page { return c.Pin.Node.Page() }

// Row returns the row of the cursor.
func (c *Cursor) Row() *page.Row { return c.Pin.Row() }

// Cell returns the cell of the cursor.
func (c *Cursor) Cell() *page.Cell { return c.Pin.Cell() }

// SavedCursor is a saved cursor.
type SavedCursor struct {
	X, Y        int
	Style       page.Style
	Protected   bool
	PendingWrap bool
	Origin      bool
	Charset     CharsetState
}

// CharsetState is the state of the character sets.
type CharsetState struct {
	// Charsets are the character sets of the slots.
	Charsets [4]charset.Charset

	// GL is the slot for characters up to 127, and GR the one for 8-bit
	// characters.
	GL, GR charset.Slot

	// SingleShift is the slot for the next character only, if HasSingleShift
	// is set.
	SingleShift    charset.Slot
	HasSingleShift bool
}

// DefaultCharsetState is the state after a reset.
var DefaultCharsetState = CharsetState{GL: charset.G0, GR: charset.G2}

// CursorCellRight returns the cell n columns to the right of the cursor.
func (s *Screen) CursorCellRight(n int) *page.Cell {
	assert(s.Cursor.X+n < s.Pages.Cols())
	return s.cursorCell(s.Cursor.X + n)
}

// CursorCellLeft returns the cell n columns to the left of the cursor.
func (s *Screen) CursorCellLeft(n int) *page.Cell {
	assert(s.Cursor.X >= n)
	return s.cursorCell(s.Cursor.X - n)
}

func (s *Screen) cursorCell(x int) *page.Cell {
	pg := s.Cursor.Page()
	return pg.Cell(pg.Row(s.Cursor.Pin.Y), x)
}

// CursorCellEndOfPrev returns the last cell of the row above the cursor.
func (s *Screen) CursorCellEndOfPrev() *page.Cell {
	assert(s.Cursor.Y > 0)
	p := must(s.Cursor.Pin.Up(1))
	p.X = p.Node.Cols() - 1
	return p.Cell()
}

// CursorRight moves the cursor right. There must be enough columns.
func (s *Screen) CursorRight(n int) {
	assert(s.Cursor.X+n < s.Pages.Cols())
	defer s.AssertIntegrity()
	s.Cursor.Pin.X += n
	s.Cursor.X += n
}

// CursorLeft moves the cursor left. There must be enough columns.
func (s *Screen) CursorLeft(n int) {
	assert(s.Cursor.X >= n)
	defer s.AssertIntegrity()
	s.Cursor.Pin.X -= n
	s.Cursor.X -= n
}

// CursorUp moves the cursor up. There must be enough rows.
func (s *Screen) CursorUp(n int) {
	assert(s.Cursor.Y >= n)
	defer s.AssertIntegrity()
	s.Cursor.Y -= n // before changePin
	s.changePin(must(s.Cursor.Pin.Up(n)))
}

// CursorRowUp returns the row n rows above the cursor.
func (s *Screen) CursorRowUp(n int) *page.Row {
	assert(s.Cursor.Y >= n)
	return must(s.Cursor.Pin.Up(n)).Row()
}

// CursorDown moves the cursor down. There must be enough rows.
func (s *Screen) CursorDown(n int) {
	assert(s.Cursor.Y+n < s.Pages.Rows())
	defer s.AssertIntegrity()
	s.Cursor.Y += n // before changePin
	s.changePin(must(s.Cursor.Pin.Down(n)))
}

// CursorHorizontalAbsolute moves the cursor to a column.
func (s *Screen) CursorHorizontalAbsolute(x int) {
	assert(x < s.Pages.Cols())
	defer s.AssertIntegrity()
	s.Cursor.Pin.X = x
	s.Cursor.X = x
}

// CursorAbsolute moves the cursor to a position in the active area.
func (s *Screen) CursorAbsolute(x, y int) {
	assert(x < s.Pages.Cols())
	assert(y < s.Pages.Rows())
	defer s.AssertIntegrity()

	p := *s.Cursor.Pin
	switch {
	case y < s.Cursor.Y:
		p = must(p.Up(s.Cursor.Y - y))
	case y > s.Cursor.Y:
		p = must(p.Down(y - s.Cursor.Y))
	}
	p.X = x
	s.Cursor.X, s.Cursor.Y = x, y // before changePin
	s.changePin(p)
}

// CursorReload sets the position from the pin, after the pin moved. If the pin
// is not in the active area anymore, the cursor moves to the top left.
func (s *Screen) CursorReload() {
	defer s.AssertIntegrity()
	pt, ok := s.Pages.PointFromPin(point.Active, *s.Cursor.Pin)
	if !ok {
		// The IDs of the style and the link are only valid in the page of the
		// pin, so the pin must not be written directly.
		s.Cursor.X, s.Cursor.Y = 0, 0 // before changePin
		s.changePin(must(s.Pages.Pin(point.Active.At(0, 0))))

		// The capacity of the page may have been increased.
		pt = must(s.Pages.PointFromPin(point.Active, *s.Cursor.Pin))
	}
	s.Cursor.X, s.Cursor.Y = pt.X, pt.Y
}

// CursorCopy copies another cursor, possibly of another screen. Its position
// must be in this screen. Without hyperlink, the cursor has no link after it.
func (s *Screen) CursorCopy(other Cursor, hyperlink bool) error {
	assert(other.X < s.Pages.Cols())
	assert(other.Y < s.Pages.Rows())

	// The link is from the page of the other cursor, which may be one of ours
	// that is about to change. Get it first.
	var link page.Hyperlink
	hyperlink = hyperlink && other.HyperlinkID != 0
	if hyperlink {
		link = other.Page().Hyperlink(other.HyperlinkID)
	}

	s.EndHyperlink()

	old := s.Cursor
	s.Cursor = other
	if other.SemanticContent != page.SemanticOutput {
		// Rows can be marked as prompts.
		s.SemanticPrompt.Seen = true
	}

	// The old style has to be released from the page it is in, the link is
	// done below, and the position is one of this screen.
	s.Cursor.StyleID = old.StyleID
	s.Cursor.HyperlinkID = 0
	s.Cursor.Hyperlink = nil
	s.Cursor.Pin = old.Pin
	s.Cursor.X, s.Cursor.Y = old.X, old.Y

	if err := s.ManualStyleUpdate(); err != nil {
		// The old style is already released, so it can not be restored.
		s.Cursor = old
		s.Cursor.Style = page.Style{}
		s.Cursor.StyleID = 0
		return err
	}

	s.CursorAbsolute(other.X, other.Y)

	if hyperlink {
		// If there is no room for the link, it is dropped.
		_ = s.StartHyperlink(link.URI, link.ID, link.Explicit)
	}
	return nil
}

// changePin moves the pin of the cursor. All other code that moves it to
// another page must take care of the style and the link, which are in a page.
//
// This can increase the capacity of the new page and so change the pin again.
func (s *Screen) changePin(p pagelist.Pin) {
	// The cursor has an influence on how runs of text are drawn.
	if !s.Cursor.Pin.Eql(p) {
		s.CursorMarkDirty()
		p.MarkDirty()
	}
	s.migratePin(p)
}

// migratePin is changePin without marking rows as dirty.
func (s *Screen) migratePin(p pagelist.Pin) {
	c := &s.Cursor
	if c.Pin.Node == p.Node {
		*c.Pin = p
		return
	}

	// Release the style and the link from the old page. This does not use
	// ManualStyleUpdate, because the position may already be the new one.
	old := c.Page()
	st := c.Style
	styled := c.StyleID != 0
	if styled {
		old.Styles.Release(c.StyleID)
		c.Style = page.Style{}
		c.StyleID = 0
	}
	link := c.Hyperlink
	if link != nil {
		old.Hyperlinks.Release(c.HyperlinkID)
		c.HyperlinkID = 0
		c.Hyperlink = nil
	}

	*c.Pin = p

	if styled {
		c.Style = st
		if s.ManualStyleUpdate() != nil {
			c.Style = page.Style{}
			c.StyleID = 0
		}
	}
	if link != nil {
		_ = s.StartHyperlink(link.URI, link.ID, link.Explicit)
	}
}

// pageReplaced adds the style and the link of the cursor to the page of the
// pin, after the old page is gone and the list moved the pin. If there is no
// room, they are dropped.
func (s *Screen) pageReplaced() {
	c := &s.Cursor
	if c.StyleID != 0 {
		id, err := c.Page().Styles.Add(c.Style)
		if err != nil {
			c.Style = page.Style{}
		}
		c.StyleID = id
	}
	if link := c.Hyperlink; link != nil {
		c.HyperlinkID = 0
		c.Hyperlink = nil
		_ = s.startHyperlinkOnce(*link)
	}
	s.CursorReload()
}

// CursorMarkDirty marks the row of the cursor as dirty.
func (s *Screen) CursorMarkDirty() { s.Cursor.Row().SetDirty(true) }

// CursorResetWrap resets the pending wrap and that the row of the cursor wraps,
// with the spacer head and the continuation in the next row. It does not know
// scrolling regions.
func (s *Screen) CursorResetWrap() {
	c := &s.Cursor
	c.PendingWrap = false
	row := c.Row()
	if !row.Wrap() {
		return
	}
	row.SetWrap(false)
	if next, ok := c.Pin.Down(1); ok {
		next.Row().SetWrapContinuation(false)
	}
	last := c.Pin.Node.Cols() - 1
	if c.Pin.Cells()[last].Wide() == page.SpacerHead {
		s.ClearCells(c.Page(), row, last, last+1)
	}
}
