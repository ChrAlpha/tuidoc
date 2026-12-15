// Ported from Ghostty src/terminal/formatter.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

// Package formatter writes the contents of pages as text or control
// sequences.
package formatter

import (
	"fmt"
	"slices"
	"unicode/utf8"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/color"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/page"
)

// assert is for conditions that the source asserts.
func assert(ok bool) {
	if !ok {
		panic("formatter: assertion failed")
	}
}

// Format is an output format.
type Format uint8

const (
	// Plain is text.
	Plain Format = iota

	// VT has control sequences for colors, styles, and links. Palette colors
	// are written as indexes, unless there is a palette in the options. Lines
	// end with CR LF.
	VT
)

// Styled reports whether the format has styles.
func (f Format) Styled() bool { return f != Plain }

// CodepointMap is a replacement of codepoints.
type CodepointMap struct {
	First, Last uint32 // inclusive

	// Text replaces the codepoint. If it is empty, Codepoint does.
	Text      string
	Codepoint uint32
}

// Options are the options of all formatters.
type Options struct {
	Format Format

	// Unwrap joins soft-wrapped rows.
	Unwrap bool

	// Trim removes spaces at the end of rows with other text. Blank rows at
	// the end are always removed, except in VT without Trim, where they are
	// part of the layout.
	Trim bool

	// CodepointMap has replacements. The last one that matches is used.
	CodepointMap []CodepointMap

	// Background and Foreground are the colors of the screen, for formats with
	// styles.
	Background, Foreground *color.RGB

	// Palette is used to write palette colors as RGB.
	Palette *color.Palette
}

// Default returns the default options of a format.
func Default(f Format) Options { return Options{Format: f, Trim: true} }

// TrailingState is what is left at the end of a page, to continue with the next
// one.
type TrailingState struct {
	Rows  int // line ends that are not written yet
	Cells int // blank cells that are not written yet
}

// PageFormatter formats a page. Use [NewPage].
type PageFormatter struct {
	Page    *page.Page
	Options Options

	// The range, inclusive. StartX is the column in the first row, and EndX
	// the one in the last. If StartX is the second cell of a wide character,
	// the character is included.
	StartX, StartY int
	EndX, EndY     int

	// Rectangle uses StartX and EndX for every row.
	Rectangle bool

	// Trailing is the state at the end of the previous page. It is only used
	// if the range starts at the top left.
	Trailing TrailingState
}

// NewPage returns a formatter for a whole page.
func NewPage(p *page.Page, o Options) PageFormatter {
	return PageFormatter{
		Page:    p,
		Options: o,
		EndX:    int(p.Size.Cols) - 1,
		EndY:    int(p.Size.Rows) - 1,
	}
}

// pageRun is the state of formatting a page.
type pageRun struct {
	*PageFormatter
	b []byte

	style page.Style
	// styleID is the ID of style, or noStyleID if it is not from an ID.
	styleID int

	link page.HyperlinkID // the open one, or 0
}

const noStyleID = -1

