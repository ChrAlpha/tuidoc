// Ported from Ghostty src/terminal/stream_terminal.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package terminal

import (
	"fmt"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/color"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/osc"
)

// dynamicXterm returns the color of a target, or nil if it is not one of those
// that are supported.
func (t *Terminal) dynamicXterm(d color.Dynamic) *color.DynamicRGB {
	switch d {
	case color.DynamicForeground:
		return &t.Colors.Foreground
	case color.DynamicBackground:
		return &t.Colors.Background
	case color.DynamicCursor:
		return &t.Colors.Cursor
	}
	return nil
}

// setPalette sets a color of the palette, or resets it if c is nil.
func (t *Terminal) setPalette(i uint8, c *color.RGB) {
	t.Flags.Dirty.Palette = true
	if c != nil {
		t.Colors.Palette.Set(i, *c)
	} else {
		t.Colors.Palette.Reset(i)
	}
}

// setDynamic does the same for another color, which can be nil.
func setDynamic(d *color.DynamicRGB, c *color.RGB) {
	switch {
	case d == nil:
	case c != nil:
		d.Set(*c)
	default:
		d.Reset()
	}
}

func (h *Handler) ColorOperation(o osc.ColorOperation) {
	t := h.Terminal
	var resp []byte
	for _, r := range o.Requests {
		c := &r.Color
		switch r.Kind {
		case osc.ColorReset:
			c = nil
			fallthrough
		case osc.ColorSet:
			switch r.Target.Kind {
			case osc.TargetPalette:
				t.setPalette(r.Target.Index, c)
			case osc.TargetDynamic:
				setDynamic(t.dynamicXterm(color.Dynamic(r.Target.Index)), c)
			}
		case osc.ColorResetPalette:
			if m := t.Colors.Palette.Mask(); m.Count() > 0 {
				t.Flags.Dirty.Palette = true
				t.Colors.Palette.ResetAll()
			}
		case osc.ColorQuery:
			c, ok := t.ColorForXterm(r.Target)
			if !ok {
				break
			}
			if r.Target.Kind == osc.TargetPalette {
				resp = fmt.Appendf(resp, "\x1b]4;%d;", r.Target.Index)
			} else {
				resp = fmt.Appendf(resp, "\x1b]%d;", r.Target.Index)
			}
			resp = append(resp, c.EncodeRGB16()+o.Terminator.String()...)
		}
	}
	h.writePTY(resp)
}
