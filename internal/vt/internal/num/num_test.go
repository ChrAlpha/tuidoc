// Ported from Ghostty src/lib/parse_int.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package num

import (
	"errors"
	"testing"
)

// The cases for the 3 bit type are left out, since no protocol has one.
//
// zig: lib/parse_int.zig: protocol integer parsing
func TestProtocolIntegers(t *testing.T) {
	if n, err := Uint("042", 10, 255); n != 42 || err != nil {
		t.Errorf("042: got %d %v", n, err)
	}
	if n, err := Uint("fF", 16, 255); n != 255 || err != nil {
		t.Errorf("fF: got %d %v", n, err)
	}
	for s, want := range map[string]int32{
		"+42":         42,
		"-2147483648": -2147483648,
		"2147483647":  2147483647,
	} {
		if n, err := Int32(s); n != want || err != nil {
			t.Errorf("%s: got %d %v", s, n, err)
		}
	}

	if _, err := Uint("256", 10, 255); !errors.Is(err, ErrRange) {
		t.Errorf("256: got %v", err)
	}
	for _, s := range []string{"2147483648", "-2147483649"} {
		if _, err := Int32(s); !errors.Is(err, ErrRange) {
			t.Errorf("%s: got %v", s, err)
		}
	}

	for _, s := range []string{
		"", "4_2", "4__2", "_42", "42_", " 42", "42 ", "0x2a", "4.2", "4e2", "\xff",
	} {
		if _, err := Uint(s, 10, 255); !errors.Is(err, ErrSyntax) {
			t.Errorf("%q: got %v", s, err)
		}
		if _, err := Int32(s); !errors.Is(err, ErrSyntax) {
			t.Errorf("%q: got %v", s, err)
		}
	}
	for _, s := range []string{"+42", "-0", "-42"} {
		if _, err := Uint(s, 10, 255); !errors.Is(err, ErrSyntax) {
			t.Errorf("%q: got %v", s, err)
		}
	}
	for _, s := range []string{"+", "-", "-4_2", "+4__2"} {
		if _, err := Int32(s); !errors.Is(err, ErrSyntax) {
			t.Errorf("%q: got %v", s, err)
		}
	}
	for _, s := range []string{"f_f", "0xff"} {
		if _, err := Uint(s, 16, 65535); !errors.Is(err, ErrSyntax) {
			t.Errorf("%q: got %v", s, err)
		}
	}
}

func TestUintLimits(t *testing.T) {
	const maxU64 = 1<<64 - 1
	if n, err := Uint("18446744073709551615", 10, maxU64); n != maxU64 || err != nil {
		t.Errorf("got %d %v", n, err)
	}
	if _, err := Uint("18446744073709551616", 10, maxU64); !errors.Is(err, ErrRange) {
		t.Errorf("got %v", err)
	}
}
