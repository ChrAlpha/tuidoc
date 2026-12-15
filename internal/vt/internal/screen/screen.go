// Ported from Ghostty src/terminal/Screen.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

// Package screen has a screen: its contents and cursor.
package screen

import (
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/ansi"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/kitty"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/osc"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/page"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/pagelist"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/point"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/sgr"
)

// assert is for conditions that the source asserts.
func assert(ok bool) {
	if !ok {
		panic("screen: assertion failed")
	}
}

// must returns a result that must exist.
func must[T any](v T, ok bool) T {
	assert(ok)
	return v
}

// Screen is a screen. Use [New]. It is not safe for concurrent use.
type Screen struct {
	Pages *pagelist.List

	// noScrollback is not the same as a limit of 0 of the list, which keeps
	// at least two pages.
	noScrollback bool

	Cursor Cursor

	// SavedCursor is nil if no cursor is saved.
	SavedCursor *SavedCursor

	Charset CharsetState

	// ProtectedMode is the last mode, which some control sequences depend on.
	// Only a reset turns it off. Whether new characters are protected is in
	// the cursor.
	ProtectedMode ansi.ProtectedMode

	KittyKeyboard kitty.FlagStack

	SemanticPrompt SemanticPrompt

	Dirty Dirty
}

// Dirty are flags for the renderer, which clears them.
type Dirty struct {
	// HyperlinkHover is set when the link below the mouse changes, because
	// links can have many rows.
	HyperlinkHover bool
}

// SemanticPrompt is the state of OSC 133.
type SemanticPrompt struct {
	// Seen is set when the cursor enters a prompt or input. Until then no row
	// is marked as a prompt, so nothing has to be searched. Other code that
	// marks rows must set it.
	Seen bool

	// Click is how clicks in a prompt are handled, from the options of the
	// last command.
	Click SemanticClick
}

// SemanticClick is how clicks in a prompt are handled.
type SemanticClick struct {
	Kind   SemanticClickKind
	Events osc.ClickEvents // for ClickEvents
	Keys   osc.Click       // for ClickKeys
}

// SemanticClickKind is the kind of a [SemanticClick].
type SemanticClickKind uint8

const (
	// ClickNone ignores clicks.
	ClickNone SemanticClickKind = iota
	// ClickEvents reports clicks as mouse events.
	ClickEvents
	// ClickKeys sends cursor keys.
	ClickKeys
)

// Options are the options of a [Screen].
type Options struct {
	Cols, Rows int

	// MaxScrollbackBytes is the limit of the scrollback. nil is unlimited and
	// 0 disables it. Other values are raised to what the active area needs.
	MaxScrollbackBytes *int

	// MaxScrollbackLines is the limit of rows of the scrollback. nil is
	// unlimited. Only whole pages are removed, and there is at least one.
	MaxScrollbackLines *int
}

// DefaultOptions are for tests and other callers that do not care.
func DefaultOptions() Options { return Options{Cols: 80, Rows: 24, MaxScrollbackBytes: new(int)} }

// New returns an empty screen.
func New(o Options) *Screen {
	s := &Screen{
		Pages: pagelist.New(pagelist.Options{
			Cols:     o.Cols,
			Rows:     o.Rows,
			MaxSize:  o.MaxScrollbackBytes,
			MaxLines: o.MaxScrollbackLines,
		}),
		noScrollback: o.MaxScrollbackBytes != nil && *o.MaxScrollbackBytes == 0,
		Charset:      DefaultCharsetState,
	}
	s.Cursor = newCursor(s.Pages.TrackPin(pagelist.Pin{Node: s.Pages.First()}))
	return s
}

// newCursor returns a cursor at the top left.
func newCursor(p *pagelist.Pin) Cursor { return Cursor{Shape: CursorBlock, Pin: p} }

// NoScrollback reports whether the scrollback is disabled.
func (s *Screen) NoScrollback() bool { return s.noScrollback }

// SetNoScrollback sets whether the scrollback is disabled. It does not change
// the limit of the list.
func (s *Screen) SetNoScrollback(v bool) { s.noScrollback = v }

// AssertIntegrity checks the state of the screen but not the pages, if
// [page.SlowChecks] is set.
func (s *Screen) AssertIntegrity() {
	// Small enough to be inlined: the checks are off outside of tests, and
	// this is called for every print and cursor move.
	if page.SlowChecks {
		s.assertIntegrity()
	}
}

