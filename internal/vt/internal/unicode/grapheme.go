// Ported from Ghostty src/unicode/grapheme.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67
// and uucode src/{grapheme,types}.zig at commit 1fb73433bba5d93366c57f23ff2e9d7939746500.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.
// Copyright (c) 2026 Jacob Sandlund. MIT License, see third_party/uucode/LICENSE.md.

package unicode

// GraphemeBreak is the grapheme cluster break property, split by what the
// rules for emoji and Indic conjuncts need, without control characters.
type GraphemeBreak uint8

// Values of GraphemeBreak. Extend of the Unicode standard is ZWNJ,
// IndicExtend, and IndicLinkerExtend.
const (
	Other GraphemeBreak = iota
	Prepend
	RegionalIndicator
	SpacingMark
	L
	V
	T
	LV
	LVT
	ZWJ
	ZWNJ
	ExtendedPictographic
	EmojiModifierBase
	EmojiModifier
	IndicExtend
	IndicLinkerExtend
	// IndicLinkerOther is InCB=Linker with Grapheme_Cluster_Break=Other, so
	// it is not part of Extend.
	IndicLinkerOther
	IndicConsonant
	numGraphemeBreaks
)

// BreakState is the state of a segmentation. The zero value is the start of a
// text.
//
// Bit 0 says that it is after an Indic linker, the bits above are the base
// state. The combination of both with regional indicators never occurs.
type BreakState uint8

const (
	stateAfterLinker BreakState = 1

	stateDefault              BreakState = 0 << 1
	stateExtendedPictographic BreakState = 1 << 1
	stateRegionalIndicator    BreakState = 2 << 1

	numBreakStates = 5
)

// WidthEffect is what a codepoint that continues a grapheme cluster does to
// its width.
type WidthEffect uint8

const (
	// WidthIgnore means that the codepoint is not appended to the cluster and
	// that the break state stays as it was before.
	WidthIgnore WidthEffect = iota
	// WidthNoChange appends the codepoint and keeps the width.
	WidthNoChange
	// WidthWide makes the cluster occupy two cells.
	WidthWide
	// WidthNarrow makes the cluster occupy one cell.
	WidthNarrow
)

// IsGraphemeBreak reports whether there is a break between two codepoints with
// these properties. It must be called sequentially with the same state.
//
// It does not work with control characters, which must be filtered out before.
func IsGraphemeBreak(gb1, gb2 GraphemeBreak, state *BreakState) bool {
	v := breakTable[uint(*state&7)|uint(gb1&31)<<3|uint(gb2&31)<<8]
	*state = BreakState(v >> 1)
	return v&1 != 0
}

// breakTable has the result in bit 0 and the next state above it.
var breakTable = buildBreakTable()

func buildBreakTable() *[1 << 13]uint8 {
	t := new([1 << 13]uint8)
	for s := range BreakState(numBreakStates) {
		for gb1 := range numGraphemeBreaks {
			for gb2 := range numGraphemeBreaks {
				state := s
				v := uint8(0)
				if computeBreak(gb1, gb2, &state) {
					v = 1
				}
				if state >= numBreakStates {
					panic("unicode: impossible break state")
				}
				t[uint(s)|uint(gb1)<<3|uint(gb2)<<8] = v | uint8(state)<<1
			}
		}
	}
	return t
}

