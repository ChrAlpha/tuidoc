// Ported from Ghostty src/unicode/{main,props,props_table,lut}.zig and
// src/simd/codepoint_width.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

// Package unicode has the Unicode properties a terminal needs: the width of
// codepoints and the segmentation into grapheme clusters.
package unicode

// Properties are the properties of a codepoint, packed as:
//
//	bits 0-1 width
//	bit  2   zero width in a grapheme
//	bits 3-7 grapheme break
//	bit  8   emoji variation selector base
type Properties uint16

// Width is the width in cells, from 0 to 2. Codepoints that are wider are
// clamped, so the 3-em dash is a 2-em dash.
func (p Properties) Width() uint8 { return uint8(p & 3) }

// WidthZeroInGrapheme reports whether the codepoint does not contribute to the
// width of a grapheme cluster. It is not used for single codepoint cells.
func (p Properties) WidthZeroInGrapheme() bool { return p&(1<<2) != 0 }

// GraphemeBreak is the grapheme break property.
func (p Properties) GraphemeBreak() GraphemeBreak { return GraphemeBreak(p >> 3 & 31) }

// EmojiVSBase reports whether the codepoint can be followed by an emoji
// variation selector.
func (p Properties) EmojiVSBase() bool { return p&(1<<8) != 0 }

// Lookup returns the properties of cp, which must be less than 1<<21.
func Lookup(cp uint32) Properties {
	return stage3[stage2[uint32(stage1[cp>>8])+cp&0xFF]]
}

// Width returns the width of a codepoint in cells: 0 for zero-width
// codepoints (controls, combining marks, default ignorables, surrogates), 2
// for wide codepoints (East Asian Wide and Fullwidth, regional indicators), 1
// otherwise.
//
// It cannot account for rules of grapheme clusters, use [GraphemeWidth] for
// that. Summing the widths of codepoints is only correct when mode 2027 is
// disabled.
func Width(cp uint32) uint8 { return Lookup(cp).Width() }
