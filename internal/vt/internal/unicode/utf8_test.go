// Ported from Ghostty src/unicode/utf8.zig and src/simd/utf8_count.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package unicode

import (
	"math"
	"strings"
	"testing"
	"unicode/utf8"
)

// zig: unicode/utf8.zig: utf8: codepoint length, count and index
func TestUTF8(t *testing.T) {
	const euro = "€" // three bytes: 0xE2 0x82 0xAC

	eq(t, UTF8Len('a'), 1)
	eq(t, UTF8Len("é"[0]), 2)
	eq(t, UTF8Len(euro[0]), 3)
	eq(t, UTF8Len("😀"[0]), 4)

	eq(t, UTF8Len(0x80), 1)
	eq(t, IsContinuation(0x80), true)
	eq(t, IsContinuation('a'), false)
	eq(t, IsContinuation(euro[0]), false)
	eq(t, IsContinuation(euro[1]), true)

	const s = "a" + euro + "b😀"
	eq(t, UTF8Count(s), 4)
	eq(t, len(s), 9)

	eq(t, UTF8Offset(s, 0), 0)
	eq(t, UTF8Offset(s, 1), 1)
	eq(t, UTF8Offset(s, 2), 4)
	eq(t, UTF8Offset(s, 3), 5)
	eq(t, UTF8Offset(s, math.MaxInt), len(s))
}

// zig: simd/utf8_count.zig: countUtf8 simd and scalar agree
func TestUTF8Count(t *testing.T) {
	for _, s := range []string{
		"",
		"hello world",
		"a€b日😀 é plain mix",
		strings.Repeat("€", 200),
		strings.Repeat("😀", 50),
	} {
		n := 0
		for b := s; b != ""; n++ {
			_, size := utf8.DecodeRuneInString(b)
			b = b[size:]
		}
		eq(t, UTF8Count(s), n)
	}
}
