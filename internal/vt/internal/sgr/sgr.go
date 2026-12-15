// Ported from Ghostty src/terminal/sgr.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

// Package sgr parses SGR (Select Graphic Rendition) attributes.
package sgr

import (
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/color"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/parser"
)

// Kind is the kind of an attribute.
type Kind uint8

// Attribute kinds. The comment names the field that carries the value.
const (
	Unset   Kind = iota
	Unknown      // Full and Partial
	Bold
	ResetBold
	Italic
	ResetItalic
	Faint             // reset with ResetBold
	Underline         // Underline
	UnderlineColor    // RGB
	UnderlineColor256 // Index
	ResetUnderlineColor
	Overline
	ResetOverline
	Blink
	ResetBlink
	Inverse
	ResetInverse
	Invisible
	ResetInvisible
	Strikethrough
	ResetStrikethrough
	DirectColorFg // RGB
	DirectColorBg // RGB
	Bg8           // Index, a color.Name
	Fg8           // Index, a color.Name
	ResetFg
	ResetBg
	BrightBg8 // Index, a color.Name
	BrightFg8 // Index, a color.Name
	Bg256     // Index
	Fg256     // Index
)

// UnderlineStyle is a style of underline.
type UnderlineStyle uint8

// Underline styles.
const (
	UnderlineNone UnderlineStyle = iota
	UnderlineSingle
	UnderlineDouble
	UnderlineCurly
	UnderlineDotted
	UnderlineDashed
)

// Attribute is one SGR attribute.
type Attribute struct {
	Kind      Kind
	Underline UnderlineStyle
	Index     uint8
	RGB       color.RGB

	// Full is the whole input of an unknown attribute, and Partial is the
	// part where parsing stopped. They alias the parameters.
	Full, Partial []uint16
}

// Name returns Index as a named color.
func (a Attribute) Name() color.Name { return color.Name(a.Index) }

// Parser parses attributes from the parameters of an SGR command.
type Parser struct {
	Params    []uint16
	ParamsSep parser.SepList

	idx int
}

