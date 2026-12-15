// Ported from Ghostty src/terminal/Terminal.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package terminal

import (
	"math"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/ansi"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/mode"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/osc"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/page"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/screen"
)

// CarriageReturn moves the cursor to the first column, or the left margin.
func (t *Terminal) CarriageReturn() {
	c := t.cursor()
	c.PendingWrap = false
	x := 0
	if t.Modes.Get(mode.Origin) || c.X >= t.Region.Left {
		x = t.Region.Left
	}
	t.Screen().CursorHorizontalAbsolute(x)
}

// Linefeed moves the cursor to the next row.
func (t *Terminal) Linefeed() {
	t.Index()
	if t.Modes.Get(mode.Linefeed) {
		t.CarriageReturn()
	}
}

// Backspace moves the cursor one column to the left.
func (t *Terminal) Backspace() { t.CursorLeft(1) }

// CursorUp moves the cursor up by n rows, or 1 if n is 0. It stops at the top
// margin, or at the top of the screen if it is above.
func (t *Terminal) CursorUp(n int) {
	c := t.cursor()
	c.PendingWrap = false
	limit := c.Y
	if c.Y >= t.Region.Top {
		limit -= t.Region.Top
	}
	t.Screen().CursorUp(min(limit, max(n, 1)))
}

// CursorDown moves the cursor down by n rows, or 1 if n is 0. It stops at the
// bottom margin, or at the bottom of the screen if it is below.
func (t *Terminal) CursorDown(n int) {
	c := t.cursor()
	c.PendingWrap = false
	limit := t.Rows - 1 - c.Y
	if c.Y <= t.Region.Bottom {
		limit = t.Region.Bottom - c.Y
	}
	t.Screen().CursorDown(min(limit, max(n, 1)))
}

// CursorRight moves the cursor to the right by n columns, or 1 if n is 0. It
// stops at the right margin, or at the edge of the screen if it is beyond.
func (t *Terminal) CursorRight(n int) {
	c := t.cursor()
	c.PendingWrap = false
	limit := t.Cols - 1 - c.X
	if c.X <= t.Region.Right {
		limit = t.Region.Right - c.X
	}
	t.Screen().CursorRight(min(limit, max(n, 1)))
}

// CursorLeft moves the cursor to the left by n columns, or 1 if n is 0. In modes
// for reverse wrapping it continues at the end of the row before.
func (t *Terminal) CursorLeft(n int) {
	s := t.Screen()
	c := &s.Cursor
	n = max(n, 1)

	wrap := t.Modes.Get(mode.Wraparound)
	extended := wrap && t.Modes.Get(mode.ReverseWrapExtended)
	reverse := wrap && t.Modes.Get(mode.ReverseWrap)

	// It stops at the left margin, or at the edge of the screen if it is beyond.
	left := t.Region.Left
	if c.X < left {
		left = 0
	}
	if !extended && !reverse {
		s.CursorLeft(min(n, c.X-left))
		c.PendingWrap = false
		return
	}

	// As in xterm, a pending wrap counts.
	if c.PendingWrap {
		n--
		c.PendingWrap = false
		if n == 0 {
			return
		}
	}

	top, bottom, right := t.Region.Top, t.Region.Bottom, t.Region.Right
	if c.X == left && !extended && c.Y <= top {
		s.CursorAbsolute(left, top)
		return
	}
	for {
		k := min(c.X-left, n)
		n -= k
		s.CursorLeft(k)
		if n == 0 {
			return
		}

		if c.Y == top {
			if !extended {
				return
			}
			s.CursorAbsolute(right, bottom)
			n--
			continue
		}

		// xterm crashes here. A large number would end there.
		if c.Y == 0 {
			assert(c.X == left)
			return
		}
		if !extended && !s.CursorRowUp(1).Wrap() {
			return
		}
		s.CursorAbsolute(right, c.Y-1)
		n--
	}
}

// SaveCursor saves the cursor. Each screen has its own.
func (t *Terminal) SaveCursor() {
	s := t.Screen()
	s.SavedCursor = &screen.SavedCursor{
		X:           s.Cursor.X,
		Y:           s.Cursor.Y,
		Style:       s.Cursor.Style,
		Protected:   s.Cursor.Protected,
		PendingWrap: s.Cursor.PendingWrap,
		Origin:      t.Modes.Get(mode.Origin),
		Charset:     s.Charset,
	}
}

