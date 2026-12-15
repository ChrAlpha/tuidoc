// Ported from Ghostty src/terminal/UTF8Decoder.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package parser

import "testing"

// zig: terminal/UTF8Decoder.zig: ASCII
func TestUTF8ASCII(t *testing.T) {
	var d UTF8Decoder
	var out []rune
	for _, b := range []byte("Hello, World!") {
		r, ok, consumed := d.Next(b)
		eq(t, consumed, true)
		if ok {
			out = append(out, r)
		}
	}
	eq(t, string(out), "Hello, World!")
}

// zig: terminal/UTF8Decoder.zig: Well formed utf-8
func TestUTF8WellFormed(t *testing.T) {
	var d UTF8Decoder
	var out []rune
	// 4 bytes, 3 bytes, 2 bytes, 1 byte
	for _, b := range []byte("😄✤ÁA") {
		// There are no errors, so every byte should be consumed first try.
		r, ok, consumed := d.Next(b)
		eq(t, consumed, true)
		if ok {
			out = append(out, r)
		}
	}
	slicesEq(t, out, 0x1F604, 0x2724, 0xC1, 0x41)
}

// zig: terminal/UTF8Decoder.zig: Partially invalid utf-8
func TestUTF8PartiallyInvalid(t *testing.T) {
	var d UTF8Decoder
	var out []rune
	// Illegally terminated sequence, valid sequence, illegal surrogate pair.
	for _, b := range []byte("\xF0\x9F😄\xED\xA0\x80") {
		for consumed := false; !consumed; {
			var r rune
			var ok bool
			r, ok, consumed = d.Next(b)
			if ok {
				out = append(out, r)
			}
		}
	}
	slicesEq(t, out, 0xFFFD, 0x1F604, 0xFFFD, 0xFFFD, 0xFFFD)
}
