package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ChrAlpha/tuidoc/internal/session"
	"github.com/ChrAlpha/tuidoc/internal/termlog"
	"github.com/ChrAlpha/tuidoc/internal/tuipreset"
)

// waitLimit bounds every wait of these tests.
const waitLimit = 20 * time.Second

// harness runs the console's routes over a Host of a fresh state directory,
// records every event the Host emits and takes the control connections of
// the fake agents it starts.
type harness struct {
	t     *testing.T
	base  string
	work  string // the programs' cwd and the page's
	fakes chan *fake
	c     *console
	srv   *httptest.Server // nil while closed

	mu  sync.Mutex
	raw []session.Event // what the Hosts emitted, before the console's sink
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	base, err := os.MkdirTemp("", "u7") // short: socket paths have a length limit
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(base) })
	hs := &harness{t: t, base: base, work: filepath.Join(base, "work"), fakes: make(chan *fake, 4)}
	if err := os.Mkdir(hs.work, 0o700); err != nil {
		t.Fatal(err)
	}
	ctl, err := net.Listen("unix", filepath.Join(base, "ctl.sock"))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(fakeEnv, ctl.Addr().String())
	go hs.accept(ctl)
	hs.serve()
	t.Cleanup(func() {
		hs.close()
		ctl.Close()
	})
	return hs
}

// serve runs a console over a Host of the harness's state directory, as
// serveConsole wires them, with the Host's events recorded on the way.
func (hs *harness) serve() {
	hs.t.Helper()
	dir := filepath.Join(hs.base, "state")
	c, err := newConsole(dir, hs.work)
	if err != nil {
		hs.t.Fatal(err)
	}
	host, err := session.New(session.Config{
		StateDir: dir,
		Sink: func(e session.Event) {
			hs.mu.Lock()
			hs.raw = append(hs.raw, e)
			hs.mu.Unlock()
			c.sink(e)
		},
	})
	if err != nil {
		hs.t.Fatal(err)
	}
	c.host = host
	hs.c, hs.srv = c, httptest.NewServer(guard(c.routes()))
}

// close stops the console's server and closes its Host, as the end of serve
// does.
func (hs *harness) close() {
	if hs.srv == nil {
		return
	}
	hs.srv.CloseClientConnections()
	hs.srv.Close()
	hs.srv = nil
	if err := hs.c.host.Close(); err != nil {
		hs.t.Errorf("Host.Close: %v", err)
	}
}

// sid returns a session ID no other process on this host uses, since the tag
// sweep kills by it.
func sid(name string) string { return "c" + strconv.Itoa(os.Getpid()) + "-" + name }

func (hs *harness) accept(ctl net.Listener) {
	for {
		c, err := ctl.Accept()
		if err != nil {
			return
		}
		go func() {
			dec := json.NewDecoder(c)
			f := &fake{enc: json.NewEncoder(c), replies: make(chan fakeMsg, 16)}
			if dec.Decode(&f.hello) != nil {
				c.Close()
				return
			}
			hs.fakes <- f
			for {
				var m fakeMsg
				if dec.Decode(&m) != nil {
					c.Close()
					return
				}
				if m.Type == "stdin" {
					f.mu.Lock()
					f.in = append(f.in, m.Data...)
					f.mu.Unlock()
					continue
				}
				f.replies <- m
			}
		}()
	}
}

// do sends a request to the console and returns its status and body.
func (hs *harness) do(method, path string, body any) (int, string) {
	hs.t.Helper()
	b, _ := json.Marshal(body)
	req, err := http.NewRequest(method, hs.srv.URL+path, bytes.NewReader(b))
	if err != nil {
		hs.t.Fatal(err)
	}
	resp, err := (&http.Client{Timeout: waitLimit}).Do(req)
	if err != nil {
		hs.t.Fatal(err)
	}
	defer resp.Body.Close()
	out, err := io.ReadAll(resp.Body)
	if err != nil {
		hs.t.Fatalf("%s %s: %v", method, path, err)
	}
	return resp.StatusCode, string(out)
}

// must sends a request that must answer with status want.
func (hs *harness) must(want int, method, path string, body any) string {
	hs.t.Helper()
	code, out := hs.do(method, path, body)
	if code != want {
		hs.t.Fatalf("%s %s: %d %q, want %d", method, path, code, out, want)
	}
	return out
}

// start starts session id with the claude preset through the console and
// returns its fake agent.
func (hs *harness) start(id string) *fake {
	hs.t.Helper()
	hs.startAs(map[string]string{"session": id, "preset": "claude", "cwd": hs.work})
	return hs.fake()
}

// startAs starts a session as req describes and returns its ID.
func (hs *harness) startAs(req map[string]string) string {
	hs.t.Helper()
	var r struct{ Session string }
	if err := json.Unmarshal([]byte(hs.must(http.StatusOK, "POST", "/api/sessions", req)), &r); err != nil {
		hs.t.Fatal(err)
	}
	return r.Session
}