// RestoreCursor restores the cursor, or the initial values if none is saved.
func (t *Terminal) RestoreCursor() {
	s := t.Screen()
	saved := screen.SavedCursor{Charset: screen.DefaultCharsetState}
	if s.SavedCursor != nil {
		saved = *s.SavedCursor
	}

	// Programs do not get errors, so restore at least everything else.
	s.Cursor.Style = saved.Style
	if err := s.ManualStyleUpdate(); err != nil {
		s.Cursor.Style = page.Style{}
		t.clearStyle()
	}

	s.Charset = saved.Charset
	t.Modes.Set(mode.Origin, saved.Origin)
	s.Cursor.PendingWrap = saved.PendingWrap
	s.Cursor.Protected = saved.Protected
	s.CursorAbsolute(min(saved.X, t.Cols-1), min(saved.Y, t.Rows-1))
	s.AssertIntegrity()
}

// clearStyle sets the default style, which always has room.
func (t *Terminal) clearStyle() {
	s := t.Screen()
	s.Cursor.Style = page.Style{}
	if err := s.ManualStyleUpdate(); err != nil {
		panic(err)
	}
}

// SetProtectedMode sets whether new characters are protected.
func (t *Terminal) SetProtectedMode(m ansi.ProtectedMode) {
	s := t.Screen()
	s.Cursor.Protected = m != ansi.ProtectedOff

	// The last mode is kept, because erasing depends on it.
	if m != ansi.ProtectedOff {
		s.ProtectedMode = m
	}
}

// SemanticPrompt runs a command of OSC 133.
func (t *Terminal) SemanticPrompt(p osc.SemanticPrompt) {
	s := t.Screen()
	switch p.Action {
	case osc.FreshLine:
		t.freshLine()

	// A new command can also end another one, but commands are not tracked.
	case osc.FreshLineNewPrompt, osc.NewCommand:
		t.freshLine()
		kind, _ := p.PromptKind()
		s.CursorSetPrompt(kind)
		if v, ok := p.Redraw(); ok {
			t.Flags.ShellRedrawsPrompt = v
		}
		if v, ok := p.ClickEvents(); ok {
			s.SemanticPrompt.Click = screen.SemanticClick{Kind: screen.ClickEvents, Events: v}
		} else if v, ok := p.Cl(); ok {
			s.SemanticPrompt.Click = screen.SemanticClick{Kind: screen.ClickKeys, Keys: v}
		}

	case osc.PromptStart:
		kind, _ := p.PromptKind()
		s.CursorSetPrompt(kind)

	case osc.EndPromptStartInput:
		s.CursorSetInput(false)

	case osc.EndPromptStartInputTerminateEOL:
		s.CursorSetInput(true)

	case osc.EndInputStartOutput:
		s.CursorSetOutput()

		// Fish does not mark continuation lines, so a new line in a prompt is
		// marked as one. But it ends the prompt after the newline, so in the
		// first column the mark was wrong.
		if row := s.Cursor.Row(); row.SemanticPrompt() != page.PromptNone && s.Cursor.X == 0 {
			row.SetSemanticPrompt(page.PromptNone)
		}

	case osc.EndCommand:
		s.CursorSetOutput()
	}
}

// freshLine moves the cursor to a new line, if it is not in the first column.
// Outside of the margins this is the edge of the screen.
func (t *Terminal) freshLine() {
	left := t.Region.Left
	if t.cursor().X < left {
		left = 0
	}
	if t.cursor().X == left {
		return
	}
	t.CarriageReturn()
	t.Index()
}

// CursorIsAtPrompt reports whether the cursor is at a prompt and not in the
// output of a command. It needs marks of the shell.
func (t *Terminal) CursorIsAtPrompt() bool {
	if t.Screens.ActiveKey() == screen.Alternate {
		return false
	}
	c := t.cursor()
	return c.Row().SemanticPrompt() != page.PromptNone || c.SemanticContent != page.SemanticOutput
}

// HorizontalTab moves the cursor to the next tab stop.
func (t *Terminal) HorizontalTab() {
	c := t.cursor()
	for c.X < t.Region.Right {
		t.Screen().CursorRight(1)
		if t.Tabstops.Get(c.X) {
			return
		}
	}
}