func computeBreak(gb1, gb2 GraphemeBreak, state *BreakState) bool {
	// Whether the next flag is set depends only on the input, not on the rules
	// below, which only use the base state.
	base := *state &^ stateAfterLinker
	afterLinker := gb1 == IndicLinkerExtend || gb1 == IndicLinkerOther ||
		*state&stateAfterLinker != 0 && isIndicExtend(gb1)
	defer func() {
		*state = base
		if afterLinker && isIndicExtend(gb2) {
			*state |= stateAfterLinker
		}
	}()

	// Set the state back if gb1 or gb2 is not expected in the sequence.
	switch base {
	case stateRegionalIndicator:
		if gb1 != RegionalIndicator || gb2 != RegionalIndicator {
			base = stateDefault
		}
	case stateExtendedPictographic:
		if !inEmojiSequence(gb1) || !inEmojiSequence(gb2) {
			base = stateDefault
		}
	}

	switch {
	// GB6: L x (L | V | LV | VT)
	case gb1 == L && (gb2 == L || gb2 == V || gb2 == LV || gb2 == LVT):
		return false
	// GB7: (LV | V) x (V | T)
	case (gb1 == LV || gb1 == V) && (gb2 == V || gb2 == T):
		return false
	// GB8: (LVT | T) x T
	case (gb1 == LVT || gb1 == T) && gb2 == T:
		return false
	}

	// GB9 (Extend | ZWJ) is handled later, since it can also match the start
	// of GB9c and GB11.

	// GB9a: SpacingMark
	if gb2 == SpacingMark {
		return false
	}

	// GB9b: Prepend
	if gb1 == Prepend {
		return false
	}

	// GB9c: InCB=Linker InCB=Extend* x InCB=Consonant
	if afterLinker && gb2 == IndicConsonant {
		base = stateDefault
		return false
	}

	// GB11: Emoji ZWJ sequence and emoji modifier sequence
	if isPictographic(gb1) {
		if isExtend(gb2) || gb2 == ZWJ {
			base = stateExtendedPictographic
			return false
		}
		// UTS #51 ED-13. A modifier that is not after a base is displayed in
		// isolation, so it is not treated as Extend.
		if gb1 == EmojiModifierBase && gb2 == EmojiModifier {
			base = stateExtendedPictographic
			return false
		}
	} else if base == stateExtendedPictographic {
		switch {
		case (isExtend(gb1) || gb1 == EmojiModifier) && (isExtend(gb2) || gb2 == ZWJ):
			return false
		case gb1 == ZWJ && isPictographic(gb2):
			base = stateDefault
			return false
		}
		base = stateDefault
	}

	// GB12 and GB13: Regional Indicator
	if gb1 == RegionalIndicator && gb2 == RegionalIndicator {
		if base == stateDefault {
			base = stateRegionalIndicator
			return false
		}
		base = stateDefault
		return true
	}

	// GB9: x (Extend | ZWJ), GB999
	return !isExtend(gb2) && gb2 != ZWJ
}

func inEmojiSequence(gb GraphemeBreak) bool {
	switch gb {
	case IndicExtend, IndicLinkerExtend, ZWNJ, ZWJ, ExtendedPictographic, EmojiModifierBase, EmojiModifier:
		return true
	}
	return false
}

func isIndicExtend(gb GraphemeBreak) bool { return gb == IndicExtend || gb == ZWJ }

func isExtend(gb GraphemeBreak) bool {
	return gb == ZWNJ || gb == IndicExtend || gb == IndicLinkerExtend
}

func isPictographic(gb GraphemeBreak) bool {
	return gb == ExtendedPictographic || gb == EmojiModifierBase
}

// GraphemeWidthEffect returns what appending cp after prev within a grapheme
// cluster does to the width. [IsGraphemeBreak] must have said that there is no
// break between them.
//
// [WidthIgnore] is the result for invalid emoji variation selectors. The
// terminal does not store them, so callers must also restore their break state
// and leave prev unchanged.
func GraphemeWidthEffect(prev, cp uint32) WidthEffect {
	// Emoji variation selectors modify the width of a valid base: VS16 makes
	// the cluster wide and VS15 makes it narrow.
	if cp == 0xFE0F || cp == 0xFE0E {
		switch {
		case !Lookup(prev).EmojiVSBase():
			return WidthIgnore
		case cp == 0xFE0F:
			return WidthWide
		}
		return WidthNarrow
	}

	// If a codepoint contributes to the width, the cluster is at least two
	// wide because the first codepoint must be at least one wide. Prepend
	// codepoints could mean that the first codepoint has width 0, but that is
	// not handled.
	if !Lookup(cp).WidthZeroInGrapheme() {
		return WidthWide
	}
	return WidthNoChange
}

// GraphemeWidth measures the first grapheme cluster in cps with the rules the
// terminal uses in mode 2027. It returns the number of codepoints and the
// width in cells.
//
// cps must contain a complete first cluster or the end of the text. Values
// above U+10FFFF are a cluster of their own with width 1.
func GraphemeWidth(cps []uint32) (n int, width uint8) {
	if len(cps) == 0 {
		return 0, 0
	}
	if cps[0] > 0x10FFFF {
		return 1, 1
	}

	width = Width(cps[0])
	prev := cps[0]
	var state BreakState
	for n = 1; n < len(cps); n++ {
		cp := cps[n]
		if cp > 0x10FFFF {
			break
		}
		before := state
		if IsGraphemeBreak(Lookup(prev).GraphemeBreak(), Lookup(cp).GraphemeBreak(), &state) {
			break
		}
		switch GraphemeWidthEffect(prev, cp) {
		case WidthIgnore:
			state = before
			continue
		case WidthWide:
			width = 2
		case WidthNarrow:
			width = 1
		}
		prev = cp
	}
	return n, width
}
