package session

import (
	"bufio"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/ChrAlpha/tuidoc/internal/arbiter"
	"github.com/ChrAlpha/tuidoc/internal/termlog"
	"github.com/ChrAlpha/tuidoc/internal/vt"
)

// The rows a program prints reach the row log: subscribers get frames with
// them, and the rows that scroll off the top are sealed. The run opens an
// epoch labelled with the preset; a delivery opens a gui
// epoch, which a working report marks; an Enter typed at the prompt opens a
// terminal epoch, while the program works or shows the alternate screen not.
func TestRowLog(t *testing.T) {
	hs := newHarness(t)
	id := sid("rowlog")
	f := hs.start(id, "codex")
	sub := hs.subscribe(id)
	if es := sub.snap.Epochs; !sub.snap.Live || len(es) != 1 || es[0].N != 1 || es[0].Origin != "start" || es[0].Text != "codex" {
		t.Errorf("snapshot live %v, epochs %+v; want live, one start epoch with the run's label", sub.snap.Live, es)
	}

	m := sub.mark()
	f.out(numbered(50))
	sub.await(m, "line 01 sealed", func(op termlog.Op) bool { return op.Type == "frame" && hasText(op.Seal, "line 01") })
	sub.await(m, "line 50 on screen", func(op termlog.Op) bool { return op.Type == "frame" && hasText(op.Rows, "line 50") })

	hs.ready(id, f)
	m = sub.mark()
	hs.send(id, "c1", "hello")
	gui := sub.await(m, "a gui epoch", func(op termlog.Op) bool { return op.Type == "epoch" && op.Epoch.Origin == "gui" }).Epoch
	if *gui != (termlog.Epoch{N: 2, Origin: "gui", CommandID: "c1", Text: "hello", At: gui.At}) {
		t.Errorf("gui epoch %+v, want N 2, c1, hello, no turn", *gui)
	}
	f.report("state=working")
	sub.await(m, "the gui epoch's turn", func(op termlog.Op) bool { return op.Type == "epoch" && op.Epoch.N == 2 && op.Epoch.Turn })

	keys := func(s string) {
		t.Helper()
		if err := hs.h.TerminalKeys(id, []byte(s)); err != nil {
			t.Fatal(err)
		}
	}
	keys("x\r") // the program works
	m2 := hs.mark()
	f.report("state=idle")
	hs.awaitState(m2, id, arbiter.StateIdle)
	keys("ls\r")
	f.out("\x1b[?1049h")
	sub.await(m, "an alternate-screen frame", func(op termlog.Op) bool { return op.Type == "frame" && op.Alt })
	keys("\x1b[13u")
	n := sub.mark()
	f.out("\x1b[?1049l")
	sub.await(n, "a primary-screen frame", func(op termlog.Op) bool { return op.Type == "frame" && !op.Alt })
	keys("\x1b[13u")
	var terminal []int
	for _, op := range sub.since(m) {
		if op.Type == "epoch" && op.Epoch.Origin == "terminal" {
			terminal = append(terminal, op.Epoch.N)
		}
	}
	if !slices.Equal(terminal, []int{3, 4}) {
		t.Errorf("terminal epochs %v, want 3 at the prompt and 4 back from the alternate screen", terminal)
	}
}

// The journal outlives the Host: a new Host's snapshot of a recorded session
// without a run holds what the run sealed, the screen it ended on too, and a
// later run continues its epochs. LogPage pages back through the sealed rows;
// an unknown session has no log.
func TestRowLogAcrossRestart(t *testing.T) {
	hs := newHarness(t)
	id := sid("rowlog-restart")
	f := hs.start(id, "claude")
	f.out(numbered(30))
	hs.ready(id, f) // the output before the report has been read
	hs.terminate(id)
	hs.close()
	hs.open()

	snap, cancel, err := hs.h.SubscribeLog(id, func(termlog.Op) {})
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	want := strings.Split(strings.TrimSuffix(numbered(30), "\r\n"), "\r\n")
	if got := texts(snap.Sealed); snap.Live || snap.More || !slices.Equal(got, want) || len(snap.Screen) != 0 {
		t.Errorf("snapshot live %v, more %v, screen %d rows, sealed %q; want lines 01 to 30 sealed", snap.Live, snap.More, len(snap.Screen), got)
	}
	if es := snap.Epochs; len(es) != 1 || es[0].Origin != "start" || es[0].Text != "claude" {
		t.Errorf("epochs %+v, want the start", es)
	}
	if page, err := hs.h.LogPage(id, snap.Sealed[10].ID, 3); err != nil || !slices.Equal(texts(page), want[7:10]) {
		t.Errorf("LogPage = %q, %v; want %q", texts(page), err, want[7:10])
	}
	other := sid("rowlog-none")
	if _, _, err := hs.h.SubscribeLog(other, func(termlog.Op) {}); !errors.Is(err, ErrUnknownSession) {
		t.Errorf("SubscribeLog of an unknown session: %v", err)
	}
	if _, err := hs.h.LogPage(other, 1, 1); !errors.Is(err, ErrUnknownSession) {
		t.Errorf("LogPage of an unknown session: %v", err)
	}

	hs.start(id, "claude")
	sub := hs.subscribe(id)
	if es := sub.snap.Epochs; !sub.snap.Live || len(es) != 2 || es[1].N != 2 || es[1].Origin != "start" || len(sub.snap.Sealed) != 30 {
		t.Errorf("after a new start: live %v, epochs %+v, %d sealed rows", sub.snap.Live, es, len(sub.snap.Sealed))
	}
}

