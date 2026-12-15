// Ported from Ghostty src/terminal/osc/parsers/color.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package osc

import (
	"strings"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/color"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/num"
)

// ColorOp is the OSC number of a color operation.
type ColorOp uint8

// The color operations.
const (
	OSC4   ColorOp = 4
	OSC5   ColorOp = 5
	OSC10  ColorOp = 10
	OSC11  ColorOp = 11
	OSC12  ColorOp = 12
	OSC13  ColorOp = 13
	OSC14  ColorOp = 14
	OSC15  ColorOp = 15
	OSC16  ColorOp = 16
	OSC17  ColorOp = 17
	OSC18  ColorOp = 18
	OSC19  ColorOp = 19
	OSC104 ColorOp = 104
	OSC105 ColorOp = 105
	OSC110 ColorOp = 110
	OSC111 ColorOp = 111
	OSC112 ColorOp = 112
	OSC113 ColorOp = 113
	OSC114 ColorOp = 114
	OSC115 ColorOp = 115
	OSC116 ColorOp = 116
	OSC117 ColorOp = 117
	OSC118 ColorOp = 118
	OSC119 ColorOp = 119
)

// ColorRequestKind is the kind of a [ColorRequest].
type ColorRequestKind uint8

const (
	// ColorSet sets Target to Color.
	ColorSet ColorRequestKind = iota
	// ColorQuery reports Target.
	ColorQuery
	// ColorReset resets Target.
	ColorReset
	// ColorResetPalette resets the whole palette.
	ColorResetPalette
	// ColorResetSpecial resets all special colors.
	ColorResetSpecial
)

// ColorRequest is one request of a [ColorOperation].
type ColorRequest struct {
	Kind   ColorRequestKind
	Target ColorTarget
	Color  color.RGB
}

// ColorTargetKind is the kind of a [ColorTarget].
type ColorTargetKind uint8

const (
	// TargetPalette is a palette index.
	TargetPalette ColorTargetKind = iota
	// TargetSpecial is a [color.Special].
	TargetSpecial
	// TargetDynamic is a [color.Dynamic].
	TargetDynamic
)

// ColorTarget is the color that a request applies to.
type ColorTarget struct {
	Kind  ColorTargetKind
	Index uint8
}

// colorParser returns the parse function for OSC 4, 5, 10 to 19, 104, 105, or
// 110 to 119.
func colorParser(op ColorOp) parseFunc {
	return func(p *Parser, terminator byte) Command {
		var data string
		if p.capturing {
			data = string(p.buf)
		}
		return ColorOperation{op, parseColor(op, data), terminatorOf(terminator)}
	}
}

// parseColor parses the body of a color operation.
func parseColor(op ColorOp, body string) []ColorRequest {
	it := tokens(body)
	switch {
	case op == OSC4 || op == OSC5:
		return parseSetAnsiColor(op, it)
	case op == OSC104 || op == OSC105:
		return parseResetAnsiColor(op-100, it)
	case op >= OSC110:
		if len(it) > 0 {
			return nil
		}
		return []ColorRequest{{
			Kind:   ColorReset,
			Target: ColorTarget{TargetDynamic, uint8(op - 100)},
		}}
	}
	return parseSetDynamicColor(color.Dynamic(op), it)
}

// tokens splits on semicolons and drops empty parts.
func tokens(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return r == ';' })
}

// ansiTarget returns the target of an index in OSC 4 or 5. OSC 5 only has
// special colors, OSC 4 has the palette followed by the special colors.
func ansiTarget(op ColorOp, s string) (ColorTarget, bool) {
	n, err := num.Uint(s, 10, 511)
	if err != nil {
		return ColorTarget{}, false
	}
	if op == OSC4 {
		if n < 256 {
			return ColorTarget{TargetPalette, uint8(n)}, true
		}
		n -= 256
	}
	if n >= color.NumSpecial {
		return ColorTarget{}, false
	}
	return ColorTarget{TargetSpecial, uint8(n)}, true
}

// parseSetAnsiColor parses OSC 4 and 5. Any error returns the requests so far,
// which matches xterm.
func parseSetAnsiColor(op ColorOp, it []string) (reqs []ColorRequest) {
	for ; len(it) >= 2; it = it[2:] {
		target, ok := ansiTarget(op, it[0])
		if !ok {
			return reqs
		}
		if it[1] == "?" {
			reqs = append(reqs, ColorRequest{Kind: ColorQuery, Target: target})
			continue
		}
		c, err := color.ParseRGB(it[1])
		if err != nil {
			return reqs
		}
		reqs = append(reqs, ColorRequest{ColorSet, target, c})
	}
	return reqs
}

// parseResetAnsiColor parses OSC 104 and 105, with op being the matching set
// operation. Invalid indexes are skipped, which matches kitty but not xterm.
func parseResetAnsiColor(op ColorOp, it []string) (reqs []ColorRequest) {
	for _, s := range it {
		if target, ok := ansiTarget(op, s); ok {
			reqs = append(reqs, ColorRequest{Kind: ColorReset, Target: target})
		}
	}
	// Without a valid index, everything is reset.
	if len(reqs) == 0 {
		kind := ColorResetPalette
		if op == OSC5 {
			kind = ColorResetSpecial
		}
		reqs = append(reqs, ColorRequest{Kind: kind})
	}
	return reqs
}

// parseSetDynamicColor parses OSC 10 to 19. Each value applies to the next
// color. Any error returns the requests so far, which matches xterm.
func parseSetDynamicColor(d color.Dynamic, it []string) (reqs []ColorRequest) {
	for _, s := range it {
		target := ColorTarget{TargetDynamic, uint8(d)}
		if s == "?" {
			reqs = append(reqs, ColorRequest{Kind: ColorQuery, Target: target})
		} else {
			c, err := color.ParseRGB(s)
			if err != nil {
				return reqs
			}
			reqs = append(reqs, ColorRequest{ColorSet, target, c})
		}
		next, ok := d.Next()
		if !ok {
			return reqs
		}
		d = next
	}
	return reqs
}
