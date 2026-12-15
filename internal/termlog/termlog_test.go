package termlog

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/ChrAlpha/tuidoc/internal/vt"
)

// lines returns unstyled rows with the given texts; "" is a blank row.
func lines(texts ...string) []vt.Line {
	out := make([]vt.Line, len(texts))
	for i, t := range texts {
		if t != "" {
			out[i] = vt.Line{Spans: []vt.Span{{Text: t}}}
		}
	}
	return out
}

func openLog(t *testing.T, path string) *Log {
	t.Helper()
	l, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

// newLog opens a log in a fresh directory that the test closes at its end.
func newLog(t *testing.T) (*Log, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "s.jsonl")
	l := openLog(t, path)
	t.Cleanup(func() { l.Close() })
	return l, path
}

// recorder keeps the ops a subscription gets.
type recorder struct {
	mu  sync.Mutex
	ops []Op
}

func subscribe(l *Log) (*recorder, Snapshot) {
	r := &recorder{}
	s, _ := l.Subscribe(func(op Op) {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.ops = append(r.ops, op)
	})
	return r, s
}

// take returns the ops since the last take.
func (r *recorder) take() []Op {
	r.mu.Lock()
	defer r.mu.Unlock()
	ops := r.ops
	r.ops = nil
	return ops
}

// one returns the only op since the last take.
func (r *recorder) one(t *testing.T) Op {
	t.Helper()
	ops := r.take()
	if len(ops) != 1 {
		t.Fatalf("got %d ops, want 1: %+v", len(ops), ops)
	}
	return ops[0]
}

func texts(rows []Row) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.text()
	}
	return out
}

func ids(rows []Row) []RowID {
	out := make([]RowID, len(rows))
	for i, r := range rows {
		out[i] = r.ID
	}
	return out
}

func snapshot(l *Log) Snapshot {
	s, cancel := l.Subscribe(func(Op) {})
	cancel()
	return s
}

// client applies ops the way the page does.
type client struct {
	epochs []Epoch
	sealed []Row
	screen []RowID
	rows   map[RowID]Row
	alt    bool
}

func newClient(s Snapshot) *client {
	c := &client{epochs: s.Epochs, sealed: s.Sealed, rows: map[RowID]Row{}, alt: s.Alt}
	for _, r := range s.Screen {
		c.screen = append(c.screen, r.ID)
		c.rows[r.ID] = r
	}
	return c
}

func (c *client) apply(op Op) error {
	switch op.Type {
	case "epoch":
		if n := len(c.epochs); n > 0 && c.epochs[n-1].N == op.Epoch.N {
			c.epochs[n-1] = *op.Epoch
		} else {
			c.epochs = append(c.epochs, *op.Epoch)
		}
	case "frame":
		for _, r := range op.Seal {
			delete(c.rows, r.ID)
			c.sealed = append(c.sealed, r)
		}
		c.screen, c.alt = op.Screen, op.Alt
		for _, r := range op.Rows {
			c.rows[r.ID] = r
		}
		on := map[RowID]bool{}
		for _, id := range op.Screen {
			if _, ok := c.rows[id]; !ok {
				return fmt.Errorf("row %d on screen was never sent", id)
			}
			on[id] = true
		}
		for id := range c.rows {
			if !on[id] {
				delete(c.rows, id)
			}
		}
	default:
		return fmt.Errorf("op type %q", op.Type)
	}
	return nil
}

func (c *client) screenRows() []Row {
	out := []Row{}
	for _, id := range c.screen {
		out = append(out, c.rows[id])
	}
	return out
}