// fake returns the next fake agent that connects.
func (hs *harness) fake() *fake {
	hs.t.Helper()
	select {
	case f := <-hs.fakes:
		f.t = hs.t
		return f
	case <-time.After(waitLimit):
		hs.t.Fatal("no fake agent connected")
		return nil
	}
}

// ready makes f's program enable bracketed paste and report idle, and waits
// for ready.
func (hs *harness) ready(id string, f *fake) {
	hs.t.Helper()
	m := hs.mark()
	f.out("\x1b[?2004h")
	f.report("state=idle")
	hs.await(m, id, "ready", func(e session.Event) bool { return e.Kind == session.EvReady })
}

func (hs *harness) input(id, commandID, text string) {
	hs.t.Helper()
	hs.must(http.StatusAccepted, "POST", "/api/sessions/"+id+"/input", message{commandID, text})
}

func (hs *harness) stop(id string) (sent bool) {
	hs.t.Helper()
	var r struct{ Sent bool }
	if err := json.Unmarshal([]byte(hs.must(http.StatusOK, "POST", "/api/sessions/"+id+"/stop", nil)), &r); err != nil {
		hs.t.Fatal(err)
	}
	return r.Sent
}

type listed struct {
	Session string    `json:"session"`
	Title   string    `json:"title"`
	Preset  string    `json:"preset"`
	Cwd     string    `json:"cwd"`
	Running bool      `json:"running"`
	Ready   bool      `json:"ready"`
	State   string    `json:"state"`
	Pending []message `json:"pending"`
	Created time.Time `json:"created"`
	Updated time.Time `json:"updated"`
}

// list returns GET /api/sessions.
func (hs *harness) list() []listed {
	hs.t.Helper()
	var list []listed
	if err := json.Unmarshal([]byte(hs.must(http.StatusOK, "GET", "/api/sessions", nil)), &list); err != nil {
		hs.t.Fatal(err)
	}
	return list
}

// listed returns session id as GET /api/sessions lists it.
func (hs *harness) listed(id string) listed {
	hs.t.Helper()
	list := hs.list()
	for _, s := range list {
		if s.Session == id {
			return s
		}
	}
	hs.t.Fatalf("session %s not listed in %+v", id, list)
	return listed{}
}

// pending returns the texts of session id's queued inputs.
func (hs *harness) pending(id string) []string {
	hs.t.Helper()
	var texts []string
	for _, m := range hs.listed(id).Pending {
		texts = append(texts, m.Text)
	}
	return texts
}

// mark returns the number of Host events so far, for await and none.
func (hs *harness) mark() int {
	hs.mu.Lock()
	defer hs.mu.Unlock()
	return len(hs.raw)
}

func (hs *harness) since(from int, id string) []session.Event {
	hs.mu.Lock()
	defer hs.mu.Unlock()
	var es []session.Event
	for _, e := range hs.raw[from:] {
		if string(e.Session) == id {
			es = append(es, e)
		}
	}
	return es
}

// await waits for a Host event of session id from index from on that match
// accepts.
func (hs *harness) await(from int, id, what string, match func(session.Event) bool) session.Event {
	hs.t.Helper()
	for deadline := time.Now().Add(waitLimit); ; time.Sleep(5 * time.Millisecond) {
		for _, e := range hs.since(from, id) {
			if match(e) {
				return e
			}
		}
		if time.Now().After(deadline) {
			hs.t.Fatalf("timed out waiting for %s", what)
		}
	}
}

func (hs *harness) awaitInput(from int, id, commandID, phase string) {
	hs.t.Helper()
	hs.await(from, id, "input "+commandID+" "+phase, func(e session.Event) bool {
		return e.Kind == session.EvInput && e.CommandID == commandID && e.Phase == phase
	})
}

func (hs *harness) awaitState(from int, id, state string) {
	hs.t.Helper()
	hs.await(from, id, "status "+state, func(e session.Event) bool {
		return e.Kind == session.EvStatus && e.State.String() == state
	})
}

// fake is the test's side of one fake agent.
type fake struct {
	t       *testing.T
	hello   fakeMsg
	replies chan fakeMsg

	wmu sync.Mutex
	enc *json.Encoder

	mu sync.Mutex
	in []byte // what the fake read from its terminal
}

func (f *fake) do(op fakeOp) {
	f.t.Helper()
	f.wmu.Lock()
	defer f.wmu.Unlock()
	if err := f.enc.Encode(op); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fake) reply(typ string) fakeMsg {
	f.t.Helper()
	select {
	case m := <-f.replies:
		if m.Type != typ || m.Err != "" {
			f.t.Fatalf("fake answered %+v, want %s", m, typ)
		}
		return m
	case <-time.After(waitLimit):
		f.t.Fatalf("fake did not answer %s", typ)
		return fakeMsg{}
	}
}

