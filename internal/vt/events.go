package vt

import "github.com/ChrAlpha/tuidoc/internal/vt/internal/osc"

// ProgramState is what a program says it is doing, with the program status
// protocol (OSC 7501): https://www.superlogical.com/rex/docs/build/program-status.
type ProgramState uint8

// Program states. [ProgramClear] is not a state: it removes the record and
// every record beneath it, or every record when it has no ID. A full reset
// reports it.
const (
	// ProgramIdle is at rest, waiting for the next instruction.
	ProgramIdle ProgramState = iota
	// ProgramWorking is running, at Progress if HasProgress.
	ProgramWorking
	// ProgramDone finished work the user has not looked at yet.
	ProgramDone
	// ProgramBlocked cannot go on until the user does what Kind says.
	ProgramBlocked
	// ProgramError failed and stopped.
	ProgramError
	ProgramClear
)

// BlockedKind is what a blocked program needs from the user.
type BlockedKind uint8

const (
	// BlockedUnsaid is a blocked program that did not say what it needs, and
	// every other state.
	BlockedUnsaid BlockedKind = iota
	// BlockedPermission needs approval to do something.
	BlockedPermission
	// BlockedQuestion needs an answer.
	BlockedQuestion
	// BlockedAuth needs a login or another credential.
	BlockedAuth
)

// MarshalText encodes the kind by its name in the protocol: "permission",
// "question" or "auth", and "" for [BlockedUnsaid].
func (k BlockedKind) MarshalText() ([]byte, error) {
	switch k {
	case BlockedPermission:
		return []byte("permission"), nil
	case BlockedQuestion:
		return []byte("question"), nil
	case BlockedAuth:
		return []byte("auth"), nil
	}
	return nil, nil
}

// ProgramStatus is one report of a record, which replaces the record with the
// same ID whole: a field left empty is no longer on it. The terminal keeps
// no records; it checks each report against the protocol's limits and drops
// those that break one, and answers programs that ask whether it supports
// the protocol once [Events.ProgramStatus] is set.
type ProgramStatus struct {
	State ProgramState
	// ID is the record, "" for the program's own. "a/b" is a child of "a".
	ID string
	// App names the program for machines, like "claude-code"; a record
	// without one takes its nearest ancestor's.
	App  string
	Kind BlockedKind
	// Progress is from 0 to 100, of a working or blocked program.
	Progress    int
	HasProgress bool
	// Title labels the record and Msg says in a line what it is doing,
	// waiting for, or finished. Both are UTF-8 without control characters,
	// written by the program and so not to be trusted otherwise.
	Title string
	Msg   string
}

func programStatusOf(r osc.ProgramStatusReport) ProgramStatus {
	s := ProgramStatus{State: ProgramState(r.State)}
	s.ID, _ = r.ID()
	s.App, _ = r.App()
	if k, ok := r.Kind(); ok {
		s.Kind = BlockedKind(k) + 1
	}
	if p, ok := r.Progress(); ok {
		s.Progress, s.HasProgress = int(p), true
	}
	s.Title, _ = r.Title()
	s.Msg, _ = r.Msg()
	return s
}