// A run frames at most every frameEvery, and while synchronized output holds
// the screen back it waits for the update to end, up to syncWait.
func TestFrames(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := testRun(t, 20, 4)
		type frame struct {
			at   time.Duration
			text string
		}
		var mu sync.Mutex
		var frames []frame
		start := time.Now()
		_, cancel := r.log.Subscribe(func(op termlog.Op) {
			if op.Type == "frame" && len(op.Rows) > 0 {
				mu.Lock()
				defer mu.Unlock()
				frames = append(frames, frame{time.Since(start), texts(op.Rows)[0]})
			}
		})
		defer cancel()
		check := func(want ...frame) {
			t.Helper()
			synctest.Wait()
			mu.Lock()
			defer mu.Unlock()
			if !slices.Equal(frames, want) {
				t.Fatalf("frames %v, want %v", frames, want)
			}
		}
		go r.frames()
		feed := func(s string) {
			r.feed([]byte(s))
			synctest.Wait()
		}

		feed("a")
		time.Sleep(10 * time.Millisecond)
		feed("b")
		check(frame{0, "a"})
		time.Sleep(30 * time.Millisecond)
		check(frame{0, "a"}, frame{33 * time.Millisecond, "ab"})

		time.Sleep(100 * time.Millisecond) // 140 ms
		feed("\x1b[?2026hc")
		time.Sleep(52 * time.Millisecond)
		feed("\x1b[?2026l")
		time.Sleep(3 * time.Millisecond) // the next poll
		synced := frame{195 * time.Millisecond, "abc"}
		check(frame{0, "a"}, frame{33 * time.Millisecond, "ab"}, synced)

		time.Sleep(105 * time.Millisecond) // 300 ms
		feed("\x1b[?2026hd")
		time.Sleep(syncWait)

		forced := frame{400 * time.Millisecond, "abcd"}
		check(frame{0, "a"}, frame{33 * time.Millisecond, "ab"}, synced, forced)

		feed("e") // still synchronized: due at 433 ms
		time.Sleep(time.Second)
		late := frame{533 * time.Millisecond, "abcde"}
		check(frame{0, "a"}, frame{33 * time.Millisecond, "ab"}, synced, forced, late)

		// The pump's last chunk, and the pump returns.
		r.feed([]byte("\x1b[?2026lf"))
		close(r.pumped)
		<-r.framed
		check(frame{0, "a"}, frame{33 * time.Millisecond, "ab"}, synced, forced, late, frame{1400 * time.Millisecond, "abcdef"})
	})
}

// The rows a frame hands the log after an erased scrollback are in the
// replay window, and those before it are not: a program that erases its
// scrollback and reprints it within one frame seals each row once.
func TestFrameEraseScrollback(t *testing.T) {
	r := testRun(t, 10, 3)
	r.feed([]byte("1\r\n2\r\n3\r\n\x1b[2J\x1b[3J\x1b[H1\r\n2\r\n3\r\n4\r\n5\r\n"))
	r.frame(true)
	snap, cancel := r.log.Subscribe(func(termlog.Op) {})
	cancel()
	if got := texts(snap.Sealed); !slices.Equal(got, []string{"1", "2", "3"}) {
		t.Errorf("sealed %q, want 1 2 3: the row sealed before the erase, then only the reprinted rows not sealed yet", got)
	}
}

