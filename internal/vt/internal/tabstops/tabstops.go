// Ported from Ghostty src/terminal/Tabstops.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

// Package tabstops has the tab stops of a screen.
package tabstops

// Stops are the tab stops, as a bit set. The zero value has no columns.
type Stops struct {
	cols int

	// prealloc is enough for nearly all screens. dynamic is what follows.
	prealloc [preallocCount]uint8
	dynamic  []uint8
}

const (
	unitBits        = 8
	preallocColumns = 512
	preallocCount   = preallocColumns / unitBits
)

// assert is for conditions that the source asserts.
func assert(ok bool) {
	if !ok {
		panic("tabstops: assertion failed")
	}
}

func entry(col int) int { return col / unitBits }

func index(col int) int { return col % unitBits }

func mask(i int) uint8 { return 1 << i }

// New returns stops with an interval, see [Stops.Reset].
func New(cols, interval int) *Stops {
	s := &Stops{}
	s.Resize(cols)
	s.Reset(interval)
	return s
}

// unit returns the bits that have a column.
func (s *Stops) unit(col int) *uint8 {
	i := entry(col)
	if i < preallocCount {
		return &s.prealloc[i]
	}
	assert(i-preallocCount < len(s.dynamic))
	return &s.dynamic[i-preallocCount]
}

// Set adds a stop at a column, from 0.
func (s *Stops) Set(col int) { *s.unit(col) |= mask(index(col)) }

// Unset removes the stop at a column.
func (s *Stops) Unset(col int) { *s.unit(col) &^= mask(index(col)) }

// Get reports whether there is a stop at a column.
func (s *Stops) Get(col int) bool { return *s.unit(col)&mask(index(col)) != 0 }

// Cols returns the number of columns.
func (s *Stops) Cols() int { return s.cols }

// Resize changes the number of columns. It keeps the stops and adds none.
func (s *Stops) Resize(cols int) {
	s.cols = cols
	if cols <= preallocColumns {
		return
	}
	n := (cols - preallocColumns + unitBits - 1) / unitBits
	if n > len(s.dynamic) {
		d := make([]uint8, n)
		copy(d, s.dynamic)
		s.dynamic = d
	}
}

// Capacity returns the number of columns that there is room for.
func (s *Stops) Capacity() int { return (preallocCount + len(s.dynamic)) * unitBits }

// Reset removes all stops and adds one every interval columns, except in the
// first and the last column. If interval is 0 it adds none.
func (s *Stops) Reset(interval int) {
	clear(s.prealloc[:])
	clear(s.dynamic)
	if interval == 0 || s.cols <= 1 {
		return
	}
	for i := interval; i < s.cols-1; i += interval {
		s.Set(i)
	}
}
