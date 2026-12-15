// Package arbiter decides when the one message a session holds may be typed
// into an interactive agent, and when its stop key may be: a message only
// after the program has reported its state, only at rest (idle, done or
// error), never into a person's unsent draft; the stop key only while the
// program works or shows a dialog; and neither in the middle of the other.
//
// The arbiter sees no bytes. Its owner reports the program's effective state
// (OnProgramStatus, from OSC 7501) and a person's key chunks (Typed,
// ClearDraft), and
// supplies the typing (Config.Deliver and Config.Interrupt), which the
// arbiter runs one call at a time. The queue belongs to the caller:
// the arbiter holds at most one message and reports how each one ends
// (Config.Resolved).
package arbiter

import (
	"context"
	"errors"
	"sync"
	"time"
)

const (
	// outcomeWait is how long a typed message waits for a status report
	// before it counts as not started.
	outcomeWait = 5 * time.Second
	// draftWait holds deliveries after a person's last key, since a paste
	// would join their unsent draft.
	draftWait = 60 * time.Second
	// notesQuiet holds deliveries after a person's Enter or Ctrl+C, until
	// the program's report of their turn has landed.
	notesQuiet = 3 * time.Second
	// stopRearm allows another stop this long after the last one when no
	// status report came in between.
	stopRearm = 90 * time.Second
)

var (
	// ErrBusy is returned by Offer while a message is held or awaits its
	// outcome.
	ErrBusy = errors.New("arbiter: a message is held or awaits its outcome")
	// ErrEmptyCommandID is returned by Offer for a message without a command
	// ID, which could not be told apart from a retry.
	ErrEmptyCommandID = errors.New("arbiter: empty command ID")
	// ErrClosed is returned by Offer and Interrupt after Close.
	ErrClosed = errors.New("arbiter: closed")
)

// Message is one piece of input, typed and submitted as a whole.
type Message struct{ CommandID, Text string }

// Outcome is how an accepted message ended.
type Outcome uint8

const (
	Started    Outcome = iota // a working report came during or after typing
	NotStarted                // the first report after typing was not working, typing failed, or 5 s passed without a report
	Dropped                   // released untyped by Interrupt or Close
)

// Config wires an Arbiter. Every field is required.
type Config struct {
	// Deliver types one message: its paste and Enter. It runs on a
	// goroutine of its own, never beside Interrupt, and Close cancels its
	// ctx.
	Deliver func(ctx context.Context, m Message) error
	// Interrupt types the stop key, on the goroutine that called
	// Arbiter.Interrupt.
	Interrupt func(ctx context.Context) error
	// Resolved reports how an accepted message ended, once per message. It is
	// called with no lock held and must not block.
	Resolved func(commandID string, o Outcome)
}

// phase is where the one message stands.
type phase uint8

const (
	empty    phase = iota // no message
	holding               // accepted, waiting for every gate to open
	typing                // handed to Deliver
	awaiting              // typed; its outcome is still open
)

// Arbiter holds at most one message for one program and types it when it is
// safe to.
type Arbiter struct {
	cfg    Config
	ctx    context.Context // Deliver's; cancelled by Close
	cancel context.CancelFunc
	slot   chan struct{}  // the typing slot: one Deliver or Interrupt at a time
	wg     sync.WaitGroup // the delivery goroutine

	mu         sync.Mutex
	closed     bool
	state      ProgramState
	msg        Message // the one message, unless phase is empty
	phase      phase
	lastTyped  string      // the command ID last handed to Deliver
	sawWorking bool        // a working report came while msg was being typed
	outcomeBy  time.Time   // an awaiting msg resolves NotStarted then if no report came
	needReport bool        // a delivery ended and no status report came since
	holdUntil  time.Time   // a person's keys hold deliveries until then
	stopUntil  time.Time   // a stop went in; the next waits for a report or until then
	timer      *time.Timer // wakes the arbiter at holdUntil or outcomeBy
}

// New returns an arbiter for a program that has just started. Close releases
// it.
func New(cfg Config) *Arbiter {
	ctx, cancel := context.WithCancel(context.Background())
	return &Arbiter{cfg: cfg, ctx: ctx, cancel: cancel, slot: make(chan struct{}, 1)}
}

