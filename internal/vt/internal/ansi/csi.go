// Ported from Ghostty src/terminal/csi.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package ansi

// EraseDisplay is a parameter of ED. Other values are invalid.
type EraseDisplay uint16

// Parts of the display.
const (
	EraseDisplayBelow EraseDisplay = iota
	EraseDisplayAbove
	EraseDisplayComplete
	EraseDisplayScrollback

	// EraseDisplayScrollComplete is an extension of Kitty. It moves the
	// screen into the scrollback and then erases it.
	EraseDisplayScrollComplete EraseDisplay = 22
)

// EraseLine is a parameter of EL. Other values are invalid.
type EraseLine uint16

// Parts of the line.
const (
	EraseLineRight                  EraseLine = 0
	EraseLineLeft                   EraseLine = 1
	EraseLineComplete               EraseLine = 2
	EraseLineRightUnlessPendingWrap EraseLine = 4
)

// TabClear is a parameter of TBC. Other values are invalid.
type TabClear uint16

// Tab stops to clear.
const (
	TabClearCurrent TabClear = 0
	TabClearAll     TabClear = 3
)

// SizeReport is a report of XTWINOPS, by its parameter.
type SizeReport uint8

// Reports.
const (
	SizeReport14 SizeReport = 14 // text area in pixels
	SizeReport16 SizeReport = 16 // cell in pixels
	SizeReport18 SizeReport = 18 // text area in characters
	SizeReport19 SizeReport = 19 // screen in characters
	SizeReport21 SizeReport = 21 // window title
)
