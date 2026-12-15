package session

import (
	"time"

	"github.com/ChrAlpha/tuidoc/internal/arbiter"
	"github.com/ChrAlpha/tuidoc/internal/pty"
	"github.com/ChrAlpha/tuidoc/internal/vt"
)

// EventKind names an event.
type EventKind string

const (
	EvStarted EventKind = "started" // PID
	EvReady   EventKind = "ready"   // first root OSC 7501 report that is not blocked: input may be typed
	EvStatus  EventKind = "status"  // State, Blocked, Msg (the effective state changed)
	EvInput   EventKind = "input"   // CommandID, Phase: typed | started | not_started | dropped
	EvNotice  EventKind = "notice"  // Notice, Message
	EvExited  EventKind = "exited"  // Exit
)

// Input phases. Typed is the consumption point: exactly one of started and
// not_started follows it. Dropped means the message was never typed.
const (
	PhaseTyped      = "typed"
	PhaseStarted    = "started"
	PhaseNotStarted = "not_started"
	PhaseDropped    = "dropped"
)

// Notices.
const (
	NoticeReadyTimeout = "ready_timeout" // no ready within 60 s of the launch
	NoticeInputStalled = "input_stalled" // a write to the terminal hit its 10 s deadline
)

// Event is one thing that happened to a session. The events of one session
// come in order, with consecutive Seq within one Host incarnation: a new Host
// value means the Host restarted, so a held message is gone (it was never
// typed) and status comes from new events. Status is latest-wins. In JSON, a
// field the kind does not set is omitted, and so are an unknown State and an
// unsaid Blocked.
type Event struct {
	Session ID        `json:"session"`
	Host    string    `json:"host"` // incarnation ID, random per New
	Seq     uint64    `json:"seq"`  // +1 per event of this session within one incarnation
	At      time.Time `json:"at"`
	Kind    EventKind `json:"kind"`

	PID       int                  `json:"pid,omitempty"`
	State     arbiter.ProgramState `json:"state,omitempty"`
	Blocked   vt.BlockedKind       `json:"blocked,omitempty"`
	Msg       string               `json:"msg,omitempty"`
	CommandID string               `json:"command_id,omitempty"`
	Phase     string               `json:"phase,omitempty"`
	Notice    string               `json:"notice,omitempty"`
	Message   string               `json:"message,omitempty"`
	Exit      *pty.ExitStatus      `json:"exit,omitempty"`
}

// emit hands e to the Sink as the session's next event.
func (s *session) emit(e Event) {
	s.emitMu.Lock()
	defer s.emitMu.Unlock()
	s.emitLocked(e)
}

// emitLocked is emit for a caller that holds emitMu, so that what it read
// under s.mu goes out before any later state.
func (s *session) emitLocked(e Event) {
	s.seq++
	e.Session, e.Host, e.Seq, e.At = s.id, s.h.incarnation, s.seq, time.Now()
	s.h.cfg.Sink(e)
}

func statusEvent(e effective) Event {
	return Event{Kind: EvStatus, State: e.State, Blocked: e.Blocked, Msg: e.Msg}
}

func notice(name, message string) Event {
	return Event{Kind: EvNotice, Notice: name, Message: message}
}