// Next returns the next attribute. ok is false when there are no more.
func (p *Parser) Next() (a Attribute, ok bool) {
	if p.idx >= len(p.Params) {
		// An empty list means unset. The increment makes sure that it is
		// only returned once.
		first := p.idx == 0
		p.idx++
		return Attribute{Kind: Unset}, first
	}

	s := p.Params[p.idx:]
	colon := p.ParamsSep.IsSet(p.idx)
	p.idx++

	// Only some attributes allow a colon. Others consume all the values
	// separated by colons and are unknown.
	if colon {
		switch s[0] {
		case 4, 38, 48, 58:
		default:
			start := p.idx
			for p.ParamsSep.IsSet(p.idx) {
				p.idx++
			}
			p.idx++
			return Attribute{
				Kind:    Unknown,
				Full:    p.Params,
				Partial: s[:min(p.idx-start+1, len(s))],
			}, true
		}
	}

	switch n := s[0]; {
	case n == 0:
		return Attribute{Kind: Unset}, true
	case n == 1:
		return Attribute{Kind: Bold}, true
	case n == 2:
		return Attribute{Kind: Faint}, true
	case n == 3:
		return Attribute{Kind: Italic}, true
	case n == 4:
		if !colon {
			return Attribute{Kind: Underline, Underline: UnderlineSingle}, true
		}
		// A trailing colon such as in "58:4:" sets the separator of the last
		// parameter without adding another one.
		if len(s) < 2 {
			break
		}
		if p.ParamsSep.IsSet(p.idx) {
			p.consumeUnknownColon()
			break
		}
		p.idx++
		style := UnderlineSingle
		if s[1] <= uint16(UnderlineDashed) {
			style = UnderlineStyle(s[1])
		}
		return Attribute{Kind: Underline, Underline: style}, true
	case n == 5, n == 6:
		return Attribute{Kind: Blink}, true
	case n == 7:
		return Attribute{Kind: Inverse}, true
	case n == 8:
		return Attribute{Kind: Invisible}, true
	case n == 9:
		return Attribute{Kind: Strikethrough}, true
	case n == 21:
		return Attribute{Kind: Underline, Underline: UnderlineDouble}, true
	case n == 22:
		return Attribute{Kind: ResetBold}, true
	case n == 23:
		return Attribute{Kind: ResetItalic}, true
	case n == 24:
		return Attribute{Kind: Underline, Underline: UnderlineNone}, true
	case n == 25:
		return Attribute{Kind: ResetBlink}, true
	case n == 27:
		return Attribute{Kind: ResetInverse}, true
	case n == 28:
		return Attribute{Kind: ResetInvisible}, true
	case n == 29:
		return Attribute{Kind: ResetStrikethrough}, true
	case n >= 30 && n <= 37:
		return Attribute{Kind: Fg8, Index: uint8(n - 30)}, true
	case n == 38:
		if a, ok := p.extended(DirectColorFg, Fg256, s, colon); ok {
			return a, true
		}
	case n == 39:
		return Attribute{Kind: ResetFg}, true
	case n >= 40 && n <= 47:
		return Attribute{Kind: Bg8, Index: uint8(n - 40)}, true
	case n == 48:
		if a, ok := p.extended(DirectColorBg, Bg256, s, colon); ok {
			return a, true
		}
	case n == 49:
		return Attribute{Kind: ResetBg}, true
	case n == 53:
		return Attribute{Kind: Overline}, true
	case n == 55:
		return Attribute{Kind: ResetOverline}, true
	case n == 58:
		if a, ok := p.extended(UnderlineColor, UnderlineColor256, s, colon); ok {
			return a, true
		}
	case n == 59:
		return Attribute{Kind: ResetUnderlineColor}, true
	case n >= 90 && n <= 97:
		// 82 instead of 90 to offset to the bright colors.
		return Attribute{Kind: BrightFg8, Index: uint8(n - 82)}, true
	case n >= 100 && n <= 107:
		return Attribute{Kind: BrightBg8, Index: uint8(n - 92)}, true
	}

	return Attribute{Kind: Unknown, Full: p.Params, Partial: s}, true
}

// extended parses the parameters of 38, 48, and 58.
func (p *Parser) extended(direct, indexed Kind, s []uint16, colon bool) (Attribute, bool) {
	if len(s) < 2 {
		return Attribute{}, false
	}
	switch s[1] {
	case 2:
		return p.directColor(direct, s, colon)
	case 5:
		if len(s) >= 3 {
			p.idx += 2
			return Attribute{Kind: indexed, Index: uint8(s[2])}, true
		}
	}
	return Attribute{}, false
}

func (p *Parser) directColor(kind Kind, s []uint16, colon bool) (Attribute, bool) {
	if len(s) < 5 {
		return Attribute{}, false
	}

	// Values should be 0 to 255, others are truncated.
	rgb := func(v []uint16) Attribute {
		return Attribute{Kind: kind, RGB: color.RGB{
			R: uint8(v[0]), G: uint8(v[1]), B: uint8(v[2]),
		}}
	}

	// Semicolons are always followed by exactly 3 values. Colons may have the
	// color space before them.
	if !colon {
		p.idx += 4
		return rgb(s[2:5]), true
	}
	switch p.countColon() {
	case 3:
		p.idx += 4
		return rgb(s[2:5]), true
	case 4:
		p.idx += 5
		return rgb(s[3:6]), true
	}
	p.consumeUnknownColon()
	return Attribute{}, false
}

func (p *Parser) countColon() int {
	n := 0
	for i := p.idx; i < len(p.Params)-1 && p.ParamsSep.IsSet(i); i++ {
		n++
	}
	return n
}

// consumeUnknownColon skips the remaining values separated by colons.
func (p *Parser) consumeUnknownColon() { p.idx += p.countColon() + 1 }