// out makes the fake's program write s to its terminal.
func (f *fake) out(s string) { f.t.Helper(); f.do(fakeOp{Op: "write", Data: []byte(s)}) }

// report makes the program report OSC 7501 fields, as Claude Code does.
func (f *fake) report(fields string) { f.t.Helper(); f.out("\x1b]7501;" + fields + ":app=fake\x07") }

// winsize returns the size of the program's terminal as ROWSxCOLS.
func (f *fake) winsize() string {
	f.t.Helper()
	f.do(fakeOp{Op: "winsize"})
	return string(f.reply("winsize").Data)
}

func (f *fake) stdin() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return string(f.in)
}

// awaitStdin waits until what the program read contains s.
func (f *fake) awaitStdin(s string) {
	f.t.Helper()
	for deadline := time.Now().Add(waitLimit); !strings.Contains(f.stdin(), s); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			f.t.Fatalf("program read %q, never %q", f.stdin(), s)
		}
	}
}

// stream is a server-sent event stream.
type stream struct {
	t      *testing.T
	events chan sse
}

type sse struct{ name, data string }

func (hs *harness) stream(path string) *stream {
	hs.t.Helper()
	resp, err := http.Get(hs.srv.URL + path)
	if err != nil {
		hs.t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		hs.t.Fatalf("GET %s: %d %q", path, resp.StatusCode, b)
	}
	hs.t.Cleanup(func() { resp.Body.Close() })
	s := &stream{t: hs.t, events: make(chan sse, 4096)}
	go func() {
		defer close(s.events)
		r := bufio.NewReader(resp.Body)
		var ev sse
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			switch line = strings.TrimSuffix(line, "\n"); {
			case line == "":
				s.events <- ev
				ev = sse{}
			case strings.HasPrefix(line, "event: "):
				ev.name = line[len("event: "):]
			case strings.HasPrefix(line, "data: "):
				ev.data = line[len("data: "):]
			}
		}
	}()
	return s
}

// next returns the stream's next event, decoding its data into v.
func (s *stream) next(v any) string {
	s.t.Helper()
	select {
	case ev, ok := <-s.events:
		if !ok {
			s.t.Fatal("the stream ended")
		}
		if err := json.Unmarshal([]byte(ev.data), v); err != nil {
			s.t.Fatalf("event %s: %v", ev.name, err)
		}
		return ev.name
	case <-time.After(waitLimit):
		s.t.Fatal("no event within the wait limit")
		return ""
	}
}

// ended waits for the stream's end.
func (s *stream) ended() {
	s.t.Helper()
	for deadline := time.After(waitLimit); ; {
		select {
		case _, ok := <-s.events:
			if !ok {
				return
			}
		case <-deadline:
			s.t.Fatal("the stream did not end")
		}
	}
}

// loggedEvent is what these tests read of a logged event.
type loggedEvent struct {
	Host      string `json:"host"`
	Seq       uint64 `json:"seq"`
	Kind      string `json:"kind"`
	CommandID string `json:"command_id"`
	Phase     string `json:"phase"`
}

// Start (with the preset's arguments), input, stop and terminate reach the
// Host, and the list shows the session's state. The terminal has the
// session's size.
func TestStartInputStopTerminate(t *testing.T) {
	hs := newHarness(t)
	id := sid("basic")
	f := hs.start(id)
	if !slices.Contains(f.hello.Argv, "--verbose") {
		t.Errorf("argv %q lacks the claude preset's --verbose", f.hello.Argv)
	}
	if got := f.winsize(); got != "40x120" {
		t.Errorf("terminal size %s, want 40x120", got)
	}
	hs.ready(id, f)
	s := hs.listed(id)
	if !s.Running || !s.Ready || s.State != "idle" || len(s.Pending) != 0 {
		t.Errorf("listed %+v, want running, ready, idle, nothing pending", s)
	}
	if s.Preset != "claude" || s.Cwd != hs.work {
		t.Errorf("listed %+v, want the start's preset and cwd", s)
	}

	m := hs.mark()
	hs.input(id, "c1", "hello")
	f.awaitStdin("\x1b[200~hello\x1b[201~\r")
	hs.awaitInput(m, id, "c1", session.PhaseTyped)

	f.report("state=working")
	hs.awaitState(m, id, "working")
	if !hs.stop(id) {
		t.Error("stop while working: not sent")
	}
	f.awaitStdin("\x1b[201~\r\x1b")
	if hs.stop(id) {
		t.Error("a second stop before a report was sent")
	}

	hs.must(http.StatusNoContent, "POST", "/api/sessions/"+id+"/terminate", nil)
	hs.await(m, id, "exited", func(e session.Event) bool { return e.Kind == session.EvExited })
	if s := hs.listed(id); s.Running {
		t.Errorf("listed %+v after terminate, want not running", s)
	}
	hs.must(http.StatusConflict, "POST", "/api/sessions/"+id+"/stop", nil)
	hs.must(http.StatusConflict, "POST", "/api/sessions/"+id+"/terminate", nil)
}

