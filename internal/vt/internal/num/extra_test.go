package num

import "testing"

// The tests in this file are not from Ghostty.

func TestZig(t *testing.T) {
	for _, c := range []struct {
		s      string
		base   int64
		lo, hi int64
		want   int64
		err    error
	}{
		{"0", 10, 0, 9, 0, nil}, {"9", 10, 0, 9, 9, nil}, {"10", 10, 0, 9, 0, ErrRange},
		{"+5", 10, 0, 9, 5, nil}, {"-5", 10, 0, 9, 0, ErrRange}, {"-5", 10, -5, 9, -5, nil},
		{"-6", 10, -5, 9, 0, ErrRange}, {"-0", 10, 0, 9, 0, nil}, {"1_0", 10, 0, 99, 10, nil},
		{"1__0", 10, 0, 99, 10, nil}, {"_1", 10, 0, 99, 0, ErrSyntax}, {"1_", 10, 0, 99, 0, ErrSyntax},
		{"-_1", 10, -9, 99, 0, ErrSyntax}, {"", 10, 0, 9, 0, ErrSyntax}, {"+", 10, 0, 9, 0, ErrSyntax},
		{"-", 10, 0, 9, 0, ErrSyntax}, {"_", 10, 0, 9, 0, ErrSyntax}, {"1a", 10, 0, 99, 0, ErrSyntax},
		{"fF", 16, 0, 255, 255, nil}, {"g", 16, 0, 255, 0, ErrSyntax}, {"0x1", 16, 0, 255, 0, ErrSyntax},
		{"a", 10, 0, 99, 0, ErrSyntax}, {"1:", 10, 0, 99, 0, ErrSyntax}, {"--1", 10, -9, 9, 0, ErrSyntax},
		{"99999999999999999999999", 10, 0, 1 << 40, 0, ErrRange},
	} {
		if v, err := Zig(c.s, c.base, c.lo, c.hi); v != c.want || err != c.err {
			t.Errorf("%q: got %d %v", c.s, v, err)
		}
	}
}
