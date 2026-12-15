package unicode

import (
	"testing"
)

// The tests in this file are not from Ghostty. They cover behavior of the
// source that its own tests do not.

// From uucode: Unicode 18 Indic linker boundaries and overlapping emoji
// sequences.
func TestBreakIndicLinkers(t *testing.T) {
	const x, o = true, false
	for _, c := range []struct {
		cps    []uint32
		breaks []bool
	}{
		// GB9c does not need a leading consonant.
		{[]uint32{0x094D, 0x0915}, []bool{o}},
		{[]uint32{0x0061, 0x094D, 0x0915}, []bool{o, o}},
		{[]uint32{0x094D, 0x0300, 0x200D, 0x0915}, []bool{o, o, o}},
		{[]uint32{0x094D, 0x094D, 0x0915}, []bool{o, o}},
		// Extend without a linker does not join a consonant.
		{[]uint32{0x0915, 0x0300, 0x0915}, []bool{o, x}},
		// A consonant ends the linker sequence.
		{[]uint32{0x094D, 0x0915, 0x0300, 0x0915}, []bool{o, o, x}},
		// Only InCB=Extend continues the sequence.
		{[]uint32{0x094D, 0x200C, 0x0300, 0x0915}, []bool{o, o, x}},
		{[]uint32{0x094D, 0x0903, 0x0915}, []bool{o, x}},
		{[]uint32{0x094D, 0x1F3FB, 0x0915}, []bool{x, x}},
		// InCB=Linker with Grapheme_Cluster_Break=Other breaks before it, but
		// still joins a following consonant.
		{[]uint32{0x0061, 0x1CF5, 0x0300, 0x0915}, []bool{x, o, o}},
		{[]uint32{0x0061, 0x1CF6, 0x0915}, []bool{x, o}},
		{[]uint32{0x0061, 0x11A3A, 0x11A0B}, []bool{x, o}},
		{[]uint32{0x11A3A, 0x0061}, []bool{x}},
		// GB9c and GB11 overlap.
		{[]uint32{0x1F600, 0x094D, 0x0300, 0x200D, 0x1F600}, []bool{o, o, o, o}},
		{[]uint32{0x1F600, 0x094D, 0x0300, 0x0915}, []bool{o, o, o}},
		{[]uint32{0x1F600, 0x094D, 0x200C, 0x200D, 0x1F600}, []bool{o, o, o, o}},
		{[]uint32{0x1F600, 0x094D, 0x200C, 0x0915}, []bool{o, o, x}},
		// An emoji modifier sequence can lead into GB9c.
		{[]uint32{0x1F44D, 0x1F3FB, 0x094D, 0x0915}, []bool{o, o, o}},
		// A Grapheme_Cluster_Break=Other linker ends the emoji sequence.
		{[]uint32{0x1F600, 0x1CF5, 0x0915}, []bool{x, o}},
	} {
		var state BreakState
		for i, want := range c.breaks {
			if got := breaks(c.cps[i], c.cps[i+1], &state); got != want {
				t.Errorf("%X: break %d: got %v, want %v", c.cps, i, got, want)
			}
		}
	}
}

// From uucode: long emoji zwj sequences with emoji modifiers, and sequence of
// regional indicators.
func TestBreakSequences(t *testing.T) {
	for _, c := range []struct {
		cps    []uint32
		breaks string
	}{
		{[]uint32{0x1F468, 0x1F3FB, 0x200D, 0x2764, 0xFE0F, 0x200D, 0x1F48B, 0x200D, 0x1F468, 0x1F3FF, '_'}, "000000000" + "1"},
		{[]uint32{0x1F1FA, 0x1F1F8, 0x1F1E6, 0x1F1F9, 0x1F1FC, '_', 0x1F1F3, '_'}, "0101111"},
	} {
		var state BreakState
		for i := range len(c.cps) - 1 {
			if got, want := breaks(c.cps[i], c.cps[i+1], &state), c.breaks[i] == '1'; got != want {
				t.Errorf("%X: break %d: got %v, want %v", c.cps, i, got, want)
			}
		}
	}
}

// VS15 and VS16 that are ignored leave the break state and the previous
// codepoint as they were.
func TestGraphemeWidthIgnoredSelector(t *testing.T) {
	widthEq(t, 3, 2, 0x1F1E6, 0xFE0F, 0x1F1E7)
	widthEq(t, 4, 2, 0x1F468, 0x200D, 0xFE0F, 0x1F469)
}

// A codepoint of three cells is clamped, and U+20E3 is zero width by itself.
func TestWidthSpecial(t *testing.T) {
	eq(t, Width(0xAD), 1)
	eq(t, Width(0x20E3), 0)
	eq(t, Width(0x1F3FB), 2)
	eq(t, Width(0x0600), 1)
	eq(t, Width(0x110000), 1)
	eq(t, Width(0x1FFFFF), 1)
}

func TestUTF8LenInvalid(t *testing.T) {
	eq(t, UTF8Len(0xBF), 1)
	eq(t, UTF8Len(0xC0), 2)
	eq(t, UTF8Len(0xF7), 4)
	eq(t, UTF8Len(0xF8), 1)
	eq(t, UTF8Len(0xFF), 1)
	eq(t, UTF8Offset("ab", 2), 2)
	eq(t, UTF8Offset("ab", 1), 1)
}

// Invalid codepoints do not continue a cluster, not even after Prepend.
func TestGraphemeWidthInvalidAfterPrepend(t *testing.T) {
	widthEq(t, 1, 1, 0x0600, 0x110000)
	widthEq(t, 1, 1, 'a', 0xFFFFFFFF)
	widthEq(t, 1, 1, 0xFFFFFFFF)
}

// The emoji state is only kept within a sequence.
func TestBreakStateKept(t *testing.T) {
	for gb1 := range numGraphemeBreaks {
		for gb2 := range numGraphemeBreaks {
			state := stateExtendedPictographic
			IsGraphemeBreak(gb1, gb2, &state)
			if state&^stateAfterLinker == stateExtendedPictographic &&
				(!inEmojiSequence(gb1) || !inEmojiSequence(gb2)) {
				t.Errorf("state is kept between %d and %d", gb1, gb2)
			}
		}
	}
}
