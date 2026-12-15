// Ported from Ghostty src/terminal/point.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

// Package point has positions in a part of the screen.
package point

// Tag is the part of the screen that a point is relative to.
type Tag uint8

const (
	// Active is the part where a running program can move the cursor and make
	// changes. Its bottom right always includes the full height of the screen,
	// also rows that are not written yet, because the program can address all
	// of it.
	Active Tag = iota

	// Viewport is the visible part. If the user scrolls, its top left changes.
	Viewport

	// Screen starts with the oldest row of the scrollback and ends with the
	// last written row.
	Screen

	// History starts like Screen and ends with the row above Active. It is
	// only the scrollback.
	History
)

// Coordinate is a column and a row, from 0.
type Coordinate struct{ X, Y int }

// Point is a coordinate in a part of the screen. Points can be compared.
type Point struct {
	Tag Tag
	Coordinate
}

// At returns a point.
func (t Tag) At(x, y int) Point { return Point{t, Coordinate{x, y}} }

// Region is a scrolling region. All sides are from 0 and inside.
type Region struct{ Top, Bottom, Left, Right int }
