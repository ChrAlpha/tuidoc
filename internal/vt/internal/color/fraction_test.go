// Ported from Ghostty src/terminal/fraction.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package color

import (
	"strings"
	"testing"
)

// zig: terminal/fraction.zig: parse
func TestParseFraction(t *testing.T) {
	for _, c := range []struct {
		in   string
		want float64
	}{
		// Plain values
		{"0", 0}, {"1", 1}, {"0.5", 0.5}, {"0.25", 0.25}, {"1.0", 1}, {"1.000000", 1}, {"0.0", 0},
		// Partial forms
		{".5", 0.5}, {"1.", 1}, {"00.00", 0},
		// Signs
		{"+0.5", 0.5}, {"-0", 0}, {"-0.000", 0},
		// Same rounding as a full parser for typical inputs.
		{"0.3", 0.3}, {"0.123456789012345", 0.123456789012345},
	} {
		got, ok := ParseFraction(c.in)
		if !ok || got != c.want {
			t.Errorf("%q: got %v %v, want %v", c.in, got, ok, c.want)
		}
	}

	// Digits past the 15th are ignored.
	want, _ := ParseFraction("0.333333333333333")
	if got, ok := ParseFraction("0." + strings.Repeat("3", 398)); !ok || got != want {
		t.Errorf("long fraction: got %v %v, want %v", got, ok, want)
	}

	for _, s := range []string{
		"-0.5", "-1",
		// Out of range
		"1.0000001", "2", "255", strings.Repeat("1", 400),
		// Invalid syntax
		"", ".", "+", "-", "+.", "abc", "0.5x", "0x0.8", "0..5", "0.5.5", " 0.5", "0.5 ", "1e-1", "nan", "inf",
	} {
		if v, ok := ParseFraction(s); ok {
			t.Errorf("%.20q: got %v, want none", s, v)
		}
	}
}
