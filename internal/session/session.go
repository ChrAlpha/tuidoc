package session

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ChrAlpha/tuidoc/internal/arbiter"
	"github.com/ChrAlpha/tuidoc/internal/pty"
	"github.com/ChrAlpha/tuidoc/internal/termlog"
	"github.com/ChrAlpha/tuidoc/internal/tuipreset"
	"github.com/ChrAlpha/tuidoc/internal/vt"
)

const (
	readyWait      = 60 * time.Second // a launch not ready by then gets notice ready_timeout
	terminateGrace = 10 * time.Second // from hang-up to kill
	writeTimeout   = 10 * time.Second // per unit written to a terminal
	readChunk      = 32 << 10
)

// session is one session: its record and, while its program runs, the run.
type session struct {
	h  *Host
	id ID

	// op serializes what starts and ends a run. It is held across blocking
	// calls.
	op sync.Mutex

	// mu guards the fields below and the run fields marked so. It is never
	// held across a blocking call.
	mu    sync.Mutex
	rec   record
	saved bool // rec is on disk: the session exists
	run   *run // the live program, nil when none

	// emitMu orders events: the Sink gets them in Seq order, and state read
	// under mu while emitMu is held goes out before any newer state.
	emitMu sync.Mutex
	seq    uint64

	// logMu guards log, the session's row log, which opens on first use and
	// stays open until the Host closes.
	logMu sync.Mutex
	log   *termlog.Log
}

func (s *session) current() *run {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.run
}

// run is one launch of a session's program.
type run struct {
	s   *session
	arb *arbiter.Arbiter
	t   *pty.Terminal
	pid int
	log *termlog.Log // the session's row log

	wmu sync.Mutex // the single terminal writer: one unit at a time

	// vtMu guards vt and the fields below. It is never held across terminal
	// reads or writes.
	vtMu     sync.Mutex
	vt       *vt.Terminal
	replies  []byte             // what vt answered during the current call
	reports  []vt.ProgramStatus // the OSC 7501 reports vt read during the current call
	offset   uint64             // bytes of output read so far
	out      func(offset uint64, data []byte)
	consumer uint64 // counts attaches, so a stale detach does nothing
	// What vt sealed since the last frame, and whether the program erased
	// its scrollback, after the first erasedAt rows of sealed.
	sealed   []vt.Line
	erased   bool
	erasedAt int

	// Guarded by s.mu.
	records    records
	eff        effective
	ready      bool
	terminated bool

	readyTimer *time.Timer
	term       chan struct{} // closed by terminate
	dirty      chan struct{} // the pump's signal to the frame goroutine that output came
	pumped     chan struct{} // closed when the pump returns
	framed     chan struct{} // closed when the frame goroutine returns
	ended      chan struct{} // closed once exited is out
}

func newRun(s *session) *run {
	r := &run{
		s: s, term: make(chan struct{}), dirty: make(chan struct{}, 1), pumped: make(chan struct{}),
		framed: make(chan struct{}), ended: make(chan struct{}),
	}
	r.arb = arbiter.New(arbiter.Config{Deliver: r.deliver, Interrupt: r.interrupt, Resolved: r.resolved})
	return r
}

// launch starts the session's program from preset p in cwd. It runs under
// s.op.
func (s *session) launch(p tuipreset.Preset, cwd string) error {
	h := s.h
	// The program cannot start in a cwd that is not a directory, and the
	// error from starting it would name the program, not the cwd.
	fi, err := os.Stat(cwd)
	if err == nil && !fi.IsDir() {
		err = fmt.Errorf("%s is not a directory", cwd)
	}
	if err != nil {
		return fmt.Errorf("session: cwd: %w", err)
	}
	log, err := s.openLog()
	if err != nil {
		return err
	}
	s.mu.Lock()
	rec, created := s.rec, !s.saved
	s.mu.Unlock()
	// The record goes first, so that the next Host sweeps this session's
	// processes even if this one dies right after the launch.
	if created {
		if err := h.writeRecord(rec); err != nil {
			return err
		}
	}
	argv, env := p.Apply([]string{p.Bin}, childEnv(s.id))
	r := newRun(s)
	r.log = log
	r.vt, err = vt.New(vt.Options{Size: vt.Size{Cols: int(Size.Cols), Rows: int(Size.Rows)}, Events: r.events()})
	if err == nil {
		r.t, err = pty.Start(pty.Command{Path: argv[0], Args: argv[1:], Dir: cwd, Env: env, Size: Size})
	}
	if err != nil {
		if created { // a session exists once its program has started
			_ = os.Remove(h.recordPath(s.id))
		}
		return fmt.Errorf("session: start %s: %w", s.id, err)
	}
	r.pid = r.t.Pid()
	log.Begin(false, p.Name)
	h.wg.Add(1)
	s.emitMu.Lock()
	s.mu.Lock()
	s.saved, s.run = true, r
	s.mu.Unlock()
	s.emitLocked(Event{Kind: EvStarted, PID: r.pid})
	s.emitMu.Unlock()
	r.readyTimer = time.AfterFunc(readyWait, r.readyTimedOut)
	go r.pump()
	go r.frames()
	go r.wait()
	return nil
}

