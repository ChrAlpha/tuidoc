// Ported from Ghostty src/terminal/osc/parsers/color.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package osc

import (
	"slices"
	"strconv"
	"testing"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/color"
)

var (
	red  = color.RGB{R: 255}
	blue = color.RGB{B: 255}
)

func palette(i int) ColorTarget { return ColorTarget{TargetPalette, uint8(i)} }
func special(i int) ColorTarget { return ColorTarget{TargetSpecial, uint8(i)} }
func dynamic(d color.Dynamic) ColorTarget {
	return ColorTarget{TargetDynamic, uint8(d)}
}

func set(t ColorTarget, c color.RGB) ColorRequest { return ColorRequest{ColorSet, t, c} }
func query(t ColorTarget) ColorRequest            { return ColorRequest{Kind: ColorQuery, Target: t} }
func reset(t ColorTarget) ColorRequest            { return ColorRequest{Kind: ColorReset, Target: t} }

func wantColor(t *testing.T, op ColorOp, body string, want ...ColorRequest) {
	t.Helper()
	if got := parseColor(op, body); !slices.Equal(got, want) {
		t.Fatalf("%d;%s: got %v, want %v", op, body, got, want)
	}
}

// zig: terminal/osc/parsers/color.zig: OSC color indexes reject digit separators
func TestColorIndexesRejectDigitSeparators(t *testing.T) {
	for _, op := range []ColorOp{OSC4, OSC5} {
		// Invalid indexes stop get/set requests at the valid prefix.
		eq(t, len(parseColor(op, "1;red;0_3;blue;2;green")), 1)
	}
	for _, op := range []ColorOp{OSC104, OSC105} {
		// Invalid indexes are skipped in reset requests.
		eq(t, len(parseColor(op, "1;0_3;2")), 2)
	}
}

// zig: terminal/osc/parsers/color.zig: OSC 4:
func TestOSC4(t *testing.T) {
	// Ghostty's test stops at 254.
	for i := range 256 {
		s := strconv.Itoa(i)
		wantColor(t, OSC4, s+";red", set(palette(i), red))
		wantColor(t, OSC4, s+";?", query(palette(i)))
		// Trailing invalid data produces results up to that point.
		wantColor(t, OSC4, s+";red;", set(palette(i), red))
		// Whitespace doesn't work in xterm, but does in kitty.
		wantColor(t, OSC4, s+";red ", set(palette(i), red))
	}
	for i := range color.NumSpecial {
		wantColor(t, OSC4, strconv.Itoa(256+i)+";red", set(special(i), red))
	}
}

// zig: terminal/osc/parsers/color.zig: OSC 5:
func TestOSC5(t *testing.T) {
	for i := range color.NumSpecial {
		wantColor(t, OSC5, strconv.Itoa(i)+";red", set(special(i), red))
	}
}

// zig: terminal/osc/parsers/color.zig: OSC 4: multiple requests
func TestOSC4Multiple(t *testing.T) {
	wantColor(t, OSC4, "0;red;1;blue", set(palette(0), red), set(palette(1), blue))
	// Multiple requests with the same index overwrite each other.
	wantColor(t, OSC4, "0;red;0;blue", set(palette(0), red), set(palette(0), blue))
}

// zig: terminal/osc/parsers/color.zig: OSC 104:
func TestOSC104(t *testing.T) {
	for i := range 256 {
		wantColor(t, OSC104, strconv.Itoa(i), reset(palette(i)))
	}
	for i := range color.NumSpecial {
		wantColor(t, OSC104, strconv.Itoa(256+i), reset(special(i)))
	}
}

// zig: terminal/osc/parsers/color.zig: OSC 104: empty index
func TestOSC104EmptyIndex(t *testing.T) {
	wantColor(t, OSC104, "0;;1", reset(palette(0)), reset(palette(1)))
}

// zig: terminal/osc/parsers/color.zig: OSC 104: invalid index
func TestOSC104InvalidIndex(t *testing.T) {
	wantColor(t, OSC104, "ffff;1", reset(palette(1)))
}

// zig: terminal/osc/parsers/color.zig: OSC 104: reset all
func TestOSC104ResetAll(t *testing.T) {
	wantColor(t, OSC104, "", ColorRequest{Kind: ColorResetPalette})
}

// zig: terminal/osc/parsers/color.zig: OSC 105: reset all
func TestOSC105ResetAll(t *testing.T) {
	wantColor(t, OSC105, "", ColorRequest{Kind: ColorResetSpecial})
}

// zig: terminal/osc/parsers/color.zig: OSC 10: OSC 11: OSC 12: OSC: 13: OSC 14: OSC 15: OSC: 16: OSC 17: OSC 18: OSC 19: dynamic
func TestOSCDynamic(t *testing.T) {
	for d := color.DynamicForeground; d <= color.DynamicHighlightForeground; d++ {
		wantColor(t, ColorOp(d), "red", set(dynamic(d), red))
	}
}

// zig: terminal/osc/parsers/color.zig: OSC 10: OSC 11: OSC 12: OSC: 13: OSC 14: OSC 15: OSC: 16: OSC 17: OSC 18: OSC 19: dynamic multiple
func TestOSCDynamicMultiple(t *testing.T) {
	wantColor(t, OSC11, "red;blue",
		set(dynamic(color.DynamicBackground), red),
		set(dynamic(color.DynamicCursor), blue))
}

// zig: terminal/osc/parsers/color.zig: OSC 110: OSC 111: OSC 112: OSC: 113: OSC 114: OSC 115: OSC: 116: OSC 117: OSC 118: OSC 119: reset dynamic
func TestOSCDynamicReset(t *testing.T) {
	for d := color.DynamicForeground; d <= color.DynamicHighlightForeground; d++ {
		op := ColorOp(d) + 100
		wantColor(t, op, "", reset(dynamic(d)))
		// xterm allows a trailing semicolon, but no whitespace.
		wantColor(t, op, ";", reset(dynamic(d)))
		wantColor(t, op, " ")
	}
}
