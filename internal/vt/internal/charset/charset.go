// Ported from Ghostty src/terminal/charsets.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

// Package charset has the character sets.
package charset

// Slot is a slot that a character set is designated to.
type Slot uint8

// Slots.
const (
	G0 Slot = iota
	G1
	G2
	G3
)

// ActiveSlot is a side of the code table that a slot is invoked to.
type ActiveSlot uint8

// Sides.
const (
	GL ActiveSlot = iota
	GR
)

// Charset is a character set.
type Charset uint8

// Character sets.
const (
	UTF8 Charset = iota
	ASCII
	British
	DECSpecial
)

// Table returns the mapping of a character set. UTF8 has none. ASCII maps to
// itself, so it is faster to not use the table.
func (c Charset) Table() *[256]uint16 {
	switch c {
	case ASCII:
		return &ascii
	case British:
		return &british
	case DECSpecial:
		return &decSpecial
	}
	panic("charset: no table")
}

var ascii = asciiWith(0)

// https://vt100.net/docs/vt220-rm/chapter2.html
var british = asciiWith(0x23, 0x00A3)

// https://en.wikipedia.org/wiki/DEC_Special_Graphics
var decSpecial = asciiWith(0x60,
	0x25C6, 0x2592, 0x2409, 0x240C, 0x240D, 0x240A, 0x00B0, 0x00B1,
	0x2424, 0x240B, 0x2518, 0x2510, 0x250C, 0x2514, 0x253C, 0x23BA,
	0x23BB, 0x2500, 0x23BC, 0x23BD, 0x251C, 0x2524, 0x2534, 0x252C,
	0x2502, 0x2264, 0x2265, 0x03C0, 0x2260, 0x00A3, 0x00B7,
)

// asciiWith returns the identity, with other values from start.
func asciiWith(start int, values ...uint16) (t [256]uint16) {
	for i := range t {
		t[i] = uint16(i)
	}
	copy(t[start:], values)
	return t
}