// restate answers a start on a running session: it emits the current state.
// It runs under s.op.
func (r *run) restate() {
	s := r.s
	s.emitMu.Lock()
	defer s.emitMu.Unlock()
	s.mu.Lock()
	ready, eff := r.ready, r.eff
	s.mu.Unlock()
	s.emitLocked(Event{Kind: EvStarted, PID: r.pid})
	if ready {
		s.emitLocked(Event{Kind: EvReady})
	}
	s.emitLocked(statusEvent(eff))
}

// pump is the terminal's one reader. It feeds the output on, then writes the
// replies and applies the reports.
func (r *run) pump() {
	defer close(r.pumped)
	buf := make([]byte, readChunk)
	for {
		n, err := r.t.Read(buf)
		if n > 0 {
			replies, reports := r.feed(buf[:n])
			if len(replies) > 0 {
				_ = r.write(replies)
			}
			for _, rep := range reports {
				r.apply(rep)
			}
		}
		if err != nil {
			return
		}
	}
}

// feed hands a chunk of output to vt, whose events only collect, and to the
// consumer, under vtMu, and wakes the frame goroutine. It returns what vt
// answered and the reports it read.
func (r *run) feed(p []byte) (replies []byte, reports []vt.ProgramStatus) {
	r.vtMu.Lock()
	_, _ = r.vt.Write(p)
	if r.out != nil {
		r.out(r.offset, bytes.Clone(p))
	}
	r.offset += uint64(len(p))
	replies, reports = r.replies, r.reports
	r.replies, r.reports = nil, nil
	r.vtMu.Unlock()
	select {
	case r.dirty <- struct{}{}:
	default: // a wake is pending already
	}
	return replies, reports
}

// events are the run's vt events; vt calls them under vtMu.
func (r *run) events() vt.Events {
	return vt.Events{Reply: r.reply, ProgramStatus: r.programStatus, Sealed: r.seal, EraseScrollback: r.eraseScrollback}
}

func (r *run) reply(b []byte)                   { r.replies = append(r.replies, b...) }
func (r *run) programStatus(p vt.ProgramStatus) { r.reports = append(r.reports, p) }

// apply takes one OSC 7501 report. From ready on it hands every report's
// effective state to the arbiter, first, so that a caller acting on the
// events finds the arbiter there already. Then it emits status when the
// effective state changed and ready at the first root report that is not
// blocked. Only the pump applies reports, so its events keep their order.
func (r *run) apply(rep vt.ProgramStatus) {
	s := r.s
	root := rep.ID == "" && rep.State != vt.ProgramClear
	s.mu.Lock()
	r.records.apply(rep)
	was := r.eff
	r.eff = r.records.effective()
	eff := r.eff
	becameReady := !r.ready && root && rep.State != vt.ProgramBlocked
	r.ready = r.ready || becameReady
	ready := r.ready
	s.mu.Unlock()
	if eff.State == arbiter.StateWorking && was.State != arbiter.StateWorking {
		r.log.Working()
	}
	if becameReady {
		r.readyTimer.Stop()
	}
	if ready {
		r.arb.OnProgramStatus(eff.State)
	}
	s.emitMu.Lock()
	defer s.emitMu.Unlock()
	if eff != was {
		s.emitLocked(statusEvent(eff))
	}
	if becameReady {
		s.emitLocked(Event{Kind: EvReady})
	}
}

// readyTimedOut tells, once, that the program reported no ready: a CLI that
// does not speak OSC 7501, a first-run screen that reports nothing, or a
// dialog nobody answered. A held message stays held.
func (r *run) readyTimedOut() {
	s := r.s
	s.emitMu.Lock()
	defer s.emitMu.Unlock()
	s.mu.Lock()
	late := !r.ready && s.run == r
	s.mu.Unlock()
	if late {
		s.emitLocked(notice(NoticeReadyTimeout, "no OSC 7501 status report that is not blocked within 60 s"))
	}
}

// deliver types one message in one write: the paste and its Enter. With a
// pause between the two, a picker the paste opened (Codex's file picker after
// a trailing @-mention) took the Enter. From typed on the message is consumed:
// it is never typed again. The message opens an epoch of the row log.
func (r *run) deliver(_ context.Context, m arbiter.Message) error {
	r.s.emit(Event{Kind: EvInput, CommandID: m.CommandID, Phase: PhaseTyped})
	r.vtMu.Lock()
	paste, err := r.vt.EncodePaste(m.Text)
	r.vtMu.Unlock()
	if err != nil {
		return err
	}
	r.log.OpenEpoch(termlog.OriginGUI, m.CommandID, m.Text)
	return r.write(append(paste, '\r'))
}

// interrupt types the stop key: CSI 27 u once the program has pushed kitty
// keyboard flag 1, which makes a bare ESC ambiguous, else ESC.
func (r *run) interrupt(context.Context) error {
	r.vtMu.Lock()
	key := "\x1b"
	if r.vt.KittyKeyboardFlags()&1 != 0 {
		key = "\x1b[27u"
	}
	r.vtMu.Unlock()
	return r.write([]byte(key))
}