// Append appends the formatted page to b.
//
// The source has a second, faster path for runs of cells with the same style.
// It saves calls of the writer, which do not exist here, and has the same
// result.
func (f PageFormatter) Append(b []byte) ([]byte, TrailingState) {
	var blankRows, blankCells int
	if f.StartX == 0 && f.StartY == 0 {
		blankRows, blankCells = f.Trailing.Rows, f.Trailing.Cells
	}

	cols, rows := int(f.Page.Size.Cols), int(f.Page.Size.Rows)
	endX, endY := min(f.EndX, cols-1), min(f.EndY, rows-1)
	if f.StartX >= cols || f.StartY >= rows || f.StartY > f.EndY ||
		f.StartY == endY && f.StartX > endX {
		return b, TrailingState{blankRows, blankCells}
	}

	r := &pageRun{PageFormatter: &f, b: b}
	r.header()

	format := f.Options.Format
	styled := format.Styled()
	newline := "\n"
	if format == VT {
		// LF alone does not return to the first column on a PTY in raw mode.
		newline = "\r\n"
	}

	// Most pages have no hyperlinks.
	links := f.Page.HyperlinkCount() > 0

	// Plain text without replacements copies runs of ASCII at once.
	plainRuns := format == Plain && len(f.Options.CodepointMap) == 0

	for y := f.StartY; y <= endY; y++ {
		row := f.Page.Row(y)
		cells := f.Page.Cells(row)

		rowEnd := cols
		if f.Rectangle || y == endY {
			rowEnd = endX + 1
		}
		rowStart := 0
		if f.StartX > 0 && (f.Rectangle || y == f.StartY) {
			rowStart = f.StartX
			switch cells[f.StartX].Wide() {
			case page.SpacerTail:
				rowStart--
			case page.SpacerHead:
				continue
			}
		}
		cells = cells[rowStart:rowEnd]

		// In VT, cells with only a background are not blank, because the color
		// would be lost.
		if !page.HasTextAny(cells) && !(format == VT && hasBackground(cells)) {
			blankRows++
			continue
		}

		if blankRows > 0 {
			// Otherwise the background would continue on the next row.
			if !r.style.IsDefault() {
				r.resetStyle()
			}

			for range blankRows {
				r.b = append(r.b, newline...)
			}
			blankRows = 0
		}

		if !row.Wrap() || !f.Options.Unwrap {
			blankRows++
		}
		if !row.WrapContinuation() || !f.Options.Unwrap {
			blankCells = 0
		}

		for i := 0; i < len(cells); i++ {
			// Runs of visible ASCII in plain text are copied as they are, which
			// is what the general path below does with them, cell by cell.
			if plainRuns && blankCells == 0 {
				if n := plainASCIIRun(cells[i:]); n > 0 {
					r.plainASCII(cells[i : i+n])
					i += n - 1
					continue
				}
			}

			cell := cells[i]
			x := rowStart + i
			if w := cell.Wide(); w == page.SpacerTail || w == page.SpacerHead {
				continue
			}

			// Blanks only become spaces if there is something after them.
			if !styled || cell.IsEmpty() && !cell.HasStyling() {
				if cp := cell.Codepoint(); cp == 0 || cp == ' ' && f.Options.Trim {
					blankCells++
					continue
				}
			}

			if format == VT && blankCells > 0 {
				if blankCells <= i {
					// Blanks of this row are stepped over. Spaces would turn
					// them into text with the current style.
					r.b = fmt.Appendf(r.b, "\x1b[%dC", blankCells)
					blankCells = 0
				} else if !r.style.IsDefault() {
					// Blanks of the previous row can not be stepped over.
					// They become spaces without the current style.
					r.resetStyle()
				}
			}
			if blankCells > 0 {
				// Blanks have no link, and an open one would apply in VT.
				if r.link != 0 {
					r.closeLink()
				}
				for range blankCells {
					r.b = append(r.b, ' ')
				}
				blankCells = 0
			}

			if styled {
				r.setStyle(cell)
				if links {
					r.setLink(row, cell, x)
				}
			}

			switch cell.ContentTag() {
			case page.ContentCodepoint, page.ContentGrapheme:
				r.cell(row, cell, x)

			default:
				// VT restores cells with only a background as they are made:
				// erased with the background, which is already the current
				// style.
				if format != VT {
					r.b = append(r.b, ' ')
					continue
				}
				n := 1
				for i+n < len(cells) && sameBackground(cell, cells[i+n]) {
					n++
				}
				r.b = fmt.Appendf(r.b, "\x1b[%dX\x1b[%dC", n, n)
				i += n - 1
			}
		}
	}

	if !r.style.IsDefault() {
		r.closeStyle()
	}
	if r.link != 0 {
		r.closeLink()
	}
	return r.b, TrailingState{blankRows, blankCells}
}

// plainASCIIRun returns how many cells from the first one are narrow, of a
// single visible ASCII codepoint (not a space, which can be trimmed).
func plainASCIIRun(cells []page.Cell) int {
	for i, c := range cells {
		if c.ContentTag() != page.ContentCodepoint || c.Wide() != page.Narrow {
			return i
		}
		if cp := c.Codepoint(); cp <= ' ' || cp >= utf8.RuneSelf {
			return i
		}
	}
	return len(cells)
}

// plainASCII writes the cells of a plainASCIIRun, a byte each.
func (r *pageRun) plainASCII(cells []page.Cell) {
	b := slices.Grow(r.b, len(cells))
	for _, c := range cells {
		b = append(b, byte(c.Codepoint()))
	}
	r.b = b
}

// header writes the colors of the screen.
func (r *pageRun) header() {
	fg, bg := r.Options.Foreground, r.Options.Background
	if r.Options.Format == VT {
		if fg != nil {
			r.b = fmt.Appendf(r.b, "\x1b]10;rgb:%02x/%02x/%02x\x1b\\", fg.R, fg.G, fg.B)
		}
		if bg != nil {
			r.b = fmt.Appendf(r.b, "\x1b]11;rgb:%02x/%02x/%02x\x1b\\", bg.R, bg.G, bg.B)
		}
	}
}