// The console's queue offers one message at a time, drops a repeated
// command ID, keeps a message a stop released untyped, and offers nothing
// after a stop until the next send.
func TestQueue(t *testing.T) {
	hs := newHarness(t)
	id := sid("queue")
	f := hs.start(id)
	hs.ready(id, f)
	m := hs.mark()
	f.report("state=working")
	hs.awaitState(m, id, "working")
	hs.input(id, "c1", "one")
	hs.input(id, "c2", "two")
	hs.input(id, "c3", "three")
	hs.input(id, "c1", "one again")
	if got := hs.pending(id); !slices.Equal(got, []string{"one", "two", "three"}) {
		t.Fatalf("pending %q, want one, two, three", got)
	}

	f.report("state=idle")
	f.awaitStdin("one\x1b[201~\r")
	hs.awaitInput(m, id, "c1", session.PhaseTyped)
	if got := hs.pending(id); !slices.Equal(got, []string{"two", "three"}) {
		t.Errorf("pending %q after c1 was typed, want two, three", got)
	}
	time.Sleep(300 * time.Millisecond)
	if strings.Contains(f.stdin(), "two") {
		t.Fatal("c2 was typed before c1 had its outcome")
	}
	f.report("state=working")
	hs.awaitInput(m, id, "c1", session.PhaseStarted)

	// The console offers c2 now. Offering it as the console does makes sure
	// the Host holds it, whichever offer comes first; the stop then releases
	// it untyped, and the queue keeps it.
	if _, err := hs.c.host.Send(t.Context(), session.ID(id), "c2", "two"); err != nil {
		t.Fatal(err)
	}
	if !hs.stop(id) {
		t.Error("stop while working: not sent")
	}
	hs.awaitInput(m, id, "c2", session.PhaseDropped)
	f.report("state=idle")
	hs.awaitState(m, id, "idle")
	time.Sleep(500 * time.Millisecond)
	if strings.Contains(f.stdin(), "two") {
		t.Fatal("c2 was typed after the stop and before the next send")
	}
	if got := hs.pending(id); !slices.Equal(got, []string{"two", "three"}) {
		t.Errorf("pending %q after the stop, want two, three", got)
	}

	hs.input(id, "c4", "four")
	for _, text := range []string{"two", "three", "four"} {
		f.awaitStdin(text + "\x1b[201~\r")
		f.report("state=working")
		f.report("state=idle")
	}
	var typed []string
	for _, e := range hs.since(m, id) {
		if e.Kind == session.EvInput && e.Phase == session.PhaseTyped {
			typed = append(typed, e.CommandID)
		}
	}
	if !slices.Equal(typed, []string{"c1", "c2", "c3", "c4"}) {
		t.Errorf("typed %q, want c1, c2, c3, c4", typed)
	}
	if strings.Contains(f.stdin(), "again") {
		t.Error("the repeated command ID was typed")
	}
}

// A message the program's exit released untyped stays queued, and so
// does one sent while the session is not running; both are typed, in order,
// once the next start is ready.
func TestQueueAcrossRestart(t *testing.T) {
	hs := newHarness(t)
	id := sid("restart")
	f := hs.start(id)
	hs.ready(id, f)
	m := hs.mark()
	f.report("state=working")
	hs.awaitState(m, id, "working")
	hs.input(id, "c1", "one")
	if _, err := hs.c.host.Send(t.Context(), session.ID(id), "c1", "one"); err != nil {
		t.Fatal(err) // makes sure the Host holds c1, as in TestQueue
	}
	hs.must(http.StatusNoContent, "POST", "/api/sessions/"+id+"/terminate", nil)
	hs.awaitInput(m, id, "c1", session.PhaseDropped)
	hs.input(id, "c2", "two")
	if got := hs.pending(id); !slices.Equal(got, []string{"one", "two"}) {
		t.Fatalf("pending %q while not running, want one, two", got)
	}

	f = hs.start(id)
	time.Sleep(300 * time.Millisecond)
	if in := f.stdin(); in != "" {
		t.Fatalf("the program read %q before it was ready", in)
	}
	hs.ready(id, f)
	f.awaitStdin("one\x1b[201~\r")
	f.report("state=working")
	f.report("state=idle")
	f.awaitStdin("two\x1b[201~\r")
	if got := hs.pending(id); len(got) != 0 {
		t.Errorf("pending %q, want nothing", got)
	}
}

// startAgain starts session id again with the preset and cwd it runs.
func (hs *harness) startAgain(id string) {
	hs.t.Helper()
	hs.startAs(map[string]string{"session": id, "preset": "claude", "cwd": hs.work})
}

