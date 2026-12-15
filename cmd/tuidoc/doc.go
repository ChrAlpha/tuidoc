package main

import (
	"context"
	"net/http"
	"time"

	"github.com/ChrAlpha/tuidoc/internal/termlog"
	"github.com/ChrAlpha/tuidoc/internal/tuidoc"
)

// docEvery is the least time from one update of a document stream to the
// next.
const docEvery = 50 * time.Millisecond

// doc streams the session's terminal as a document, which the page's GUI
// renders, as server-sent events: a doc event (tuidoc.Doc), then an update
// event (tuidoc.Update) per change, at most one per docEvery. The document
// is built from the row log alone: all of its sealed rows, then the ops. A
// reader that falls more than rowLag of ops behind is disconnected.
func (c *console) doc(w http.ResponseWriter, r *http.Request, s *chat) {
	f := newFeed[termlog.Op](rowLag)
	snap, cancel, err := c.host.SubscribeLog(s.id, func(op termlog.Op) { f.push(op, opBytes(op)) })
	if err != nil {
		httpError(w, err)
		return
	}
	defer cancel()
	m, ok := s.metadata()
	if !ok {
		http.Error(w, "the console has no metadata of this session", http.StatusNotFound)
		return
	}
	sealed := snap.Sealed
	for more := snap.More; more && len(sealed) > 0; {
		page, err := c.host.LogPage(s.id, sealed[0].ID, 2000)
		if err != nil {
			httpError(w, err)
			return
		}
		sealed, more = append(page, sealed...), len(page) > 0
	}
	t := tuidoc.NewTracker(m.Preset, sealed, snap)
	streamHeaders(w)
	rc := http.NewResponseController(w)
	emit := func(event string, v any) bool {
		send(w, event, v)
		return rc.Flush() == nil
	}
	if emit("doc", t.Doc()) {
		pace(r.Context(), f, t, emit)
	}
}

// opBytes is about how many bytes an op takes on the wire.
func opBytes(op termlog.Op) int {
	n := 32 + 8*len(op.Screen)
	for _, rows := range [][]termlog.Row{op.Seal, op.Rows} {
		for _, r := range rows {
			n += 24
			for _, s := range r.Spans {
				n += 16 + len(s.T)
			}
		}
	}
	return n
}

// pace applies the ops f queues to t and emits an update of what changed,
// at most one per docEvery, until the reader is cut off, goes away or emit
// fails.
func pace(ctx context.Context, f *feed[termlog.Op], t *tuidoc.Tracker, emit func(string, any) bool) {
	dirty := map[string]bool{}
	header, changed := false, false
	var last time.Time
	timer := time.NewTimer(time.Hour)
	timer.Stop()
	defer timer.Stop()
	for {
		select {
		case <-f.ready:
			ops, n := f.take()
			for _, op := range ops {
				u, ok := t.Apply(op)
				if !ok {
					continue
				}
				changed = true
				header = header || u.Header != nil
				for _, tn := range u.Turns {
					dirty[tn.ID] = true
				}
			}
			f.wrote(n)
			if !changed {
				continue
			}
			if wait := docEvery - time.Since(last); wait > 0 {
				timer.Reset(wait)
				continue
			}
		case <-timer.C:
		case <-f.gone:
			return
		case <-ctx.Done():
			return
		}
		if !changed {
			continue
		}
		d := t.Doc()
		u := tuidoc.Update{Order: make([]string, len(d.Turns)), Live: d.Live}
		for i, tn := range d.Turns {
			u.Order[i] = tn.ID
			if dirty[tn.ID] {
				u.Turns = append(u.Turns, tn)
			}
		}
		if header {
			u.Header = d.Header
		}
		if !emit("update", u) {
			return
		}
		clear(dirty)
		header, changed, last = false, false, time.Now()
	}
}
