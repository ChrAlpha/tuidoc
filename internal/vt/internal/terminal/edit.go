// Ported from Ghostty src/terminal/Terminal.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package terminal

import (
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/ansi"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/mode"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/page"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/pagelist"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/point"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/screen"
)

// Index moves the cursor down. At the bottom of the region it scrolls the region
// instead, with scrollback if it starts at the top of the screen and has all
// columns.
func (t *Terminal) Index() {
	t.index()

	// Scrolling can be to a new row, so this is after it.
	c := t.cursor()
	switch {
	case c.SemanticContent == page.SemanticOutput:
		assert(!c.SemanticContentClearEOL)
	case c.SemanticContentClearEOL:
		c.SemanticContent = page.SemanticOutput
		c.SemanticContentClearEOL = false
	default:
		// For shells that do not mark continuation lines. SemanticPrompt
		// handles that this can be wrong.
		c.Row().SetSemanticPrompt(page.PromptContinuation)
	}
}

func (t *Terminal) index() {
	s := t.Screen()
	c := &s.Cursor
	r := t.Region
	c.PendingWrap = false

	if c.Y < r.Top || c.Y > r.Bottom {
		if c.Y < t.Rows-1 {
			s.CursorDown(1)
		}
		return
	}
	if c.Y < r.Bottom {
		s.CursorDown(1)
		return
	}
	if c.X < r.Left || c.X > r.Right {
		return
	}
	if r.Top == 0 && t.fullWidth() {
		t.scrollOut(1)
	}

	// Without scrollback there is no reason to create it, but the scrolling of
	// a region needs two rows.
	switch {
	case r.Top == 0 && t.fullWidth() && (!s.NoScrollback() || r.Bottom == 0):
		s.CursorScrollAbove()
	case !t.fullWidth():
		t.ScrollUp(1)
	default:
		s.CursorScrollRegionUp(r.Bottom - r.Top)
	}
}

// ReverseIndex moves the cursor up. At the top of the region it scrolls the
// region instead.
func (t *Terminal) ReverseIndex() {
	c, r := t.cursor(), t.Region
	if c.Y != r.Top || c.X < r.Left || c.X > r.Right {
		t.CursorUp(1)
		return
	}
	t.ScrollDown(1)
}

// keepCursor returns a function that restores the position of the cursor.
func (t *Terminal) keepCursor() func() {
	s := t.Screen()
	x, y, wrap := s.Cursor.X, s.Cursor.Y, s.Cursor.PendingWrap
	return func() {
		s.CursorAbsolute(x, y)
		s.Cursor.PendingWrap = wrap
	}
}

// ScrollDown inserts n rows at the top of the region.
func (t *Terminal) ScrollDown(n int) {
	defer t.keepCursor()()
	t.Screen().CursorAbsolute(t.Region.Left, t.Region.Top)
	t.InsertLines(n)
}

// ScrollUp removes n rows from the top of the region. If it starts at the top of
// the screen and has all columns, they go to the scrollback. Without scrollback,
// this is only faster if the region is the whole screen.
func (t *Terminal) ScrollUp(n int) {
	s := t.Screen()
	defer t.keepCursor()()

	r := t.Region
	n = min(n, r.Bottom-r.Top+1)
	top := r.Top == 0 && t.fullWidth()
	if top && n > 0 {
		t.scrollOut(n)
	}
	if top && (!s.NoScrollback() || r.Bottom == t.Rows-1) {
		s.CursorAbsolute(0, r.Bottom)
		for range n {
			s.CursorScrollAbove()
		}
		return
	}
	s.CursorAbsolute(r.Left, r.Top)
	t.DeleteLines(n)
}

// scrollOut calls ScrollOut on the primary screen. The region must start at
// the first row and have all columns.
func (t *Terminal) scrollOut(n int) {
	if t.ScrollOut != nil && t.Screens.ActiveKey() == screen.Primary {
		t.ScrollOut(n)
	}
}