// The events stream replays the log from ?after= and goes on live.
func TestEventsReplay(t *testing.T) {
	hs := newHarness(t)
	id := sid("replay")
	f := hs.start(id)
	hs.ready(id, f) // started, status idle, ready
	all := hs.stream("/api/sessions/" + id + "/events")
	var first [3]loggedEvent
	for i := range first {
		all.next(&first[i])
	}
	if first[0].Kind != "started" || first[0].Seq != 1 || first[1].Seq != 2 || first[2].Seq != 3 {
		t.Fatalf("replay from the start: %+v", first)
	}
	after := hs.stream("/api/sessions/" + id + "/events?after=1")
	for _, want := range first[1:] {
		var e loggedEvent
		if after.next(&e); e != want {
			t.Errorf("replay after 1: %+v, want %+v", e, want)
		}
	}
	f.report("state=working")
	for _, s := range []*stream{all, after} {
		var e loggedEvent
		if s.next(&e); e.Kind != "status" || e.Seq != 4 || e.Host != first[0].Host {
			t.Errorf("live event %+v, want status with Seq 4", e)
		}
	}
	hs.must(http.StatusBadRequest, "GET", "/api/sessions/"+id+"/events?after=x", nil)
}

// An invalid session ID is refused with 400 on every route, and a valid ID
// the console does not know with 404; neither leaves state behind.
func TestInvalidSessionIDs(t *testing.T) {
	hs := newHarness(t)
	routes := []struct{ method, path string }{
		{"GET", "/events"}, {"GET", "/log"}, {"GET", "/log/page?before=1&limit=1"},
		{"POST", "/input"}, {"POST", "/stop"}, {"POST", "/terminate"}, {"GET", "/terminal"}, {"POST", "/keys"},
	}
	for _, id := range []string{"a%20b", "a%2Fb", "%C3%A9", "a:b", strings.Repeat("a", 129)} {
		for _, r := range routes {
			path := "/api/sessions/" + id + r.path
			if code, body := hs.do(r.method, path, message{"c1", "x"}); code != http.StatusBadRequest {
				t.Errorf("%s %s: %d %q, want 400", r.method, path, code, body)
			}
		}
	}
	for _, id := range []string{"a b", "a/b", "é", "../x", strings.Repeat("a", 129)} {
		body := map[string]string{"session": id, "preset": "claude", "cwd": hs.work}
		if code, out := hs.do("POST", "/api/sessions", body); code != http.StatusBadRequest {
			t.Errorf("start %q: %d %q, want 400", id, code, out)
		}
	}
	for _, r := range routes {
		path := "/api/sessions/" + sid("unknown") + r.path
		if code, body := hs.do(r.method, path, message{"c1", "x"}); code != http.StatusNotFound {
			t.Errorf("%s %s: %d %q, want 404", r.method, path, code, body)
		}
	}
	hs.c.mu.Lock()
	if n := len(hs.c.sessions); n != 0 {
		t.Errorf("the console keeps state for %d invalid or unknown IDs", n)
	}
	hs.c.mu.Unlock()
}