var phases = [...]string{arbiter.Started: PhaseStarted, arbiter.NotStarted: PhaseNotStarted, arbiter.Dropped: PhaseDropped}

func (r *run) resolved(commandID string, o arbiter.Outcome) {
	r.s.emit(Event{Kind: EvInput, CommandID: commandID, Phase: phases[o]})
}

// write writes p to the terminal as one unit: a reply, a person's key chunk,
// a stop key or a whole delivery. Units never interleave, so nothing lands
// inside a paste. A unit that does not finish within writeTimeout fails and
// emits input_stalled; the session stays up.
func (r *run) write(p []byte) error {
	r.wmu.Lock()
	err := r.t.SetWriteDeadline(time.Now().Add(writeTimeout))
	if err == nil {
		_, err = r.t.Write(p)
	}
	r.wmu.Unlock()
	if errors.Is(err, os.ErrDeadlineExceeded) {
		r.s.emit(notice(NoticeInputStalled, "a write to the terminal did not finish within 10 s"))
	}
	return err
}

// terminate asks the run to end through hang-up, grace and kill.
func (r *run) terminate() {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	if !r.terminated {
		r.terminated = true
		close(r.term)
	}
}

// wait ends the run once its program has exited or terminate asked. It closes
// the arbiter first: from then on sends and stops return ErrNotRunning, so the
// caller keeps its input, and a held message is released untyped at once.
// Then it kills what is left of the program's group and session, ends the row
// log's run after the last frame, kills every process tagged with the session
// and emits exited.
func (r *run) wait() {
	s := r.s
	defer s.h.wg.Done()
	defer close(r.ended)
	select {
	case <-r.t.Done():
	case <-r.term:
	}
	r.arb.Close()
	s.op.Lock()
	defer s.op.Unlock()
	r.readyTimer.Stop()
	s.mu.Lock()
	terminated := r.terminated
	s.mu.Unlock()
	grace := time.Duration(0)
	if terminated {
		grace = terminateGrace
	}
	_ = r.t.Shutdown(grace) // also when the program exited by itself: the rest of its session goes
	<-r.pumped
	<-r.framed
	r.log.End()
	exit, _ := r.t.Wait()

	s.emitMu.Lock()
	s.mu.Lock()
	r.records = records{}
	was := r.eff
	r.eff = effective{}
	s.mu.Unlock()
	if was != (effective{}) {
		s.emitLocked(statusEvent(effective{}))
	}
	s.emitMu.Unlock()

	_ = pty.KillTagged(tag(s.id)) // best effort: no caller to tell

	s.emitMu.Lock()
	s.mu.Lock()
	s.run = nil
	s.mu.Unlock()
	s.emitLocked(Event{Kind: EvExited, Exit: &exit})
	s.emitMu.Unlock()
}

// childEnv is the program's environment: the Host's, so that a CLI finds the
// user's own configuration and login (CLAUDE_CONFIG_DIR, CODEX_HOME and the
// like), with a real TERM and the session tag.
func childEnv(id ID) []string {
	env := slices.DeleteFunc(os.Environ(), func(kv string) bool { return strings.HasPrefix(kv, "TERM=") })
	return append(env, "TERM=xterm-256color", tag(id))
}

// tag is the environment entry of every process of session id, which the
// program's tools inherit: the mark the tag sweep kills by.
func tag(id ID) string { return "TUIDOC_SESSION_ID=" + string(id) }

// record is a session's record on the state directory.
type record struct {
	Session ID     `json:"session"`
	Preset  string `json:"preset"`
	Cwd     string `json:"cwd"`
}

func (h *Host) recordPath(id ID) string {
	return filepath.Join(h.cfg.StateDir, "sessions", string(id)+".json")
}

// writeRecord replaces a session's record whole: it writes a temporary file,
// syncs it to disk and renames it over the record, so that a crash never
// leaves half of one.
func (h *Host) writeRecord(rec record) error {
	b, _ := json.Marshal(rec) // strings only
	path := h.recordPath(rec.Session)
	f, err := os.OpenFile(path+".tmp", os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return fmt.Errorf("session: %w", err)
	}
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err == nil {
		err = os.Rename(path+".tmp", path)
	}
	if err != nil {
		return fmt.Errorf("session: %w", err)
	}
	return nil
}

func loadRecords(dir string) ([]record, error) {
	entries, err := os.ReadDir(filepath.Join(dir, "sessions"))
	if err != nil {
		return nil, fmt.Errorf("session: %w", err)
	}
	var recs []record
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, "sessions", e.Name()))
		if err != nil {
			return nil, fmt.Errorf("session: %w", err)
		}
		var rec record
		if err := json.Unmarshal(b, &rec); err != nil {
			return nil, fmt.Errorf("session: record %s: %w", e.Name(), err)
		}
		recs = append(recs, rec)
	}
	return recs, nil
}