func TestRowOfWireForm(t *testing.T) {
	line := vt.Line{Wrap: true, Spans: []vt.Span{
		{Text: "a", Style: vt.Style{Fg: vt.Color{Kind: vt.ColorPalette, Index: 9}, Bold: true, Italic: true, Underline: vt.UnderlineCurly}},
		// Differs from the span before only in what the wire leaves out.
		{Text: "b", Style: vt.Style{Fg: vt.Color{Kind: vt.ColorPalette, Index: 9}, Bold: true, Italic: true, Underline: vt.UnderlineDouble,
			UnderlineColor: vt.Color{Kind: vt.ColorPalette, Index: 1}, Overline: true}},
		{Text: "c", Style: vt.Style{Bg: vt.Color{Kind: vt.ColorRGB, RGB: vt.RGB{R: 10, G: 11, B: 255}},
			Faint: true, Blink: true, Inverse: true, Invisible: true, Strikethrough: true}},
		{Text: " d"},
	}}
	r := rowOf(line)
	r.ID, r.Epoch = 7, 2
	got, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"id":7,"e":2,"w":true,"s":[{"t":"ab","fg":"p9","a":13},{"t":"c","bg":"#0a0bff","a":242},{"t":" d"}]}`
	if string(got) != want {
		t.Errorf("row = %s\nwant  %s", got, want)
	}
	if r := rowOf(vt.Line{}); r.Spans != nil || r.Wrap {
		t.Errorf("blank row = %+v", r)
	}
}

func TestFrameShiftSendsOnlyNewRows(t *testing.T) {
	l, _ := newLog(t)
	l.Begin(false, "claude-code")
	rec, _ := subscribe(l)

	l.Frame(lines("a", "b", "c", "d"), false)
	first := rec.one(t)
	if got := texts(first.Rows); !reflect.DeepEqual(got, []string{"a", "b", "c", "d"}) {
		t.Fatalf("first frame rows = %q", got)
	}
	id := map[string]RowID{}
	for _, r := range first.Rows {
		id[r.text()] = r.ID
		if r.Epoch != 1 {
			t.Errorf("row %q epoch = %d, want 1", r.text(), r.Epoch)
		}
	}

	// The screen scrolled by one row without a seal.
	l.Frame(lines("b", "c", "d", "e"), false)
	op := rec.one(t)
	if got := texts(op.Rows); !reflect.DeepEqual(got, []string{"e"}) {
		t.Fatalf("shifted frame rows = %q, want only the new row", got)
	}
	if op.Seal != nil || op.Alt {
		t.Errorf("shifted frame = %+v", op)
	}
	e := op.Rows[0].ID
	if want := []RowID{id["b"], id["c"], id["d"], e}; !reflect.DeepEqual(op.Screen, want) || e <= id["d"] {
		t.Errorf("screen = %v, want %v with a new last ID", op.Screen, want)
	}

	// Nothing changed: nothing is sent.
	l.Frame(lines("b", "c", "d", "e"), false)
	if ops := rec.take(); len(ops) != 0 {
		t.Errorf("an unchanged frame sent %+v", ops)
	}

	// A row changed in place: only it is new; blank rows are taken over.
	l.Frame(lines("b", "x", "d", ""), false)
	op = rec.one(t)
	if got := texts(op.Rows); !reflect.DeepEqual(got, []string{"x", ""}) {
		t.Fatalf("changed frame rows = %q", got)
	}
	if op.Screen[0] != id["b"] || op.Screen[2] != id["d"] {
		t.Errorf("screen = %v, want b and d kept", op.Screen)
	}
	l.Frame(lines("x", "d", "", ""), false)
	op = rec.one(t)
	if got := texts(op.Rows); !reflect.DeepEqual(got, []string{""}) {
		t.Errorf("after a shift with blank rows, rows = %q, want one new blank row", got)
	}
}

func TestSealReusesScreenIDs(t *testing.T) {
	l, _ := newLog(t)
	l.Begin(false, "codex")
	rec, _ := subscribe(l)
	l.Frame(lines("a", "b", "c"), false)
	screen := rec.one(t).Rows
	l.OpenEpoch("gui", "c1", "hi")
	rec.take()

	// x was never framed: its row is new, in the current epoch.
	l.Seal(lines("a", "x"))
	l.Frame(lines("b", "c", "y"), false)
	op := rec.one(t)
	if got := texts(op.Seal); !reflect.DeepEqual(got, []string{"a", "x"}) {
		t.Fatalf("seal = %q", got)
	}
	if a := op.Seal[0]; a.ID != screen[0].ID || a.Epoch != 1 {
		t.Errorf("sealed a = %+v, want ID %d epoch 1", a, screen[0].ID)
	}
	if x := op.Seal[1]; x.ID <= screen[2].ID || x.Epoch != 2 {
		t.Errorf("sealed x = %+v, want a new ID in epoch 2", x)
	}
	if want := []RowID{screen[1].ID, screen[2].ID, op.Rows[0].ID}; !reflect.DeepEqual(op.Screen, want) {
		t.Errorf("screen = %v, want %v", op.Screen, want)
	}
	if got := texts(op.Rows); !reflect.DeepEqual(got, []string{"y"}) {
		t.Errorf("rows = %q, want y", got)
	}

	// The cursor moves past a row that changed before it scrolled off.
	l.Frame(lines("p", "q", "r", "s"), false)
	screen = rec.one(t).Rows
	l.Seal(lines("P", "q", "r"))
	l.Frame(lines("s", "", "", ""), false)
	op = rec.one(t)
	if got := []RowID{op.Seal[1].ID, op.Seal[2].ID}; !reflect.DeepEqual(got, []RowID{screen[1].ID, screen[2].ID}) {
		t.Errorf("sealed q, r IDs = %v, want %v", got, []RowID{screen[1].ID, screen[2].ID})
	}
	if op.Screen[0] != screen[3].ID {
		t.Errorf("screen = %v, want s kept as %d", op.Screen, screen[3].ID)
	}

	// A sealed row left the screen: the same text shown again is a new row.
	l.Seal(lines("s"))
	l.Frame(lines("s", "", "", ""), false)
	op = rec.one(t)
	if op.Seal[0].ID != screen[3].ID || op.Screen[0] == screen[3].ID {
		t.Errorf("op = %+v, want s sealed as %d and shown under a new ID", op, screen[3].ID)
	}
}

func TestAltFramesNeverSeal(t *testing.T) {
	l, _ := newLog(t)
	l.Begin(false, "codex")
	rec, _ := subscribe(l)
	l.Frame(lines("a", "b", "c"), false)
	primary := rec.one(t).Rows

	l.Frame(lines("x", "y", "z"), true)
	op := rec.one(t)
	if !op.Alt || op.Seal != nil || len(op.Rows) != 3 {
		t.Fatalf("alt frame = %+v", op)
	}
	l.Frame(lines("y", "z", "w"), true)
	op = rec.one(t)
	if !op.Alt || op.Seal != nil || !reflect.DeepEqual(texts(op.Rows), []string{"w"}) {
		t.Errorf("scrolled alt frame = %+v", op)
	}
	if s := snapshot(l); len(s.Sealed) != 0 || !s.Alt || !reflect.DeepEqual(texts(s.Screen), []string{"y", "z", "w"}) {
		t.Errorf("snapshot on the alternate screen = %+v", s)
	}

	// Back on the primary screen: its rows keep their IDs, and are sent
	// again, since the subscriber dropped them.
	l.Frame(lines("a", "b", "c"), false)
	op = rec.one(t)
	if op.Alt || op.Seal != nil || !reflect.DeepEqual(op.Rows, primary) {
		t.Errorf("primary frame = %+v, want rows %+v", op, primary)
	}
}

func TestEndSealsScreenDownToLastNonBlankRow(t *testing.T) {
	l, _ := newLog(t)
	l.Begin(false, "claude-code")
	rec, _ := subscribe(l)
	l.Frame(lines("a", "", "b", "", ""), false)
	screen := rec.one(t).Rows
	l.Frame(lines("full", "screen"), true)
	rec.take()

	l.End()
	op := rec.one(t)
	if !reflect.DeepEqual(op.Seal, screen[:3]) {
		t.Errorf("seal = %+v, want the primary rows down to b: %+v", op.Seal, screen[:3])
	}
	if b, _ := json.Marshal(op); !strings.Contains(string(b), `"screen":[]`) || op.Alt {
		t.Errorf("end frame = %s, want an empty primary screen", b)
	}
	s := snapshot(l)
	if s.Live || len(s.Screen) != 0 || !reflect.DeepEqual(s.Sealed, screen[:3]) {
		t.Errorf("snapshot after End = %+v", s)
	}
	l.End()
	if ops := rec.take(); len(ops) != 0 {
		t.Errorf("a second End sent %+v", ops)
	}
}

func TestReplayDropsTheReprint(t *testing.T) {
	l, _ := newLog(t)
	l.Begin(false, "claude-code")
	l.Frame(lines("hello", "world", "", "> "), false)
	l.End()
	if got := texts(snapshot(l).Sealed); !reflect.DeepEqual(got, []string{"hello", "world", "", "> "}) {
		t.Fatalf("sealed before the resume = %q", got)
	}

	// The reprint of the history is dropped, its blank row too; the new row
	// after it is kept each time it is shown.
	l.Begin(true, "claude-code")
	rec, _ := subscribe(l)
	l.Frame(lines("hello", "world", "", "new"), false)
	rec.take()
	l.Seal(lines("hello", "world", "  ", "new", "new"))
	l.Frame(lines("> ", "", "", ""), false)
	op := rec.one(t)
	if got := texts(op.Seal); !reflect.DeepEqual(got, []string{"new", "new"}) {
		t.Errorf("replayed seal = %q, want the new row twice", got)
	}
	if c := newClient(snapshot(l)); len(c.screen) != 4 {
		t.Errorf("screen = %v", c.screen)
	}

	// The replay window closes once the agent works: a row that was never on
	// screen seals as it is, and so does the blank row that came on screen in
	// the window, as the history has no blank row left to align it with.
	l.Working()
	l.Seal(lines("hello", ""))
	l.Frame(lines("", "", "", ""), false)
	want := []string{"hello", "world", "", "> ", "new", "new", "hello", ""}
	if got := texts(snapshot(l).Sealed); !reflect.DeepEqual(got, want) {
		t.Errorf("sealed after Working = %q, want %q", got, want)
	}

	// Erasing the scrollback opens it again, for a reprint from the first row
	// of the history on.
	l.EraseScrollback()
	l.Seal(lines("world", "", "again"))
	l.Frame(lines("x", "", "", ""), false)
	want = append(want, "again")
	if got := texts(snapshot(l).Sealed); !reflect.DeepEqual(got, want) {
		t.Errorf("sealed after EraseScrollback = %q, want %q", got, want)
	}

	// A fresh start does not replay.
	l.End()
	l.Begin(false, "claude-code")
	l.Seal(lines("world"))
	l.Frame(lines(""), false)
	if got := texts(snapshot(l).Sealed); got[len(got)-1] != "world" {
		t.Errorf("sealed after a fresh Begin = %q", got)
	}
}

func TestReplayedRowsDropWhenTheySealLater(t *testing.T) {
	l, _ := newLog(t)
	l.Begin(false, "codex")
	l.Frame(lines("question", "answer", "> "), false)
	l.End()

	// The resumed agent reprints the conversation, and the last screenful of
	// the reprint is still on screen when the next turn starts and pushes it
	// off.
	l.Begin(true, "codex")
	l.Frame(lines("question", "answer", "> "), false)
	l.Working()
	l.Frame(lines("question", "answer", "> again"), false)
	l.Seal(lines("question", "answer", "> again"))
	l.Frame(lines("reply", "", ""), false)
	want := []string{"question", "answer", "> ", "> again"}
	if got := texts(snapshot(l).Sealed); !reflect.DeepEqual(got, want) {
		t.Errorf("sealed = %q, want %q", got, want)
	}
}

func TestJournalRoundTrip(t *testing.T) {
	l, path := newLog(t)
	l.Begin(false, "claude-code · opus · high")
	l.Frame(lines("a", "b", "", ""), false)
	l.OpenEpoch("gui", "c1", "hello")
	l.Working()
	l.Seal(lines("a"))
	l.Frame(lines("b", "c", "", ""), false)
	l.End()
	before := snapshot(l)
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	if got := texts(before.Sealed); !reflect.DeepEqual(got, []string{"a", "b", "c"}) {
		t.Fatalf("sealed = %q", got)
	}

	l = openLog(t, path)
	defer l.Close()
	after := snapshot(l)
	if !reflect.DeepEqual(after.Sealed, before.Sealed) {
		t.Errorf("reopened sealed = %+v\nwant %+v", after.Sealed, before.Sealed)
	}
	if !reflect.DeepEqual(after.Epochs, before.Epochs) || len(after.Epochs) != 2 || !after.Epochs[1].Turn {
		t.Errorf("reopened epochs = %+v\nwant %+v", after.Epochs, before.Epochs)
	}
	if after.Live || len(after.Screen) != 0 {
		t.Errorf("reopened snapshot = %+v", after)
	}

	// Epoch numbers and IDs continue.
	rec, _ := subscribe(l)
	l.Begin(true, "claude-code · opus · high")
	if e := rec.one(t).Epoch; e.N != 3 || e.Origin != "resume" {
		t.Errorf("epoch after reopen = %+v", e)
	}
	l.Frame(lines("z"), false)
	maxID := max(before.Sealed[0].ID, before.Sealed[1].ID, before.Sealed[2].ID)
	if r := rec.one(t).Rows[0]; r.ID != maxID+1 || r.Epoch != 3 {
		t.Errorf("row after reopen = %+v, want ID %d in epoch 3", r, maxID+1)
	}
}

func TestJournalTornLastLine(t *testing.T) {
	l, path := newLog(t)
	l.Begin(false, "codex")
	l.Seal(lines("a", "b"))
	l.Close()
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString(`{"row":{"id":9,"e":1,"s":[{"t":"cut sh`)
	f.Close()

	l = openLog(t, path)
	if got := texts(snapshot(l).Sealed); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Fatalf("sealed with a torn last line = %q", got)
	}
	l.Seal(lines("c"))
	l.Close()
	l = openLog(t, path)
	defer l.Close()
	if got := texts(snapshot(l).Sealed); !reflect.DeepEqual(got, []string{"a", "b", "c"}) {
		t.Errorf("sealed after appending past a torn line = %q", got)
	}

	// A complete line that does not parse is not a torn line.
	bad := filepath.Join(t.TempDir(), "bad.jsonl")
	os.WriteFile(bad, []byte("{\"row\":\n{\"epoch\":{\"n\":1}}\n"), 0o600)
	if _, err := Open(bad); err == nil {
		t.Error("Open of a journal with a bad line succeeded")
	}
}

func TestPage(t *testing.T) {
	l, _ := newLog(t)
	l.Begin(false, "codex")
	var sealed []string
	for i := range 3005 {
		sealed = append(sealed, fmt.Sprintf("row %d", i))
	}
	l.Seal(lines(sealed...))
	l.Frame(lines(""), false)

	s := snapshot(l)
	if len(s.Sealed) != 3000 || !s.More || s.Sealed[0].text() != "row 5" {
		t.Fatalf("snapshot holds %d rows from %q, more %v", len(s.Sealed), s.Sealed[0].text(), s.More)
	}
	if got := texts(l.Page(s.Sealed[0].ID, 100)); !reflect.DeepEqual(got, sealed[:5]) {
		t.Errorf("page before the snapshot = %q", got)
	}
	if got := l.Page(s.Sealed[2999].ID, 2500); len(got) != 2000 || got[1999].text() != "row 3003" {
		t.Errorf("a capped page holds %d rows", len(got))
	}
	if got := texts(l.Page(s.Sealed[10].ID, 3)); !reflect.DeepEqual(got, sealed[12:15]) {
		t.Errorf("page = %q, want %q", got, sealed[12:15])
	}
	first := l.Page(s.Sealed[0].ID, 100)[0].ID
	for _, before := range []RowID{first, 0, 1 << 40} {
		if got := l.Page(before, 10); got == nil || len(got) != 0 {
			t.Errorf("Page(%d) = %v, want none", before, got)
		}
	}

	// A row lower on the screen can have a newer ID than the row above it;
	// pages follow the order rows were sealed in.
	l.Frame(lines("p", "q"), false)
	l.Frame(lines("P", "q"), false)
	l.Seal(lines("P", "q", "r"))
	l.Frame(lines(""), false)
	all := snapshot(l).Sealed
	p, q, r := all[len(all)-3], all[len(all)-2], all[len(all)-1]
	if p.ID <= q.ID {
		t.Fatalf("IDs P %d, q %d: want P newer", p.ID, q.ID)
	}
	if got := texts(l.Page(r.ID, 2)); !reflect.DeepEqual(got, []string{"P", "q"}) {
		t.Errorf("page before r = %q, want P, q", got)
	}
}

func TestEpochs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now().UTC()
		l, _ := newLog(t)
		rec, _ := subscribe(l)
		l.Begin(false, "claude-code · opus")
		l.Frame(lines("a"), false)
		time.Sleep(time.Minute)
		l.OpenEpoch("gui", "c1", "fix the build")
		l.Working()
		l.Working()
		l.OpenEpoch("terminal", "", "")
		l.Begin(true, "claude-code · opus")

		var got []Epoch
		for _, op := range rec.take() {
			if op.Type == "epoch" {
				got = append(got, *op.Epoch)
			}
		}
		later := start.Add(time.Minute)
		want := []Epoch{
			{N: 1, Origin: "start", Text: "claude-code · opus", At: start},
			{N: 2, Origin: "gui", CommandID: "c1", Text: "fix the build", At: later},
			{N: 2, Origin: "gui", CommandID: "c1", Text: "fix the build", At: later, Turn: true},
			{N: 3, Origin: "terminal", At: later},
			{N: 4, Origin: "resume", Text: "claude-code · opus", At: later},
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("epoch ops = %+v\nwant %+v", got, want)
		}
		if s := snapshot(l); len(s.Epochs) != 4 || !s.Epochs[1].Turn || !s.Live {
			t.Errorf("snapshot = %+v", s)
		}
	})
}

