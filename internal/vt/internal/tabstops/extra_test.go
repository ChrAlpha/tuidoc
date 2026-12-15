package tabstops

import "testing"

// The last column never has a stop of the interval.
func TestIntervalEnds(t *testing.T) {
	s := New(9, 4)
	expect(t, s.Get(4))
	expect(t, !s.Get(8))
	s = New(10, 4)
	expect(t, s.Get(8))
	expectEq(t, New(1, 4).Cols(), 1)
}

// Reset also covers what is after the columns that are always there, and
// shrinking keeps stops.
func TestResetDynamic(t *testing.T) {
	s := New(preallocColumns*2, 8)
	expect(t, s.Get(preallocColumns+8))
	expectEq(t, s.Capacity(), preallocColumns*2)
	s.Resize(80)
	expectEq(t, s.Cols(), 80)
	s.Resize(preallocColumns * 2)
	expect(t, s.Get(preallocColumns+8))
	s.Reset(0)
	for i := range s.Cols() {
		expect(t, !s.Get(i))
	}
}

func TestOutOfRange(t *testing.T) {
	defer func() { expect(t, recover() != nil) }()
	New(80, 8).Set(preallocColumns)
}
