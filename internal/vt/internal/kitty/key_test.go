// Ported from Ghostty src/terminal/kitty/key.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package kitty

import "testing"

func expectEq[T comparable](t *testing.T, got, want T) {
	t.Helper()
	if got != want {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// zig: terminal/kitty/key.zig: (anonymous 1)
func TestStackWraps(t *testing.T) {
	var s FlagStack
	s.idx = stackLen - 1
	s.move(1)
	expectEq(t, s.idx, 0)

	s.idx = 0
	s.move(-1)
	expectEq(t, s.idx, stackLen-1)
}

// zig: terminal/kitty/key.zig: (anonymous 2)
func TestFlagBits(t *testing.T) {
	expectEq(t, Disambiguate, 0b1)
	expectEq(t, ReportEvents, 0b10)
}

// zig: terminal/kitty/key.zig: FlagStack: push pop
func TestPushPop(t *testing.T) {
	var s FlagStack
	s.Push(Disambiguate)
	expectEq(t, s.Current(), Disambiguate)
	s.Pop(1)
	expectEq(t, s.Current(), 0)
}

// zig: terminal/kitty/key.zig: FlagStack: pop big number
func TestPopBigNumber(t *testing.T) {
	var s FlagStack
	s.Pop(100)
	expectEq(t, s.Current(), 0)
}

// zig: terminal/kitty/key.zig: FlagStack: set
func TestSet(t *testing.T) {
	var s FlagStack
	s.Set(Set, Disambiguate)
	expectEq(t, s.Current(), Disambiguate)
	s.Set(Or, ReportEvents)
	expectEq(t, s.Current(), Disambiguate|ReportEvents)
	s.Set(Not, ReportEvents)
	expectEq(t, s.Current(), Disambiguate)
}