// rowWillBeShifted is called before a part of a row is moved. It clears what
// would be split.
func (t *Terminal) rowWillBeShifted(pg *page.Page, row *page.Row) {
	cells := pg.Cells(row)
	left, right := t.Region.Left, t.Region.Right

	// If the last column moves, or a wide character in the first one, a spacer
	// head does not belong to it any longer. Whole rows keep it.
	if !t.fullWidth() && (right == t.Cols-1 || left < 2) {
		if end := &cells[len(cells)-1]; end.Wide() == page.SpacerHead {
			end.SetWide(page.Narrow)
		}
	}

	clearWide := func(x int) {
		if cells[x].HasGrapheme() {
			pg.ClearGrapheme(row, x)
			pg.UpdateRowGraphemeFlag(row)
		}
		cells[x].SetCodepoint(0)
		cells[x].SetWide(page.Narrow)
		cells[x+1].SetWide(page.Narrow)
	}
	if cells[left].Wide() == page.SpacerTail {
		clearWide(left - 1)
	}
	if cells[right].Wide() == page.WideChar {
		clearWide(right)
	}
}

// clearWrap says that a row does not wrap into the next one any longer. xterm
// keeps the flag, but it does not wrap rows again when it is resized.
func clearWrap(p pagelist.Pin) {
	pg := p.Node.Page()
	row := pg.Row(p.Y)
	if !row.Wrap() {
		return
	}
	row.SetWrap(false)
	row.SetDirty(true)
	cells := pg.Cells(row)
	if end := &cells[len(cells)-1]; end.Wide() == page.SpacerHead {
		end.SetWide(page.Narrow)
	}
}

// clearWrapContinuation says that a row does not continue the one before it.
func clearWrapContinuation(p pagelist.Pin) {
	if row := p.Row(); row.WrapContinuation() {
		row.SetWrapContinuation(false)
		row.SetDirty(true)
	}
}

// lines is an operation that moves rows of the region from the cursor down.
type lines struct {
	t     *Terminal
	s     *screen.Screen
	full  bool // the region has all columns
	rem   int  // rows from the cursor to the bottom margin
	count int
	y     int // the row of the cursor
}

// beginLines starts an operation. ok is false if it does nothing.
func (t *Terminal) beginLines(n int) (_ lines, ok bool) {
	if n == 0 || !t.cursorInRegion() {
		return lines{}, false
	}
	s := t.Screen()
	rem := t.Region.Bottom - s.Cursor.Y + 1
	l := lines{t, s, t.fullWidth(), rem, min(n, rem), s.Cursor.Y}
	if l.full {
		// Whole rows get other coordinates.
		last := must(s.Cursor.Pin.Down(rem - 1)).Node
		for node := s.Cursor.Pin.Node; ; node = node.Next() {
			s.Pages.InvalidateNodeLayout(node)
			if node == last {
				break
			}
		}
	}
	return l, true
}

func (l lines) end() {
	l.s.CursorAbsolute(l.t.Region.Left, l.y)
	l.s.Cursor.PendingWrap = false
}

// move moves the row at src to dst, which are tracked or stay valid.
func (l lines) move(dst *pagelist.Pin, src pagelist.Pin) {
	t, r := l.t, l.t.Region
	t.rowWillBeShifted(dst.Node.Page(), dst.Row())
	t.rowWillBeShifted(src.Node.Page(), src.Row())
	switch {
	case src.Node != dst.Node:
		// This can replace the page of dst, which is tracked.
		l.s.ClonePartialRowGrowCapacity(dst.Node, dst.Y, src.Node.Page(), src.Row(), r.Left, r.Right+1)
	case l.full:
		// Swap them, so that the source has cells that can be cleared.
		d, s := dst.Row(), src.Row()
		*d, *s = *s, *d
		dst.Node.Page().AssertIntegrity()
	default:
		dst.Node.Page().MoveCells(src.Row(), r.Left, dst.Row(), r.Left, r.Right-r.Left+1)
	}
}

// clear clears a row that was moved.
func (l lines) clear(p *pagelist.Pin) {
	pg, row := p.Node.Page(), p.Row()
	l.t.rowWillBeShifted(pg, row)
	l.s.ClearCells(pg, row, l.t.Region.Left, l.t.Region.Right+1)
	if l.full {
		row.Reset()
	}
}

