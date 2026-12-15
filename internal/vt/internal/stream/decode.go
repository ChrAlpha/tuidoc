// Ported from Ghostty src/simd/vt.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package stream

import (
	"bytes"
	"encoding/binary"
)

// isASCII reports whether all bytes are below 0x80.
func isASCII(b []byte) bool {
	for len(b) >= 8 {
		if binary.LittleEndian.Uint64(b)&0x8080808080808080 != 0 {
			return false
		}
		b = b[8:]
	}
	for _, c := range b {
		if c >= 0x80 {
			return false
		}
	}
	return true
}

// decode decodes UTF-8 until an ESC or an incomplete sequence at the end, and
// returns how many bytes it decoded to how many codepoints. Invalid sequences
// are replaced as in "U+FFFD Substitution of Maximal Subparts".
//
// If ascii is true, the bytes are ASCII and out is not used. Otherwise out must
// have room for a codepoint for every byte.
func decode(in []byte, out []uint32) (consumed, decoded int, ascii bool) {
	end := bytes.IndexByte(in, 0x1B)
	atEnd := end < 0
	if atEnd {
		end = len(in)
	}
	b := in[:end]
	if isASCII(b) {
		return len(b), len(b), true
	}

	i, n := 0, 0
	for i < len(b) {
		c := b[i]
		if c < 0x80 {
			out[n] = uint32(c)
			n++
			i++
			continue
		}

		// A continuation byte or an invalid byte.
		if c < 0xC2 || c > 0xF4 {
			out[n] = 0xFFFD
			n++
			i++
			continue
		}

		// Only the second byte has a range that depends on the first.
		size, lo, hi := 4, byte(0x80), byte(0xBF)
		switch {
		case c < 0xE0:
			size = 2
		case c < 0xF0:
			size = 3
		}
		switch c {
		case 0xE0:
			lo = 0xA0
		case 0xED:
			hi = 0x9F
		case 0xF0:
			lo = 0x90
		case 0xF4:
			hi = 0x8F
		}

		cp := uint32(c & (0x7F >> size))
		valid := 1
		for ; valid < size; valid++ {
			if i+valid >= len(b) {
				// The rest can still come. After an ESC it can not.
				if atEnd {
					return i, n, false
				}
				break
			}
			cc := b[i+valid]
			if cc < lo || cc > hi {
				break
			}
			cp = cp<<6 | uint32(cc&0x3F)
			lo, hi = 0x80, 0xBF
		}
		if valid < size {
			cp = 0xFFFD
		}
		out[n] = cp
		n++
		i += valid
	}
	return i, n, false
}
