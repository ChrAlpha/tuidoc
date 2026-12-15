// Ported from Ghostty src/terminal/ansi.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

// Package ansi has values of control sequences.
package ansi

// C0 is a 7-bit control character. Only the ones that are handled have a name.
type C0 uint8

// Control characters.
const (
	NUL C0 = 0x00
	SOH C0 = 0x01
	STX C0 = 0x02
	ENQ C0 = 0x05
	BEL C0 = 0x07
	BS  C0 = 0x08
	HT  C0 = 0x09
	LF  C0 = 0x0A
	VT  C0 = 0x0B
	FF  C0 = 0x0C
	CR  C0 = 0x0D
	SO  C0 = 0x0E
	SI  C0 = 0x0F
)

// RenditionAspect is a parameter of SGR.
type RenditionAspect uint16

// Aspects.
const (
	RenditionDefault   RenditionAspect = 0
	RenditionBold      RenditionAspect = 1
	RenditionDefaultFg RenditionAspect = 39
	RenditionDefaultBg RenditionAspect = 49
)

// CursorStyle is a parameter of DECSCUSR.
type CursorStyle uint8

// Cursor styles.
const (
	CursorDefault CursorStyle = iota
	CursorBlinkingBlock
	CursorSteadyBlock
	CursorBlinkingUnderline
	CursorSteadyUnderline
	CursorBlinkingBar
	CursorSteadyBar
)

// StatusLineType is a parameter of DECSSDT. Other values are unsupported.
type StatusLineType uint16

// Status line types.
const (
	StatusLineNone StatusLineType = iota
	StatusLineIndicator
	StatusLineHostWritable
)

// StatusDisplay is the display that is written to, for DECSASD.
type StatusDisplay uint8

// Displays.
const (
	StatusDisplayMain StatusDisplay = iota
	StatusDisplayStatusLine
)

// ModifyKeyFormat is a format of XTMODKEYS. This is not complete.
type ModifyKeyFormat uint8

// Formats.
const (
	ModifyKeyLegacy ModifyKeyFormat = iota
	ModifyKeyCursorKeys
	ModifyKeyFunctionKeys
	ModifyKeyOtherKeysNone
	ModifyKeyOtherKeysNumericExcept
	ModifyKeyOtherKeysNumeric
)

// ProtectedMode is how characters are protected from erasure.
type ProtectedMode uint8

// Modes.
const (
	ProtectedOff ProtectedMode = iota
	ProtectedISO               // ESC V and ESC W
	ProtectedDEC               // DECSCA
)
