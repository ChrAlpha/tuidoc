package session

import (
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"github.com/ChrAlpha/tuidoc/internal/termlog"
	"github.com/ChrAlpha/tuidoc/internal/vt"
)

// ErrUnknownSession is returned by the row log calls for a session that has no
// record.
var ErrUnknownSession = errors.New("session: unknown session")

const (
	frameEvery = 33 * time.Millisecond  // the least time from one frame of the row log to the next
	syncWait   = 100 * time.Millisecond // the longest a frame waits for a synchronized update to end
	syncPoll   = 5 * time.Millisecond
)

// SubscribeLog returns the snapshot of a session's row log, the rows its
// terminal showed grouped into epochs, and calls fn with every later op, in
// order, until the returned func cancels. fn runs with the log's lock held and
// must not block. A recorded session without a run has a log too: what its
// earlier runs sealed, kept in StateDir/logs.
func (h *Host) SubscribeLog(id ID, fn func(termlog.Op)) (termlog.Snapshot, func(), error) {
	l, err := h.rowLog(id)
	if err != nil {
		return termlog.Snapshot{}, nil, err
	}
	snap, cancel := l.Subscribe(fn)
	return snap, cancel, nil
}

// LogPage returns the newest limit rows (at most 2000) that a session's row
// log sealed before the sealed row before, oldest first.
func (h *Host) LogPage(id ID, before termlog.RowID, limit int) ([]termlog.Row, error) {
	l, err := h.rowLog(id)
	if err != nil {
		return nil, err
	}
	return l.Page(before, limit), nil
}

// rowLog returns the row log of recorded session id.
func (h *Host) rowLog(id ID) (*termlog.Log, error) {
	h.mu.Lock()
	s := h.sessions[id]
	h.mu.Unlock()
	if s == nil {
		return nil, ErrUnknownSession
	}
	s.mu.Lock()
	saved := s.saved
	s.mu.Unlock()
	if !saved {
		return nil, ErrUnknownSession
	}
	return s.openLog()
}

// openLog returns the session's row log, opening it on first use.
func (s *session) openLog() (*termlog.Log, error) {
	s.logMu.Lock()
	defer s.logMu.Unlock()
	if s.log == nil {
		l, err := termlog.Open(filepath.Join(s.h.cfg.StateDir, "logs", string(s.id)+".jsonl"))
		if err != nil {
			return nil, fmt.Errorf("session: %w", err)
		}
		s.log = l
	}
	return s.log, nil
}

// closeLog closes the session's row log if it is open.
func (s *session) closeLog() error {
	s.logMu.Lock()
	defer s.logMu.Unlock()
	if s.log == nil {
		return nil
	}
	if err := s.log.Close(); err != nil {
		return fmt.Errorf("session: %w", err)
	}
	return nil
}

// seal and eraseScrollback are vt's events too: they collect, under vtMu,
// what the next frame hands the log.
func (r *run) seal(lines []vt.Line) { r.sealed = append(r.sealed, lines...) }

func (r *run) eraseScrollback() {
	if !r.erased {
		r.erased, r.erasedAt = true, len(r.sealed)
	}
}

// frames is the run's frame goroutine. After the pump fed output, it takes a
// frame, at most one per frameEvery; a frame that synchronized output holds
// back waits for the update to end, up to syncWait. Once the pump returns, it
// takes the last frame.
func (r *run) frames() {
	defer close(r.framed)
	var last time.Time
	for {
		select {
		case <-r.dirty:
		case <-r.pumped:
			r.frame(true)
			return
		}
		time.Sleep(time.Until(last.Add(frameEvery)))
		for due := time.Now(); !r.frame(time.Since(due) >= syncWait); {
			time.Sleep(syncPoll)
		}
		last = time.Now()
	}
}

// frame hands the log what the terminal did since the last frame: the rows it
// sealed, an erased scrollback between the rows sealed before and after it,
// and its screen. Unless force, it takes nothing and returns false while the
// program holds the screen back with synchronized output (mode 2026), whose
// screen may be half of a redraw.
func (r *run) frame(force bool) bool {
	r.vtMu.Lock()
	if !force && r.vt.Synchronized() {
		r.vtMu.Unlock()
		return false
	}
	sealed, erased, at := r.sealed, r.erased, r.erasedAt
	r.sealed, r.erased = nil, false
	lines, alt := r.vt.Lines(), r.vt.AltScreen()
	r.vtMu.Unlock()
	if erased {
		r.log.Seal(sealed[:at])
		r.log.EraseScrollback()
		sealed = sealed[at:]
	}
	r.log.Seal(sealed)
	r.log.Frame(lines, alt)
	return true
}