func (s *Screen) assertIntegrity() {
	c := &s.Cursor
	assert(c.X < s.Pages.Cols())
	assert(c.Y < s.Pages.Rows())

	// If these differ, the pin moved and the cursor was not reloaded.
	pt := must(s.Pages.PointFromPin(point.Active, *c.Pin))
	assert(c.X == pt.X)
	assert(c.Y == pt.Y)

	// The IDs must be ones of the page.
	if c.StyleID != 0 {
		assert(c.Page().Styles.RefCount(c.StyleID) > 0)
	}
	if c.HyperlinkID != 0 {
		assert(c.Page().Hyperlinks.RefCount(c.HyperlinkID) > 0)
	}
}

// Reset resets the screen like RIS: it removes the contents and the state of
// the cursor, character sets, the keyboard, and protection.
func (s *Screen) Reset() {
	s.Pages.Reset()

	// The list keeps tracked pins and moves them to the top left as garbage.
	// The one of the cursor is still used, and copies of it must not be
	// garbage.
	p := s.Cursor.Pin
	assert(p.Node == s.Pages.First())
	assert(p.X == 0)
	assert(p.Y == 0)
	p.Garbage = false
	s.Cursor = newCursor(p)

	s.SavedCursor = nil
	s.Charset = DefaultCharsetState
	s.KittyKeyboard = kitty.FlagStack{}
	s.ProtectedMode = ansi.ProtectedOff
	s.SemanticPrompt = SemanticPrompt{}
}

// Clone returns a copy of a region. If bottom is nil, the region ends at the
// end of that part of the screen. The viewport is the active area. If the
// region has less rows than the active area, blank ones are added.
//
// The copy has the contents, the position of the cursor if it is in the region,
// the state of OSC 133, and the dirty flags, and nothing else.
func (s *Screen) Clone(top point.Point, bottom *point.Point) *Screen {
	pins := map[*pagelist.Pin]*pagelist.Pin{}
	c := &Screen{
		Pages: s.Pages.Clone(pagelist.CloneOptions{
			Top: top, Bottom: bottom, TrackedPins: pins,
		}),
		noScrollback:   s.noScrollback,
		Charset:        DefaultCharsetState,
		SemanticPrompt: s.SemanticPrompt,
		Dirty:          s.Dirty,
	}

	// If the cursor is not in the region, use the top left.
	if p := pins[s.Cursor.Pin]; p != nil {
		if pt, ok := c.Pages.PointFromPin(point.Active, *p); ok {
			c.Cursor = newCursor(p)
			c.Cursor.X, c.Cursor.Y = pt.X, pt.Y
		}
	}
	if c.Cursor.Pin == nil {
		c.Cursor = newCursor(c.Pages.TrackPin(pagelist.Pin{Node: c.Pages.First()}))
	}

	c.AssertIntegrity()
	return c
}

// IncreaseCapacity increases the capacity of a page, see
// [pagelist.List.IncreaseCapacity]. It must be used instead of that, because it
// keeps the style and the link of the cursor.
func (s *Screen) IncreaseCapacity(n *pagelist.Node, d pagelist.Dimension) (*pagelist.Node, error) {
	// The list moves the pin of the cursor, so check this first.
	isCursor := n == s.Cursor.Pin.Node
	to, err := s.Pages.IncreaseCapacity(n, d)
	if err != nil {
		return nil, err
	}
	if isCursor {
		// The new page has no reference for the style and the link of the
		// cursor.
		assert(s.Cursor.Pin.Node == to)
		s.pageReplaced()
	}
	return to, nil
}

// ClonePartialRowGrowCapacity copies the cells in columns from x0 to x1 of a
// row to row y of a node, and increases the capacity as needed. It returns the
// node, which can be a new one. The source must be another page.
//
// Callers have already moved rows, so it panics if there is no room.
func (s *Screen) ClonePartialRowGrowCapacity(n *pagelist.Node, y int, src *page.Page, row *page.Row, x0, x1 int) *pagelist.Node {
	assert(src != n.Page())
	for {
		pg := n.Page()
		err := pg.ClonePartialRowFrom(src, pg.Row(y), row, x0, x1)
		if err == nil {
			return n
		}
		if n, err = s.IncreaseCapacity(n, pagelist.DimensionForError(err)); err != nil {
			panic("screen: increasing the capacity: " + err.Error())
		}
	}
}

// ViewportIsBottom reports whether the viewport is the active area.
func (s *Screen) ViewportIsBottom() bool { return s.Pages.Viewport() == pagelist.ViewportActive }

