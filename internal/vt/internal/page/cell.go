// Ported from Ghostty src/terminal/page.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package page

import "math"

// Cell is a cell of the grid. The zero value is empty. The bits are the same
// as in the source:
//
//	bits 0-1   content tag
//	bits 2-25  content: the codepoint (21 bits), the palette index (8 bits),
//	           or the red, green, and blue components (8 bits each)
//	bits 26-41 style ID
//	bits 42-43 wide
//	bit  44    protected
//	bit  45    hyperlink
//	bits 46-47 semantic content
type Cell uint64

// ContentTag says what the content of a cell is.
type ContentTag uint8

const (
	// ContentCodepoint is a codepoint, which is 0 in an empty cell.
	ContentCodepoint ContentTag = iota
	// ContentGrapheme is the first codepoint of a cluster. The others are in
	// the grapheme data of the page.
	ContentGrapheme
	// ContentBgPalette is a cell without text and with a background color.
	// Such cells need no style.
	ContentBgPalette
	// ContentBgRGB is a cell without text and with a background color.
	ContentBgRGB
)

// Wide is the role of a cell for wide characters.
type Wide uint8

const (
	// Narrow is not a wide character.
	Narrow Wide = iota
	// WideChar is a wide character.
	WideChar
	// SpacerTail is after a wide character and not rendered.
	SpacerTail
	// SpacerHead is at the end of a soft-wrapped row and says that a wide
	// character is continued on the next row.
	SpacerHead
)

// SemanticContent is the type of the content of a cell for OSC 133.
type SemanticContent uint8

// Types of content.
const (
	SemanticOutput SemanticContent = iota // such as the output of a command
	SemanticInput                         // such as a command at a prompt
	SemanticPromptContent
)

const (
	cellTagShift      = 0
	cellContentShift  = 2
	cellStyleShift    = 26
	cellWideShift     = 42
	cellSemanticShift = 46

	cellTagMask       Cell = 3 << cellTagShift
	cellContentMask   Cell = (1<<24 - 1) << cellContentShift
	cellCodepointMask Cell = (1<<21 - 1) << cellContentShift
	cellStyleMask     Cell = math.MaxUint16 << cellStyleShift
	cellWideMask      Cell = 3 << cellWideShift
	cellProtectedBit  Cell = 1 << 44
	cellHyperlinkBit  Cell = 1 << 45
	cellSemanticMask  Cell = 3 << cellSemanticShift

	// The bit of the tag that is set for the two background color tags.
	cellBgTagBit Cell = 2 << cellTagShift

	// A cell is not empty if one of these is set.
	cellNonEmptyMask = cellBgTagBit | cellCodepointMask | cellWideMask
)

// NewCell returns a cell with a codepoint.
func NewCell(cp uint32) Cell { return Cell(cp&(1<<21-1)) << cellContentShift }

// NewBgPaletteCell returns a cell with a background color from the palette.
func NewBgPaletteCell(idx uint8) Cell {
	return Cell(ContentBgPalette)<<cellTagShift | Cell(idx)<<cellContentShift
}

// NewBgRGBCell returns a cell with a background color.
func NewBgRGBCell(r, g, b uint8) Cell {
	return Cell(ContentBgRGB)<<cellTagShift |
		(Cell(r)|Cell(g)<<8|Cell(b)<<16)<<cellContentShift
}

// IsZero reports whether the cell is the zero value.
func (c Cell) IsZero() bool { return c == 0 }

// ContentTag returns what the content is.
func (c Cell) ContentTag() ContentTag { return ContentTag(c & cellTagMask >> cellTagShift) }

// SetContentTag sets the tag and keeps the content.
func (c *Cell) SetContentTag(t ContentTag) {
	*c = *c&^cellTagMask | Cell(t)<<cellTagShift
}

// SetCodepoint sets the content and the tag of a cell with one codepoint.
func (c *Cell) SetCodepoint(cp uint32) {
	*c = *c&^(cellTagMask|cellContentMask) | NewCell(cp)
}

// Codepoint returns the first codepoint, or 0 if the cell only has a
// background color.
func (c Cell) Codepoint() uint32 {
	if c&cellBgTagBit != 0 {
		return 0
	}
	return uint32(c & cellCodepointMask >> cellContentShift)
}

// BgPalette returns the color of a [ContentBgPalette].
func (c Cell) BgPalette() uint8 { return uint8(c >> cellContentShift) }

// BgRGB returns the color of a [ContentBgRGB].
func (c Cell) BgRGB() (r, g, b uint8) {
	v := c >> cellContentShift
	return uint8(v), uint8(v >> 8), uint8(v >> 16)
}

// StyleID returns the ID of the style, 0 is the default style.
func (c Cell) StyleID() StyleID { return StyleID(c >> cellStyleShift) }

// SetStyleID sets the ID of the style.
func (c *Cell) SetStyleID(id StyleID) {
	*c = *c&^cellStyleMask | Cell(id)<<cellStyleShift
}

// Wide returns the role for wide characters.
func (c Cell) Wide() Wide { return Wide(c & cellWideMask >> cellWideShift) }

// SetWide sets the role for wide characters.
func (c *Cell) SetWide(w Wide) { *c = *c&^cellWideMask | Cell(w)<<cellWideShift }

