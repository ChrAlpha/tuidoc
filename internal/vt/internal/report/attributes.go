// Ported from Ghostty src/terminal/device_attributes.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

// Package report encodes the replies to requests of programs.
package report

import (
	"fmt"
	"strconv"
)

// DARequest is a request for device attributes.
type DARequest uint8

// Requests.
const (
	DAPrimary   DARequest = iota // CSI c
	DASecondary                  // CSI > c
	DATertiary                   // CSI = c
)

// Attributes are the replies to requests for device attributes.
type Attributes struct {
	Primary   PrimaryDA
	Secondary SecondaryDA
	Tertiary  TertiaryDA
}

// DefaultAttributes are the attributes of a VT220 with colors.
func DefaultAttributes() Attributes {
	return Attributes{
		Primary:   PrimaryDA{VT220, []Feature{ANSIColor}},
		Secondary: SecondaryDA{DeviceType: DeviceVT220},
	}
}

// Append appends the reply to a request.
func (a Attributes) Append(b []byte, r DARequest) []byte {
	switch r {
	case DAPrimary:
		return a.Primary.Append(b)
	case DASecondary:
		return a.Secondary.Append(b)
	}
	return a.Tertiary.Append(b)
}

// PrimaryDA is the reply to DA1.
type PrimaryDA struct {
	ConformanceLevel ConformanceLevel
	Features         []Feature
}

// Append appends the reply.
func (d PrimaryDA) Append(b []byte) []byte {
	b = append(b, "\x1b[?"...)
	b = strconv.AppendUint(b, uint64(d.ConformanceLevel), 10)
	for _, f := range d.Features {
		b = append(b, ';')
		b = strconv.AppendUint(b, uint64(f), 10)
	}
	return append(b, 'c')
}

// Feature is a feature in the reply to DA1. Other values are allowed.
type Feature uint16

// Features.
const (
	Columns132          Feature = 1
	Printer             Feature = 2
	ReGIS               Feature = 3
	Sixel               Feature = 4
	SelectiveErase      Feature = 6
	UserDefinedKeys     Feature = 8
	NationalReplacement Feature = 9
	TechnicalCharacters Feature = 15
	Locator             Feature = 16
	TerminalState       Feature = 17
	Windowing           Feature = 18
	HorizontalScrolling Feature = 21
	ANSIColor           Feature = 22
	RectangularEditing  Feature = 28
	ANSITextLocator     Feature = 29
	Clipboard           Feature = 52
)

// ConformanceLevel is the first parameter of the reply to DA1. Other values
// are allowed.
type ConformanceLevel uint16

// Levels. The VT100 series has a value for each model, later ones have 60 plus
// the level.
const (
	VT100  ConformanceLevel = 1
	VT101                   = VT100
	VT132  ConformanceLevel = 4
	VT102  ConformanceLevel = 6
	VT131  ConformanceLevel = 7
	VT125  ConformanceLevel = 12
	Level2 ConformanceLevel = 62
	VT220                   = Level2
	VT240                   = Level2
	Level3 ConformanceLevel = 63
	VT320                   = Level3
	VT340                   = Level3
	Level4 ConformanceLevel = 64
	VT420                   = Level4
	Level5 ConformanceLevel = 65
	VT510                   = Level5
	VT520                   = Level5
	VT525                   = Level5
)

// SecondaryDA is the reply to DA2.
type SecondaryDA struct {
	DeviceType      DeviceType
	FirmwareVersion uint16
	ROMCartridge    uint16 // 0 for emulators
}

// Append appends the reply.
func (d SecondaryDA) Append(b []byte) []byte {
	return fmt.Appendf(b, "\x1b[>%d;%d;%dc", d.DeviceType, d.FirmwareVersion, d.ROMCartridge)
}

// DeviceType is the first parameter of the reply to DA2, as in xterm. Other
// values are allowed.
type DeviceType uint16

// Device types.
const (
	DeviceVT100 DeviceType = 0
	DeviceVT220 DeviceType = 1
	DeviceVT240 DeviceType = 2
	DeviceVT330 DeviceType = 18
	DeviceVT340 DeviceType = 19
	DeviceVT320 DeviceType = 24
	DeviceVT382 DeviceType = 32
	DeviceVT420 DeviceType = 41
	DeviceVT510 DeviceType = 61
	DeviceVT520 DeviceType = 64
	DeviceVT525 DeviceType = 65
)

// TertiaryDA is the reply to DA3, DECRPTUI.
type TertiaryDA struct{ UnitID uint32 }

// Append appends the reply.
func (d TertiaryDA) Append(b []byte) []byte {
	return fmt.Appendf(b, "\x1bP!|%08X\x1b\\", d.UnitID)
}
