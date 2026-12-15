// Ported from Ghostty src/terminal/page.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package page

// Row is the header of a row. The bits are the same as in the source, except
// that the first 32 bits are the index of the first cell instead of its offset
// in bytes:
//
//	bits 0-31  index of the first cell
//	bit  32    wrap
//	bit  33    wrap continuation
//	bit  34    grapheme
//	bit  35    styled
//	bit  36    hyperlink
//	bits 37-38 semantic prompt
//	bit  39    kitty virtual placeholder
//	bit  40    dirty
//	bit  41    blank
type Row uint64

// SemanticPrompt says if any cells of a row are part of a prompt. It may have
// false positives.
type SemanticPrompt uint8

const (
	// PromptNone has no prompt cells.
	PromptNone SemanticPrompt = iota
	// PromptPrimary has prompt cells and is the start of a prompt.
	PromptPrimary
	// PromptContinuation has prompt cells with k=c set. If no start is found,
	// the first continuation is considered the start.
	PromptContinuation
)

// Combine returns the mark for a row with cells of rows with both marks. A
// wrong start only adds a stop when jumping between prompts, a wrong
// continuation would skip a prompt.
func (s SemanticPrompt) Combine(o SemanticPrompt) SemanticPrompt {
	switch {
	case s == PromptPrimary || o == PromptPrimary:
		return PromptPrimary
	case s == PromptContinuation || o == PromptContinuation:
		return PromptContinuation
	}
	return PromptNone
}

const (
	rowCellsMask           Row = 1<<32 - 1
	rowWrapBit             Row = 1 << 32
	rowWrapContinuationBit Row = 1 << 33
	rowGraphemeBit         Row = 1 << 34
	rowStyledBit           Row = 1 << 35
	rowHyperlinkBit        Row = 1 << 36
	rowPromptShift             = 37
	rowPromptMask          Row = 3 << rowPromptShift
	rowPlaceholderBit      Row = 1 << 39
	rowDirtyBit            Row = 1 << 40
	rowBlankBit            Row = 1 << 41
	rowManagedMask             = rowGraphemeBit | rowStyledBit | rowHyperlinkBit
)

func (r Row) cells() uint32 { return uint32(r) }

// Wrap reports whether the row is soft-wrapped, so that the next row continues
// it.
func (r Row) Wrap() bool { return r&rowWrapBit != 0 }

// SetWrap sets whether the row is soft-wrapped.
func (r *Row) SetWrap(v bool) { setBit(r, rowWrapBit, v) }

// WrapContinuation reports whether the row continues the previous row.
func (r Row) WrapContinuation() bool { return r&rowWrapContinuationBit != 0 }

// SetWrapContinuation sets whether the row continues the previous row.
func (r *Row) SetWrapContinuation(v bool) { setBit(r, rowWrapContinuationBit, v) }

// Grapheme reports whether any cells have more than one codepoint.
func (r Row) Grapheme() bool { return r&rowGraphemeBit != 0 }

// SetGrapheme sets whether any cells have more than one codepoint.
func (r *Row) SetGrapheme(v bool) { setBit(r, rowGraphemeBit, v) }

// Styled reports whether any cells have a style. It may have false positives.
func (r Row) Styled() bool { return r&rowStyledBit != 0 }

// SetStyled sets whether any cells have a style.
func (r *Row) SetStyled(v bool) { setBit(r, rowStyledBit, v) }

// Hyperlink reports whether any cells have a hyperlink. It may have false
// positives.
func (r Row) Hyperlink() bool { return r&rowHyperlinkBit != 0 }

// SetHyperlink sets whether any cells have a hyperlink.
func (r *Row) SetHyperlink(v bool) { setBit(r, rowHyperlinkBit, v) }

// SemanticPrompt returns the prompt mark.
func (r Row) SemanticPrompt() SemanticPrompt {
	return SemanticPrompt(r & rowPromptMask >> rowPromptShift)
}

// SetSemanticPrompt sets the prompt mark.
func (r *Row) SetSemanticPrompt(s SemanticPrompt) {
	*r = *r&^rowPromptMask | Row(s)<<rowPromptShift
}

// KittyVirtualPlaceholder reports whether the row has a virtual placeholder of
// the Kitty graphics protocol.
func (r Row) KittyVirtualPlaceholder() bool { return r&rowPlaceholderBit != 0 }

// SetKittyVirtualPlaceholder sets whether the row has a virtual placeholder.
func (r *Row) SetKittyVirtualPlaceholder(v bool) { setBit(r, rowPlaceholderBit, v) }

// Dirty reports whether the row requires a redraw. It may have false
// positives. The consumer clears it.
func (r Row) Dirty() bool { return r&rowDirtyBit != 0 }

// SetDirty sets whether the row requires a redraw.
func (r *Row) SetDirty(v bool) { setBit(r, rowDirtyBit, v) }

// Blank reports whether every cell is the zero cell and the row has no managed
// memory. It may be false for an empty row but must not be true for a row with
// content: code that writes cells must clear it, usually with MarkWritten.
func (r Row) Blank() bool { return r&rowBlankBit != 0 }

// SetBlank sets the blank flag.
func (r *Row) SetBlank(v bool) { setBit(r, rowBlankBit, v) }

// MarkWritten marks the row as dirty and not blank, after writing cells.
func (r *Row) MarkWritten() { *r = (*r | rowDirtyBit) &^ rowBlankBit }

// MarkCleared marks the row as dirty and blank. The cells and the metadata
// must already be zero.
func (r *Row) MarkCleared() { *r |= rowDirtyBit | rowBlankBit }

// ManagedMemory reports whether the row has graphemes, styles, or hyperlinks.
func (r Row) ManagedMemory() bool { return r&rowManagedMask != 0 }

// Reset resets the metadata and marks the row as dirty. The row must not have
// managed memory.
func (r *Row) Reset() {
	assert(!r.ManagedMemory())
	*r = *r&rowCellsMask | rowDirtyBit
}

// ResetMetadata resets the metadata except for the dirty and the blank flag. It
// also resets the flags for managed memory.
func (r *Row) ResetMetadata() { *r &= rowCellsMask | rowDirtyBit | rowBlankBit }