// Protected reports whether the cell was written with the protection flag.
func (c Cell) Protected() bool { return c&cellProtectedBit != 0 }

// SetProtected sets the protection flag.
func (c *Cell) SetProtected(v bool) { setBit(c, cellProtectedBit, v) }

// Hyperlink reports whether the cell is part of a hyperlink, see
// [Page.LookupHyperlink].
func (c Cell) Hyperlink() bool { return c&cellHyperlinkBit != 0 }

// SetHyperlink sets the hyperlink flag.
func (c *Cell) SetHyperlink(v bool) { setBit(c, cellHyperlinkBit, v) }

// SemanticContent returns the type of the content.
func (c Cell) SemanticContent() SemanticContent {
	return SemanticContent(c & cellSemanticMask >> cellSemanticShift)
}

// SetSemanticContent sets the type of the content.
func (c *Cell) SetSemanticContent(s SemanticContent) {
	*c = *c&^cellSemanticMask | Cell(s)<<cellSemanticShift
}

func setBit[T Cell | Row](v *T, bit T, on bool) {
	if on {
		*v |= bit
	} else {
		*v &^= bit
	}
}

// HasText reports whether there is text to render.
func (c Cell) HasText() bool { return c.Codepoint() != 0 }

// GridWidth returns the number of cells the cell takes up.
func (c Cell) GridWidth() int {
	if c.Wide() == WideChar {
		return 2
	}
	return 1
}

// HasStyling reports whether the style is not the default.
func (c Cell) HasStyling() bool { return c&cellStyleMask != 0 }

// IsEmpty reports whether there is no text or background color. Wide spacers
// are not empty.
func (c Cell) IsEmpty() bool { return c&cellNonEmptyMask == 0 }

// IsBlank is like IsEmpty, but a cell with only a background color is blank.
func (c Cell) IsBlank() bool { return !c.HasText() && c.Wide() == Narrow }

// HasGrapheme reports whether the cell has more than one codepoint.
func (c Cell) HasGrapheme() bool { return c.ContentTag() == ContentGrapheme }

// HasTextAny reports whether any of the cells has text.
func HasTextAny(cells []Cell) bool {
	// Check groups at once. A group without codepoint bits has no text. Only a
	// group that mixes background colors and codepoint bits is checked one by
	// one.
	for len(cells) >= 8 {
		g := cells[:8]
		cells = cells[8:]
		or := g[0] | g[1] | g[2] | g[3] | g[4] | g[5] | g[6] | g[7]
		if or&cellCodepointMask == 0 {
			continue
		}
		if or&cellBgTagBit == 0 {
			return true
		}
		for _, c := range g {
			if c.HasText() {
				return true
			}
		}
	}
	for _, c := range cells {
		if c.HasText() {
			return true
		}
	}
	return false
}

// IsEmptyAll reports whether all of the cells are empty.
func IsEmptyAll(cells []Cell) bool {
	for len(cells) >= 8 {
		g := cells[:8]
		cells = cells[8:]
		if (g[0]|g[1]|g[2]|g[3]|g[4]|g[5]|g[6]|g[7])&cellNonEmptyMask != 0 {
			return false
		}
	}
	var or Cell
	for _, c := range cells {
		or |= c
	}
	return or&cellNonEmptyMask == 0
}

// Mask covers some fields of cells or rows, to compare several fields at once.
type Mask[T Cell | Row] struct{ bits T }

// Masks of fields of cells.
var (
	MaskCellStyle     = Mask[Cell]{cellStyleMask}
	MaskCellTagStyle  = Mask[Cell]{cellTagMask | cellStyleMask}
	MaskCellCodepoint = Mask[Cell]{cellCodepointMask}

	// MaskCellRun covers what cells that are copied at once must share.
	MaskCellRun = Mask[Cell]{cellTagMask | cellStyleMask | cellWideMask | cellHyperlinkBit}
)

// Pattern returns v with only the fields of the mask.
func (m Mask[T]) Pattern(v T) T { return v & m.bits }

// Strip returns v without the fields of the mask.
func (m Mask[T]) Strip(v T) T { return v &^ m.bits }

// Match reports whether the fields of all values are zero.
func (m Mask[T]) Match(values ...T) bool {
	var or T
	for _, v := range values {
		or |= v
	}
	return or&m.bits == 0
}

// Eql reports whether the fields of all values are equal to a pattern.
func (m Mask[T]) Eql(values []T, pattern T) bool {
	assert(pattern&^m.bits == 0)
	var diff T
	for _, v := range values {
		diff |= v ^ pattern
	}
	return diff&m.bits == 0
}

// EqlAny reports whether the fields of any value are equal to a pattern.
func (m Mask[T]) EqlAny(values []T, pattern T) bool {
	for _, v := range values {
		if v&m.bits == pattern {
			return true
		}
	}
	return false
}

// EqlPrefix returns the number of leading values whose fields are equal to a
// pattern.
func (m Mask[T]) EqlPrefix(values []T, pattern T) int {
	for i, v := range values {
		if v&m.bits != pattern {
			return i
		}
	}
	return len(values)
}

// EqlEnd returns the index of the first value at or after i whose fields are
// not equal to a pattern.
func (m Mask[T]) EqlEnd(values []T, i int, pattern T) int {
	return i + m.EqlPrefix(values[i:], pattern)
}
