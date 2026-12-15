// Ported from Ghostty src/terminal/Terminal.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package terminal

import (
	"math"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/ansi"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/mode"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/osc"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/screen"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/tabstops"
)

// Deccolm sets 80 or 132 columns. It does nothing without the mode EnableMode3.
func (t *Terminal) Deccolm(wide bool) error {
	if !t.Modes.Get(mode.EnableMode3) {
		t.Modes.Set(mode.Columns132, false)
		return nil
	}
	t.Modes.Set(mode.Columns132, wide)
	cols := 80
	if wide {
		cols = 132
	}
	if err := t.Resize(Resize{Cols: cols, Rows: t.Rows}); err != nil {
		return err
	}
	t.EraseDisplay(ansi.EraseDisplayComplete, false)
	t.SetCursorPos(1, 1)
	return nil
}

// Resize is a new size.
type Resize struct {
	// Cols and Rows must be from 1 to 65535.
	Cols, Rows int

	// Cell is the size of a cell in pixels, or nil to keep the size of the
	// screen in pixels.
	Cell *CellSize
}

// CellSize is the size of a cell in pixels of the display.
type CellSize struct{ Width, Height uint32 }

// Resize changes the size. It resets the region and the mode SynchronizedOutput,
// and the tab stops if the number of columns changes.
func (t *Terminal) Resize(o Resize) error {
	if !validSize(o.Cols, o.Rows) {
		return ErrInvalidSize
	}
	if c := o.Cell; c != nil {
		t.WidthPx = mulSat(o.Cols, c.Width)
		t.HeightPx = mulSat(o.Rows, c.Height)
	}
	t.Modes.Set(mode.SynchronizedOutput, false)
	if t.Cols == o.Cols && t.Rows == o.Rows {
		return nil
	}
	if t.Cols != o.Cols {
		t.Tabstops = tabstops.New(o.Cols, tabInterval)
	}

	redraw := screen.RedrawPrompt
	switch t.Flags.ShellRedrawsPrompt {
	case osc.RedrawFalse:
		redraw = screen.RedrawNothing
	case osc.RedrawLast:
		redraw = screen.RedrawLast
	}
	t.primary().Resize(screen.Resize{
		Cols:           o.Cols,
		Rows:           o.Rows,
		NoReflow:       !t.Modes.Get(mode.Wraparound),
		PromptRedraw:   redraw,
		KeepScrollback: t.Flags.KeepScrollback,
	})
	if s := t.Screens.Get(screen.Alternate); s != nil {
		s.Resize(screen.Resize{
			Cols:           o.Cols,
			Rows:           o.Rows,
			NoReflow:       true,
			KeepScrollback: t.Flags.KeepScrollback,
		})
	}

	t.Flags.Dirty.Clear = true
	t.Cols, t.Rows = o.Cols, o.Rows
	t.resetRegion()
	return nil
}

func mulSat(a int, b uint32) uint32 {
	return uint32(min(uint64(a)*uint64(b), math.MaxUint32))
}

// SwitchScreen makes a screen active. It returns the one before, or nil if it is
// active already. It does not clear anything.
func (t *Terminal) SwitchScreen(k screen.Key) *screen.Screen {
	if t.Screens.ActiveKey() == k {
		return nil
	}
	old := t.Screen()
	old.EndHyperlink()

	s := t.Screens.Get(k)
	if s == nil {
		assert(k == screen.Alternate) // the primary one always exists
		none := 0
		s = t.Screens.GetInit(k, screen.Options{
			Cols:               t.Cols,
			Rows:               t.Rows,
			MaxScrollbackBytes: &none,
		})
	}
	assert(s.Cursor.HyperlinkID == 0)

	s.Charset = old.Charset
	t.Flags.Dirty.Clear = true
	t.Screens.Switch(k)
	return old
}

// SwitchMode is a mode that switches screens.
type SwitchMode uint8

const (
	// Switch47 copies the cursor.
	Switch47 SwitchMode = iota
	// Switch1047 copies the cursor, and clears the alternate screen at the end.
	Switch1047
	// Switch1049 saves the cursor and clears the alternate screen at the
	// start, and restores the cursor at the end.
	Switch1049
)

// SwitchScreenMode switches the screen as xterm does in a mode.
func (t *Terminal) SwitchScreenMode(m SwitchMode, enabled bool) {
	k := screen.Primary
	if enabled {
		k = screen.Alternate
	}
	switch {
	case m == Switch1047 && !enabled && t.Screens.ActiveKey() == screen.Alternate:
		t.EraseDisplay(ansi.EraseDisplayComplete, false)
	case m == Switch1049 && enabled:
		t.SaveCursor() // also if it is active already
	}

	old := t.SwitchScreen(k)
	if m == Switch1049 {
		if !enabled {
			t.RestoreCursor()
			return
		}
		t.EraseDisplay(ansi.EraseDisplayComplete, false)
	}
	if old != nil {
		// The cursor has the default style if there is an error.
		_ = t.Screen().CursorCopy(old.Cursor, false)
	}
}

// FullReset is RIS.
func (t *Terminal) FullReset() {
	t.Screens.Switch(screen.Primary)
	t.Screens.Remove(screen.Alternate)
	t.Screen().Reset()

	t.Flags = Flags{
		Focused: true,
		// These are not states of the terminal.
		Visible:        t.Flags.Visible,
		KeepScrollback: t.Flags.KeepScrollback,
	}
	t.Modes.Reset()
	t.TabReset()
	t.PreviousChar = 0
	t.Pwd, t.Title = "", ""
	t.StatusDisplay = ansi.StatusDisplayMain
	t.resetRegion()
	t.SetCursorStyle(ansi.CursorDefault)
	t.Colors.Palette.ResetAll()
	t.Flags.Dirty.Clear = true
}

// softResetModes are the modes that DECSTR resets.
var softResetModes = []mode.Mode{
	mode.CursorVisible,
	mode.Insert,
	mode.Origin,
	mode.Wraparound,
	mode.ReverseWrap,
	mode.ReverseWrapExtended,
	mode.DisableKeyboard,
	mode.CursorKeys,
	mode.KeypadKeys,
	mode.EnableLeftAndRightMargin,
}

// SoftReset is DECSTR. It resets what programs can leave behind, and keeps the
// screen and the position of the cursor. Beyond the manual of the VT510, it
// resets what xterm does.
func (t *Terminal) SoftReset() {
	for _, m := range softResetModes {
		t.Modes.Set(m, t.Modes.GetDefault(m))
	}
	t.resetRegion()

	s := t.Screen()
	t.clearStyle()
	s.Cursor.Protected = false
	s.ProtectedMode = ansi.ProtectedOff
	s.Charset = screen.DefaultCharsetState
	s.SavedCursor = nil

	t.StatusDisplay = ansi.StatusDisplayMain
	t.Flags.ModifyOtherKeys2 = false
	t.SetCursorStyle(ansi.CursorDefault)

	// Other colors are kept, as in xterm.
	if m := t.Colors.Palette.Mask(); m.Count() > 0 {
		t.Colors.Palette.ResetAll()
		t.Flags.Dirty.Palette = true
	}
}
