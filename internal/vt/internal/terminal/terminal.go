// Ported from Ghostty src/terminal/Terminal.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

// Package terminal has the state of a terminal, the operations of control
// sequences on it, and the handler that connects them to a stream.
package terminal

import (
	"errors"
	"math"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/ansi"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/charset"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/color"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/mode"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/mouse"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/osc"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/point"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/screen"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/sgr"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/tabstops"
)

// tabInterval is the distance between the default tab stops.
const tabInterval = 8

// ErrInvalidSize means that a number of columns or rows is not from 1 to 65535.
var ErrInvalidSize = errors.New("terminal: invalid size")

// assert is for conditions that the source asserts.
func assert(ok bool) {
	if !ok {
		panic("terminal: assertion failed")
	}
}

// must returns a result that must exist.
func must[T any](v T, ok bool) T {
	assert(ok)
	return v
}

// Terminal is the state of a terminal. Use [New]. It is not safe for concurrent
// use.
type Terminal struct {
	// Screens are the primary and the alternate screen.
	Screens *screen.Set

	// StatusDisplay is where text goes. There is no status line, so text for
	// it is discarded.
	StatusDisplay ansi.StatusDisplay

	Tabstops *tabstops.Stops

	Cols, Rows int

	// WidthPx and HeightPx are the size in pixels, or 0 if it is not known.
	WidthPx, HeightPx uint32

	// Region is the scrolling region. Top is less than Bottom and Left less
	// than Right, unless the screen has only one row or column.
	Region point.Region

	// Pwd and Title are what programs reported, as it is.
	Pwd, Title string

	Colors Colors

	// PreviousChar is the last character, for REP. It is 0 if there is none.
	PreviousChar uint32

	Modes mode.State

	Cursor Cursor

	MouseShape mouse.Shape

	Flags Flags

	// ScrollOut is called, if it is set, before the top n rows of the primary
	// screen leave it as rows that xterm keeps in its scrollback: when a line
	// feed at the bottom margin or CSI S scrolls a region that starts at the
	// first row and has all columns. Erasing and deleting rows do not keep
	// them, and nor does the alternate screen.
	ScrollOut func(n int)
}

// Flags are more state of a terminal.
type Flags struct {
	// ShellRedrawsPrompt is how a resize clears the prompt.
	ShellRedrawsPrompt osc.Redraw

	// ModifyOtherKeys2 is set by CSI > 4 ; 2 m. All other formats are mode 1.
	ModifyOtherKeys2 bool

	// MouseEvent and MouseFormat are what was set last. The modes do not say
	// that if several are set.
	MouseEvent  mouse.Event
	MouseFormat mouse.Format

	MouseShiftCapture ShiftCapture

	// Focused says that the window has the focus.
	Focused bool

	// Visible says that the terminal may be visible. It is true if that is not
	// known.
	Visible bool

	// KeepScrollback prevents that a resize moves rows from the scrollback back
	// into the active area, see [screen.Resize]. A reset does not change it.
	KeepScrollback bool

	// PasswordInput says that a password is entered.
	PasswordInput bool

	Dirty Dirty
}

// ShiftCapture says if a program gets mouse events with the shift key.
type ShiftCapture uint8

// Values for XTSHIFTESCAPE.
const (
	ShiftCaptureUnset ShiftCapture = iota
	ShiftCaptureFalse
	ShiftCaptureTrue
)

// Dirty are flags for a renderer, which clears them. Screens have their own.
type Dirty struct {
	Palette       bool // the palette changed
	ReverseColors bool // the mode changed
	Clear         bool // the screen was cleared, switched, or resized
	Preedit       bool // the text of an input method changed
}

// Colors are the colors. Programs can change them.
type Colors struct {
	Background, Foreground, Cursor color.DynamicRGB
	Palette                        *color.DynamicPalette
}

// Cursor is the state of the cursor that the screens share.
type Cursor struct {
	// IsDefault says that the appearance is the default one.
	IsDefault bool

	// DefaultShape and DefaultBlink are the default appearance.
	DefaultShape screen.CursorStyle
	DefaultBlink bool
}

