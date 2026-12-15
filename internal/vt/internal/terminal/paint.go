package terminal

import (
	"fmt"
	"slices"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/ansi"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/color"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/formatter"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/mode"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/point"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/screen"
)

// screenModes switch to the alternate screen. They are set where the paint
// switches, before the contents of that screen.
var screenModes = [...]mode.Mode{mode.AltScreenLegacy, mode.AltScreen, mode.AltScreenSaveCursorClearEnter}

// paintSkips are modes that the paint does not set. Saving the cursor and 132
// columns act instead of setting state: they save, or resize and clear.
// Synchronized output would hold the display of the other terminal until the
// program ends its frame.
var paintSkips = [...]mode.Mode{mode.SaveCursor, mode.Columns132, mode.SynchronizedOutput}

// AppendPaint appends what paints the terminal onto another terminal of the
// same size, which it resets first (RIS): the active area of the screen, and
// of the primary screen beneath the alternate one, with styles and links, the
// colors that programs changed, the modes but [paintSkips], the scrolling
// region, the tab stops, and the cursor. The output of the program can
// continue from there. The scrollback is not painted.
//
// Unlike [Formatter], the modes come after the contents, which they would
// change: soft-wrapped rows are painted as they wrap, which needs autowrap.
func (t *Terminal) AppendPaint(b []byte) []byte {
	b = append(b, "\x1bc"...)
	b = t.appendColorOverrides(b)

	if t.Screens.ActiveKey() == screen.Alternate {
		// Leaving the alternate screen shows the primary one, and 1049 restores
		// the cursor that it saves now.
		b = paintContents(b, t.primary())
		sf := screen.NewFormatter(t.primary(), paintOptions)
		sf.NoContent, sf.Extra = true, screen.Extra{Cursor: true}
		b = sf.Append(b)
		for _, m := range screenModes {
			b = t.appendMode(b, m)
		}
		b = append(b, "\x1b[H"...)
	}

	s := t.Screen()
	b = paintContents(b, s)

	if !t.Cursor.IsDefault {
		b = fmt.Appendf(b, "\x1b[%d q", t.cursorStyle())
	}
	for m := range mode.All {
		if !slices.Contains(screenModes[:], m) && !slices.Contains(paintSkips[:], m) {
			b = t.appendMode(b, m)
		}
	}
	f := Formatter{Terminal: t, Options: paintOptions, Extra: Extra{Region: true, Tabstops: true, Keyboard: true}}
	b = f.appendBefore(b)
	b = f.appendAfter(b)

	// The cursor is last, because the region moves it. In origin mode its
	// position is relative to the region. At the right margin a wrap can be
	// pending.
	sf := screen.NewFormatter(s, paintOptions)
	sf.NoContent, sf.Extra = true, screen.ExtraAll
	if t.Modes.Get(mode.Origin) {
		sf.CursorOrigin = point.Coordinate{X: t.Region.Left, Y: t.Region.Top}
	}
	if s.Cursor.X <= t.Region.Right {
		sf.WrapColumn = t.Region.Right
	}
	return sf.Append(b)
}

// paintOptions format the contents as VT that wraps soft-wrapped rows again,
// on a terminal of the same width.
var paintOptions = formatter.Options{Format: formatter.VT, Unwrap: true, Trim: true}

// paintContents appends the active area of a screen, from the top left.
func paintContents(b []byte, s *screen.Screen) []byte {
	br, _ := s.Pages.BottomRight(point.Active)
	sel := screen.NewSelection(s.Pages.TopLeft(point.Active), br, false)
	sf := screen.NewFormatter(s, paintOptions)
	sf.Selection = &sel
	return sf.Append(b)
}

// appendColorOverrides appends the colors that programs changed. The defaults
// are the other terminal's.
func (t *Terminal) appendColorOverrides(b []byte) []byte {
	p := t.Colors.Palette
	mask := p.Mask()
	for i, c := range p.Current {
		if mask.IsSet(uint8(i)) {
			b = fmt.Appendf(b, "\x1b]4;%d;rgb:%02x/%02x/%02x\x1b\\", i, c.R, c.G, c.B)
		}
	}
	for _, d := range []struct {
		osc int
		rgb *color.DynamicRGB
	}{{10, &t.Colors.Foreground}, {11, &t.Colors.Background}, {12, &t.Colors.Cursor}} {
		if c := d.rgb.Override; d.rgb.HasOverride {
			b = fmt.Appendf(b, "\x1b]%d;rgb:%02x/%02x/%02x\x1b\\", d.osc, c.R, c.G, c.B)
		}
	}
	return b
}

// cursorStyle returns the DECSCUSR style of the cursor of the active screen.
func (t *Terminal) cursorStyle() ansi.CursorStyle {
	blink := t.Modes.Get(mode.CursorBlinking)
	switch t.cursor().Shape {
	case screen.CursorBar:
		if blink {
			return ansi.CursorBlinkingBar
		}
		return ansi.CursorSteadyBar
	case screen.CursorUnderline:
		if blink {
			return ansi.CursorBlinkingUnderline
		}
		return ansi.CursorSteadyUnderline
	}
	if blink {
		return ansi.CursorBlinkingBlock
	}
	return ansi.CursorSteadyBlock
}
