// Ported from Ghostty src/unicode/grapheme.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package unicode

import "testing"

func breaks(cp1, cp2 uint32, state *BreakState) bool {
	return IsGraphemeBreak(Lookup(cp1).GraphemeBreak(), Lookup(cp2).GraphemeBreak(), state)
}

func widthEq(t *testing.T, n int, width uint8, cps ...uint32) {
	t.Helper()
	gotN, gotWidth := GraphemeWidth(cps)
	if gotN != n || gotWidth != width {
		t.Errorf("%x: got len %d width %d, want len %d width %d", cps, gotN, gotWidth, n, width)
	}
}

// zig: unicode/grapheme.zig: grapheme break: emoji modifier
func TestBreakEmojiModifier(t *testing.T) {
	// Emoji and modifier
	var state BreakState
	eq(t, breaks(0x261D, 0x1F3FF, &state), false)

	// Non-emoji and emoji modifier
	state = 0
	eq(t, breaks(0x22, 0x1F3FF, &state), true)
}

// zig: unicode/grapheme.zig: long emoji zwj sequences
func TestBreakLongZWJSequences(t *testing.T) {
	var state BreakState
	// 👩‍👩‍👧‍👦 (family: woman, woman, girl, boy)
	cps := []uint32{0x1F469, 0x200D, 0x1F469, 0x200D, 0x1F467, 0x200D, 0x1F466, '_'}
	for i := range len(cps) - 1 {
		eq(t, breaks(cps[i], cps[i+1], &state), i == len(cps)-2)
	}
}

// zig: unicode/grapheme.zig: grapheme width: variation selectors
func TestGraphemeWidthVariationSelectors(t *testing.T) {
	eq(t, GraphemeWidthEffect(0x2764, 0xFE0F), WidthWide)
	eq(t, GraphemeWidthEffect(0x23, 0xFE0E), WidthNarrow)
	eq(t, GraphemeWidthEffect('x', 0xFE0F), WidthIgnore)

	widthEq(t, 2, 2, 0x2764, 0xFE0F)
	widthEq(t, 2, 2, 0x23, 0xFE0F)
	widthEq(t, 2, 1, 'x', 0xFE0F)
	widthEq(t, 3, 1, 'x', 0xFE0F, 0xFE0F)
	widthEq(t, 2, 1, 0x23, 0xFE0E)
	widthEq(t, 2, 1, 0x231A, 0xFE0E)
	widthEq(t, 3, 1, 0x231A, 0xFE0E, 0xFE0F)
	widthEq(t, 4, 2, 0x1F3F4, 0x200D, 0x2620, 0xFE0F)
}

// zig: unicode/grapheme.zig: grapheme width: emoji sequences
func TestGraphemeWidthEmojiSequences(t *testing.T) {
	widthEq(t, 5, 2, 0x1F468, 0x200D, 0x1F469, 0x200D, 0x1F467)
	widthEq(t, 3, 2, 0x23, 0xFE0F, 0x20E3)
	widthEq(t, 2, 1, '1', 0x20E3)
	widthEq(t, 2, 2, 0x1F44B, 0x1F3FF)
}

// zig: unicode/grapheme.zig: grapheme width: emoji modifiers widen text-default bases
func TestGraphemeWidthModifiers(t *testing.T) {
	// Every emoji that accepts a skin tone but is drawn as text by default
	// (Emoji_Modifier_Base minus Emoji_Presentation in emoji-data.txt). Each is
	// narrow on its own, and a modifier asks for its emoji form, which is wide.
	for _, base := range []uint32{
		0x261D, 0x26F9, 0x270C, 0x270D, 0x1F3CB,
		0x1F3CC, 0x1F574, 0x1F575, 0x1F590,
	} {
		widthEq(t, 1, 1, base)
		for modifier := uint32(0x1F3FB); modifier < 0x1F400; modifier++ {
			eq(t, GraphemeWidthEffect(base, modifier), WidthWide)
			widthEq(t, 2, 2, base, modifier)
		}
	}

	// A modifier after anything else starts its own cluster.
	widthEq(t, 1, 1, 'a', 0x1F3FB)
	widthEq(t, 1, 2, 0x1F3FB)

	// The exception is a Prepend codepoint, which joins whatever comes after it
	// (Unicode rule GB9b). A modifier then widens the cluster, as any other
	// visible codepoint does.
	widthEq(t, 2, 2, 0x0600, 'a')
	widthEq(t, 2, 2, 0x0600, 0x1F3FB)
}

// zig: unicode/grapheme.zig: grapheme width: spacing marks can widen narrow clusters
func TestGraphemeWidthSpacingMarks(t *testing.T) {
	for cp := range uint32(0x110000) {
		p := Lookup(cp)
		if p.Width() != 1 || p.WidthZeroInGrapheme() {
			continue
		}
		var state BreakState
		if breaks('a', cp, &state) {
			continue
		}
		eq(t, Lookup(cp).Width(), 1)
		eq(t, Lookup(cp).WidthZeroInGrapheme(), false)
		widthEq(t, 2, 2, 'a', cp)
		return
	}
	t.Error("no spacing mark found")
}

// zig: unicode/grapheme.zig: grapheme width: segmentation
func TestGraphemeWidthSegmentation(t *testing.T) {
	widthEq(t, 1, 1, 'a')
	widthEq(t, 1, 1, 'a', 'b')
	widthEq(t, 2, 2, 0x1F1E6, 0x1F1E7, 0x1F1E8)
	widthEq(t, 1, 2, 0x1F1E8)
	widthEq(t, 0, 0)
	widthEq(t, 2, 0, 0x0301, 0x0302)
}

// zig: unicode/grapheme.zig: grapheme width: u32 invalid codepoints stand alone
func TestGraphemeWidthInvalid(t *testing.T) {
	widthEq(t, 1, 1, 0x110000, 0x0301)
	widthEq(t, 1, 1, 'a', 0x110000)
}
