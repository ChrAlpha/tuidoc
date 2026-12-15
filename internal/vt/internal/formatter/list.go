// Ported from Ghostty src/terminal/formatter.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package formatter

import (
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/page"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/pagelist"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/point"
)

// ListFormatter formats the pages of a list. Use [NewList].
type ListFormatter struct {
	List    *pagelist.List
	Options Options

	// TopLeft and BottomRight are the range, inclusive. They must be in this
	// order.
	TopLeft, BottomRight pagelist.Pin

	// Rectangle uses the columns of both for every row.
	Rectangle bool
}

// NewList returns a formatter for a whole list.
func NewList(l *pagelist.List, o Options) ListFormatter {
	br, _ := l.BottomRight(point.Screen)
	return ListFormatter{List: l, Options: o, TopLeft: l.TopLeft(point.Screen), BottomRight: br}
}

// Append appends the formatted rows to b.
func (f ListFormatter) Append(b []byte) []byte {
	tl, br := f.TopLeft, f.BottomRight

	// If the end is a spacer head, move it to the wide character, which can be
	// in another page.
	if f.Options.Unwrap && !f.Rectangle && br.ReadCell().Wide() == page.SpacerHead {
		if p, ok := br.RightWrap(1); ok {
			br = p
		}
	}

	var state TrailingState
	pages := false
	it := tl.PageIterator(pagelist.RightDown, br)
	for c, ok := it.Next(); ok; c, ok = it.Next() {
		assert(c.Start < c.End)
		pages = true
		pf := NewPage(c.Node.Page(), f.Options)
		pf.StartY, pf.EndY = c.Start, c.End-1
		pf.Trailing = state
		pf.Rectangle = f.Rectangle
		if f.Rectangle || c.Node == tl.Node {
			pf.StartX = tl.X
		}
		if f.Rectangle || c.Node == br.Node {
			pf.EndX = br.X
		}
		b, state = pf.Append(b)
	}

	// Without trimming, VT keeps the blank rows at the end. Without them the
	// output would scroll less.
	if f.Options.Format != VT || f.Options.Trim || !pages || state.Rows <= 1 {
		return b
	}
	// The last row has no line end.
	for range state.Rows - 1 {
		b = append(b, "\r\n"...)
	}
	return b
}
