// Ported from Ghostty src/terminal/style.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package page

import (
	"strconv"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/color"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/sgr"
)

// StyleID identifies a style in a page. 0 is the default style.
type StyleID = uint16

// Style are the attributes of a cell. The zero value is the default style.
// Styles can be compared.
type Style struct {
	Fg        Color
	Bg        Color
	Underline Color
	Flags     StyleFlags
}

// StyleFlags are attributes without a color. Bits 8 to 10 are the style of the
// underline.
type StyleFlags uint16

// Flags.
const (
	Bold StyleFlags = 1 << iota
	Italic
	Faint
	Blink
	Inverse
	Invisible
	Strikethrough
	Overline

	underlineShift            = 8
	underlineMask  StyleFlags = 7 << underlineShift
)

// UnderlineFlags returns the flags with a style of underline.
func UnderlineFlags(u sgr.UnderlineStyle) StyleFlags { return StyleFlags(u) << underlineShift }

// Underline returns the style of the underline.
func (f StyleFlags) Underline() sgr.UnderlineStyle {
	return sgr.UnderlineStyle(f & underlineMask >> underlineShift)
}

// Color is a color with its source, so that it can react to changes of the
// palette. The zero value is no color. The low 8 bits are the kind and the
// others the palette index or the red, green, and blue components.
type Color uint32

// ColorKind is the source of a color.
type ColorKind uint8

// Sources of a color.
const (
	ColorNone ColorKind = iota
	ColorPalette
	ColorRGB
)

// PaletteColor returns a color of the palette.
func PaletteColor(idx uint8) Color { return Color(ColorPalette) | Color(idx)<<8 }

// RGBColor returns a color.
func RGBColor(c color.RGB) Color {
	return Color(ColorRGB) | Color(c.R)<<8 | Color(c.G)<<16 | Color(c.B)<<24
}

// Kind returns the source.
func (c Color) Kind() ColorKind { return ColorKind(c) }

// Palette returns the index of a [ColorPalette].
func (c Color) Palette() uint8 { return uint8(c >> 8) }

// RGB returns the color of a [ColorRGB].
func (c Color) RGB() color.RGB {
	return color.RGB{R: uint8(c >> 8), G: uint8(c >> 16), B: uint8(c >> 24)}
}

// resolve returns the color with a palette.
func (c Color) resolve(p *color.Palette) (color.RGB, bool) {
	switch c.Kind() {
	case ColorPalette:
		return p[c.Palette()], true
	case ColorRGB:
		return c.RGB(), true
	}
	return color.RGB{}, false
}

// IsDefault reports whether the style is the default style.
func (s Style) IsDefault() bool { return s == Style{} }

// WithAttribute returns the style with an attribute applied. Unknown
// attributes are ignored.
func (s Style) WithAttribute(a sgr.Attribute) Style {
	switch a.Kind {
	case sgr.Unset:
		return Style{}

	case sgr.Bold:
		s.Flags |= Bold
	case sgr.Faint:
		s.Flags |= Faint
	case sgr.ResetBold:
		// Bold and faint have the same code for reset.
		s.Flags &^= Bold | Faint
	case sgr.Italic:
		s.Flags |= Italic
	case sgr.ResetItalic:
		s.Flags &^= Italic
	case sgr.Underline:
		s.Flags = s.Flags&^underlineMask | UnderlineFlags(a.Underline)
	case sgr.Overline:
		s.Flags |= Overline
	case sgr.ResetOverline:
		s.Flags &^= Overline
	case sgr.Blink:
		s.Flags |= Blink
	case sgr.ResetBlink:
		s.Flags &^= Blink
	case sgr.Inverse:
		s.Flags |= Inverse
	case sgr.ResetInverse:
		s.Flags &^= Inverse
	case sgr.Invisible:
		s.Flags |= Invisible
	case sgr.ResetInvisible:
		s.Flags &^= Invisible
	case sgr.Strikethrough:
		s.Flags |= Strikethrough
	case sgr.ResetStrikethrough:
		s.Flags &^= Strikethrough

	case sgr.DirectColorFg:
		s.Fg = RGBColor(a.RGB)
	case sgr.Fg8, sgr.BrightFg8, sgr.Fg256:
		s.Fg = PaletteColor(a.Index)
	case sgr.ResetFg:
		s.Fg = 0

	case sgr.DirectColorBg:
		s.Bg = RGBColor(a.RGB)
	case sgr.Bg8, sgr.BrightBg8, sgr.Bg256:
		s.Bg = PaletteColor(a.Index)
	case sgr.ResetBg:
		s.Bg = 0

	case sgr.UnderlineColor:
		s.Underline = RGBColor(a.RGB)
	case sgr.UnderlineColor256:
		s.Underline = PaletteColor(a.Index)
	case sgr.ResetUnderlineColor:
		s.Underline = 0
	}
	return s
}

// BgColor returns the background color of a cell with this style.
func (s Style) BgColor(c Cell, p *color.Palette) (_ color.RGB, ok bool) {
	switch c.ContentTag() {
	case ContentBgPalette:
		return p[c.BgPalette()], true
	case ContentBgRGB:
		r, g, b := c.BgRGB()
		return color.RGB{R: r, G: g, B: b}, true
	}
	return s.Bg.resolve(p)
}

// BoldKind says how bold text is colored.
type BoldKind uint8

const (
	// BoldDefault does not change the color.
	BoldDefault BoldKind = iota
	// BoldColor uses a color.
	BoldColor
	// BoldBright uses the bright colors of the palette.
	BoldBright
)

