package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"sync"

	"github.com/ChrAlpha/tuidoc/internal/session"
	"github.com/ChrAlpha/tuidoc/internal/termlog"
)

// How far a reader may fall behind a stream before it is disconnected; its
// page then attaches again, for a fresh view of the terminal or a new
// snapshot of the row log.
const (
	termLag = 4 << 20
	rowLag  = 8 << 20
)

// feed is one reader's queue of a stream that a producer fills under a lock
// of its own, so the producer only queues. A reader more than limit bytes
// behind is cut off.
type feed[T any] struct {
	limit int
	ready chan struct{} // the queue grew
	gone  chan struct{} // closed when the reader is cut off

	mu     sync.Mutex
	items  []T
	queued int  // the bytes of items
	behind int  // bytes queued and not yet written to the reader
	cut    bool // gone is closed
}

func newFeed[T any](limit int) *feed[T] {
	return &feed[T]{limit: limit, ready: make(chan struct{}, 1), gone: make(chan struct{})}
}

// push queues v, n bytes long, and reports false once the reader is cut off.
func (f *feed[T]) push(v T, n int) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.cut {
		return false
	}
	if f.behind += n; f.behind > f.limit {
		f.cutLocked()
		return false
	}
	f.items = append(f.items, v)
	f.queued += n
	select {
	case f.ready <- struct{}{}:
	default:
	}
	return true
}

// cutOff disconnects the reader.
func (f *feed[T]) cutOff() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.cut {
		f.cutLocked()
	}
}

func (f *feed[T]) cutLocked() {
	f.cut, f.items = true, nil
	close(f.gone)
}

// take returns the queued items and their bytes, which count as behind until
// wrote.
func (f *feed[T]) take() ([]T, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	items, n := f.items, f.queued
	f.items, f.queued = nil, 0
	return items, n
}

// wrote records that n bytes taken were written to the reader.
func (f *feed[T]) wrote(n int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.behind -= n
}

// drain writes what f queues to w, an event stream, with write, until the
// reader is cut off or goes away.
func drain[T any](w http.ResponseWriter, r *http.Request, f *feed[T], write func(T)) {
	rc := http.NewResponseController(w)
	for {
		if rc.Flush() != nil {
			return
		}
		select {
		case <-f.ready:
		case <-f.gone:
			return
		case <-r.Context().Done():
			return
		}
		items, n := f.take()
		for _, v := range items {
			write(v)
		}
		f.wrote(n)
	}
}

// send writes one server-sent event.
func send(w http.ResponseWriter, event string, v any) {
	b, _ := json.Marshal(v)
	fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, b)
}

// fanout is a session's one terminal consumer at the Host, fanned out to
// every tab that watches the terminal. A new tab attaches again for a fresh View,
// and the other tabs go on at the same offset.
type fanout struct {
	c  *console
	id session.ID

	// op serializes attaches and leaves. It is held across Host calls, so
	// the Host's callbacks never take it.
	op     sync.Mutex
	detach func() // ends the Host attach; nil once the last tab left

	// mu guards tabs. out takes it under the Host's vt lock.
	mu   sync.Mutex
	tabs map[*feed[chunk]]bool
}

type chunk struct {
	Offset uint64 `json:"offset"`
	Data   []byte `json:"data"`
}

// attach adds a tab and attaches to the Host again for a View. The tab
// queues output from before the attach on, so it misses nothing; what
// precedes View.Offset is in the paint.
func (f *fanout) attach() (*feed[chunk], session.View, error) {
	f.op.Lock()
	defer f.op.Unlock()
	t := newFeed[chunk](termLag)
	f.mu.Lock()
	f.tabs[t] = true
	f.mu.Unlock()
	view, detach, err := f.c.host.AttachTerminal(f.id, f.out)
	if err != nil {
		f.mu.Lock()
		delete(f.tabs, t)
		f.mu.Unlock()
		return nil, session.View{}, err
	}
	f.detach = detach
	return t, view, nil
}

// out is the Host's terminal consumer. It runs under the Host's vt lock, so
// it only queues; a tab that falls more than termLag behind is disconnected.
func (f *fanout) out(offset uint64, data []byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for t := range f.tabs {
		if !t.push(chunk{offset, data}, len(data)) {
			delete(f.tabs, t)
		}
	}
}

// end disconnects every tab: the program they watched has exited.
func (f *fanout) end() {
	f.mu.Lock()
	defer f.mu.Unlock()
	for t := range f.tabs {
		t.cutOff()
	}
	clear(f.tabs)
}

// leave removes a tab; the last one ends the Host attach.
func (f *fanout) leave(t *feed[chunk]) {
	f.op.Lock()
	defer f.op.Unlock()
	f.mu.Lock()
	delete(f.tabs, t)
	last := len(f.tabs) == 0
	f.mu.Unlock()
	if last && f.detach != nil {
		f.detach()
		f.detach = nil
	}
}

// terminal streams the session's terminal to a new tab as server-sent
// events: one view event (the size, the output offset and the paint), then
// output events (offset and data), with bytes in base64.
func (c *console) terminal(w http.ResponseWriter, r *http.Request, s *chat) {
	t, view, err := s.term.attach()
	if err != nil {
		httpError(w, err)
		return
	}
	defer s.term.leave(t)
	streamHeaders(w)
	send(w, "view", struct {
		Rows   uint16 `json:"rows"`
		Cols   uint16 `json:"cols"`
		Offset uint64 `json:"offset"`
		Paint  []byte `json:"paint"`
	}{view.Rows, view.Cols, view.Offset, view.Paint})
	drain(w, r, t, func(ch chunk) {
		if ch.Offset >= view.Offset {
			send(w, "output", ch)
		}
	})
}

func (c *console) keys(w http.ResponseWriter, r *http.Request, s *chat) {
	var req struct {
		Data []byte `json:"data"`
	}
	if !decode(w, r, &req) {
		return
	}
	if err := c.host.TerminalKeys(s.id, req.Data); err != nil {
		httpError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// rowLog streams the session's row log, which the page's GUI renders, as
// server-sent events: a snapshot event, then an op event for each op. A
// reader that falls more than rowLag behind is disconnected.
func (c *console) rowLog(w http.ResponseWriter, r *http.Request, s *chat) {
	f := newFeed[[]byte](rowLag)
	snap, cancel, err := c.host.SubscribeLog(s.id, func(op termlog.Op) {
		b, _ := json.Marshal(op) // here, so that the lag counts the bytes the reader is sent
		f.push(b, len(b))
	})
	if err != nil {
		httpError(w, err)
		return
	}
	defer cancel()
	streamHeaders(w)
	send(w, "snapshot", snap)
	drain(w, r, f, func(b []byte) { fmt.Fprintf(w, "event: op\ndata: %s\n\n", b) })
}

// rowPage returns the newest ?limit= rows the session's row log sealed before
// the sealed row ?before=, oldest first.
func (c *console) rowPage(w http.ResponseWriter, r *http.Request, s *chat) {
	q := r.URL.Query()
	before, err1 := strconv.ParseUint(q.Get("before"), 10, 64)
	limit, err2 := strconv.Atoi(q.Get("limit"))
	if err1 != nil || err2 != nil {
		http.Error(w, "before must be a row ID and limit a count", http.StatusBadRequest)
		return
	}
	rows, err := c.host.LogPage(s.id, termlog.RowID(before), limit)
	if err != nil {
		httpError(w, err)
		return
	}
	writeJSON(w, rows)
}