// Options are the options of a terminal.
type Options struct {
	// Cols and Rows must be from 1 to 65535.
	Cols, Rows int

	// MaxScrollbackBytes and MaxScrollbackLines are limits of the primary
	// screen, see [screen.Options].
	MaxScrollbackBytes, MaxScrollbackLines *int

	// Background, Foreground, Cursor are the default colors, if they are set.
	Background, Foreground, CursorColor color.DynamicRGB

	// Palette is the default palette. nil is [color.Default].
	Palette *color.Palette

	// Modes are the default modes. nil is what [mode.NewState] has.
	Modes *mode.Set

	DefaultCursorShape screen.CursorStyle
	DefaultCursorBlink bool
}

// DefaultScrollbackBytes is the limit in [DefaultOptions].
const DefaultScrollbackBytes = 10_000

// DefaultOptions returns the default options for a size.
func DefaultOptions(cols, rows int) Options {
	n := DefaultScrollbackBytes
	return Options{
		Cols:               cols,
		Rows:               rows,
		MaxScrollbackBytes: &n,
		DefaultCursorShape: screen.CursorBlock,
	}
}

func validSize(cols, rows int) bool {
	return cols >= 1 && cols <= math.MaxUint16 && rows >= 1 && rows <= math.MaxUint16
}

// New returns a terminal.
func New(o Options) (*Terminal, error) {
	if !validSize(o.Cols, o.Rows) {
		return nil, ErrInvalidSize
	}
	palette := o.Palette
	if palette == nil {
		palette = color.Default
	}
	t := &Terminal{
		Cols: o.Cols,
		Rows: o.Rows,
		Screens: screen.NewSet(screen.Options{
			Cols:               o.Cols,
			Rows:               o.Rows,
			MaxScrollbackBytes: o.MaxScrollbackBytes,
			MaxScrollbackLines: o.MaxScrollbackLines,
		}),
		Tabstops: tabstops.New(o.Cols, tabInterval),
		Colors: Colors{
			Background: o.Background,
			Foreground: o.Foreground,
			Cursor:     o.CursorColor,
			Palette:    color.NewDynamicPalette(palette),
		},
		Modes: mode.NewState(),
		Cursor: Cursor{
			DefaultShape: o.DefaultCursorShape,
			DefaultBlink: o.DefaultCursorBlink,
		},
		MouseShape: mouse.Text,
		Flags:      Flags{Focused: true, Visible: true},
	}
	if o.Modes != nil {
		t.Modes.Values, t.Modes.Default = *o.Modes, *o.Modes
	}
	t.resetRegion()
	t.SetCursorStyle(ansi.CursorDefault)
	return t, nil
}

// Screen returns the active screen.
func (t *Terminal) Screen() *screen.Screen { return t.Screens.Active() }

// primary returns the primary screen.
func (t *Terminal) primary() *screen.Screen { return t.Screens.Get(screen.Primary) }

// cursor returns the cursor of the active screen.
func (t *Terminal) cursor() *screen.Cursor { return &t.Screens.Active().Cursor }

func (t *Terminal) resetRegion() {
	t.Region = point.Region{Bottom: t.Rows - 1, Right: t.Cols - 1}
}

// fullWidth reports whether the region has all columns.
func (t *Terminal) fullWidth() bool { return t.Region.Left == 0 && t.Region.Right == t.Cols-1 }

// ColorForXterm returns the color of a target. ok is false if it has none. The
// cursor has the color of the foreground if it has none of its own.
func (t *Terminal) ColorForXterm(target osc.ColorTarget) (_ color.RGB, ok bool) {
	switch target.Kind {
	case osc.TargetPalette:
		return t.Colors.Palette.Current[target.Index], true
	case osc.TargetDynamic:
		switch color.Dynamic(target.Index) {
		case color.DynamicForeground:
			return t.Colors.Foreground.Get()
		case color.DynamicBackground:
			return t.Colors.Background.Get()
		case color.DynamicCursor:
			if c, ok := t.Colors.Cursor.Get(); ok {
				return c, true
			}
			return t.Colors.Foreground.Get()
		}
	}
	return color.RGB{}, false
}

