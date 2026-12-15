// Ported from Ghostty src/terminal/osc/parsers/osc9.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package osc

import (
	"math"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/num"
)

// ConEmuProgressReport reports progress from 0 to 100 (OSC 9;4), see
// https://conemu.github.io/en/AnsiEscapeCodes.html#ConEmu_specific_OSC.
type ConEmuProgressReport struct {
	State       ProgressState
	Progress    uint8
	HasProgress bool
}

func (ConEmuProgressReport) isCommand() {}

// ProgressState is the state of a progress report.
type ProgressState uint8

// The progress states.
const (
	ProgressRemove ProgressState = iota
	ProgressSet
	ProgressError
	ProgressIndeterminate
	ProgressPause
)

// parseOSC9 parses OSC 9, which is the progress report of ConEmu or else an
// iTerm2 notification. The other commands of ConEmu read as notifications.
func (p *Parser) parseOSC9(byte) Command {
	data, ok := p.data()
	if !ok {
		return nil
	}
	if len(data) >= 2 && data[0] == '4' && data[1] == ';' {
		if cmd, ok := parseConEmuProgress(string(data[2:])); ok {
			return cmd
		}
	}
	if data, ok = p.terminated(); !ok {
		return nil
	}
	return ShowDesktopNotification{Body: string(data)}
}

// parseConEmuProgress parses the argument of OSC 9;4.
func parseConEmuProgress(arg string) (Command, bool) {
	if arg == "" || arg[0] < '0' || arg[0] > '4' {
		return nil, false
	}
	cmd := ConEmuProgressReport{State: ProgressState(arg[0] - '0')}
	cmd.HasProgress = cmd.State == ProgressSet
	switch cmd.State {
	case ProgressSet, ProgressError, ProgressPause:
		if len(arg) >= 2 && arg[1] == ';' {
			n, err := num.Uint(arg[2:], 10, math.MaxUint64)
			cmd.HasProgress = err == nil
			cmd.Progress = uint8(min(n, 100))
		}
	}
	return cmd, true
}
