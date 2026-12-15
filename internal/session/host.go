// Package session runs coding agent CLIs on terminals, one live process per
// session, behind four calls: Start, Send, Stop and Terminate, plus a terminal
// view for the dialogs only a person can answer, and a row log of each
// session's terminal that a GUI renders.
//
// A program's state comes only from its own OSC 7501 reports, and its history
// only from what its terminal shows. The Host keeps no input queue: it holds
// at most one message per session. Records on the state directory keep each
// session's preset, working directory and row log across restarts of the
// Host; a later start runs the preset afresh.
package session

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/ChrAlpha/tuidoc/internal/arbiter"
	"github.com/ChrAlpha/tuidoc/internal/pty"
	"github.com/ChrAlpha/tuidoc/internal/tuipreset"
	"github.com/ChrAlpha/tuidoc/internal/vt"
)

// ID names a session. The Host uses it as a file name: callers validate it.
type ID string

// Size is the terminal size of every session. No viewer resizes it: Codex
// reprints its history on every resize.
var Size = pty.Size{Cols: 120, Rows: 40}

var (
	// ErrNotRunning is returned for a session without a live program.
	ErrNotRunning = errors.New("session: not running")
	// ErrBusy is returned by Send while a message is held or awaits its
	// outcome.
	ErrBusy = arbiter.ErrBusy
	// ErrEmptyCommandID is returned by Send for a message without a command
	// ID.
	ErrEmptyCommandID = arbiter.ErrEmptyCommandID

	errClosed = errors.New("session: host closed")
)

// Config wires a Host. Every field is required.
type Config struct {
	StateDir string      // session records and row logs
	Sink     func(Event) // every event, in order per session; must not block
}

// Host runs the sessions of one state directory.
type Host struct {
	cfg         Config // StateDir absolute
	incarnation string
	wg          sync.WaitGroup // every run

	mu       sync.Mutex
	closed   bool
	sessions map[ID]*session
}

// New loads the session records, kills every process tagged with a recorded
// session and starts no program. One Host may use a state directory at a
// time.
func New(cfg Config) (*Host, error) {
	dir, err := filepath.Abs(cfg.StateDir)
	if err != nil {
		return nil, fmt.Errorf("session: %w", err)
	}
	cfg.StateDir = dir
	for _, sub := range []string{"sessions", "logs"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o700); err != nil {
			return nil, fmt.Errorf("session: %w", err)
		}
	}
	recs, err := loadRecords(dir)
	if err != nil {
		return nil, err
	}
	h := &Host{cfg: cfg, incarnation: rand.Text(), sessions: make(map[ID]*session, len(recs))}
	tags := make([]string, 0, len(recs))
	for _, rec := range recs {
		h.sessions[rec.Session] = &session{h: h, id: rec.Session, rec: rec, saved: true}
		tags = append(tags, tag(rec.Session))
	}
	if len(tags) > 0 {
		// Tool processes outlive the agent that started them; best effort,
		// as at every exit.
		_ = pty.KillTagged(tags...)
	}
	return h, nil
}

// Close terminates every live session, as Terminate does, and closes the row
// logs. Later starts fail.
func (h *Host) Close() error {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return nil
	}
	h.closed = true
	ss := slices.Collect(maps.Values(h.sessions))
	h.mu.Unlock()
	errs := make([]error, len(ss))
	var wg sync.WaitGroup
	for i, s := range ss {
		wg.Go(func() {
			s.op.Lock() // a start in progress finishes first
			r := s.current()
			s.op.Unlock()
			if r != nil {
				r.terminate()
				<-r.ended
			}
			errs[i] = s.closeLog()
		})
	}
	wg.Wait()
	h.wg.Wait()
	return errors.Join(errs...)
}

// StartRequest describes one start of a session.
type StartRequest struct {
	Session ID
	Preset  string // a tuipreset name or alias: the CLI and how it is launched
	Cwd     string // absolute working directory
}