// TestInlineTracesThroughTermlog replays the agents' inline traces through a
// run's frame goroutine on trace time: the sealed rows and the screen hold
// each row of the answer once, and no row ID twice.
func TestInlineTracesThroughTermlog(t *testing.T) {
	for _, name := range []string{"claude-code-2.1.340-inline", "codex-0.175.0-inline"} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				r := testRun(t, 120, 40)
				go r.frames()
				replayTrace(t, "../../testdata/traces/"+name+".trace.gz", "redraw", func(delay time.Duration, out []byte) {
					time.Sleep(delay)
					r.feed(out)
					synctest.Wait()
				})
				close(r.pumped)
				<-r.framed
				snap, cancel := r.log.Subscribe(func(termlog.Op) {})
				cancel()
				if snap.More {
					t.Fatal("more sealed rows than a snapshot holds")
				}
				rows := append(snap.Sealed, snap.Screen...)
				ids := map[termlog.RowID]bool{}
				var all strings.Builder
				for _, row := range rows {
					if ids[row.ID] {
						t.Errorf("row ID %d twice", row.ID)
					}
					ids[row.ID] = true
					all.WriteString(text(row))
					if !row.Wrap {
						all.WriteByte('\n')
					}
				}
				once := []string{"Print the numbered lines, then walk me through the result in detail", "All parts check out"}
				for i := 1; i <= 60; i++ {
					once = append(once, fmt.Sprintf("Part %02d: lines", i))
				}
				for _, s := range once {
					if n := strings.Count(all.String(), s); n != 1 {
						t.Errorf("%q %d times", s, n)
					}
				}
			})
		})
	}
}

// testLog returns a row log in a temporary directory with a run begun.
func testLog(t *testing.T) *termlog.Log {
	t.Helper()
	l, err := termlog.Open(filepath.Join(t.TempDir(), "log.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	l.Begin(false, "test")
	return l
}

// testRun is a run without a program, for the frame logic alone: its output
// goes in through feed.
func testRun(t *testing.T, cols, rows int) *run {
	t.Helper()
	r := &run{log: testLog(t), dirty: make(chan struct{}, 1), pumped: make(chan struct{}), framed: make(chan struct{})}
	var err error
	if r.vt, err = vt.New(vt.Options{Size: vt.Size{Cols: cols, Rows: rows}, Events: r.events()}); err != nil {
		t.Fatal(err)
	}
	return r
}

// replayTrace hands out the output records of a recorded PTY trace
// (a gzip stream of the magic, then records: a kind, microseconds since the
// record before, and an output, a size or a phase), each with the time since
// the output before, up to the start of a phase.
func replayTrace(t *testing.T, path, phase string, out func(time.Duration, []byte)) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	br := bufio.NewReader(gz)
	magic := make([]byte, 8)
	if _, err := io.ReadFull(br, magic); err != nil || string(magic) != "BMTRACE\x01" {
		t.Fatalf("%s: no trace header", path)
	}
	read := func() uint64 {
		n, err := binary.ReadUvarint(br)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		return n
	}
	bytes := func() []byte {
		b := make([]byte, read())
		if _, err := io.ReadFull(br, b); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		return b
	}
	var delay time.Duration
	for {
		kind, err := br.ReadByte()
		if err != nil {
			t.Fatalf("%s: no phase %q: %v", path, phase, err)
		}
		delay += time.Duration(read()) * time.Microsecond
		switch kind {
		case 1:
			out(delay, bytes())
			delay = 0
		case 3:
			if string(bytes()) == phase {
				return
			}
		default: // a resize: sessions keep their size
			t.Fatalf("%s: record kind %d", path, kind)
		}
	}
}

// logSub records the ops of a session's row log after its snapshot.
type logSub struct {
	t    *testing.T
	snap termlog.Snapshot

	mu  sync.Mutex
	ops []termlog.Op
}

func (hs *harness) subscribe(id ID) *logSub {
	hs.t.Helper()
	s := &logSub{t: hs.t}
	snap, cancel, err := hs.h.SubscribeLog(id, func(op termlog.Op) {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.ops = append(s.ops, op)
	})
	if err != nil {
		hs.t.Fatal(err)
	}
	hs.t.Cleanup(cancel)
	s.snap = snap
	return s
}

// mark returns the number of ops so far, for since and await.
func (s *logSub) mark() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.ops)
}

func (s *logSub) since(from int) []termlog.Op {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.ops[from:])
}

// await waits for an op from index from on that match accepts.
func (s *logSub) await(from int, what string, match func(termlog.Op) bool) termlog.Op {
	s.t.Helper()
	for deadline := time.Now().Add(waitLimit); ; time.Sleep(5 * time.Millisecond) {
		for _, op := range s.since(from) {
			if match(op) {
				return op
			}
		}
		if time.Now().After(deadline) {
			s.t.Fatalf("timed out waiting for %s; ops: %+v", what, s.since(from))
		}
	}
}

// numbered returns n lines "line NN" with CR LF after each.
func numbered(n int) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "line %02d\r\n", i)
	}
	return b.String()
}

func text(r termlog.Row) string {
	var b strings.Builder
	for _, s := range r.Spans {
		b.WriteString(s.T)
	}
	return b.String()
}

func texts(rows []termlog.Row) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = text(r)
	}
	return out
}

func hasText(rows []termlog.Row, s string) bool {
	return slices.ContainsFunc(rows, func(r termlog.Row) bool { return text(r) == s })
}