// InsertLines inserts n blank rows at the cursor. Rows at the bottom of the
// region are lost. The cursor moves to the left margin. It does nothing outside
// of the region.
func (t *Terminal) InsertLines(n int) {
	l, ok := t.beginLines(n)
	if !ok {
		return
	}
	defer l.end()

	s := l.s
	p := s.Pages.TrackPin(must(s.Cursor.Pin.Down(l.rem - 1)))
	defer s.Pages.UntrackPin(p)
	for y := l.rem; y > 0; y-- {
		if y > l.count {
			l.move(p, must(p.Up(l.count)))
		} else {
			l.clear(p)
		}
		p.MarkDirty()
		if up, ok := p.Up(1); ok {
			*p = up
		}
	}
	if !l.full {
		return
	}

	// Rows that moved together still wrap into each other.
	top := *s.Cursor.Pin
	if p, ok := top.Up(1); ok {
		clearWrap(p)
	}
	if l.count < l.rem {
		clearWrapContinuation(must(top.Down(l.count)))
	}
	clearWrap(must(top.Down(l.rem - 1)))
	if p, ok := top.Down(l.rem); ok {
		clearWrapContinuation(p)
	}
}

// DeleteLines removes n rows from the cursor on. Blank rows are added at the
// bottom of the region. The cursor moves to the left margin. It does nothing
// outside of the region.
func (t *Terminal) DeleteLines(n int) {
	l, ok := t.beginLines(n)
	if !ok {
		return
	}
	defer l.end()

	s := l.s
	p := s.Pages.TrackPin(*s.Cursor.Pin)
	defer s.Pages.UntrackPin(p)
	for y := range l.rem {
		if y < l.rem-l.count {
			l.move(p, must(p.Down(l.count)))
		} else {
			l.clear(p)
		}
		p.MarkDirty()
		if down, ok := p.Down(1); ok {
			*p = down
		}
	}
	if !l.full {
		return
	}

	top := *s.Cursor.Pin
	if p, ok := top.Up(1); ok {
		clearWrap(p)
	}
	clearWrapContinuation(top)
	if l.count < l.rem {
		clearWrap(must(top.Down(l.rem - l.count - 1)))
	}
	if p, ok := top.Down(l.rem); ok {
		clearWrapContinuation(p)
	}
}

// InsertBlanks inserts n blank cells at the cursor. Cells at the right margin
// are lost.
func (t *Terminal) InsertBlanks(n int) {
	s := t.Screen()
	c := &s.Cursor

	// Also outside of the margins, as in xterm.
	c.PendingWrap = false
	if n == 0 || c.X < t.Region.Left || c.X > t.Region.Right {
		return
	}

	pg, row := c.Page(), c.Row()
	cells := pg.Cells(row)
	x, right := c.X, t.Region.Right
	if cells[x].Wide() == page.SpacerTail {
		assert(x > 0)
		s.ClearCells(pg, row, x-1, x+1)
	}
	// Its tail is outside of the region.
	if cells[right].Wide() == page.WideChar {
		s.ClearCells(pg, row, right, right+2)
	}

	rem := right - x + 1
	n = min(n, rem)
	if move := rem - n; move > 0 {
		pg.PauseIntegrityChecks(true)
		if end := x + move - 1; cells[end].Wide() == page.WideChar {
			assert(cells[end+1].Wide() == page.SpacerTail)
			s.ClearCells(pg, row, end, end+2)
		}
		for i := x + move - 1; i >= x; i-- {
			pg.SwapCells(row, i, i+n)
		}
		pg.PauseIntegrityChecks(false)
	}
	s.ClearCells(pg, row, x, x+n)
	s.CursorMarkDirty()
}

