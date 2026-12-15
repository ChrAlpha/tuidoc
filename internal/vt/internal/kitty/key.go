// Ported from Ghostty src/terminal/kitty/key.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

// Package kitty has the state of the Kitty keyboard protocol.
package kitty

// Flags are the flags of the Kitty keyboard protocol.
type Flags uint8

// Flags.
const (
	Disambiguate Flags = 1 << iota
	ReportEvents
	ReportAlternates
	ReportAll
	ReportAssociated

	AllFlags = 1<<iota - 1
)

// SetMode is how flags are set.
type SetMode uint8

// Modes.
const (
	Set SetMode = iota
	Or
	Not
)

const stackLen = 8

// FlagStack is the stack of flags of a screen. It has a fixed size, so that
// programs can not make it large.
type FlagStack struct {
	flags [stackLen]Flags
	idx   uint8 // below stackLen, it wraps around
}

// Current returns the flags at the top.
func (s *FlagStack) Current() Flags { return s.flags[s.idx] }

// Set changes the flags at the top.
func (s *FlagStack) Set(m SetMode, v Flags) {
	switch m {
	case Set:
		s.flags[s.idx] = v
	case Or:
		s.flags[s.idx] |= v
	case Not:
		s.flags[s.idx] &^= v
	}
}

// Push adds flags. If the stack is full it removes the oldest.
func (s *FlagStack) Push(v Flags) {
	s.move(1)
	s.flags[s.idx] = v
}

// Pop removes n flags. If there are not that many it removes all.
func (s *FlagStack) Pop(n int) {
	// Without this a large number would take long.
	if n >= stackLen {
		*s = FlagStack{}
		return
	}
	for range n {
		s.flags[s.idx] = 0
		s.move(-1)
	}
}

func (s *FlagStack) move(n int) { s.idx = uint8(int(s.idx)+n) % stackLen }