// EraseHistory removes the rows of the scrollback up to bottom, or all.
func (s *Screen) EraseHistory(bottom *point.Point) {
	defer s.AssertIntegrity()

	s.Pages.EraseHistory(bottom)
	s.CursorReload()
}

// EraseActive removes the rows of the active area up to y.
func (s *Screen) EraseActive(y int) {
	defer s.AssertIntegrity()
	s.Pages.EraseActive(y)
	s.CursorReload()
}

// ClearRows clears rows with the background of the cursor, and resets their
// metadata. If protected is set, it keeps protected cells and the metadata. If
// bottom is nil, it clears up to the end of that part of the screen.
//
// Rows that are blank already are not marked as dirty.
func (s *Screen) ClearRows(top point.Point, bottom *point.Point, protected bool) {
	defer s.AssertIntegrity()

	blankZero := s.BlankCell().IsZero()
	it := s.Pages.PageIterator(pagelist.RightDown, top, bottom)
	for c, ok := it.Next(); ok; c, ok = it.Next() {
		pg := c.Node.Page()
		rows := c.Rows()
		for i := range rows {
			row := &rows[i]
			if row.Blank() && blankZero {
				if !protected {
					row.ResetMetadata()
				}
				continue
			}
			if protected {
				s.ClearUnprotectedCells(pg, row, 0, int(pg.Size.Cols))
			} else {
				s.ClearCells(pg, row, 0, int(pg.Size.Cols))
				row.ResetMetadata()
			}
			row.SetDirty(true)
		}
	}
}

// ClearCells clears the cells of a row from left to end with the background of
// the cursor.
func (s *Screen) ClearCells(pg *page.Page, row *page.Row, left, end int) {
	if left == end {
		return
	}
	defer s.AssertIntegrity()
	pg.ClearCells(row, left, end, s.BlankCell())
}

// ClearUnprotectedCells is ClearCells without protected cells.
func (s *Screen) ClearUnprotectedCells(pg *page.Page, row *page.Row, left, end int) {
	cells := pg.Cells(row)
	for x := left; x < end; x++ {
		if cells[x].Protected() {
			continue
		}
		start := x
		for x < end && !cells[x].Protected() {
			x++
		}
		s.ClearCells(pg, row, start, x)
	}
	pg.AssertIntegrity()
	s.AssertIntegrity()
}

// SplitCellBoundary clears characters that are on both sides of the left edge
// of column x of the row of the cursor, because the cells there are about to be
// moved or cleared separately. x can be the number of columns. For cells from a
// to b, call it with a and with b+1.
//
// It clears a wide character with its spacer, a spacer head before a wide
// character at the start of the row, and a spacer head at the end. It does not
// change whether rows wrap, and does not know scrolling regions.
func (s *Screen) SplitCellBoundary(x int) {
	pin := s.Cursor.Pin
	pg := s.Cursor.Page()
	pg.PauseIntegrityChecks(true)
	defer pg.PauseIntegrityChecks(false)

	row := s.Cursor.Row()
	cells := pg.Cells(row)
	cols := len(cells)
	assert(x <= cols)

	if x == cols {
		// Only a spacer head at the end.
		if row.Wrap() && cells[cols-1].Wide() == page.SpacerHead {
			s.ClearCells(pg, row, cols-1, cols)
		}
		return
	}

	// The first cell can be a wide character with a spacer head in the previous
	// row.
	if x <= 1 && row.WrapContinuation() && cells[0].Wide() == page.WideChar {
		if prev, ok := pin.Up(1); ok {
			last := prev.Node.Cols() - 1
			if prev.Cells()[last].Wide() == page.SpacerHead {
				s.ClearCells(prev.Node.Page(), prev.Row(), last, last+1)
				// Callers only mark the row of the cursor.
				prev.MarkDirty()
			}
		}
	}
	if x == 0 {
		return
	}

	switch cells[x-1].Wide() {
	case page.SpacerHead:
		panic("screen: spacer head in the middle of a row")
	case page.WideChar:
		s.ClearCells(pg, row, x-1, x+1)
	}
}

// BlankCell returns a cell that has only the background of the cursor.
func (s *Screen) BlankCell() page.Cell {
	if s.Cursor.StyleID == 0 {
		return 0
	}
	c, _ := s.Cursor.Style.BgCell()
	return c
}

// SetAttribute changes the style of the cursor. If there is no room for the
// style, it does not change.
func (s *Screen) SetAttribute(a sgr.Attribute) error {
	old := s.Cursor.Style
	s.Cursor.Style = old.WithAttribute(a)
	return s.commitStyle(old)
}

