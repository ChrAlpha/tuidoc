// Ported from Ghostty src/unicode/{main,props_uucode}.zig and
// src/simd/codepoint_width.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package unicode

import (
	"testing"
)

func eq[T comparable](t *testing.T, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("got %v, want %v", got, want)
	}
}

// zig: unicode/main.zig: codepointWidth
func TestWidth(t *testing.T) {
	// Narrow (width 1)
	eq(t, Width('a'), 1)
	eq(t, Width(' '), 1)
	eq(t, Width(0x10FFFF), 1) // max codepoint

	// C0/C1 control characters (width 0)
	eq(t, Width(0x00), 0) // NUL
	eq(t, Width(0x07), 0) // BEL
	eq(t, Width(0x1B), 0) // ESC
	eq(t, Width(0x7F), 0) // DEL
	eq(t, Width(0x80), 0) // C1 PAD

	// Zero-width codepoints
	eq(t, Width(0x0301), 0) // combining acute
	eq(t, Width(0x200B), 0) // zero width space
	eq(t, Width(0x200D), 0) // ZWJ
	eq(t, Width(0xFE0F), 0) // VS16
	eq(t, Width(0xD800), 0) // surrogate

	// Wide (width 2)
	eq(t, Width(0x4E00), 2)  // CJK ideograph
	eq(t, Width(0xFF21), 2)  // fullwidth A
	eq(t, Width(0xAC00), 2)  // Hangul syllable
	eq(t, Width(0x1F600), 2) // emoji
	eq(t, Width(0x1F1E6), 2) // regional indicator
	eq(t, Width(0x2E3B), 2)  // three-em dash (clamped)
}

// zig: simd/codepoint_width.zig: codepointWidth basic
func TestWidthBasic(t *testing.T) {
	eq(t, Width('a'), 1)
	eq(t, Width(0x100), 1)   // Ā
	eq(t, Width(0x3400), 2)  // 㐀
	eq(t, Width(0x2E3A), 2)  // ⸺
	eq(t, Width(0x1F1E6), 2) // 🇦
	eq(t, Width(0x4E00), 2)  // 一
	eq(t, Width(0xF900), 2)  // 豈
	eq(t, Width(0x20000), 2) // 𠀀
	eq(t, Width(0x30000), 2) // 𠀀
}
