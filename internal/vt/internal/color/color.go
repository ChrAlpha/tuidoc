// Ported from Ghostty src/terminal/color.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

// Package color implements terminal colors and palettes.
package color

import (
	"errors"
	"fmt"
	"math"
	"math/bits"
	"strconv"
	"strings"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/num"
)

// Errors returned when parsing colors.
var (
	ErrInvalidFormat = errors.New("color: invalid format")
	ErrOverflow      = errors.New("color: palette index out of range")
)

// Palette is the 256 color palette.
type Palette [256]RGB

// Default is the default palette. It must not be modified.
var Default = defaultPalette()

func defaultPalette() *Palette {
	p := new(Palette)
	copy(p[:], namedDefaults[:])

	i := 16
	level := func(n int) uint8 {
		if n == 0 {
			return 0
		}
		return uint8(n*40 + 55)
	}
	for r := range 6 {
		for g := range 6 {
			for b := range 6 {
				p[i] = RGB{level(r), level(g), level(b)}
				i++
			}
		}
	}
	for ; i < len(p); i++ {
		v := uint8((i-232)*10 + 8)
		p[i] = RGB{v, v, v}
	}
	return p
}

// PaletteEntry is a parsed "N=COLOR" palette entry.
type PaletteEntry struct {
	Index uint8
	Color RGB
}

// ParsePaletteEntry parses "N=COLOR", where N is a palette index in decimal or
// prefixed with 0x, 0o or 0b, and COLOR is anything [ParseRGB] accepts. Spaces
// and tabs around both are ignored.
func ParsePaletteEntry(s string) (PaletteEntry, error) {
	idx, spec, ok := strings.Cut(s, "=")
	if !ok {
		return PaletteEntry{}, ErrInvalidFormat
	}
	n, err := parseIndex(strings.Trim(idx, " \t"))
	if err != nil {
		return PaletteEntry{}, err
	}
	c, err := ParseRGB(spec)
	if err != nil {
		return PaletteEntry{}, err
	}
	return PaletteEntry{n, c}, nil
}

// parseIndex follows Zig's integer literal rules with base 0: an optional
// sign, an optional 0x, 0o or 0b prefix in either case, and single underscores
// between digits.
func parseIndex(s string) (uint8, error) {
	neg := false
	if s != "" && (s[0] == '+' || s[0] == '-') {
		neg = s[0] == '-'
		s = s[1:]
	}
	base := 10
	if len(s) > 2 && s[0] == '0' {
		switch s[1] | 0x20 {
		case 'x':
			base, s = 16, s[2:]
		case 'o':
			base, s = 8, s[2:]
		case 'b':
			base, s = 2, s[2:]
		}
	}
	if s == "" || s[0] == '_' || s[len(s)-1] == '_' {
		return 0, ErrInvalidFormat
	}
	n, err := strconv.ParseUint(strings.ReplaceAll(s, "_", ""), base, 64)
	if errors.Is(err, strconv.ErrRange) {
		return 0, ErrOverflow
	}
	if err != nil {
		return 0, ErrInvalidFormat
	}
	if n > 255 || neg && n != 0 {
		return 0, ErrOverflow
	}
	return uint8(n), nil
}

// PaletteMask marks palette indexes.
type PaletteMask [4]uint64

// Set marks i.
func (m *PaletteMask) Set(i uint8) { m[i/64] |= 1 << (i % 64) }

// Unset clears i.
func (m *PaletteMask) Unset(i uint8) { m[i/64] &^= 1 << (i % 64) }

// IsSet reports whether i is marked.
func (m *PaletteMask) IsSet(i uint8) bool { return m[i/64]&(1<<(i%64)) != 0 }

// Count is the number of marked indexes.
func (m *PaletteMask) Count() int {
	n := 0
	for _, w := range m {
		n += bits.OnesCount64(w)
	}
	return n
}

// DynamicPalette is a palette whose colors can be changed and reset. Use
// [NewDynamicPalette] to create one.
type DynamicPalette struct {
	// Current is the palette including modifications.
	Current Palette

	// original points at Default unless another default was given, so that
	// terminals share it. It is never modified.
	original *Palette
	mask     PaletteMask
}

// NewDynamicPalette returns a palette whose default is def. Passing [Default]
// shares it.
func NewDynamicPalette(def *Palette) *DynamicPalette {
	p := &DynamicPalette{Current: *Default, original: Default}
	if def != Default {
		p.ChangeDefault(*def)
	}
	return p
}

// Original returns the default palette. It must not be modified.
func (p *DynamicPalette) Original() *Palette { return p.original }

