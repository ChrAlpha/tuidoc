// Ported from Ghostty src/unicode/utf8.zig and src/simd/utf8_count.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package unicode

import "unicode/utf8"

// UTF8Len returns the byte length of a codepoint by its first byte, or 1 for
// bytes that cannot start one.
func UTF8Len(b byte) int {
	switch {
	case b&0xE0 == 0xC0:
		return 2
	case b&0xF0 == 0xE0:
		return 3
	case b&0xF8 == 0xF0:
		return 4
	}
	return 1
}

// UTF8Count returns the number of codepoints in s, which must be valid UTF-8.
func UTF8Count(s string) int {
	if !utf8.ValidString(s) {
		panic("unicode: invalid UTF-8")
	}
	return utf8.RuneCountInString(s)
}

// UTF8Offset returns the byte offset of the n-th codepoint in s, or len(s) if
// there are fewer. A stray continuation byte counts as one codepoint.
func UTF8Offset(s string, n int) int {
	i := 0
	for ; i < len(s) && n > 0; n-- {
		i += UTF8Len(s[i])
	}
	return i
}

// IsContinuation reports whether b is a UTF-8 continuation byte.
func IsContinuation(b byte) bool { return b&0xC0 == 0x80 }