// TestSnapshotBetweenSealAndFrame takes a snapshot after a seal and before
// the frame that sends it: the sealed row is not in the snapshot yet, so the
// frame does not send it twice.
func TestSnapshotBetweenSealAndFrame(t *testing.T) {
	l, _ := newLog(t)
	l.Begin(false, "codex")
	l.Frame(lines("a", "b"), false)
	l.Seal(lines("a"))
	rec, s := subscribe(l)
	if len(s.Sealed) != 0 || len(s.Screen) != 2 {
		t.Fatalf("snapshot = %+v, want a still on screen", s)
	}
	l.Frame(lines("b", "c"), false)
	c := newClient(s)
	if err := c.apply(rec.one(t)); err != nil {
		t.Fatal(err)
	}
	final := snapshot(l)
	if !reflect.DeepEqual(c.sealed, final.Sealed) || !reflect.DeepEqual(c.screenRows(), final.Screen) {
		t.Errorf("client sealed %+v, screen %+v; want %+v, %+v", c.sealed, c.screenRows(), final.Sealed, final.Screen)
	}
}

// TestSubscribeAtomic subscribes while a writer frames and seals: every
// subscriber that applies its snapshot and then its ops ends where a fresh
// snapshot is.
func TestSubscribeAtomic(t *testing.T) {
	l, _ := newLog(t)
	l.Begin(false, "claude-code")
	const steps, subscribers = 400, 16

	var wg sync.WaitGroup
	recs := make([]*recorder, subscribers)
	snaps := make([]Snapshot, subscribers)
	// Subscriber i subscribes once the writer passed step i*steps/subscribers.
	marks := make([]chan struct{}, subscribers)
	for i := range subscribers {
		marks[i] = make(chan struct{})
		wg.Go(func() {
			<-marks[i]
			recs[i], snaps[i] = subscribe(l)
		})
	}
	wg.Go(func() {
		for i := range steps {
			if i%(steps/subscribers) == 0 {
				close(marks[i/(steps/subscribers)])
			}
			switch {
			case i%50 == 0:
				l.OpenEpoch("gui", fmt.Sprint(i), "message")
			case i%50 == 10:
				l.Working()
			}
			screen := make([]string, 6)
			for y := range screen {
				screen[y] = fmt.Sprintf("line %d", i+y)
			}
			screen[5] = fmt.Sprintf("status %d", i%7)
			if i%3 == 0 {
				l.Seal(lines(fmt.Sprintf("line %d", i-1)))
			}
			l.Frame(lines(screen...), i%97 == 50)
		}
		l.End()
	})
	wg.Wait()

	final := snapshot(l)
	for i, rec := range recs {
		c := newClient(snaps[i])
		for _, op := range rec.take() {
			if err := c.apply(op); err != nil {
				t.Fatalf("subscriber %d: %v", i, err)
			}
		}
		if !reflect.DeepEqual(c.sealed, final.Sealed) {
			t.Errorf("subscriber %d sealed %d rows, want %d", i, len(c.sealed), len(final.Sealed))
		}
		if !reflect.DeepEqual(c.screenRows(), final.Screen) || c.alt != final.Alt {
			t.Errorf("subscriber %d screen = %+v, want %+v", i, c.screenRows(), final.Screen)
		}
		if !reflect.DeepEqual(c.epochs, final.Epochs) {
			t.Errorf("subscriber %d epochs = %+v, want %+v", i, c.epochs, final.Epochs)
		}
	}
	if len(final.Sealed) == 0 || len(final.Epochs) != 1+steps/50 {
		t.Errorf("final snapshot holds %d sealed rows and %d epochs", len(final.Sealed), len(final.Epochs))
	}
	seen := map[RowID]bool{}
	for _, r := range final.Sealed {
		if seen[r.ID] {
			t.Errorf("row ID %d sealed twice", r.ID)
		}
		seen[r.ID] = true
	}
}