// Start launches the session's preset. Preset and Cwd must equal the record's.
// On a running session it launches nothing: it emits the session's current
// state (started, ready, status), so a caller that lost events gets them
// again.
func (h *Host) Start(_ context.Context, req StartRequest) error {
	p, ok := tuipreset.Lookup(req.Preset)
	if !ok {
		return fmt.Errorf("session: unknown preset %q", req.Preset)
	}
	req.Preset = p.Name
	h.mu.Lock()
	s, closed := h.sessions[req.Session], h.closed
	if s == nil && !closed {
		s = &session{h: h, id: req.Session}
		h.sessions[req.Session] = s
	}
	h.mu.Unlock()
	if closed {
		return errClosed
	}
	s.op.Lock()
	defer s.op.Unlock()
	if h.isClosed() { // Close waits for this start
		return errClosed
	}
	s.mu.Lock()
	if !s.saved {
		s.rec = record{Session: req.Session, Preset: req.Preset, Cwd: req.Cwd}
	}
	rec, r := s.rec, s.run
	s.mu.Unlock()
	if rec.Preset != req.Preset || rec.Cwd != req.Cwd {
		return fmt.Errorf("session: %s runs %s in %s", req.Session, rec.Preset, rec.Cwd)
	}
	if r != nil {
		r.restate()
		return nil
	}
	return s.launch(p, req.Cwd)
}

// Send hands the program one message, held until it can be typed safely:
// after ready, at rest, with no person's draft open, and after a status report
// since the previous delivery. The held or the last typed command ID returns
// (false, nil). Errors: ErrBusy, ErrEmptyCommandID, and ErrNotRunning, also
// from the moment the program exits or a terminate begins, so the caller keeps
// the message.
func (h *Host) Send(_ context.Context, id ID, commandID, text string) (accepted bool, err error) {
	r, err := h.running(id)
	if err != nil {
		return false, err
	}
	accepted, err = r.arb.Offer(commandID, text)
	if errors.Is(err, arbiter.ErrClosed) {
		return false, ErrNotRunning
	}
	return accepted, err
}

// Stop is a cooperative stop: it types the stop key if the program is working
// or blocked and has not been stopped since its last status report (or for
// 90 s), and releases a held message untyped (phase dropped). It returns at
// once; the outcome shows in status events.
func (h *Host) Stop(ctx context.Context, id ID) (sent bool, err error) {
	r, err := h.running(id)
	if err != nil {
		return false, err
	}
	sent, err = r.arb.Interrupt(ctx)
	switch {
	case errors.Is(err, arbiter.ErrClosed):
		return false, ErrNotRunning
	case err != nil:
		return false, fmt.Errorf("session: stop %s: %w", id, err)
	}
	return sent, nil
}

// Terminate ends the session's program. At once a held message is dropped,
// and sends and stops return ErrNotRunning. Then it hangs up the terminal,
// waits up to 10 s for the program to exit, kills its process group and
// session, then every process tagged with the session, and emits exited. The
// record and the row log stay. If ctx ends first, it returns ctx's error and
// the termination goes on.
func (h *Host) Terminate(ctx context.Context, id ID) error {
	r, err := h.running(id)
	if err != nil {
		return err
	}
	r.terminate()
	select {
	case <-r.ended:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Info is a session's record and live state.
type Info struct {
	Session ID
	Preset  string
	Cwd     string
	Running bool
	PID     int
	Ready   bool
	State   arbiter.ProgramState
	Blocked vt.BlockedKind
	Msg     string
}

// Sessions returns every recorded session, sorted by ID. It does no I/O.
func (h *Host) Sessions() []Info {
	h.mu.Lock()
	ss := slices.Collect(maps.Values(h.sessions))
	h.mu.Unlock()
	infos := make([]Info, 0, len(ss))
	for _, s := range ss {
		s.mu.Lock()
		if s.saved {
			info := Info{Session: s.id, Preset: s.rec.Preset, Cwd: s.rec.Cwd}
			if r := s.run; r != nil {
				info.Running, info.PID, info.Ready = true, r.pid, r.ready
				info.State, info.Blocked, info.Msg = r.eff.State, r.eff.Blocked, r.eff.Msg
			}
			infos = append(infos, info)
		}
		s.mu.Unlock()
	}
	slices.SortFunc(infos, func(a, b Info) int { return strings.Compare(string(a.Session), string(b.Session)) })
	return infos
}

func (h *Host) isClosed() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.closed
}

// running returns the live run of session id.
func (h *Host) running(id ID) (*run, error) {
	h.mu.Lock()
	s := h.sessions[id]
	h.mu.Unlock()
	if s == nil {
		return nil, ErrNotRunning
	}
	if r := s.current(); r != nil {
		return r, nil
	}
	return nil, ErrNotRunning
}
