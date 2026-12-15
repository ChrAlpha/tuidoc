// Ported from Ghostty src/terminal/PageList.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package pagelist

import (
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/page"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/point"
)

// scroll moves the viewport with f. Without scrollback, the viewport is always
// the active area.
func (l *List) scroll(f func()) {
	defer l.AssertIntegrity()
	if l.limits.bytes.explicit == 0 {
		l.viewport = ViewportActive
		return
	}
	f()
}

// setViewportPin moves the viewport to a row. offset is the number of rows
// above it, or unknownOffset.
func (l *List) setViewportPin(p Pin, offset int) {
	*l.viewportPin = p
	l.viewport = ViewportPin
	l.viewportPinRowOffset = offset
}

// ScrollActive moves the viewport to the active area.
func (l *List) ScrollActive() { l.scroll(func() { l.viewport = ViewportActive }) }

// ScrollTop moves the viewport to the start of the scrollback.
func (l *List) ScrollTop() { l.scroll(func() { l.viewport = ViewportTop }) }

// ScrollPin moves the viewport so that the pin is in its first row.
func (l *List) ScrollPin(p Pin) { l.scroll(func() { l.scrollPin(p) }) }

func (l *List) scrollPin(p Pin) {
	switch {
	case l.pinIsActive(p):
		l.viewport = ViewportActive
	case l.pinIsTop(p):
		l.viewport = ViewportTop
	default:
		l.setViewportPin(p, unknownOffset)
	}
}

// ScrollRow moves the viewport to a row of the screen, from 0.
func (l *List) ScrollRow(n int) { l.scroll(func() { l.scrollRow(n) }) }

func (l *List) scrollRow(n int) {
	if n <= 0 {
		l.viewport = ViewportTop
		return
	}
	if n >= l.totalRows-l.rows {
		l.viewport = ViewportActive
		return
	}
	if l.viewport == ViewportPin && l.viewportPinRowOffset != unknownOffset {
		l.ScrollDeltaRow(n - l.viewportPinRowOffset)
		return
	}

	// Start from the end that is nearer.
	if n < l.totalRows/2 {
		rem := n
		for node := l.pages.first; node != nil; node = node.next {
			if rem < node.Rows() {
				l.setViewportPin(Pin{Node: node, Y: rem}, n)
				return
			}
			rem -= node.Rows()
		}
	} else {
		rem := l.totalRows - n
		for node := l.pages.last; node != nil; node = node.prev {
			if rem <= node.Rows() {
				l.setViewportPin(Pin{Node: node, Y: node.Rows() - rem}, n)
				return
			}
			rem -= node.Rows()
		}
	}
	l.viewport = ViewportActive // not possible
}

// ScrollDeltaRow moves the viewport up, if n is negative, or down by a number
// of rows.
func (l *List) ScrollDeltaRow(n int) { l.scroll(func() { l.scrollDeltaRow(n) }) }

func (l *List) scrollDeltaRow(n int) {
	amount := abs(n)
	switch l.viewport {
	case ViewportTop:
		if n <= 0 {
			return
		}
	case ViewportActive:
		if n >= 0 {
			return
		}
	case ViewportPin:
		// Move the pin, so that the offset stays known.
		switch {
		case n < 0:
			p, missing := l.viewportPin.UpOverflow(amount)
			if missing > 0 {
				l.viewport = ViewportTop
				return
			}
			l.moveViewportPin(p, n)
		case n > 0:
			p, missing := l.viewportPin.DownOverflow(amount)
			if missing > 0 || l.pinIsActive(p) {
				l.viewport = ViewportActive
				return
			}
			l.moveViewportPin(p, n)
		}
		return
	}

	// If it is the active area, the viewport follows it when there is new
	// scrollback. Check this before the top, because they can overlap.
	var p Pin
	if top := l.TopLeft(point.Viewport); n < 0 {
		p, _ = top.UpOverflow(amount)
	} else {
		p, _ = top.DownOverflow(amount)
	}
	l.scrollPin(p)
}

// moveViewportPin moves the pin of the viewport by n rows.
func (l *List) moveViewportPin(p Pin, n int) {
	*l.viewportPin = p
	if l.viewportPinRowOffset != unknownOffset {
		l.viewportPinRowOffset += n
	}
}

// ScrollDeltaPrompt moves the viewport up, if n is negative, or down by a
// number of prompts, or to the last one in that direction.
func (l *List) ScrollDeltaPrompt(n int) { l.scroll(func() { l.scrollDeltaPrompt(n) }) }

func (l *List) scrollDeltaPrompt(n int) {
	if n == 0 {
		return
	}

	// Start next to the viewport, so that it does not stay where it is. An
	// iterator upwards finds the start of a prompt itself. Downwards, the
	// continuation of a prompt has to be skipped, because it can not know if
	// the prompt was cut off.
	top := l.TopLeft(point.Viewport)
	var start Pin
	var ok bool
	direction := LeftUp
	if n < 0 {
		if start, ok = top.Up(1); !ok {
			return
		}
	} else {
		direction = RightDown
		if start, ok = top.Down(1); !ok {
			return
		}
		if top.ReadRow().SemanticPrompt() != page.PromptNone {
			for start.ReadRow().SemanticPrompt() == page.PromptContinuation {
				next, ok := start.Down(1)
				if !ok {
					break
				}
				start = next
			}
		}
	}

	var found Pin
	it := start.PromptIterator(direction, Pin{})
	for rem := abs(n); rem > 0; rem-- {
		p, ok := it.Next()
		if !ok {
			break
		}
		found = p
	}
	if found.Node == nil {
		return
	}
	if l.pinIsActive(found) {
		l.viewport = ViewportActive
	} else {
		l.setViewportPin(found, unknownOffset)
	}
}

// ScrollClear moves the content of the active area to the scrollback. It does
// not change the viewport.
func (l *List) ScrollClear() {
	defer l.AssertIntegrity()
	for range l.nonEmptyActiveRows() {
		l.Grow()
	}
}

// nonEmptyActiveRows returns the number of rows of the active area up to the
// last one that is not empty.
func (l *List) nonEmptyActiveRows() int {
	blank := 0
	for n := l.pages.last; n != nil; n = n.prev {
		pg := n.Page()
		rows := pg.Rows()
		for y := len(rows) - 1; y >= 0; y-- {
			if !rows[y].Blank() && !page.IsEmptyAll(pg.Cells(&rows[y])) {
				return l.rows - blank
			}
			if blank++; blank > l.rows {
				return 0
			}
		}
	}
	return 0
}