// The page's config: the cwd serve offers, the size of every terminal, and
// the presets, with whether each one's executable is on PATH.
func TestConfig(t *testing.T) {
	hs := newHarness(t)
	var cfg struct {
		Cwd        string
		Cols, Rows int
		Presets    []presetConfig
	}
	if err := json.Unmarshal([]byte(hs.must(http.StatusOK, "GET", "/api/config", nil)), &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Cwd != hs.work || cfg.Cols != 120 || cfg.Rows != 40 {
		t.Errorf("config cwd %q, %dx%d; want %q, 120x40", cfg.Cwd, cfg.Cols, cfg.Rows, hs.work)
	}
	if len(cfg.Presets) != len(tuipreset.List()) {
		t.Fatalf("%d presets, want %d", len(cfg.Presets), len(tuipreset.List()))
	}
	for _, p := range cfg.Presets {
		// TestMain links claude and codex into PATH.
		if (p.Name == "claude" || p.Name == "codex") && (!p.Installed || p.Bin != p.Name) {
			t.Errorf("preset %+v, want installed with bin %s", p, p.Name)
		}
	}
}

// A start without an ID makes a new session. The console stores each
// session's preset, cwd, title and times, lists the most recently updated
// first, and keeps them when serve restarts; a later start runs the session
// again; another preset is refused.
func TestSessionMetadata(t *testing.T) {
	hs := newHarness(t)
	a := hs.startAs(map[string]string{"preset": "codex", "cwd": hs.work})
	if !validID.MatchString(a) {
		t.Fatalf("generated session ID %q", a)
	}
	if argv := hs.fake().hello.Argv; !slices.Contains(argv, `tui.alternate_screen="never"`) {
		t.Errorf("argv %q lacks the codex preset", argv)
	}
	s := hs.listed(a)
	if s.Title != "" || s.Preset != "codex" || s.Cwd != hs.work ||
		s.Created.IsZero() || !s.Updated.Equal(s.Created) {
		t.Errorf("listed %+v after the start", s)
	}

	long := "Fix the flaky test in the parser module, then run the whole suite again"
	hs.input(a, "c1", "  \n"+long+"\nand report back")
	hs.input(a, "c2", "another message")
	s = hs.listed(a)
	if want := long[:60]; s.Title != want {
		t.Errorf("title %q, want %q", s.Title, want)
	}
	if !s.Updated.After(s.Created) {
		t.Errorf("updated %v after inputs, created %v", s.Updated, s.Created)
	}
	b := sid("meta-b")
	hs.start(b)
	if ids := sessionIDs(hs.list()); !slices.Equal(ids, []string{b, a}) {
		t.Errorf("listed %q, want the newest start first", ids)
	}
	hs.input(a, "c3", "one more")
	if ids := sessionIDs(hs.list()); !slices.Equal(ids, []string{a, b}) {
		t.Errorf("listed %q, want the newest input first", ids)
	}
	before := hs.list()

	hs.close()
	hs.serve()
	after := hs.list()
	for i := range after {
		after[i].Pending = before[i].Pending
		if after[i].Running {
			t.Errorf("%s runs after serve restarted", after[i].Session)
		}
		after[i].Running, after[i].Ready, after[i].State = before[i].Running, before[i].Ready, before[i].State
	}
	if !reflect.DeepEqual(after, before) {
		t.Errorf("after serve restarted: %+v, want %+v", after, before)
	}

	if code, out := hs.do("POST", "/api/sessions", map[string]string{"session": a, "preset": "claude", "cwd": hs.work}); code != http.StatusInternalServerError {
		t.Errorf("a start of codex session %s as claude: %d %q, want refused", a, code, out)
	}
	hs.startAs(map[string]string{"session": a, "preset": "codex", "cwd": hs.work})
	hs.fake()
	if s := hs.listed(a); s.Preset != "codex" || s.Title != long[:60] || !s.Running {
		t.Errorf("listed %+v after the new start", s)
	}
}

func sessionIDs(list []listed) []string {
	ids := make([]string, len(list))
	for i, s := range list {
		ids[i] = s.Session
	}
	return ids
}

// text returns what a row shows.
func text(r termlog.Row) string {
	var b strings.Builder
	for _, s := range r.Spans {
		b.WriteString(s.T)
	}
	return b.String()
}

func texts(rows []termlog.Row) []string {
	ts := make([]string, len(rows))
	for i, r := range rows {
		ts[i] = text(r)
	}
	return ts
}

func numbered(from, to int) []string {
	var ts []string
	for i := from; i <= to; i++ {
		ts = append(ts, fmt.Sprintf("line %02d", i))
	}
	return ts
}

// The row log stream starts with a snapshot and goes on with ops: frames
// with the rows the program prints and the ones that scroll off, and the
// epoch a message opens. Pages read sealed rows back; once the program ends,
// a new snapshot holds what its screen showed.
func TestRowLog(t *testing.T) {
	hs := newHarness(t)
	id := sid("rowlog")
	f := hs.start(id)
	rows := hs.stream("/api/sessions/" + id + "/log")
	var snap termlog.Snapshot
	if name := rows.next(&snap); name != "snapshot" || !snap.Live || len(snap.Epochs) != 1 ||
		snap.Epochs[0].Origin != "start" || snap.Epochs[0].Text != "claude" {
		t.Fatalf("first event %s %+v, want a live snapshot with the start epoch", name, snap)
	}

	var out strings.Builder
	for _, s := range numbered(1, 45) {
		out.WriteString(s + "\r\n")
	}
	f.out(out.String())
	var sealed []termlog.Row
	shown := false
	for len(sealed) < 6 || !shown {
		var op termlog.Op
		if name := rows.next(&op); name != "op" || op.Type != "frame" {
			t.Fatalf("event %s %+v, want a frame op", name, op)
		}
		sealed = append(sealed, op.Seal...)
		shown = shown || slices.Contains(texts(op.Rows), "line 45")
	}
	if got := texts(sealed); !slices.Equal(got, numbered(1, 6)) {
		t.Fatalf("sealed %q, want lines 01 to 06", got)
	}
	var page []termlog.Row
	path := fmt.Sprintf("/api/sessions/%s/log/page?before=%d&limit=2", id, sealed[3].ID)
	if err := json.Unmarshal([]byte(hs.must(http.StatusOK, "GET", path, nil)), &page); err != nil {
		t.Fatal(err)
	}
	if got := texts(page); !slices.Equal(got, numbered(2, 3)) {
		t.Errorf("page before line 04: %q, want lines 02 and 03", got)
	}

	hs.ready(id, f)
	hs.input(id, "c1", "hello")
	for {
		var op termlog.Op
		if rows.next(&op); op.Type == "epoch" {
			if e := op.Epoch; e.N != 2 || e.Origin != "gui" || e.CommandID != "c1" || e.Text != "hello" {
				t.Errorf("epoch %+v, want 2, gui, c1, hello", e)
			}
			break
		}
	}

	hs.must(http.StatusNoContent, "POST", "/api/sessions/"+id+"/terminate", nil)
	if hs.stream("/api/sessions/"+id+"/log").next(&snap) != "snapshot" ||
		snap.Live || len(snap.Screen) != 0 || len(snap.Epochs) != 2 || !slices.Equal(texts(snap.Sealed), numbered(1, 45)) {
		t.Errorf("snapshot after the exit: %+v, want lines 01 to 45 sealed, not live", snap)
	}

	hs.must(http.StatusNotFound, "GET", "/api/sessions/"+sid("none")+"/log", nil)
	hs.must(http.StatusNotFound, "GET", "/api/sessions/"+sid("none")+"/log/page?before=1&limit=1", nil)
	hs.must(http.StatusBadRequest, "GET", "/api/sessions/"+id+"/log/page?before=x&limit=1", nil)
	hs.must(http.StatusBadRequest, "GET", "/api/sessions/"+id+"/log/page?before=1", nil)
}

// viewEvent is the first event of a terminal stream.
type viewEvent struct {
	Rows, Cols uint16
	Offset     uint64
	Paint      []byte
}

// output reads a terminal stream's output events until their data holds
// want, checking that each continues where the previous one ended.
func output(s *stream, offset *uint64, want string) {
	s.t.Helper()
	var data []byte
	for !bytes.Contains(data, []byte(want)) {
		var ch chunk
		if name := s.next(&ch); name != "output" || ch.Offset != *offset {
			s.t.Fatalf("event %s at offset %d, want output at %d", name, ch.Offset, *offset)
		}
		data = append(data, ch.Data...)
		*offset += uint64(len(ch.Data))
	}
}

// A terminal stream starts with a view event of the session's size;
// two tabs share one Host attach, each following the stream from its view;
// keys from any tab reach the program and leave the size alone; the
// program's exit ends every stream.
func TestTerminal(t *testing.T) {
	hs := newHarness(t)
	id := sid("term")
	f := hs.start(id)
	f.out("hello ")
	path := "/api/sessions/" + id + "/terminal"
	tab1 := hs.stream(path)
	var v1 viewEvent
	if name := tab1.next(&v1); name != "view" || v1.Rows != 40 || v1.Cols != 120 {
		t.Fatalf("first event %s %+v, want a 40x120 view", name, v1)
	}
	off1 := v1.Offset
	f.out("one ")
	output(tab1, &off1, "one")

	tab2 := hs.stream(path)
	var v2 viewEvent
	if name := tab2.next(&v2); name != "view" || v2.Rows != 40 || v2.Cols != 120 {
		t.Fatalf("second tab: %s %+v, want a 40x120 view", name, v2)
	}
	if !bytes.Contains(v2.Paint, []byte("one")) {
		t.Errorf("the second view's paint %q lacks the screen", v2.Paint)
	}
	f.out("two ")
	off2 := v2.Offset
	output(tab1, &off1, "two")
	output(tab2, &off2, "two")
	if off1 != off2 {
		t.Errorf("the tabs stand at offsets %d and %d", off1, off2)
	}

	hs.must(http.StatusNoContent, "POST", "/api/sessions/"+id+"/keys", map[string]any{"data": []byte("kj")})
	f.awaitStdin("kj")
	if got := f.winsize(); got != "40x120" {
		t.Errorf("size %s after the tabs attached and typed, want 40x120", got)
	}
	hs.must(http.StatusNotFound, "POST", "/api/sessions/"+id+"/resize", map[string]any{"rows": 24, "cols": 80})

	hs.must(http.StatusNoContent, "POST", "/api/sessions/"+id+"/terminate", nil)
	tab1.ended()
	tab2.ended()
	hs.must(http.StatusConflict, "GET", path, nil)
	hs.must(http.StatusConflict, "POST", "/api/sessions/"+id+"/keys", map[string]any{"data": []byte("k")})
}

// A tab that reads its stream stays attached however much output passes; a
// reader of the terminal or the row log that falls more than its limit
// behind is disconnected, and the others are not.
func TestLaggingReaders(t *testing.T) {
	hs := newHarness(t)
	id := sid("lag")
	fk := hs.start(id)
	fk.out("warm up")
	ts := hs.stream("/api/sessions/" + id + "/terminal")
	var v viewEvent
	ts.next(&v)
	for v.Offset < uint64(len("warm up")) { // the warm-up came as output, not in the paint
		var ch chunk
		ts.next(&ch)
		v.Offset += uint64(len(ch.Data))
	}
	// The program is quiet: feed the fan-out as the Host would, 6 MiB in all,
	// a chunk at a time.
	s := hs.c.session(session.ID(id))
	off := v.Offset
	data := bytes.Repeat([]byte("x"), 64<<10)
	for range 96 {
		s.term.out(off, data)
		var ch chunk
		if ts.next(&ch); ch.Offset != off || len(ch.Data) != len(data) {
			t.Fatalf("output of %d bytes at %d, want %d at %d", len(ch.Data), ch.Offset, len(data), off)
		}
		off += uint64(len(data))
	}

	// A chunk the fan-out queued for a tab before its View, from the attach
	// that this tab's replaced, lies before the View's offset and is in the
	// paint: the tab skips it.
	ts2 := hs.stream("/api/sessions/" + id + "/terminal")
	var v2 viewEvent
	ts2.next(&v2)
	s.term.out(v2.Offset-1, []byte("y"))
	s.term.out(v2.Offset, []byte("z"))
	var ch chunk
	if ts2.next(&ch); ch.Offset != v2.Offset || string(ch.Data) != "z" {
		t.Errorf("first output %q at %d, want %q at %d", ch.Data, ch.Offset, "z", v2.Offset)
	}

	f := &fanout{tabs: map[*feed[chunk]]bool{}}
	slow, fast := newFeed[chunk](termLag), newFeed[chunk](termLag)
	f.tabs[slow], f.tabs[fast] = true, true
	f.out(0, make([]byte, termLag))
	items, n := fast.take()
	if len(items) != 1 || n != termLag {
		t.Fatalf("fast tab took %d chunks of %d bytes, want one of %d", len(items), n, termLag)
	}
	fast.wrote(n)
	f.out(termLag, []byte{0})
	select {
	case <-slow.gone:
	default:
		t.Error("a tab 4 MiB + 1 byte behind is still attached")
	}
	select {
	case <-fast.gone:
		t.Error("a tab 1 byte behind was disconnected")
	default:
	}
	if !f.tabs[fast] || len(f.tabs) != 1 {
		t.Errorf("tabs %v, want only the fast one", f.tabs)
	}

	r := newFeed[[]byte](rowLag)
	if !r.push(make([]byte, rowLag), rowLag) {
		t.Fatal("a row log reader 8 MiB behind was disconnected")
	}
	if r.push([]byte{0}, 1) || r.push([]byte{0}, 1) {
		t.Error("a row log reader 8 MiB + 1 byte behind is still attached")
	}
	select {
	case <-r.gone:
	default:
		t.Error("the row log reader's stream did not end")
	}
}

// The events log keeps a session's newest logLimit events; a replay from
// before them starts at the oldest one kept.
func TestLogIsBounded(t *testing.T) {
	hs := newHarness(t)
	id := session.ID(sid("bounded"))
	for seq := uint64(1); seq <= logLimit+1; seq++ {
		hs.c.sink(session.Event{Session: id, Host: "h", Seq: seq, Kind: session.EvNotice, Notice: "n"})
	}
	s := hs.c.session(id)
	hs.c.mu.Lock()
	if n := len(s.log); n != logLimit {
		t.Errorf("%d events logged, want %d", n, logLimit)
	}
	hs.c.mu.Unlock()
	var e loggedEvent
	if hs.stream("/api/sessions/" + string(id) + "/events?after=0").next(&e); e.Seq != 2 {
		t.Errorf("replay from the start begins at Seq %d, want 2", e.Seq)
	}
}

// The page is index.html, app.css and the ES modules under js; index.html
// loads xterm.js from a pinned URL with its integrity hash.
func TestPage(t *testing.T) {
	hs := newHarness(t)
	for _, f := range []struct{ path, typ, holds string }{
		{"/", "text/html; charset=utf-8", `src="https://cdn.jsdelivr.net/npm/@xterm/xterm@6.0.0/lib/xterm.js" integrity="sha384-`},
		{"/", "text/html; charset=utf-8", `<script type="module" src="/js/main.js">`},
		{"/js/main.js", "text/javascript; charset=utf-8", "boot();"},
		{"/js/state.js", "text/javascript; charset=utf-8", "/api/sessions"},
		{"/app.css", "text/css; charset=utf-8", "{"},
	} {
		resp, err := http.Get(hs.srv.URL + f.path)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != f.typ || !bytes.Contains(body, []byte(f.holds)) {
			t.Errorf("GET %s: %d %s, %d bytes", f.path, resp.StatusCode, resp.Header.Get("Content-Type"), len(body))
		}
	}
	hs.must(http.StatusNotFound, "GET", "/other", nil)
	hs.must(http.StatusNotFound, "GET", "/web.go", nil)
	hs.must(http.StatusNotFound, "GET", "/js/", nil)
}