// SetAttributes is [Screen.SetAttribute] with all attributes of a sequence. It
// adds only the resulting style.
func (s *Screen) SetAttributes(p sgr.Parser) error {
	old := s.Cursor.Style
	for a, ok := p.Next(); ok; a, ok = p.Next() {
		s.Cursor.Style = s.Cursor.Style.WithAttribute(a)
	}
	return s.commitStyle(old)
}

// commitStyle updates the ID of the style. If there is no room, it restores the
// old style, or the default style if there is no room for that either.
func (s *Screen) commitStyle(old page.Style) error {
	// Programs often set the same style again.
	if s.Cursor.Style == old {
		return nil
	}
	err := s.ManualStyleUpdate()
	if err != nil {
		s.Cursor.Style = old
		if s.ManualStyleUpdate() != nil {
			s.Cursor.Style = page.Style{}
			if s.ManualStyleUpdate() != nil {
				panic("screen: no room for the default style")
			}
		}
	}
	return err
}

// ManualStyleUpdate updates the ID after the style of the cursor was changed
// directly. It increases the capacity and splits the page as needed. If there
// is still no room, the ID is 0 and the style is as it was set. It never fails
// for the default style.
func (s *Screen) ManualStyleUpdate() error {
	defer s.AssertIntegrity()
	c := &s.Cursor
	pg := c.Page()
	if c.StyleID != 0 {
		pg.Styles.Release(c.StyleID)
	}

	// If the capacity has to be increased, the cursor must not seem to have
	// the old style.
	c.StyleID = 0
	if c.Style.IsDefault() {
		return nil
	}

	id, err := pg.Styles.Add(c.Style)
	if err != nil {
		d := pagelist.Styles
		if err == page.ErrNeedsRehash {
			// A page with the same capacity has a correct set.
			d = pagelist.Rehash
		}
		if _, err := s.IncreaseCapacity(c.Pin.Node, d); err != nil {
			// Split the page and hope that there is room then.
			if err := s.splitForCapacity(*c.Pin); err != nil {
				return err
			}
		}
		// One more always fits now, unless the split was not enough.
		id, err = c.Page().Styles.Add(c.Style)
		if err == page.ErrNeedsRehash {
			return nil
		} else if err != nil {
			return err
		}
	}
	c.StyleID = id
	return nil
}

// splitForCapacity splits a page so that the row of a pin is in the part that
// needs less capacity. It returns an error if the page can not be split.
func (s *Screen) splitForCapacity(p pagelist.Pin) error {
	// Both include the row.
	pg := p.Node.Page()
	above := page.NewLayout(pg.ExactRowCapacity(0, p.Y+1)).TotalSize
	below := page.NewLayout(pg.ExactRowCapacity(p.Y, p.Node.Rows())).TotalSize
	if above < below {
		// The row is a part of what moves, so keep it.
		if down, ok := p.Down(1); ok {
			p = down
		}
	}

	old := *s.Cursor.Pin
	if err := s.Pages.Split(p); err != nil {
		return err
	}
	if s.Cursor.Pin.Node == old.Node {
		return nil
	}

	// The style and the link are still in the old page. Its row is gone, so
	// only the new one is marked as dirty.
	to := *s.Cursor.Pin
	*s.Cursor.Pin = old
	to.MarkDirty()
	s.migratePin(to)
	return nil
}

// AppendGrapheme adds a codepoint to the cell at a column of the row of the
// cursor.
func (s *Screen) AppendGrapheme(x int, cp uint32) error {
	defer func() { s.Cursor.Page().AssertIntegrity() }()
	if s.appendGrapheme(x, cp) == nil {
		return nil
	}
	if _, err := s.IncreaseCapacity(s.Cursor.Pin.Node, pagelist.GraphemeBytes); err != nil {
		return err
	}
	return s.appendGrapheme(x, cp)
}

func (s *Screen) appendGrapheme(x int, cp uint32) error {
	pg := s.Cursor.Page()
	return pg.AppendGrapheme(pg.Row(s.Cursor.Pin.Y), x, cp)
}

// SetGraphemes sets the codepoints after the first one of the cell at a column
// of the row of the cursor. The cell must have one codepoint.
func (s *Screen) SetGraphemes(x int, cps []uint32) error {
	defer func() { s.Cursor.Page().AssertIntegrity() }()
	if s.setGraphemes(x, cps) == nil {
		return nil
	}
	if _, err := s.IncreaseCapacity(s.Cursor.Pin.Node, pagelist.GraphemeBytes); err != nil {
		return err
	}
	return s.setGraphemes(x, cps)
}