// SetCursorStyle sets the appearance of the cursor. [ansi.CursorDefault] is the
// default one.
func (t *Terminal) SetCursorStyle(s ansi.CursorStyle) {
	t.Cursor.IsDefault = s == ansi.CursorDefault

	blink, shape := false, screen.CursorBlock
	switch s {
	case ansi.CursorDefault:
		blink, shape = t.Cursor.DefaultBlink, t.Cursor.DefaultShape
	case ansi.CursorBlinkingBlock:
		blink = true
	case ansi.CursorBlinkingBar:
		blink, shape = true, screen.CursorBar
	case ansi.CursorSteadyBar:
		shape = screen.CursorBar
	case ansi.CursorBlinkingUnderline:
		blink, shape = true, screen.CursorUnderline
	case ansi.CursorSteadyUnderline:
		shape = screen.CursorUnderline
	}
	t.Modes.Set(mode.CursorBlinking, blink)
	t.cursor().Shape = shape
}

// SetDefaultCursorShape sets the default shape. It is used at once if the cursor
// has its default appearance.
func (t *Terminal) SetDefaultCursorShape(s screen.CursorStyle) {
	t.Cursor.DefaultShape = s
	if t.Cursor.IsDefault {
		t.SetCursorStyle(ansi.CursorDefault)
	}
}

// SetDefaultCursorBlink sets whether the cursor blinks by default. It is used at
// once if the cursor has its default appearance.
func (t *Terminal) SetDefaultCursorBlink(v bool) {
	t.Cursor.DefaultBlink = v
	if t.Cursor.IsDefault {
		t.SetCursorStyle(ansi.CursorDefault)
	}
}

// SetScrollbackMaxBytes sets the limit of the scrollback of the primary screen.
// nil is unlimited. 0 disables it and erases the history. The alternate screen
// never has any.
func (t *Terminal) SetScrollbackMaxBytes(v *int) {
	p := t.primary()
	p.Pages.SetMaxBytes(v)
	p.SetNoScrollback(v != nil && *v == 0)
	if p.NoScrollback() {
		p.EraseHistory(nil)
	}
}

// SetScrollbackMaxLines sets the limit of rows of the scrollback of the primary
// screen. nil is unlimited.
func (t *Terminal) SetScrollbackMaxLines(v *int) {
	t.primary().Pages.SetMaxLines(v)
}

// ConfigureCharset sets the character set of a slot.
func (t *Terminal) ConfigureCharset(s charset.Slot, c charset.Charset) {
	t.Screen().Charset.Charsets[s] = c
}

// InvokeCharset makes a slot active, or only for the next character.
func (t *Terminal) InvokeCharset(a charset.ActiveSlot, s charset.Slot, single bool) {
	c := &t.Screen().Charset
	switch {
	case single:
		assert(a == charset.GL)
		c.SingleShift, c.HasSingleShift = s, true
	case a == charset.GL:
		c.GL = s
	default:
		c.GR = s
	}
}

// ScrollTop scrolls the viewport to the top of the scrollback.
func (t *Terminal) ScrollTop() { t.Screen().ScrollTop() }

// ScrollBottom scrolls the viewport to the active area.
func (t *Terminal) ScrollBottom() { t.Screen().ScrollActive() }

// ScrollDelta scrolls the viewport by a number of rows. Up is negative.
func (t *Terminal) ScrollDelta(n int) { t.Screen().ScrollDeltaRow(n) }

// ScrollRow scrolls the viewport so that it starts with a row of the scrollable
// area, but not below the active area.
func (t *Terminal) ScrollRow(n int) { t.Screen().ScrollRow(n) }

// ScrollPrompt scrolls the viewport by a number of prompts. Up is negative.
func (t *Terminal) ScrollPrompt(n int) { t.Screen().ScrollDeltaPrompt(n) }

// SetAttribute sets an attribute for new characters.
func (t *Terminal) SetAttribute(a sgr.Attribute) error { return t.Screen().SetAttribute(a) }

// SetAttributes sets the attributes of a sequence.
func (t *Terminal) SetAttributes(p sgr.Parser) error { return t.Screen().SetAttributes(p) }

// PlainString returns the text of the viewport.
func (t *Terminal) PlainString() string { return t.dump(false) }

// PlainStringUnwrapped returns the text of the viewport without the newlines of
// wrapped rows.
func (t *Terminal) PlainStringUnwrapped() string { return t.dump(true) }

func (t *Terminal) dump(unwrap bool) string {
	s := t.Screen()
	return s.DumpString(s.Pages.TopLeft(point.Viewport), must(s.Pages.BottomRight(point.Viewport)), unwrap)
}
