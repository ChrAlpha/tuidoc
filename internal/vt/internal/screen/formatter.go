// Ported from Ghostty src/terminal/formatter.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package screen

import (
	"fmt"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/charset"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/formatter"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/page"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/pagelist"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/point"
)

// Formatter formats a screen. Use [NewFormatter].
type Formatter struct {
	Screen  *Screen
	Options formatter.Options

	// NoContent only formats the state.
	NoContent bool

	// Selection is what is formatted. nil is everything.
	Selection *Selection

	// Extra is state that is restored after the contents. It is only used for
	// VT.
	Extra Extra

	// CursorOrigin is what the position of the cursor counts from, if the
	// output is replayed in origin mode.
	CursorOrigin point.Coordinate

	// WrapColumn is the column in which a wrap can be pending. It is the last
	// one, unless the output is replayed with a right margin.
	WrapColumn int
}

// Extra is state of a screen that is formatted.
type Extra struct {
	Cursor        bool // the position and a pending wrap
	Style         bool
	Hyperlink     bool
	Protection    bool // DECSCA
	KittyKeyboard bool
	Charsets      bool
}

// Sets of state.
var (
	ExtraStyles = Extra{Style: true, Hyperlink: true}
	ExtraAll    = Extra{true, true, true, true, true, true}
)

// NewFormatter returns a formatter for the contents of a screen.
func NewFormatter(s *Screen, o formatter.Options) Formatter {
	return Formatter{Screen: s, Options: o, WrapColumn: s.Pages.Cols() - 1}
}

// DumpString returns the text of the rows from top to bottom, inclusive. The
// whole rows are included. With unwrap, soft-wrapped rows are joined.
func (s *Screen) DumpString(top, bottom pagelist.Pin, unwrap bool) string {
	sel := NewSelection(top, bottom, false)
	f := NewFormatter(s, formatter.Options{Unwrap: unwrap})
	f.Selection = &sel
	return string(f.Append(nil))
}

// Append appends the formatted screen to b.
func (f Formatter) Append(b []byte) []byte {
	if !f.NoContent {
		l := formatter.NewList(f.Screen.Pages, f.Options)
		if f.Selection != nil {
			l.TopLeft = f.Selection.TopLeft(f.Screen)
			l.BottomRight = f.Selection.BottomRight(f.Screen)
			l.Rectangle = f.Selection.Rectangle
		}
		b = l.Append(b)
	}
	if f.Options.Format != formatter.VT {
		return b
	}
	return f.appendExtra(b)
}

// appendExtra appends the state. It is after the contents, which change it.
func (f Formatter) appendExtra(b []byte) []byte {
	s := f.Screen
	c := &s.Cursor

	// The position is first: restoring a pending wrap prints a character, which
	// uses and changes the other state.
	if f.Extra.Cursor {
		b = f.appendCursor(b)
	}
	if f.Extra.Style {
		b = c.Style.AppendVT(b, nil)
	}
	if f.Extra.Hyperlink && c.Hyperlink != nil {
		b = formatter.AppendHyperlink(b, *c.Hyperlink)
	}
	if f.Extra.Protection && c.Protected {
		b = append(b, "\x1b[1\"q"...)
	}
	if flags := s.KittyKeyboard.Current(); f.Extra.KittyKeyboard && flags != 0 {
		b = fmt.Appendf(b, "\x1b[=%d;1u", flags)
	}
	if f.Extra.Charsets {
		b = appendCharsets(b, &s.Charset)
	}
	return b
}

func (f Formatter) appendCursor(b []byte) []byte {
	c := &f.Screen.Cursor
	cup := func(x int) {
		b = fmt.Appendf(b, "\x1b[%d;%dH",
			max(c.Y-f.CursorOrigin.Y, 0)+1, max(x-f.CursorOrigin.X, 0)+1)
	}
	if !c.PendingWrap || c.X != f.WrapColumn {
		cup(c.X)
		return b
	}

	// CUP resets a pending wrap, so print the cell again.
	cell := *c.Cell()
	if cell.Wide() == page.SpacerTail {
		cup(c.X - 1)
	} else {
		cup(c.X)
		if !cell.HasText() {
			// A blank cell is formatted as nothing. Print a space, save the
			// cursor with the wrap (DECSC), erase the space (ECH), which also
			// resets the wrap, and restore the cursor (DECRC). This replaces
			// the saved cursor, which is not formatted.
			return append(b, " \x1b7\x1b[X\x1b8"...)
		}
	}

	p := formatter.NewPage(c.Page(), f.Options)
	p.StartX, p.EndX = c.X, c.X
	p.StartY, p.EndY = c.Pin.Y, c.Pin.Y
	b, _ = p.Append(b)
	return b
}

func appendCharsets(b []byte, s *CharsetState) []byte {
	for slot, c := range s.Charsets {
		var final byte
		switch c {
		case charset.ASCII:
			final = 'B'
		case charset.British:
			final = 'A'
		case charset.DECSpecial:
			final = '0'
		default: // UTF8 is the default
			continue
		}
		b = append(b, '\x1b', "()*+"[slot], final)
	}

	switch s.GL {
	case charset.G1:
		b = append(b, "\x0e"...) // SO
	case charset.G2:
		b = append(b, "\x1bn"...) // LS2
	case charset.G3:
		b = append(b, "\x1bo"...) // LS3
	}
	switch s.GR {
	case charset.G0:
		panic("screen: GR can not be G0")
	case charset.G1:
		b = append(b, "\x1b~"...) // LS1R
	case charset.G3:
		b = append(b, "\x1b|"...) // LS3R
	}
	return b
}