// HorizontalTabBack moves the cursor to the previous tab stop.
func (t *Terminal) HorizontalTabBack() {
	limit := 0
	if t.Modes.Get(mode.Origin) {
		limit = t.Region.Left
	}
	c := t.cursor()
	for c.X > limit {
		t.Screen().CursorLeft(1)
		if t.Tabstops.Get(c.X) {
			return
		}
	}
}

// TabClear removes tab stops.
func (t *Terminal) TabClear(c ansi.TabClear) {
	switch c {
	case ansi.TabClearCurrent:
		t.Tabstops.Unset(t.cursor().X)
	case ansi.TabClearAll:
		t.Tabstops.Reset(0)
	}
}

// TabSet adds a tab stop at the cursor.
func (t *Terminal) TabSet() { t.Tabstops.Set(t.cursor().X) }

// TabReset sets the default tab stops.
func (t *Terminal) TabReset() { t.Tabstops.Reset(tabInterval) }

// addSat adds numbers of programs.
func addSat(a, b int) int {
	if a > math.MaxInt-b {
		return math.MaxInt
	}
	return a + b
}

// SetCursorPos moves the cursor. The position is from 1, and in origin mode
// relative to the region.
func (t *Terminal) SetCursorPos(row, col int) {
	dx, dy, maxX, maxY := 0, 0, t.Cols, t.Rows
	if t.Modes.Get(mode.Origin) {
		dx, dy, maxX, maxY = t.Region.Left, t.Region.Top, t.Region.Right+1, t.Region.Bottom+1
	}
	s := t.Screen()
	c := &s.Cursor
	c.PendingWrap = false
	x := min(maxX, addSat(max(col, 1), dx)) - 1
	y := min(maxY, addSat(max(row, 1), dy)) - 1

	switch {
	case y != c.Y:
		s.CursorAbsolute(x, y)
	case x > c.X:
		s.CursorRight(x - c.X)
	default:
		s.CursorLeft(c.X - x)
	}
}

// cursorPos is the position for [Terminal.SetCursorPos].
func (t *Terminal) cursorPos() (row, col int) {
	c := t.cursor()
	if !t.Modes.Get(mode.Origin) {
		return c.Y + 1, c.X + 1
	}
	return max(c.Y-t.Region.Top, 0) + 1, max(c.X-t.Region.Left, 0) + 1
}

// SetCursorRow moves the cursor to a row and keeps the column.
func (t *Terminal) SetCursorRow(row int) {
	_, col := t.cursorPos()
	t.SetCursorPos(row, col)
}

// SetCursorCol moves the cursor to a column and keeps the row.
func (t *Terminal) SetCursorCol(col int) {
	row, _ := t.cursorPos()
	t.SetCursorPos(row, col)
}

// CursorRowRelative moves the cursor down. Unlike [Terminal.CursorDown], margins
// are only a limit in origin mode.
func (t *Terminal) CursorRowRelative(n int) {
	row, col := t.cursorPos()
	t.SetCursorPos(addSat(row, n), col)
}

// CursorColRelative moves the cursor to the right. Unlike
// [Terminal.CursorRight], margins are only a limit in origin mode.
func (t *Terminal) CursorColRelative(n int) {
	row, col := t.cursorPos()
	t.SetCursorPos(row, addSat(col, n))
}

// SetTopAndBottomMargin sets the rows of the region, from 1. 0 is the default.
// It does nothing if there are not at least two.
func (t *Terminal) SetTopAndBottomMargin(top, bottom int) {
	top, bottom, ok := margins(top, bottom, t.Rows)
	if !ok {
		return
	}
	t.Region.Top, t.Region.Bottom = top-1, bottom-1
	t.SetCursorPos(1, 1)
}

// SetLeftAndRightMargin sets the columns of the region, from 1. 0 is the
// default. It needs the mode EnableLeftAndRightMargin.
func (t *Terminal) SetLeftAndRightMargin(left, right int) {
	left, right, ok := margins(left, right, t.Cols)
	if !ok || !t.Modes.Get(mode.EnableLeftAndRightMargin) {
		return
	}
	t.Region.Left, t.Region.Right = left-1, right-1
	t.SetCursorPos(1, 1)
}

func margins(a, b, size int) (_, _ int, ok bool) {
	if b == 0 {
		b = size
	}
	a, b = max(a, 1), min(b, size)
	return a, b, a < b
}
