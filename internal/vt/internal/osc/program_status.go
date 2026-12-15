// Ported from Ghostty src/terminal/osc/parsers/program_status.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package osc

import (
	"encoding/base64"
	"errors"
	"slices"
	"strings"
)

// Size limits of the program status protocol, in bytes. A report that breaks
// any of them is discarded as a whole.
const (
	// MaxStatusSequence is the longest sequence, with its introducer and
	// terminator.
	MaxStatusSequence = 4096

	// MaxStatusBody is the longest body. It assumes the longer terminator, so
	// a sequence ended with BEL is limited to one byte less than the
	// specification allows. The specification lets terminals choose lower
	// limits.
	MaxStatusBody = MaxStatusSequence - len("\x1b]7501;") - len("\x1b\\")

	maxStatusKey          = 16
	maxStatusMsgEncoded   = 2732
	maxStatusMsg          = 2048
	maxStatusTitleEncoded = 256
	maxStatusTitle        = 192
	maxStatusApp          = 32
	maxStatusID           = 128
	maxStatusIDSegment    = 32
	maxStatusIDDepth      = 8
)

// ProgramState is what a program is doing.
type ProgramState uint8

const (
	// ProgramIdle is waiting for the next instruction.
	ProgramIdle ProgramState = iota
	// ProgramWorking is running. It may have a progress.
	ProgramWorking
	// ProgramDone finished work that the user hasn't looked at yet.
	ProgramDone
	// ProgramBlocked can't continue until the user does something, which the
	// kind says. It may have a progress.
	ProgramBlocked
	// ProgramError failed and stopped.
	ProgramError
	// ProgramClear is not a state. It removes the record and every record
	// beneath it, or every record if there is no id.
	ProgramClear
)

var programStates = []string{"idle", "working", "done", "blocked", "error", "clear"}

// BlockedKind is what a blocked program needs from the user.
type BlockedKind uint8

const (
	// BlockedPermission needs approval to do something.
	BlockedPermission BlockedKind = iota
	// BlockedQuestion needs an answer.
	BlockedQuestion
	// BlockedAuth needs a login or other credential.
	BlockedAuth
)

var blockedKinds = []string{"permission", "question", "auth"}

// StatusQueryReply is the body of the reply to a [ProgramStatusQuery]. It
// lists the accepted states and kinds. Clear is left out since it isn't a
// state.
var StatusQueryReply = "?:states=" + strings.Join(programStates[:ProgramClear], ",") +
	":kinds=" + strings.Join(blockedKinds, ",")

// ProgramStatusQuery asks whether the program status protocol is supported
// (OSC 7501). The reply ends with the same terminator.
type ProgramStatusQuery struct{ Terminator Terminator }

func (ProgramStatusQuery) isCommand() {}

// ProgramStatusReport is a valid report of one record (OSC 7501). See
// https://www.superlogical.com/rex/docs/build/program-status.
//
// A report replaces its record completely, so a key that reads as not ok means
// the record no longer has it.
type ProgramStatusReport struct {
	State ProgramState

	// Data is the validated body.
	Data string
}

func (ProgramStatusReport) isCommand() {}

// A name is the form of an app and of each part of an id.
const (
	statusNameBytes  = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789_.+-"
	statusValueBytes = statusNameBytes + ",/="
)

// ID is the record the report is about. Without it, the report is about the
// program itself. A slash makes a record the child of another.
func (r ProgramStatusReport) ID() (string, bool) { return lastStatusValue("id", r.Data) }

// App is a stable name of the program for machines to match on.
func (r ProgramStatusReport) App() (string, bool) {
	v, _ := lastStatusValue("app", r.Data)
	if !isStatusName(v) {
		return "", false
	}
	return v, true
}

// Kind is what a blocked program needs.
func (r ProgramStatusReport) Kind() (BlockedKind, bool) {
	if r.State != ProgramBlocked {
		return 0, false
	}
	v, _ := lastStatusValue("kind", r.Data)
	i := slices.Index(blockedKinds, v)
	return BlockedKind(max(i, 0)), i >= 0
}

// Progress is how far along a working or blocked program is, from 0 to 100.
func (r ProgramStatusReport) Progress() (uint8, bool) {
	if r.State != ProgramWorking && r.State != ProgramBlocked {
		return 0, false
	}
	v, _ := lastStatusValue("progress", r.Data)
	return parseStatusProgress(v)
}