func (s *Screen) setGraphemes(x int, cps []uint32) error {
	pg := s.Cursor.Page()
	return pg.SetGraphemes(pg.Row(s.Cursor.Pin.Y), x, cps)
}

// StartHyperlink starts a link. If explicit is set it has an ID. Operations like
// switching screens can end it.
func (s *Screen) StartHyperlink(uri, id string, explicit bool) error {
	link := page.Hyperlink{Explicit: explicit, ID: id, URI: uri}
	if !explicit {
		link.ID = ""
		link.Implicit = s.Cursor.HyperlinkImplicitID
		s.Cursor.HyperlinkImplicitID++
	}
	for {
		var d pagelist.Dimension
		switch s.startHyperlinkOnce(link) {
		case nil:
			return nil
		case page.ErrStringAllocOutOfMemory:
			d = pagelist.StringBytes
		case page.ErrHyperlinkSetOutOfMemory:
			d = pagelist.HyperlinkBytes
		case page.ErrHyperlinkSetNeedsRehash:
			// A page with the same capacity has a correct set.
			d = pagelist.Rehash
		}
		if _, err := s.IncreaseCapacity(s.Cursor.Pin.Node, d); err != nil {
			if !explicit {
				s.Cursor.HyperlinkImplicitID--
			}
			return err
		}
		s.AssertIntegrity()
	}
}

// startHyperlinkOnce starts a link if there is room in the page.
func (s *Screen) startHyperlinkOnce(link page.Hyperlink) error {
	s.EndHyperlink()
	id, err := s.Cursor.Page().InsertHyperlink(link)
	if err != nil {
		return err
	}
	s.Cursor.Hyperlink = &link
	s.Cursor.HyperlinkID = id
	return nil
}

// EndHyperlink ends the link, if there is one.
func (s *Screen) EndHyperlink() {
	c := &s.Cursor
	if c.HyperlinkID == 0 {
		assert(c.Hyperlink == nil)
		return
	}
	// Cells have references of their own.
	c.Page().Hyperlinks.Release(c.HyperlinkID)
	c.HyperlinkID = 0
	c.Hyperlink = nil
}

// CursorSetHyperlink sets the link of the cell of the cursor. There must be one.
func (s *Screen) CursorSetHyperlink() error {
	c := &s.Cursor
	assert(c.HyperlinkID != 0)
	for c.HyperlinkID != 0 {
		pg := c.Page()
		if pg.SetHyperlink(pg.Row(c.Pin.Y), c.Pin.X, c.HyperlinkID) == nil {
			pg.Hyperlinks.Use(c.HyperlinkID)
			return nil
		}

		// The map is full. Increasing the capacity adds the link of the cursor
		// to the new page again, so there must also be room for that.
		for c.Hyperlink != nil && !c.Page().StringFits(len(c.Hyperlink.URI)) {
			if _, err := s.IncreaseCapacity(c.Pin.Node, pagelist.StringBytes); err != nil {
				return err
			}
		}
		if _, err := s.IncreaseCapacity(c.Pin.Node, pagelist.HyperlinkCells); err != nil {
			return err
		}
		// The link can be gone now, if there was no room.
	}
	return nil
}

// CursorSetOutput says that output of a command follows.
func (s *Screen) CursorSetOutput() {
	s.Cursor.SemanticContent = page.SemanticOutput
	s.Cursor.SemanticContentClearEOL = false
}

// CursorSetInput says that input follows. With clearEOL it ends with the line.
func (s *Screen) CursorSetInput(clearEOL bool) {
	// The next rows are marked as continuations of the prompt.
	s.SemanticPrompt.Seen = true
	s.Cursor.SemanticContent = page.SemanticInput
	s.Cursor.SemanticContentClearEOL = clearEOL
}

// CursorSetPrompt says that a prompt follows, and marks the row.
func (s *Screen) CursorSetPrompt(kind osc.PromptKind) {
	s.SemanticPrompt.Seen = true
	s.Cursor.SemanticContent = page.SemanticPromptContent
	s.Cursor.SemanticContentClearEOL = false
	m := page.PromptPrimary
	if kind == osc.PromptContinuation || kind == osc.PromptSecondary {
		m = page.PromptContinuation
	}
	s.Cursor.Row().SetSemanticPrompt(m)
}