func hasBackground(cells []page.Cell) bool {
	for _, c := range cells {
		if isBackground(c) {
			return true
		}
	}
	return false
}

func isBackground(c page.Cell) bool {
	t := c.ContentTag()
	return t == page.ContentBgPalette || t == page.ContentBgRGB
}

// sameBackground reports whether both cells have only the same background.
func sameBackground(a, b page.Cell) bool {
	if a.ContentTag() != b.ContentTag() {
		return false
	}
	switch a.ContentTag() {
	case page.ContentBgPalette:
		return a.BgPalette() == b.BgPalette()
	case page.ContentBgRGB:
		ar, ag, ab := a.BgRGB()
		br, bg, bb := b.BgRGB()
		return ar == br && ag == bg && ab == bb
	}
	return false
}

// setStyle makes the style of a cell the current one.
func (r *pageRun) setStyle(cell page.Cell) {
	id := noStyleID
	if !isBackground(cell) {
		id = int(cell.StyleID())
		if id == r.styleID {
			return
		}
	}

	s := r.cellStyle(cell)
	if s == r.style {
		r.styleID = id
		return
	}

	// An opening sequence in VT resets the style.
	if !r.style.IsDefault() && s.IsDefault() {
		r.closeStyle()
	}
	r.style, r.styleID = s, id
	if !s.IsDefault() {
		r.b = s.AppendVT(r.b, r.Options.Palette)
	}
}

func (r *pageRun) cellStyle(c page.Cell) page.Style {
	switch c.ContentTag() {
	case page.ContentBgPalette:
		return page.Style{Bg: page.PaletteColor(c.BgPalette())}
	case page.ContentBgRGB:
		cr, cg, cb := c.BgRGB()
		return page.Style{Bg: page.RGBColor(color.RGB{R: cr, G: cg, B: cb})}
	}
	if !c.HasStyling() {
		return page.Style{}
	}
	return *r.Page.Styles.Get(c.StyleID())
}

func (r *pageRun) closeStyle() { r.b = append(r.b, "\x1b[0m"...) }

func (r *pageRun) resetStyle() {
	r.closeStyle()
	r.style, r.styleID = page.Style{}, 0
}

// setLink makes the link of a cell the open one.
func (r *pageRun) setLink(row *page.Row, cell page.Cell, x int) {
	var id page.HyperlinkID
	if cell.Hyperlink() {
		id, _ = r.Page.LookupHyperlink(row, x)
	}
	if id == r.link {
		return
	}

	// In VT, opening a link replaces the open one.
	if r.link != 0 && id == 0 {
		r.closeLink()
	}
	r.link = id
	if id != 0 {
		r.b = AppendHyperlink(r.b, r.Page.Hyperlink(id))
	}
}

// AppendHyperlink appends an OSC 8 sequence that starts a link.
func AppendHyperlink(b []byte, l page.Hyperlink) []byte {
	b = append(b, "\x1b]8;"...)
	if l.Explicit {
		b = append(b, "id="...)
		b = append(b, l.ID...)
	}
	b = append(b, ';')
	b = append(b, l.URI...)
	return append(b, "\x1b\\"...)
}

func (r *pageRun) closeLink() {
	r.b = append(r.b, "\x1b]8;;\x1b\\"...)
	r.link = 0
}

// cell writes the text of a cell. A cell without text is a space, which is not
// replaced.
func (r *pageRun) cell(row *page.Row, c page.Cell, x int) {
	cp := c.Codepoint()
	if cp == 0 {
		r.b = append(r.b, ' ')
		return
	}
	r.codepoint(cp)
	if c.HasGrapheme() {
		for _, cp := range r.Page.LookupGrapheme(row, x) {
			r.codepoint(cp)
		}
	}
}

// codepoint writes a codepoint or its replacement.
func (r *pageRun) codepoint(cp uint32) {
	m := r.Options.CodepointMap
	for i := len(m) - 1; i >= 0; i-- {
		if m[i].First > cp || cp > m[i].Last {
			continue
		}
		if m[i].Text == "" {
			cp = m[i].Codepoint
			break
		}
		for _, v := range m[i].Text {
			r.write(uint32(v))
		}
		return
	}
	r.write(cp)
}

func (r *pageRun) write(cp uint32) {
	r.b = utf8.AppendRune(r.b, rune(cp))
}
