// Ported from Ghostty src/terminal/osc/parsers/osc9.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package osc

import (
	"testing"
)

// zig: terminal/osc/parsers/osc9.zig: OSC 9: numeric fields reject digit separators
func TestOSC9NumericFieldsRejectDigitSeparators(t *testing.T) {
	p := NewParser()
	feed(p, "9;4;1;4_2")
	cmd := as[ConEmuProgressReport](t, p.End(0))
	wantNone(t, opt(cmd.Progress, cmd.HasProgress))
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9: show desktop notification
func TestOSC9ShowDesktopNotification(t *testing.T) {
	p := NewParser()
	input := "9;Hello world"
	feed(p, input)
	cmd := as[ShowDesktopNotification](t, p.End(0x1B))
	eq(t, cmd.Title, "")
	eq(t, cmd.Body, "Hello world")
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9: show single character desktop notification
func TestOSC9ShowSingleCharacterDesktopNotification(t *testing.T) {
	p := NewParser()
	input := "9;H"
	feed(p, input)
	cmd := as[ShowDesktopNotification](t, p.End(0x1B))
	eq(t, cmd.Title, "")
	eq(t, cmd.Body, "H")
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9;4: ConEmu progress set
func TestOSC94ConEmuProgressSet(t *testing.T) {
	p := NewParser()
	input := "9;4;1;100"
	feed(p, input)
	cmd := as[ConEmuProgressReport](t, p.End(0x1B))
	eq(t, cmd.State, ProgressSet)
	wantSome(t, opt(cmd.Progress, cmd.HasProgress), 100)
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9;4: ConEmu progress set overflow
func TestOSC94ConEmuProgressSetOverflow(t *testing.T) {
	p := NewParser()
	input := "9;4;1;900"
	feed(p, input)
	cmd := as[ConEmuProgressReport](t, p.End(0x1B))
	eq(t, cmd.State, ProgressSet)
	wantSome(t, opt(cmd.Progress, cmd.HasProgress), 100)
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9;4: ConEmu progress set single digit
func TestOSC94ConEmuProgressSetSingleDigit(t *testing.T) {
	p := NewParser()
	input := "9;4;1;9"
	feed(p, input)
	cmd := as[ConEmuProgressReport](t, p.End(0x1B))
	eq(t, cmd.State, ProgressSet)
	wantSome(t, opt(cmd.Progress, cmd.HasProgress), 9)
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9;4: ConEmu progress set double digit
func TestOSC94ConEmuProgressSetDoubleDigit(t *testing.T) {
	p := NewParser()
	input := "9;4;1;94"
	feed(p, input)
	cmd := as[ConEmuProgressReport](t, p.End(0x1B))
	eq(t, cmd.State, ProgressSet)
	wantSome(t, opt(cmd.Progress, cmd.HasProgress), 94)
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9;4: ConEmu progress set extra semicolon ignored
func TestOSC94ConEmuProgressSetExtraSemicolonIgnored(t *testing.T) {
	p := NewParser()
	input := "9;4;1;100"
	feed(p, input)
	cmd := as[ConEmuProgressReport](t, p.End(0x1B))
	eq(t, cmd.State, ProgressSet)
	wantSome(t, opt(cmd.Progress, cmd.HasProgress), 100)
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9;4: ConEmu progress remove with no progress
func TestOSC94ConEmuProgressRemoveWithNoProgress(t *testing.T) {
	p := NewParser()
	input := "9;4;0;"
	feed(p, input)
	cmd := as[ConEmuProgressReport](t, p.End(0x1B))
	eq(t, cmd.State, ProgressRemove)
	wantNone(t, opt(cmd.Progress, cmd.HasProgress))
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9;4: ConEmu progress remove with double semicolon
func TestOSC94ConEmuProgressRemoveWithDoubleSemicolon(t *testing.T) {
	p := NewParser()
	input := "9;4;0;;"
	feed(p, input)
	cmd := as[ConEmuProgressReport](t, p.End(0x1B))
	eq(t, cmd.State, ProgressRemove)
	wantNone(t, opt(cmd.Progress, cmd.HasProgress))
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9;4: ConEmu progress remove ignores progress
func TestOSC94ConEmuProgressRemoveIgnoresProgress(t *testing.T) {
	p := NewParser()
	input := "9;4;0;100"
	feed(p, input)
	cmd := as[ConEmuProgressReport](t, p.End(0x1B))
	eq(t, cmd.State, ProgressRemove)
	wantNone(t, opt(cmd.Progress, cmd.HasProgress))
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9;4: ConEmu progress remove extra semicolon
func TestOSC94ConEmuProgressRemoveExtraSemicolon(t *testing.T) {
	p := NewParser()
	input := "9;4;0;100;"
	feed(p, input)
	cmd := as[ConEmuProgressReport](t, p.End(0x1B))
	eq(t, cmd.State, ProgressRemove)
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9;4: ConEmu progress error
func TestOSC94ConEmuProgressError(t *testing.T) {
	p := NewParser()
	input := "9;4;2"
	feed(p, input)
	cmd := as[ConEmuProgressReport](t, p.End(0x1B))
	eq(t, cmd.State, ProgressError)
	wantNone(t, opt(cmd.Progress, cmd.HasProgress))
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9;4: ConEmu progress error with progress
func TestOSC94ConEmuProgressErrorWithProgress(t *testing.T) {
	p := NewParser()
	input := "9;4;2;100"
	feed(p, input)
	cmd := as[ConEmuProgressReport](t, p.End(0x1B))
	eq(t, cmd.State, ProgressError)
	wantSome(t, opt(cmd.Progress, cmd.HasProgress), 100)
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9;4: progress pause
func TestOSC94ProgressPause(t *testing.T) {
	p := NewParser()
	input := "9;4;4"
	feed(p, input)
	cmd := as[ConEmuProgressReport](t, p.End(0x1B))
	eq(t, cmd.State, ProgressPause)
	wantNone(t, opt(cmd.Progress, cmd.HasProgress))
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9;4: ConEmu progress pause with progress
func TestOSC94ConEmuProgressPauseWithProgress(t *testing.T) {
	p := NewParser()
	input := "9;4;4;100"
	feed(p, input)
	cmd := as[ConEmuProgressReport](t, p.End(0x1B))
	eq(t, cmd.State, ProgressPause)
	wantSome(t, opt(cmd.Progress, cmd.HasProgress), 100)
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9;4: progress -> desktop notification 1
func TestOSC94ProgressDesktopNotification1(t *testing.T) {
	p := NewParser()
	input := "9;4"
	feed(p, input)
	cmd := as[ShowDesktopNotification](t, p.End(0x1B))
	eq(t, cmd.Body, "4")
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9;4: progress -> desktop notification 2
func TestOSC94ProgressDesktopNotification2(t *testing.T) {
	p := NewParser()
	input := "9;4;"
	feed(p, input)
	cmd := as[ShowDesktopNotification](t, p.End(0x1B))
	eq(t, cmd.Body, "4;")
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9;4: progress -> desktop notification 3
func TestOSC94ProgressDesktopNotification3(t *testing.T) {
	p := NewParser()
	input := "9;4;5"
	feed(p, input)
	cmd := as[ShowDesktopNotification](t, p.End(0x1B))
	eq(t, cmd.Body, "4;5")
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9;4: progress -> desktop notification 4
func TestOSC94ProgressDesktopNotification4(t *testing.T) {
	p := NewParser()
	input := "9;4;5a"
	feed(p, input)
	cmd := as[ShowDesktopNotification](t, p.End(0x1B))
	eq(t, cmd.Body, "4;5a")
}

// The other commands of ConEmu are not parsed: they read as notifications.
func TestOSC9OtherConEmuCommands(t *testing.T) {
	for _, input := range []string{"1;420", "2;Hello", "3;title", "5", "9;/tmp", "10;1", "12"} {
		p := NewParser()
		feed(p, "9;"+input)
		eq(t, as[ShowDesktopNotification](t, p.End(0x1B)).Body, input)
	}
}