// Mask returns the modified indexes.
func (p *DynamicPalette) Mask() PaletteMask { return p.mask }

// Set changes a color.
func (p *DynamicPalette) Set(i uint8, c RGB) {
	p.Current[i] = c
	p.mask.Set(i)
}

// Reset restores a color to its default.
func (p *DynamicPalette) Reset(i uint8) {
	p.Current[i] = p.original[i]
	p.mask.Unset(i)
}

// ResetAll restores all colors to their defaults.
func (p *DynamicPalette) ResetAll() {
	p.Current = *p.original
	p.mask = PaletteMask{}
}

// ChangeDefault changes the default palette and keeps modified colors.
func (p *DynamicPalette) ChangeDefault(def Palette) {
	if def == *Default {
		p.original = Default
	} else {
		p.original = &def
	}
	current := *p.original
	for i := range current {
		if p.mask.IsSet(uint8(i)) {
			current[i] = p.Current[i]
		}
	}
	p.Current = current
}

// DynamicRGB is a color that can be changed and reset, or be entirely unset.
// The zero value is unset.
type DynamicRGB struct {
	Override, Default       RGB
	HasOverride, HasDefault bool
}

// Get returns the override, or else the default.
func (d *DynamicRGB) Get() (RGB, bool) {
	if d.HasOverride {
		return d.Override, true
	}
	return d.Default, d.HasDefault
}

// Set overrides the color.
func (d *DynamicRGB) Set(c RGB) { d.Override, d.HasOverride = c, true }

// Reset removes the override.
func (d *DynamicRGB) Reset() { d.Override, d.HasOverride = RGB{}, false }

// Name is a color of the standard 16 color palette. Other values are valid
// unnamed colors of the 256 color palette.
type Name uint8

// The named colors.
const (
	Black Name = iota
	Red
	Green
	Yellow
	Blue
	Magenta
	Cyan
	White
	BrightBlack
	BrightRed
	BrightGreen
	BrightYellow
	BrightBlue
	BrightMagenta
	BrightCyan
	BrightWhite
)

var namedDefaults = [16]RGB{
	Black:         {0x1D, 0x1F, 0x21},
	Red:           {0xCC, 0x66, 0x66},
	Green:         {0xB5, 0xBD, 0x68},
	Yellow:        {0xF0, 0xC6, 0x74},
	Blue:          {0x81, 0xA2, 0xBE},
	Magenta:       {0xB2, 0x94, 0xBB},
	Cyan:          {0x8A, 0xBE, 0xB7},
	White:         {0xC5, 0xC8, 0xC6},
	BrightBlack:   {0x66, 0x66, 0x66},
	BrightRed:     {0xD5, 0x4E, 0x53},
	BrightGreen:   {0xB9, 0xCA, 0x4A},
	BrightYellow:  {0xE7, 0xC5, 0x47},
	BrightBlue:    {0x7A, 0xA6, 0xDA},
	BrightMagenta: {0xC3, 0x97, 0xD8},
	BrightCyan:    {0x70, 0xC0, 0xB1},
	BrightWhite:   {0xEA, 0xEA, 0xEA},
}

// Default returns the default color of a named color.
func (n Name) Default() (RGB, bool) {
	if int(n) < len(namedDefaults) {
		return namedDefaults[n], true
	}
	return RGB{}, false
}

// Special is one of xterm's special colors, set with OSC 5, or with OSC 4 by
// adding the palette length.
type Special uint8

// The special colors.
const (
	SpecialBold Special = iota
	SpecialUnderline
	SpecialBlink
	SpecialReverse
	SpecialItalic
	NumSpecial = iota
)

// OSC4 is the index of the color in OSC 4.
func (s Special) OSC4() uint16 { return uint16(s) + uint16(len(Palette{})) }

// Dynamic is one of xterm's dynamic colors, set with OSC 10 to 19. Its value
// is the OSC number.
type Dynamic uint8

// The dynamic colors.
const (
	DynamicForeground Dynamic = iota + 10
	DynamicBackground
	DynamicCursor
	DynamicPointerForeground
	DynamicPointerBackground
	DynamicTektronixForeground
	DynamicTektronixBackground
	DynamicHighlightBackground
	DynamicTektronixCursor
	DynamicHighlightForeground
)

// Next returns the next dynamic color, which is the one that the next value in
// an OSC sequence refers to.
func (d Dynamic) Next() (Dynamic, bool) {
	if d >= DynamicHighlightForeground {
		return 0, false
	}
	return d + 1, true
}

// RGB is a color.
type RGB struct{ R, G, B uint8 }

