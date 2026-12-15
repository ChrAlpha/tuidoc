// Ported from Ghostty src/terminal/Tabstops.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package tabstops

import "testing"

func expect(t *testing.T, v bool) {
	t.Helper()
	if !v {
		t.Fatal("condition is false")
	}
}

func expectEq[T comparable](t *testing.T, got, want T) {
	t.Helper()
	if got != want {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// zig: terminal/Tabstops.zig: Tabstops: basic
func TestBasic(t *testing.T) {
	var s Stops
	expectEq(t, entry(4), 0)
	expectEq(t, entry(8), 1)
	expectEq(t, index(0), 0)
	expectEq(t, index(1), 1)
	expectEq(t, index(9), 1)

	expectEq(t, mask(3), 0b00001000)
	expectEq(t, mask(4), 0b00010000)

	expect(t, !s.Get(4))
	s.Set(4)
	expect(t, s.Get(4))
	expect(t, !s.Get(3))

	s.Reset(0)
	expect(t, !s.Get(4))

	s.Set(4)
	expect(t, s.Get(4))
	s.Unset(4)
	expect(t, !s.Get(4))

	// Unsetting a column with no tabstop should be a no-op, not a toggle.
	s.Unset(4)
	expect(t, !s.Get(4))
}

// zig: terminal/Tabstops.zig: Tabstops: dynamic allocations
func TestDynamic(t *testing.T) {
	var s Stops

	// Grow by less than one unit to verify the allocation rounds up.
	capacity := s.Capacity()
	s.Resize(capacity + 5)
	expectEq(t, s.Capacity(), capacity+unitBits)

	// Set something that was out of range of the first
	s.Set(capacity + 4)
	expect(t, s.Get(capacity+4))
	expect(t, !s.Get(capacity+3))

	// Unsetting a column with no tabstop should be a no-op, not a toggle.
	s.Unset(capacity + 3)
	expect(t, !s.Get(capacity+3))

	// Growing again preserves existing stops and clears the new unit.
	s.Resize(capacity + unitBits + 1)
	expect(t, s.Get(capacity+4))
	expect(t, !s.Get(capacity+unitBits))

	// Prealloc still works
	expect(t, !s.Get(5))
}

// zig: terminal/Tabstops.zig: Tabstops: resize to existing capacity does not allocate
func TestResizeSameCapacity(t *testing.T) {
	var s Stops
	s.Resize(preallocColumns * 2)
	expectEq(t, testing.AllocsPerRun(10, func() { s.Resize(preallocColumns * 2) }), 0)
}

// zig: terminal/Tabstops.zig: Tabstops: interval
func TestInterval(t *testing.T) {
	s := New(80, 4)
	expect(t, !s.Get(0))
	expect(t, s.Get(4))
	expect(t, !s.Get(5))
	expect(t, s.Get(8))
}

// zig: terminal/Tabstops.zig: Tabstops: interval with zero columns
func TestIntervalZeroColumns(t *testing.T) {
	expectEq(t, New(0, 8).Cols(), 0)
}

// zig: terminal/Tabstops.zig: Tabstops: count on 80
func TestCount80(t *testing.T) {
	s := New(80, 8)
	count := 0
	for i := range 80 {
		if s.Get(i) {
			count++
		}
	}
	expectEq(t, count, 9)
}
