package main

import (
	"context"
	"net/http"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/ChrAlpha/tuidoc/internal/termlog"
	"github.com/ChrAlpha/tuidoc/internal/tuidoc"
)

// The document stream starts with the document of the session's row log,
// then updates it as the program prints: a Claude Code user message and its
// answer become a turn. Once the program ends, a new stream's document
// holds the turn, sealed, with no live parts.
func TestDoc(t *testing.T) {
	hs := newHarness(t)
	id := sid("doc")
	f := hs.start(id)
	ds := hs.stream("/api/sessions/" + id + "/doc")
	var d tuidoc.Doc
	if name := ds.next(&d); name != "doc" || d.Agent != "claude" || d.Live == nil || len(d.Turns) != 0 {
		t.Fatalf("first event %s %+v, want the live document of an empty screen", name, d)
	}

	f.out("\x1b[38;5;246;48;5;237m❯ \x1b[38;5;231mhello\x1b[0m\r\n\r\n\x1b[38;5;231m●\x1b[0m Hi \x1b[1mthere\x1b[0m.\r\n")
	for !answered(d) {
		var u tuidoc.Update
		if name := ds.next(&u); name != "update" || u.Live == nil {
			t.Fatalf("event %s %+v, want an update with live parts", name, u)
		}
		d = applyUpdate(d, u)
	}
	if !d.Turns[0].Live {
		t.Errorf("turn %+v on the screen is not live", d.Turns[0])
	}

	hs.must(http.StatusNoContent, "POST", "/api/sessions/"+id+"/terminate", nil)
	var after tuidoc.Doc
	if hs.stream("/api/sessions/" + id + "/doc").next(&after); !answered(after) || after.Live != nil || after.Turns[0].Live {
		t.Errorf("document after the exit: %+v, want the turn sealed and no live parts", after)
	}
	hs.must(http.StatusNotFound, "GET", "/api/sessions/"+sid("none")+"/doc", nil)
}

// answered reports whether d is one turn of "hello" answered "Hi **there**.".
func answered(d tuidoc.Doc) bool {
	if len(d.Turns) != 1 || d.Turns[0].User == nil || d.Turns[0].User.Text != "hello" || len(d.Turns[0].Items) != 1 {
		return false
	}
	it := d.Turns[0].Items[0]
	return it.Kind == tuidoc.KindText && len(it.Blocks) == 1 && slices.Equal(it.Blocks[0].C, []tuidoc.Inline{
		{T: tuidoc.InlineText, V: "Hi "}, {T: tuidoc.InlineStrong, V: "there"}, {T: tuidoc.InlineText, V: "."},
	})
}

// applyUpdate is what the page does with an update.
func applyUpdate(d tuidoc.Doc, u tuidoc.Update) tuidoc.Doc {
	byID := map[string]tuidoc.Turn{}
	for _, tn := range d.Turns {
		byID[tn.ID] = tn
	}
	for _, tn := range u.Turns {
		byID[tn.ID] = tn
	}
	d.Turns, d.Live = nil, u.Live
	for _, id := range u.Order {
		d.Turns = append(d.Turns, byID[id])
	}
	if u.Header != nil {
		d.Header = u.Header
	}
	return d
}

// Updates go out at most once per docEvery, each with what changed since
// the last one, the first at once; a reader cut off ends the stream.
func TestPace(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFeed[termlog.Op](rowLag)
		tr := tuidoc.NewTracker("claude", nil, termlog.Snapshot{})
		var mu sync.Mutex
		var at []time.Duration
		var last tuidoc.Update
		start := time.Now()
		done := make(chan struct{})
		go func() {
			defer close(done)
			pace(context.Background(), f, tr, func(event string, v any) bool {
				mu.Lock()
				defer mu.Unlock()
				at, last = append(at, time.Since(start)), v.(tuidoc.Update)
				return true
			})
		}()
		time.Sleep(5 * time.Millisecond)
		for i := range 10 { // a frame every 10 ms, from 5 ms to 95 ms
			op := termlog.Op{Type: "frame", Screen: []termlog.RowID{termlog.RowID(i + 1)},
				Rows: []termlog.Row{{ID: termlog.RowID(i + 1), Spans: []termlog.Span{{T: "● step " + string(rune('0'+i))}}}}}
			f.push(op, opBytes(op))
			time.Sleep(10 * time.Millisecond)
		}
		time.Sleep(100 * time.Millisecond)
		synctest.Wait()
		mu.Lock()
		want := []time.Duration{5 * time.Millisecond, 55 * time.Millisecond, 105 * time.Millisecond}
		if !slices.Equal(at, want) || len(last.Turns) != 1 || len(last.Turns[0].Items) != 1 ||
			last.Turns[0].Items[0].Blocks[0].C[0].V != "step 9" {
			t.Errorf("updates at %v, the last %+v; want them at %v, the last with step 9", at, last, want)
		}
		mu.Unlock()
		f.cutOff()
		<-done
	})
}
