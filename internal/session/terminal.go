package session

import (
	"bytes"
	"fmt"

	"github.com/ChrAlpha/tuidoc/internal/arbiter"
	"github.com/ChrAlpha/tuidoc/internal/termlog"
)

// View brings a fresh terminal to a session's current screen.
type View struct {
	Rows, Cols uint16
	Paint      []byte // paints a terminal of this size; never sets synchronized output
	Offset     uint64 // the output offset Paint corresponds to
}

// AttachTerminal makes out the session's one terminal consumer. It replaces
// any earlier consumer, whose callback is not called again, and returns the
// View of the current screen. out then gets every later chunk of output with
// the offset of data[0], continuing from View.Offset without gap or overlap;
// it runs on the session's reader and must not block. The returned func
// detaches out if it is still the consumer.
func (h *Host) AttachTerminal(id ID, out func(offset uint64, data []byte)) (View, func(), error) {
	r, err := h.running(id)
	if err != nil {
		return View{}, nil, err
	}
	r.vtMu.Lock()
	defer r.vtMu.Unlock()
	r.consumer++
	n := r.consumer
	r.out = out
	size := r.vt.Size()
	v := View{Rows: uint16(size.Rows), Cols: uint16(size.Cols), Paint: r.vt.PaintANSI(), Offset: r.offset}
	return v, func() {
		r.vtMu.Lock()
		defer r.vtMu.Unlock()
		if r.consumer == n {
			r.out = nil
		}
	}, nil
}

// TerminalKeys writes a person's keys to the session's terminal unchanged.
// Every chunk opens the person's draft, which holds deliveries, except one
// made only of focus or mouse reports; a chunk that ends with Enter or Ctrl+C
// ends the draft, and deliveries then wait only for the program to report
// what it does with it. Keys typed during a delivery go in after it. An Enter
// at the program's prompt opens an epoch of the row log.
func (h *Host) TerminalKeys(id ID, data []byte) error {
	r, err := h.running(id)
	if err != nil {
		return err
	}
	if opensDraft(data) {
		r.arb.Typed()
		if endsDraft(data) {
			r.arb.ClearDraft()
		}
	}
	if endsWithEnter(data) && r.atPrompt() {
		r.log.OpenEpoch(termlog.OriginTerminal, "", "")
	}
	if err := r.write(data); err != nil {
		return fmt.Errorf("session: keys for %s: %w", id, err)
	}
	return nil
}

// atPrompt reports whether the program is at rest on the primary screen, so
// that an Enter sends what the person typed at its prompt rather than
// answering a dialog or acting in a full-screen view.
func (r *run) atPrompt() bool {
	r.vtMu.Lock()
	alt := r.vt.AltScreen()
	r.vtMu.Unlock()
	r.s.mu.Lock()
	state := r.eff.State
	r.s.mu.Unlock()
	return !alt && (state == arbiter.StateIdle || state == arbiter.StateDone || state == arbiter.StateError)
}

// opensDraft reports whether a chunk of a person's keys opens their draft:
// every chunk does but one made only of focus reports (CSI I, CSI O) and mouse
// reports.
func opensDraft(p []byte) bool {
	for len(p) > 0 {
		n := reportLen(p)
		if n == 0 {
			return true
		}
		p = p[n:]
	}
	return false
}

// reportLen returns the length of the focus or mouse report p starts with, or
// 0. Mouse reports are X10 (CSI M and three bytes), SGR (CSI < b;x;y M or m)
// and URXVT (CSI b;x;y M).
func reportLen(p []byte) int {
	switch {
	case !bytes.HasPrefix(p, []byte("\x1b[")):
		return 0
	case bytes.HasPrefix(p, []byte("\x1b[M")):
		if len(p) < 6 {
			return 0
		}
		return 6
	}
	i := 2
	sgr := i < len(p) && p[i] == '<'
	if sgr {
		i++
	}
	params := i
	for i < len(p) && (p[i] >= '0' && p[i] <= '9' || p[i] == ';') {
		i++
	}
	switch {
	case i == len(p):
		return 0
	case i == 2 && (p[i] == 'I' || p[i] == 'O'):
		return 3
	case i > params && (p[i] == 'M' || sgr && p[i] == 'm'):
		return i + 1
	}
	return 0
}

// endsDraft reports whether a chunk ends with Enter or Ctrl+C, in the legacy
// or the kitty keyboard encoding.
func endsDraft(p []byte) bool {
	return endsWithEnter(p) || bytes.HasSuffix(p, []byte("\x03")) || bytes.HasSuffix(p, []byte("\x1b[99;5u"))
}

// endsWithEnter reports whether a chunk ends with Enter, in the legacy or the
// kitty keyboard encoding.
func endsWithEnter(p []byte) bool {
	return bytes.HasSuffix(p, []byte("\r")) || bytes.HasSuffix(p, []byte("\x1b[13u"))
}