// DeleteChars removes n cells from the cursor on. Blank cells are added at the
// right margin.
func (t *Terminal) DeleteChars(n int) {
	s := t.Screen()
	c := &s.Cursor
	if n == 0 || c.X < t.Region.Left || c.X > t.Region.Right {
		return
	}

	pg, row := c.Page(), c.Row()
	x := c.X
	rem := t.Region.Right - x + 1
	n = min(n, rem)
	s.SplitCellBoundary(x)
	s.SplitCellBoundary(x + n)
	s.SplitCellBoundary(t.Region.Right + 1)

	move := rem - n
	if move > 0 {
		pg.PauseIntegrityChecks(true)
		for i := x; i < x+move; i++ {
			pg.SwapCells(row, i+n, i)
		}
		pg.PauseIntegrityChecks(false)
	}
	s.ClearCells(pg, row, x+move, x+rem)
	s.CursorResetWrap()
	s.CursorMarkDirty()
}

// InsertColumns inserts n blank columns at the cursor, in all rows of the
// region. It does nothing outside of the region.
func (t *Terminal) InsertColumns(n int) { t.columns(func() { t.InsertBlanks(n) }) }

// DeleteColumns removes n columns from the cursor on, in all rows of the region.
// It does nothing outside of the region.
func (t *Terminal) DeleteColumns(n int) { t.columns(func() { t.DeleteChars(n) }) }

func (t *Terminal) columns(f func()) {
	if !t.cursorInRegion() {
		return
	}
	s := t.Screen()
	x, y := s.Cursor.X, s.Cursor.Y
	for row := t.Region.Top; row <= t.Region.Bottom; row++ {
		s.CursorAbsolute(x, row)
		f()
	}
	s.CursorAbsolute(x, y)
}

// BackIndex moves the cursor to the left. At the left margin it moves the region
// to the right instead.
func (t *Terminal) BackIndex() {
	c := t.cursor()
	c.PendingWrap = false
	switch {
	case c.X == t.Region.Left:
		t.InsertColumns(1)
	case c.X > 0:
		t.Screen().CursorLeft(1)
	}
}

// ForwardIndex moves the cursor to the right. At the right margin it moves the
// region to the left instead.
func (t *Terminal) ForwardIndex() {
	s := t.Screen()
	c := &s.Cursor
	c.PendingWrap = false
	switch {
	case c.X == t.Region.Right:
		x, y := c.X, c.Y
		s.CursorAbsolute(t.Region.Left, y)
		t.DeleteColumns(1)
		s.CursorAbsolute(x, y)
	case c.X < t.Cols-1:
		s.CursorRight(1)
	}
}

func (t *Terminal) cursorInRegion() bool {
	c, r := t.cursor(), t.Region
	return c.X >= r.Left && c.X <= r.Right && c.Y >= r.Top && c.Y <= r.Bottom
}

// clearCells clears cells of the row of the cursor, but not protected ones if
// protected is set.
func (t *Terminal) clearCells(left, end int, protected bool) {
	s := t.Screen()
	if protected {
		s.ClearUnprotectedCells(s.Cursor.Page(), s.Cursor.Row(), left, end)
	} else {
		s.ClearCells(s.Cursor.Page(), s.Cursor.Row(), left, end)
	}
}

// EraseChars erases n cells from the cursor on, or 1 if n is 0.
func (t *Terminal) EraseChars(n int) {
	s := t.Screen()
	c := &s.Cursor
	rem := t.Cols - c.X
	n = min(rem, max(n, 1))
	if n != rem && s.CursorCellRight(n-1).Wide() == page.WideChar {
		n++
	}

	s.SplitCellBoundary(c.X)
	s.SplitCellBoundary(c.X + n)
	s.CursorResetWrap()
	s.CursorMarkDirty()

	// Only the last mode matters.
	t.clearCells(c.X, c.X+n, s.ProtectedMode == ansi.ProtectedISO)
}

// EraseLine erases a part of the row of the cursor. Protected cells are kept if
// protected is set, or if the last protected mode was ISO.
func (t *Terminal) EraseLine(e ansi.EraseLine, protected bool) {
	s := t.Screen()
	c := &s.Cursor
	left, end := 0, t.Cols
	switch e {
	case ansi.EraseLineRight:
		left = c.X
		if c.X > 0 && c.Cell().Wide() == page.SpacerTail {
			left--
		}
		s.CursorResetWrap()
	case ansi.EraseLineLeft:
		end = c.X + 1
		if c.Cell().Wide() == page.WideChar {
			end++
		}
	case ansi.EraseLineComplete:
		// xterm keeps the flag, but it does not wrap rows again.
		s.CursorResetWrap()
	default:
		return
	}

	c.PendingWrap = false
	s.CursorMarkDirty()
	t.clearCells(left, end, protected || s.ProtectedMode == ansi.ProtectedISO)
}