// Title is a short label for people. It is UTF-8 without control characters,
// but otherwise untrusted.
func (r ProgramStatusReport) Title() (string, bool) { return r.text("title") }

// Msg is a line of text for people. It is UTF-8 without control characters,
// but otherwise untrusted.
func (r ProgramStatusReport) Msg() (string, bool) { return r.text("msg") }

func (r ProgramStatusReport) text(key string) (string, bool) {
	v, _ := lastStatusValue(key, r.Data)
	if v == "" {
		return "", false
	}
	// The parser already checked that this decodes.
	s, err := decodeStatusText(v)
	return s, err == nil
}

// parseProgramStatus parses OSC 7501. Malformed pairs and unknown keys are
// skipped, but the report is discarded if the state, an id, or a text is
// invalid, or if any limit is broken.
func (p *Parser) parseProgramStatus(terminator byte) Command {
	data, ok := p.data()
	if !ok {
		return nil
	}
	if len(data) > MaxStatusBody {
		return p.invalid()
	}
	if string(data) == "?" {
		return ProgramStatusQuery{terminatorOf(terminator)}
	}
	s := string(data)
	st, err := validateStatus(s)
	if err != nil {
		return p.invalid()
	}
	return ProgramStatusReport{st, s}
}

var errStatus = errors.New("osc: invalid program status")

func validateStatus(data string) (ProgramState, error) {
	// A key that is too long breaks a limit, even one that isn't known.
	for pair := range strings.SplitSeq(data, ":") {
		key, _, ok := strings.Cut(pair, "=")
		if ok && len(strings.Trim(key, asciiWhitespace)) > maxStatusKey {
			return 0, errStatus
		}
	}

	// Every value is checked, even one that a later pair replaces, and without
	// filtering by the value bytes. Filtering would skip an id with a bad byte
	// and the report would fall back to the root record.
	ids := newValueIterator("id", "", data)
	for v, ok := ids.Next(); ok; v, ok = ids.Next() {
		if !validStatusID(v) {
			return 0, errStatus
		}
	}
	for _, l := range []struct {
		key string
		max int
	}{
		{"app", maxStatusApp},
		{"title", maxStatusTitleEncoded},
		{"msg", maxStatusMsgEncoded},
	} {
		it := newValueIterator(l.key, "", data)
		for v, ok := it.Next(); ok; v, ok = it.Next() {
			if len(v) > l.max {
				return 0, errStatus
			}
		}
	}

	if v, ok := lastStatusValue("title", data); ok {
		s, err := decodeStatusText(v)
		if err != nil {
			return 0, err
		}
		if len(s) > maxStatusTitle {
			return 0, errStatus
		}
	}
	if v, ok := lastStatusValue("msg", data); ok {
		if _, err := decodeStatusText(v); err != nil {
			return 0, err
		}
	}

	v, _ := lastStatusValue("state", data)
	i := slices.Index(programStates, v)
	if i < 0 {
		return 0, errStatus
	}
	return ProgramState(i), nil
}

func lastStatusValue(key, data string) (last string, found bool) {
	it := newValueIterator(key, statusValueBytes, data)
	for v, ok := it.Next(); ok; v, ok = it.Next() {
		last, found = v, true
	}
	return last, found
}

func isStatusName(s string) bool { return s != "" && onlyBytes(s, statusNameBytes) }

// validStatusID reports whether an id is names joined by single slashes.
func validStatusID(s string) bool {
	if len(s) > maxStatusID {
		return false
	}
	segments := strings.Split(s, "/")
	if len(segments) > maxStatusIDDepth {
		return false
	}
	for _, seg := range segments {
		if len(seg) > maxStatusIDSegment || !isStatusName(seg) {
			return false
		}
	}
	return true
}

// parseStatusProgress parses a number from 0 to 100.
func parseStatusProgress(s string) (uint8, bool) {
	n := 0
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
		if n = n*10 + int(s[i]-'0'); n > 100 {
			return 0, false
		}
	}
	return uint8(n), s != ""
}

// decodeStatusText decodes base64 text, with optional padding, and checks that
// it is safe to show.
func decodeStatusText(s string) (string, error) {
	enc := base64.RawStdEncoding.Strict()
	if strings.HasSuffix(s, "=") {
		enc = base64.StdEncoding.Strict()
	}
	b, err := enc.DecodeString(s)
	if err != nil {
		return "", err
	}
	if len(b) > maxStatusMsg || !isSafeUTF8(string(b)) {
		return "", errStatus
	}
	return string(b), nil
}
