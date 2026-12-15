package kitty

import "testing"

func TestAllFlags(t *testing.T) {
	expectEq(t, AllFlags, Disambiguate|ReportEvents|ReportAlternates|ReportAll|ReportAssociated)
}

// A full stack loses the oldest entry, and popped entries are cleared.
func TestStackFull(t *testing.T) {
	var s FlagStack
	for i := range Flags(stackLen + 1) {
		s.Push(i + 1)
	}
	expectEq(t, s.Current(), stackLen+1)
	for i := range Flags(stackLen - 1) {
		expectEq(t, s.Current(), stackLen+1-i)
		s.Pop(1)
	}
	expectEq(t, s.Current(), 2)
	s.Pop(1)
	expectEq(t, s.Current(), 0)
	s.Pop(2)
	expectEq(t, s.Current(), 0)

	for _, n := range []int{stackLen, stackLen + 1} {
		s.Push(1)
		s.Push(2)
		s.Pop(n)
		expectEq(t, s, FlagStack{})
	}
}