// EncodeRGB16 formats the color as rgb:RRRR/GGGG/BBBB.
func (c RGB) EncodeRGB16() string {
	return fmt.Sprintf("rgb:%04x/%04x/%04x",
		uint16(c.R)*257, uint16(c.G)*257, uint16(c.B)*257)
}

// Contrast is the WCAG contrast ratio of two colors, from 1 to 21.
// See https://www.w3.org/TR/WCAG20/#contrast-ratiodef.
func (c RGB) Contrast(other RGB) float64 {
	hi, lo := c.Luminance(), other.Luminance()
	if hi <= lo {
		hi, lo = lo, hi
	}
	return (hi + 0.05) / (lo + 0.05)
}

// Luminance is the WCAG relative luminance, from 0 to 1.
// See https://www.w3.org/TR/WCAG20/#relativeluminancedef.
func (c RGB) Luminance() float64 {
	return float64(0.2126*componentLuminance(c.R)) +
		float64(0.7152*componentLuminance(c.G)) +
		float64(0.0722*componentLuminance(c.B))
}

func componentLuminance(c uint8) float64 {
	n := float64(c) / 255
	if n <= 0.03928 {
		return n / 12.92
	}
	return math.Pow((n+0.055)/1.055, 2.4)
}

// PerceivedLuminance is better for telling light from dark.
// See https://www.w3.org/TR/AERT/#color-contrast.
func (c RGB) PerceivedLuminance() float64 {
	return float64(0.299*(float64(c.R)/255)) +
		float64(0.587*(float64(c.G)/255)) +
		float64(0.114*(float64(c.B)/255))
}

func fromIntensity(s string) (uint8, error) {
	v, ok := ParseFraction(s)
	if !ok {
		return 0, ErrInvalidFormat
	}
	return uint8(v * 255), nil
}

// fromHex parses 1 to 4 hexadecimal digits scaled in 4, 8, 12, or 16 bits.
func fromHex(s string) (uint8, error) {
	if len(s) == 0 || len(s) > 4 {
		return 0, ErrInvalidFormat
	}
	n, err := num.Uint(s, 16, 0xFFFF)
	if err != nil {
		return 0, ErrInvalidFormat
	}
	return uint8(n * 255 / (1<<(4*len(s)) - 1)), nil
}

func fromHex3(r, g, b string) (c RGB, err error) {
	return parse3(fromHex, r, g, b)
}

func parse3(f func(string) (uint8, error), r, g, b string) (c RGB, err error) {
	if c.R, err = f(r); err != nil {
		return RGB{}, err
	}
	if c.G, err = f(g); err != nil {
		return RGB{}, err
	}
	if c.B, err = f(b); err != nil {
		return RGB{}, err
	}
	return c, nil
}

// ParseRGB parses a color specification. Spaces and tabs around it are
// ignored. These forms are accepted:
//
//   - rgb:<red>/<green>/<blue> with 1 to 4 hexadecimal digits per channel
//   - rgbi:<red>/<green>/<blue> with fractions between 0 and 1
//   - #rgb, #rrggbb, #rrrgggbbb and #rrrrggggbbbb
//   - rgb and rrggbb, for compatibility with Ghostty configuration
//   - X11 color names
func ParseRGB(s string) (RGB, error) {
	s = strings.Trim(s, " \t")
	if s == "" {
		return RGB{}, ErrInvalidFormat
	}

	if s[0] == '#' {
		switch h := s[1:]; len(h) {
		case 3, 6, 9, 12:
			n := len(h) / 3
			return fromHex3(h[:n], h[n:2*n], h[2*n:])
		}
		return RGB{}, ErrInvalidFormat
	}

	if c, ok := X11(s); ok {
		return c, nil
	}

	switch len(s) {
	case 3, 6:
		n := len(s) / 3
		return fromHex3(s[:n], s[n:2*n], s[2*n:])
	}

	if len(s) < len("rgb:a/a/a") || s[:3] != "rgb" {
		return RGB{}, ErrInvalidFormat
	}
	s = s[3:]
	channel := fromHex
	if s[0] == 'i' {
		channel = fromIntensity
		s = s[1:]
	}
	if s[0] != ':' {
		return RGB{}, ErrInvalidFormat
	}
	r, rest, ok := strings.Cut(s[1:], "/")
	if !ok {
		return RGB{}, ErrInvalidFormat
	}
	g, b, ok := strings.Cut(rest, "/")
	if !ok {
		return RGB{}, ErrInvalidFormat
	}
	return parse3(channel, r, g, b)
}