// FgOptions are the options of [Style.FgColor].
type FgOptions struct {
	// Default is used if the style has no color.
	Default color.RGB
	Palette *color.Palette

	Bold    BoldKind
	BoldRGB color.RGB // for BoldColor
}

// FgColor returns the foreground color.
func (s Style) FgColor(o FgOptions) color.RGB {
	bold := s.Flags&Bold != 0
	switch s.Fg.Kind() {
	case ColorPalette:
		idx := s.Fg.Palette()
		if bold && o.Bold != BoldDefault && idx < uint8(color.BrightBlack) {
			idx += uint8(color.BrightBlack)
		}
		return o.Palette[idx]
	case ColorRGB:
		rgb := s.Fg.RGB()
		if bold && rgb == o.Default && o.Bold == BoldColor {
			return o.BoldRGB
		}
		return rgb
	}
	if bold && o.Bold == BoldColor {
		return o.BoldRGB
	}
	return o.Default
}

// UnderlineColor returns the color of the underline.
func (s Style) UnderlineColor(p *color.Palette) (_ color.RGB, ok bool) {
	return s.Underline.resolve(p)
}

// BgCell returns a cell with only the background color, if there is one.
func (s Style) BgCell() (_ Cell, ok bool) {
	switch s.Bg.Kind() {
	case ColorPalette:
		return NewBgPaletteCell(s.Bg.Palette()), true
	case ColorRGB:
		c := s.Bg.RGB()
		return NewBgRGBCell(c.R, c.G, c.B), true
	}
	return 0, false
}

// AppendVT appends the style as SGR sequences. It resets the style first. The
// attributes are separate sequences, because terminals have varying support
// for combined ones. If p is not nil, palette colors are written as RGB.
func (s Style) AppendVT(b []byte, p *color.Palette) []byte {
	b = append(b, "\x1b[0m"...)
	for _, f := range [...]struct {
		flag StyleFlags
		seq  string
	}{
		{Bold, "\x1b[1m"},
		{Faint, "\x1b[2m"},
		{Italic, "\x1b[3m"},
		{Blink, "\x1b[5m"},
		{Inverse, "\x1b[7m"},
		{Invisible, "\x1b[8m"},
		{Strikethrough, "\x1b[9m"},
		{Overline, "\x1b[53m"},
	} {
		if s.Flags&f.flag != 0 {
			b = append(b, f.seq...)
		}
	}
	switch s.Flags.Underline() {
	case sgr.UnderlineSingle:
		b = append(b, "\x1b[4m"...)
	case sgr.UnderlineDouble:
		b = append(b, "\x1b[4:2m"...)
	case sgr.UnderlineCurly:
		b = append(b, "\x1b[4:3m"...)
	case sgr.UnderlineDotted:
		b = append(b, "\x1b[4:4m"...)
	case sgr.UnderlineDashed:
		b = append(b, "\x1b[4:5m"...)
	}
	b = appendVTColor(b, "\x1b[38", s.Fg, p)
	b = appendVTColor(b, "\x1b[48", s.Bg, p)
	return appendVTColor(b, "\x1b[58", s.Underline, p)
}

func appendVTColor(b []byte, prefix string, c Color, p *color.Palette) []byte {
	if c.Kind() == ColorPalette && p == nil {
		b = append(b, prefix...)
		b = append(b, ";5;"...)
		b = strconv.AppendUint(b, uint64(c.Palette()), 10)
		return append(b, 'm')
	}
	rgb, ok := c.resolve(p)
	if !ok {
		return b
	}
	b = append(b, prefix...)
	b = append(b, ";2;"...)
	b = strconv.AppendUint(b, uint64(rgb.R), 10)
	b = append(b, ';')
	b = strconv.AppendUint(b, uint64(rgb.G), 10)
	b = append(b, ';')
	b = strconv.AppendUint(b, uint64(rgb.B), 10)
	return append(b, 'm')
}

func (s Style) hash() uint64 {
	// Multiply the upper half by an odd constant, so that the hash depends on
	// which half a value comes from.
	const fibonacci = 0x9e3779b97f4a7c15 // 2^64 / golden ratio
	low := uint64(s.Fg) | uint64(s.Bg)<<32
	high := uint64(s.Underline) | uint64(s.Flags)<<32

	// mx3, see https://github.com/jonmaiga/mx3
	const c = 0xbea225f9eb34556d
	x := low ^ high*fibonacci
	x = (x ^ x>>32) * c
	x = (x ^ x>>29) * c
	x = (x ^ x>>32) * c
	return x ^ x>>29
}

type styleContext struct{}

func (styleContext) hash(s Style) uint64 { return s.hash() }
func (styleContext) eql(a, b Style) bool { return a == b }
func (styleContext) deleted(Style)       {}

// StyleSet are the styles of a page.
type StyleSet struct {
	Set[Style, StyleID, styleContext]
}

// Add adds a style and takes a reference, see [Set].
func (s *StyleSet) Add(v Style) (StyleID, error) { return s.add(v, styleContext{}) }

// AddWithID is like Add and uses id if possible.
func (s *StyleSet) AddWithID(v Style, id StyleID) (StyleID, error) {
	return s.addWithID(v, id, styleContext{})
}

// Lookup returns the ID of a style, or 0.
func (s *StyleSet) Lookup(v Style) StyleID { return s.lookup(v, styleContext{}) }

// The source has the style as an u128.
var styleSetTypes = setTypes{idSize: 2, itemSize: 32, itemAlign: 16}