// EraseDisplay erases a part of the screen. Protected cells are kept if
// protected is set, or if the last protected mode was ISO.
//
// If the whole primary screen is erased and its last row that is not blank is a
// prompt, the contents go to the scrollback first. So the output before it is
// kept if the user clears the screen. This needs marks of the shell.
func (t *Terminal) EraseDisplay(e ansi.EraseDisplay, protected bool) {
	s := t.Screen()
	c := &s.Cursor
	keep := protected || s.ProtectedMode == ansi.ProtectedISO

	switch e {
	case ansi.EraseDisplayScrollComplete:
		s.ScrollClear()
		c.PendingWrap = false

	case ansi.EraseDisplayComplete:
		if t.Screens.ActiveKey() == screen.Primary && t.atPrompt() {
			s.ScrollClear()
		}
		s.ClearRows(point.Active.At(0, 0), nil, keep)
		c.PendingWrap = false
		t.Flags.Dirty.Clear = true

	case ansi.EraseDisplayBelow:
		t.EraseLine(ansi.EraseLineRight, protected)
		if c.Y+1 < t.Rows {
			s.ClearRows(point.Active.At(0, c.Y+1), nil, keep)
		}
		assert(!c.PendingWrap)

	case ansi.EraseDisplayAbove:
		t.EraseLine(ansi.EraseLineLeft, protected)
		if c.Y > 0 {
			bottom := point.Active.At(0, c.Y-1)
			s.ClearRows(point.Active.At(0, 0), &bottom, keep)
		}
		assert(!c.PendingWrap)

	case ansi.EraseDisplayScrollback:
		s.EraseHistory(nil)
	}
}

// atPrompt reports whether the last row of the active area that is not blank is
// a prompt.
func (t *Terminal) atPrompt() bool {
	s := t.Screen()
	// Programs that clear the screen often do not have marks. Looking for
	// text would be slow.
	if !s.SemanticPrompt.Seen {
		return false
	}
	bottom, ok := s.Pages.BottomRight(point.Active)
	if !ok {
		return false
	}
	it := bottom.RowIterator(pagelist.LeftUp, s.Pages.TopLeft(point.Active))
	for {
		p, ok := it.Next()
		if !ok {
			return false
		}
		row := p.Row()
		if row.SemanticPrompt() != page.PromptNone {
			return true
		}
		if !row.Blank() && page.HasTextAny(p.Cells()) {
			return false
		}
	}
}

// Decaln resets the margins and fills the screen with E.
func (t *Terminal) Decaln() error {
	s := t.Screen()
	c := &s.Cursor
	old := c.Style
	c.Style = page.Style{Fg: old.Fg, Bg: old.Bg}
	if err := s.ManualStyleUpdate(); err != nil {
		c.Style = old
		return err
	}

	t.resetRegion()
	t.Modes.Set(mode.Origin, false)
	t.SetCursorPos(1, 1)

	// Protected cells are not kept.
	s.ClearRows(point.Active.At(0, 0), nil, false)
	for {
		pg := c.Page()
		row := pg.Row(c.Pin.Y)
		row.SetBlank(false)
		e := page.NewCell('E')
		e.SetStyleID(c.StyleID)
		cells := pg.Cells(row)
		for i := range cells {
			cells[i] = e
		}
		if c.StyleID != 0 {
			pg.Styles.UseMultiple(c.StyleID, uint16(len(cells)))
			row.SetStyled(true)
		}
		pg.AssertIntegrity()

		s.CursorMarkDirty()
		if c.Y == t.Rows-1 {
			break
		}
		s.CursorDown(1)
	}
	t.SetCursorPos(1, 1)
	return nil
}