// Offer hands the arbiter a message to type as soon as it safely can. It
// returns true when it holds the message, and false with a nil error for the
// command ID it holds or typed last, so a retry is never typed twice.
func (a *Arbiter) Offer(commandID, text string) (accepted bool, err error) {
	if commandID == "" {
		return false, ErrEmptyCommandID
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	switch {
	case a.closed:
		return false, ErrClosed
	case commandID == a.msg.CommandID, commandID == a.lastTyped:
		return false, nil
	case a.phase != empty:
		return false, ErrBusy
	}
	a.msg, a.phase = Message{CommandID: commandID, Text: text}, holding
	a.settleLocked(time.Now())
	return true, nil
}

// OnProgramStatus records the program's effective state. The first call marks
// the program ready, and every call counts as a status report. A working
// report while a message is being typed makes it Started when typing ends.
// Otherwise the first report after typing decides its outcome: Started if that
// report is working, NotStarted if not. Other reports while the message is
// being typed decide nothing.
func (a *Arbiter) OnProgramStatus(s ProgramState) {
	a.mu.Lock()
	a.state = s
	a.needReport = false
	a.stopUntil = time.Time{}
	var r resolution
	switch {
	case a.phase == typing && s == StateWorking:
		a.sawWorking = true
	case a.phase == awaiting && s == StateWorking:
		r = a.resolveLocked(Started)
	case a.phase == awaiting:
		r = a.resolveLocked(NotStarted)
	}
	a.settleLocked(time.Now())
	a.mu.Unlock()
	a.call(r)
}

// Typed records a chunk of a person's keys: deliveries wait until 60 s after
// it.
func (a *Arbiter) Typed() { a.holdFor(draftWait) }

// ClearDraft records that the chunk just recorded ended with Enter or Ctrl+C:
// deliveries then wait only until 3 s after it.
func (a *Arbiter) ClearDraft() { a.holdFor(notesQuiet) }

func (a *Arbiter) holdFor(d time.Duration) {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	a.holdUntil = now.Add(d)
	a.settleLocked(now)
}

// Interrupt types the stop key if the program is working or blocked, unless a
// stop already went in since its last status report and less than 90 s ago.
// It waits for a delivery being typed before it decides, so the key never
// lands inside a paste. Whether the key goes in or not, a held message is
// released untyped (Dropped), so a stop never starts a turn. sent reports that
// the key went in; err is ctx's error while it waits, ErrClosed, or the error
// of Config.Interrupt.
func (a *Arbiter) Interrupt(ctx context.Context) (sent bool, err error) {
	select {
	case a.slot <- struct{}{}:
	case <-ctx.Done():
		return false, ctx.Err()
	}
	a.mu.Lock()
	now := time.Now()
	var r resolution
	if a.phase == holding {
		r = a.resolveLocked(Dropped)
	}
	switch {
	case a.closed:
		err = ErrClosed
	case a.state.stoppable() && !now.Before(a.stopUntil):
		sent = true
		a.stopUntil = now.Add(stopRearm)
	}
	a.mu.Unlock()
	if sent {
		if err = a.cfg.Interrupt(ctx); err != nil {
			sent = false
		}
	}
	a.mu.Lock()
	<-a.slot
	a.settleLocked(time.Now()) // a delivery may have waited for the slot
	a.mu.Unlock()
	a.call(r)
	return sent, err
}

// Close cancels a delivery being typed and waits for Deliver to return. A held
// message resolves Dropped, and a typed one whose outcome is still open
// resolves NotStarted. Offer and Interrupt then return ErrClosed.
func (a *Arbiter) Close() {
	a.mu.Lock()
	a.closed = true
	var r resolution
	switch a.phase {
	case holding:
		r = a.resolveLocked(Dropped)
	case awaiting:
		r = a.resolveLocked(NotStarted)
	}
	a.mu.Unlock()
	a.cancel()
	a.call(r)
	a.wg.Wait()
}

// settleLocked hands the held message to Deliver once every gate is open, or
// arms the timer for the hold that keeps the last gate shut. While a typed
// message awaits its outcome, it arms the timer for its 5 s mark.
func (a *Arbiter) settleLocked(now time.Time) {
	switch a.phase {
	case holding:
		if !a.state.atRest() || a.needReport {
			return // only a status report opens these gates
		}
		if now.Before(a.holdUntil) {
			a.wakeAt(a.holdUntil.Sub(now))
			return
		}
		select {
		case a.slot <- struct{}{}:
		default:
			return // Interrupt is typing and settles again when it is done
		}
		a.phase, a.lastTyped, a.sawWorking = typing, a.msg.CommandID, false
		a.wg.Add(1)
		go a.deliver(a.msg)
	case awaiting:
		a.wakeAt(a.outcomeBy.Sub(now))
	}
}

func (a *Arbiter) wakeAt(d time.Duration) {
	if a.timer == nil {
		a.timer = time.AfterFunc(d, a.wake)
		return
	}
	a.timer.Reset(d)
}

// wake runs when a hold ends or a typed message reaches its 5 s mark. A timer
// that fired for an earlier deadline finds nothing to do.
func (a *Arbiter) wake() {
	a.mu.Lock()
	now := time.Now()
	var r resolution
	if a.phase == awaiting && !now.Before(a.outcomeBy) {
		r = a.resolveLocked(NotStarted) // the next message still waits for a report
	}
	a.settleLocked(now)
	a.mu.Unlock()
	a.call(r)
}

// deliver types m in the slot settleLocked took for it. When typing ends, a
// working report during it, a failure or Close decide the outcome; otherwise
// it waits for the next report or the 5 s mark.
func (a *Arbiter) deliver(m Message) {
	defer a.wg.Done()
	err := a.cfg.Deliver(a.ctx, m)
	a.mu.Lock()
	<-a.slot
	now := time.Now()
	a.needReport = true
	var r resolution
	switch {
	case err == nil && a.sawWorking:
		r = a.resolveLocked(Started)
	case err != nil || a.closed:
		r = a.resolveLocked(NotStarted)
	default:
		a.phase, a.outcomeBy = awaiting, now.Add(outcomeWait)
		a.settleLocked(now)
	}
	a.mu.Unlock()
	a.call(r)
}

// resolution is an outcome decided under the lock and reported after it.
type resolution struct {
	commandID string
	outcome   Outcome
}

// resolveLocked ends the one message with outcome o.
func (a *Arbiter) resolveLocked(o Outcome) resolution {
	r := resolution{a.msg.CommandID, o}
	a.msg, a.phase = Message{}, empty
	return r
}

// call reports r, if it holds an outcome, with no lock held.
func (a *Arbiter) call(r resolution) {
	if r.commandID != "" {
		a.cfg.Resolved(r.commandID, r.outcome)
	}
}
