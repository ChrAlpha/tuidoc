// Ported from Ghostty src/terminal/sgr.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package sgr

import (
	"testing"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/color"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/parser"
)

func seps(idx ...int) (s parser.SepList) {
	for _, i := range idx {
		s.Set(i)
	}
	return s
}

func testParse(params ...uint16) Attribute {
	p := Parser{Params: params}
	a, _ := p.Next()
	return a
}

// testParseColon marks all parameters except the last as followed by a colon.
func testParseColon(params ...uint16) Attribute {
	p := Parser{Params: params}
	for i := range len(params) - 1 {
		p.ParamsSep.Set(i)
	}
	a, _ := p.Next()
	return a
}

func must(t *testing.T, p *Parser) Attribute {
	t.Helper()
	a, ok := p.Next()
	if !ok {
		t.Fatal("no attribute")
	}
	return a
}

func wantEnd(t *testing.T, p *Parser) {
	t.Helper()
	if a, ok := p.Next(); ok {
		t.Fatalf("got %v, want the end", a)
	}
}

func eq[T comparable](t *testing.T, got, want T) {
	t.Helper()
	if got != want {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// zig: terminal/sgr.zig: sgr: Parser
func TestSgrParser(t *testing.T) {
	eq(t, testParse().Kind, Unset)
	eq(t, testParse(0).Kind, Unset)
	{
		v := testParse(38, 2, 40, 44, 52)
		eq(t, v.Kind, DirectColorFg)
		eq(t, v.RGB.R, 40)
		eq(t, v.RGB.G, 44)
		eq(t, v.RGB.B, 52)
	}
	eq(t, testParse(38, 2, 44, 52).Kind, Unknown)
	{
		v := testParse(48, 2, 40, 44, 52)
		eq(t, v.Kind, DirectColorBg)
		eq(t, v.RGB.R, 40)
		eq(t, v.RGB.G, 44)
		eq(t, v.RGB.B, 52)
	}
	eq(t, testParse(48, 2, 44, 52).Kind, Unknown)
}

// zig: terminal/sgr.zig: sgr: Parser multiple
func TestSgrParserMultiple(t *testing.T) {
	p := Parser{Params: []uint16{0, 38, 2, 40, 44, 52}}
	eq(t, must(t, &p).Kind, Unset)
	eq(t, must(t, &p).Kind, DirectColorFg)
	wantEnd(t, &p)
	wantEnd(t, &p)
}

// zig: terminal/sgr.zig: sgr: unsupported with colon
func TestSgrUnsupportedWithColon(t *testing.T) {
	p := Parser{Params: []uint16{0, 4, 1}, ParamsSep: seps(0)}
	eq(t, must(t, &p).Kind, Unknown)
	eq(t, must(t, &p).Kind, Bold)
	wantEnd(t, &p)
}

// zig: terminal/sgr.zig: sgr: unsupported with multiple colon
func TestSgrUnsupportedWithMultipleColon(t *testing.T) {
	p := Parser{Params: []uint16{0, 4, 2, 1}, ParamsSep: seps(0, 1)}
	eq(t, must(t, &p).Kind, Unknown)
	eq(t, must(t, &p).Kind, Bold)
	wantEnd(t, &p)
}

// zig: terminal/sgr.zig: sgr: bold
func TestSgrBold(t *testing.T) {
	{
		v := testParse(1)
		eq(t, v.Kind, Bold)
	}
	{
		v := testParse(22)
		eq(t, v.Kind, ResetBold)
	}
}

// zig: terminal/sgr.zig: sgr: italic
func TestSgrItalic(t *testing.T) {
	{
		v := testParse(3)
		eq(t, v.Kind, Italic)
	}
	{
		v := testParse(23)
		eq(t, v.Kind, ResetItalic)
	}
}

// zig: terminal/sgr.zig: sgr: underline
func TestSgrUnderline(t *testing.T) {
	{
		v := testParse(4)
		eq(t, v.Kind, Underline)
	}
	{
		v := testParse(24)
		eq(t, v.Kind, Underline)
		eq(t, v.Underline, UnderlineNone)
	}
}

// zig: terminal/sgr.zig: sgr: underline styles
func TestSgrUnderlineStyles(t *testing.T) {
	{
		v := testParseColon(4, 2)
		eq(t, v.Kind, Underline)
		eq(t, v.Underline, UnderlineDouble)
	}
	{
		v := testParseColon(4, 0)
		eq(t, v.Kind, Underline)
		eq(t, v.Underline, UnderlineNone)
	}
	{
		v := testParseColon(4, 1)
		eq(t, v.Kind, Underline)
		eq(t, v.Underline, UnderlineSingle)
	}
	{
		v := testParseColon(4, 3)
		eq(t, v.Kind, Underline)
		eq(t, v.Underline, UnderlineCurly)
	}
	{
		v := testParseColon(4, 4)
		eq(t, v.Kind, Underline)
		eq(t, v.Underline, UnderlineDotted)
	}
	{
		v := testParseColon(4, 5)
		eq(t, v.Kind, Underline)
		eq(t, v.Underline, UnderlineDashed)
	}
}

// zig: terminal/sgr.zig: sgr: underline style with more
func TestSgrUnderlineStyleWithMore(t *testing.T) {
	p := Parser{Params: []uint16{4, 2, 1}, ParamsSep: seps(0)}
	eq(t, must(t, &p).Kind, Underline)
	eq(t, must(t, &p).Kind, Bold)
	wantEnd(t, &p)
}

// zig: terminal/sgr.zig: sgr: underline style with too many colons
func TestSgrUnderlineStyleWithTooManyColons(t *testing.T) {
	p := Parser{Params: []uint16{4, 2, 3, 1}, ParamsSep: seps(0, 1)}
	eq(t, must(t, &p).Kind, Unknown)
	eq(t, must(t, &p).Kind, Bold)
	wantEnd(t, &p)
}

// zig: terminal/sgr.zig: sgr: blink
func TestSgrBlink(t *testing.T) {
	{
		v := testParse(5)
		eq(t, v.Kind, Blink)
	}
	{
		v := testParse(6)
		eq(t, v.Kind, Blink)
	}
	{
		v := testParse(25)
		eq(t, v.Kind, ResetBlink)
	}
}

// zig: terminal/sgr.zig: sgr: inverse
func TestSgrInverse(t *testing.T) {
	{
		v := testParse(7)
		eq(t, v.Kind, Inverse)
	}
	{
		v := testParse(27)
		eq(t, v.Kind, ResetInverse)
	}
}

// zig: terminal/sgr.zig: sgr: strikethrough
func TestSgrStrikethrough(t *testing.T) {
	{
		v := testParse(9)
		eq(t, v.Kind, Strikethrough)
	}
	{
		v := testParse(29)
		eq(t, v.Kind, ResetStrikethrough)
	}
}

// zig: terminal/sgr.zig: sgr: 8 color
func TestSgr8Color(t *testing.T) {
	p := Parser{Params: []uint16{31, 43, 90, 103}}
	{
		v := must(t, &p)
		eq(t, v.Kind, Fg8)
		eq(t, v.Name(), color.Red)
	}
	{
		v := must(t, &p)
		eq(t, v.Kind, Bg8)
		eq(t, v.Name(), color.Yellow)
	}
	{
		v := must(t, &p)
		eq(t, v.Kind, BrightFg8)
		eq(t, v.Name(), color.BrightBlack)
	}
	{
		v := must(t, &p)
		eq(t, v.Kind, BrightBg8)
		eq(t, v.Name(), color.BrightYellow)
	}
}

// zig: terminal/sgr.zig: sgr: 256 color
func TestSgr256Color(t *testing.T) {
	p := Parser{Params: []uint16{38, 5, 161, 48, 5, 236}}
	eq(t, must(t, &p).Kind, Fg256)
	eq(t, must(t, &p).Kind, Bg256)
	wantEnd(t, &p)
}

// zig: terminal/sgr.zig: sgr: 256 color underline
func TestSgr256ColorUnderline(t *testing.T) {
	p := Parser{Params: []uint16{58, 5, 9}}
	eq(t, must(t, &p).Kind, UnderlineColor256)
	wantEnd(t, &p)
}

// zig: terminal/sgr.zig: sgr: 24-bit bg color
func TestSgr24BitBgColor(t *testing.T) {
	{
		v := testParseColon(48, 2, 1, 2, 3)
		eq(t, v.Kind, DirectColorBg)
		eq(t, v.RGB.R, 1)
		eq(t, v.RGB.G, 2)
		eq(t, v.RGB.B, 3)
	}
}

// zig: terminal/sgr.zig: sgr: underline color
func TestSgrUnderlineColor(t *testing.T) {
	{
		v := testParseColon(58, 2, 1, 2, 3)
		eq(t, v.Kind, UnderlineColor)
		eq(t, v.RGB.R, 1)
		eq(t, v.RGB.G, 2)
		eq(t, v.RGB.B, 3)
	}
	{
		v := testParseColon(58, 2, 0, 1, 2, 3)
		eq(t, v.Kind, UnderlineColor)
		eq(t, v.RGB.R, 1)
		eq(t, v.RGB.G, 2)
		eq(t, v.RGB.B, 3)
	}
}

// zig: terminal/sgr.zig: sgr: reset underline color
func TestSgrResetUnderlineColor(t *testing.T) {
	p := Parser{Params: []uint16{59}}
	eq(t, must(t, &p).Kind, ResetUnderlineColor)
}

// zig: terminal/sgr.zig: sgr: invisible
func TestSgrInvisible(t *testing.T) {
	p := Parser{Params: []uint16{8, 28}}
	eq(t, must(t, &p).Kind, Invisible)
	eq(t, must(t, &p).Kind, ResetInvisible)
}

// zig: terminal/sgr.zig: sgr: underline, bg, and fg
func TestSgrUnderlineBgAndFg(t *testing.T) {
	p := Parser{Params: []uint16{4, 38, 2, 255, 247, 219, 48, 2, 242, 93, 147, 4}, ParamsSep: seps()}
	{
		v := must(t, &p)
		eq(t, v.Kind, Underline)
		eq(t, v.Underline, UnderlineSingle)
	}
	{
		v := must(t, &p)
		eq(t, v.Kind, DirectColorFg)
		eq(t, v.RGB.R, 255)
		eq(t, v.RGB.G, 247)
		eq(t, v.RGB.B, 219)
	}
	{
		v := must(t, &p)
		eq(t, v.Kind, DirectColorBg)
		eq(t, v.RGB.R, 242)
		eq(t, v.RGB.G, 93)
		eq(t, v.RGB.B, 147)
	}
	{
		v := must(t, &p)
		eq(t, v.Kind, Underline)
		eq(t, v.Underline, UnderlineSingle)
	}
}

// zig: terminal/sgr.zig: sgr: direct color fg missing color
func TestSgrDirectColorFgMissingColor(t *testing.T) {
	// This used to crash
	p := Parser{Params: []uint16{38, 5}}
	for _, ok := p.Next(); ok; _, ok = p.Next() {
	}
}

// zig: terminal/sgr.zig: sgr: direct color bg missing color
func TestSgrDirectColorBgMissingColor(t *testing.T) {
	// This used to crash
	p := Parser{Params: []uint16{48, 5}}
	for _, ok := p.Next(); ok; _, ok = p.Next() {
	}
}

// zig: terminal/sgr.zig: sgr: direct fg/bg/underline ignore optional color space
func TestSgrDirectFgBgUnderlineIgnoreOptionalColorSpace(t *testing.T) {
	// These behaviors have been verified against xterm.
	// Colon version should skip the optional color space identifier
	{
		// 3 8 : 2 : Pi : Pr : Pg : Pb
		v := testParseColon(38, 2, 0, 1, 2, 3)
		eq(t, v.Kind, DirectColorFg)
		eq(t, v.RGB.R, 1)
		eq(t, v.RGB.G, 2)
		eq(t, v.RGB.B, 3)
	}
	{
		// 4 8 : 2 : Pi : Pr : Pg : Pb
		v := testParseColon(48, 2, 0, 1, 2, 3)
		eq(t, v.Kind, DirectColorBg)
		eq(t, v.RGB.R, 1)
		eq(t, v.RGB.G, 2)
		eq(t, v.RGB.B, 3)
	}
	{
		// 5 8 : 2 : Pi : Pr : Pg : Pb
		v := testParseColon(58, 2, 0, 1, 2, 3)
		eq(t, v.Kind, UnderlineColor)
		eq(t, v.RGB.R, 1)
		eq(t, v.RGB.G, 2)
		eq(t, v.RGB.B, 3)
	}
	// Semicolon version should not parse optional color space identifier
	{
		// 3 8 ; 2 ; Pr ; Pg ; Pb
		v := testParse(38, 2, 0, 1, 2, 3)
		eq(t, v.Kind, DirectColorFg)
		eq(t, v.RGB.R, 0)
		eq(t, v.RGB.G, 1)
		eq(t, v.RGB.B, 2)
	}
	{
		// 4 8 ; 2 ; Pr ; Pg ; Pb
		v := testParse(48, 2, 0, 1, 2, 3)
		eq(t, v.Kind, DirectColorBg)
		eq(t, v.RGB.R, 0)
		eq(t, v.RGB.G, 1)
		eq(t, v.RGB.B, 2)
	}
	{
		// 5 8 ; 2 ; Pr ; Pg ; Pb
		v := testParse(58, 2, 0, 1, 2, 3)
		eq(t, v.Kind, UnderlineColor)
		eq(t, v.RGB.R, 0)
		eq(t, v.RGB.G, 1)
		eq(t, v.RGB.B, 2)
	}
}

// zig: terminal/sgr.zig: sgr: direct fg colon with too many colons
func TestSgrDirectFgColonWithTooManyColons(t *testing.T) {
	p := Parser{Params: []uint16{38, 2, 0, 1, 2, 3, 4, 1}, ParamsSep: seps(0, 1, 2, 3, 4, 5)}
	eq(t, must(t, &p).Kind, Unknown)
	eq(t, must(t, &p).Kind, Bold)
	wantEnd(t, &p)
}

// zig: terminal/sgr.zig: sgr: direct fg colon with colorspace and extra param
func TestSgrDirectFgColonWithColorspaceAndExtraParam(t *testing.T) {
	p := Parser{Params: []uint16{38, 2, 0, 1, 2, 3, 1}, ParamsSep: seps(0, 1, 2, 3, 4)}
	{
		v := must(t, &p)
		eq(t, v.Kind, DirectColorFg)
		eq(t, v.RGB.R, 1)
		eq(t, v.RGB.G, 2)
		eq(t, v.RGB.B, 3)
	}
	eq(t, must(t, &p).Kind, Bold)
	wantEnd(t, &p)
}

// zig: terminal/sgr.zig: sgr: direct fg colon no colorspace and extra param
func TestSgrDirectFgColonNoColorspaceAndExtraParam(t *testing.T) {
	p := Parser{Params: []uint16{38, 2, 1, 2, 3, 1}, ParamsSep: seps(0, 1, 2, 3)}
	{
		v := must(t, &p)
		eq(t, v.Kind, DirectColorFg)
		eq(t, v.RGB.R, 1)
		eq(t, v.RGB.G, 2)
		eq(t, v.RGB.B, 3)
	}
	eq(t, must(t, &p).Kind, Bold)
	wantEnd(t, &p)
}

// zig: terminal/sgr.zig: sgr: kakoune input
func TestSgrKakouneInput(t *testing.T) {
	// This used to crash
	p := Parser{Params: []uint16{0, 4, 3, 38, 2, 175, 175, 215, 58, 2, 0, 190, 80, 70}, ParamsSep: seps(1, 8, 9, 10, 11, 12)}
	{
		v := must(t, &p)
		eq(t, v.Kind, Unset)
	}
	{
		v := must(t, &p)
		eq(t, v.Kind, Underline)
		eq(t, v.Underline, UnderlineCurly)
	}
	{
		v := must(t, &p)
		eq(t, v.Kind, DirectColorFg)
		eq(t, v.RGB.R, 175)
		eq(t, v.RGB.G, 175)
		eq(t, v.RGB.B, 215)
	}
	{
		v := must(t, &p)
		eq(t, v.Kind, UnderlineColor)
		eq(t, v.RGB.R, 190)
		eq(t, v.RGB.G, 80)
		eq(t, v.RGB.B, 70)
	}
	// try testing.expect(p.next() == null);
}

// zig: terminal/sgr.zig: sgr: kakoune input issue underline, fg, and bg
func TestSgrKakouneInputIssueUnderlineFgAndBg(t *testing.T) {
	// echo -e "\033[4:3;38;2;51;51;51;48;2;170;170;170;58;2;255;97;136mset everything in one sequence, broken\033[m"
	// This used to crash
	p := Parser{Params: []uint16{4, 3, 38, 2, 51, 51, 51, 48, 2, 170, 170, 170, 58, 2, 255, 97, 136}, ParamsSep: seps(0)}
	{
		v := must(t, &p)
		eq(t, v.Kind, Underline)
		eq(t, v.Underline, UnderlineCurly)
	}
	{
		v := must(t, &p)
		eq(t, v.Kind, DirectColorFg)
		eq(t, v.RGB.R, 51)
		eq(t, v.RGB.G, 51)
		eq(t, v.RGB.B, 51)
	}
	{
		v := must(t, &p)
		eq(t, v.Kind, DirectColorBg)
		eq(t, v.RGB.R, 170)
		eq(t, v.RGB.G, 170)
		eq(t, v.RGB.B, 170)
	}
	{
		v := must(t, &p)
		eq(t, v.Kind, UnderlineColor)
		eq(t, v.RGB.R, 255)
		eq(t, v.RGB.G, 97)
		eq(t, v.RGB.B, 136)
	}
	wantEnd(t, &p)
}

// zig: terminal/sgr.zig: sgr: underline colon with trailing separator and short slice
func TestSgrUnderlineColonWithTrailingSeparatorAndShortSlice(t *testing.T) {
	p := Parser{Params: []uint16{58, 4}, ParamsSep: seps(0, 1)}
	// 58:4 is not a valid underline color (sub-param 4 is not 2 or 5),
	// so it falls through as unknown.
	eq(t, must(t, &p).Kind, Unknown)
	// Param 4 with a trailing colon but no sub-param is malformed,
	// so it also falls through as unknown rather than panicking.
	eq(t, must(t, &p).Kind, Unknown)
	wantEnd(t, &p)
}
