// Ported from Ghostty src/terminal/Selection.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package screen

import (
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/pagelist"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/point"
)

// Selection is a range of a screen, which formatters read. The start can be
// after the end. It is only valid until the screen changes.
type Selection struct {
	start, end pagelist.Pin

	// Rectangle selects the columns between start and end in every row.
	Rectangle bool
}

// NewSelection returns a selection.
func NewSelection(start, end pagelist.Pin, rectangle bool) Selection {
	return Selection{start: start, end: end, Rectangle: rectangle}
}

// Start returns the start, which can be after the end.
func (s Selection) Start() pagelist.Pin { return s.start }

// End returns the end.
func (s Selection) End() pagelist.Pin { return s.end }

// Order is the order of the start and the end.
type Order uint8

const (
	// Forward is from the top left to the bottom right.
	Forward Order = iota
	// Reverse is from the bottom right to the top left.
	Reverse
	// MirroredForward is a rectangle from the top right to the bottom left.
	MirroredForward
	// MirroredReverse is a rectangle from the bottom left to the top right.
	MirroredReverse
)

// screenPoint returns the position of a pin in the screen.
func screenPoint(sc *Screen, p pagelist.Pin) point.Coordinate {
	return must(sc.Pages.PointFromPin(point.Screen, p)).Coordinate
}

// Order returns the order of the start and the end. This traverses the pages.
func (s Selection) Order(sc *Screen) Order {
	a, b := screenPoint(sc, s.Start()), screenPoint(sc, s.End())
	if s.Rectangle {
		switch {
		case a.Y > b.Y && a.X >= b.X, a.Y >= b.Y && a.X > b.X:
			return Reverse
		case a.Y > b.Y && a.X < b.X:
			return MirroredReverse
		case a.Y < b.Y && a.X > b.X:
			return MirroredForward
		}
		return Forward
	}
	if a.Y < b.Y || a.Y == b.Y && a.X <= b.X {
		return Forward
	}
	return Reverse
}

// withX returns a pin with a column of the row, at most the last one.
func withX(p pagelist.Pin, x int) pagelist.Pin {
	p.X = min(x, p.Node.Cols()-1)
	return p
}

// TopLeft returns the top left cell.
func (s Selection) TopLeft(sc *Screen) pagelist.Pin {
	switch s.Order(sc) {
	case Forward:
		return s.Start()
	case Reverse:
		return s.End()
	case MirroredForward:
		return withX(s.Start(), s.End().X)
	}
	return withX(s.End(), s.Start().X)
}

// BottomRight returns the bottom right cell.
func (s Selection) BottomRight(sc *Screen) pagelist.Pin {
	switch s.Order(sc) {
	case Forward:
		return s.End()
	case Reverse:
		return s.Start()
	case MirroredForward:
		return withX(s.End(), s.Start().X)
	}
	return withX(s.Start(), s.End().X)
}
