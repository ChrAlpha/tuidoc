package arbiter

import "fmt"

// ProgramState is the program's own account of what it is doing, as reported
// through OSC 7501. The arbiter never derives it from screen text.
type ProgramState uint8

const (
	// StateUnknown means no state is on record: the program has not reported
	// yet, or its records were cleared.
	StateUnknown ProgramState = iota
	StateIdle
	StateWorking
	StateDone
	StateBlocked
	StateError
)

var stateNames = [...]string{"unknown", "idle", "working", "done", "blocked", "error"}

func (s ProgramState) String() string {
	if int(s) < len(stateNames) {
		return stateNames[s]
	}
	return fmt.Sprintf("ProgramState(%d)", uint8(s))
}

// MarshalText encodes the state by name, in JSON too.
func (s ProgramState) MarshalText() ([]byte, error) {
	return []byte(s.String()), nil
}

// atRest reports whether a message may be typed in this state. Error means the
// turn failed and stopped, so it takes input like idle and done. Working holds
// input, blocked too because typing into a dialog answers it, and unknown
// because nothing says the program can take it.
func (s ProgramState) atRest() bool {
	return s == StateIdle || s == StateDone || s == StateError
}

// stoppable reports whether the stop key may be typed in this state. At rest,
// Esc primes or opens the program's rewind instead.
func (s ProgramState) stoppable() bool {
	return s == StateWorking || s == StateBlocked
}
