package session

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ChrAlpha/tuidoc/internal/arbiter"
	"github.com/ChrAlpha/tuidoc/internal/pty"
)

// waitLimit bounds every wait of these tests.
const waitLimit = 20 * time.Second

// harness runs a Host over a fresh state directory and records every event
// it emits.
type harness struct {
	t    *testing.T
	base string
	dir  string // the state directory
	work string // the programs' cwd
	h    *Host

	mu     sync.Mutex
	events []Event
	tags   []string // of the sessions started, swept after the test
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	base := t.TempDir()
	hs := &harness{t: t, base: base, dir: filepath.Join(base, "state"), work: filepath.Join(base, "work")}
	if err := os.Mkdir(hs.work, 0o700); err != nil {
		t.Fatal(err)
	}
	hs.open()
	t.Cleanup(func() {
		hs.close()
		hs.checkSeq()
		_ = pty.KillTagged(hs.tags...) // so that a failing test leaves no process behind
	})
	return hs
}

// open starts a Host over the state directory.
func (hs *harness) open() {
	hs.t.Helper()
	h, err := New(Config{StateDir: hs.dir, Sink: hs.sink})
	if err != nil {
		hs.t.Fatal(err)
	}
	hs.h = h
}

func (hs *harness) close() {
	hs.t.Helper()
	if err := hs.h.Close(); err != nil {
		hs.t.Errorf("Close: %v", err)
	}
}

func (hs *harness) sink(e Event) {
	hs.mu.Lock()
	defer hs.mu.Unlock()
	hs.events = append(hs.events, e)
}

// checkSeq checks that the events of every session have consecutive Seq from
// 1 within each Host incarnation.
func (hs *harness) checkSeq() {
	hs.t.Helper()
	hs.mu.Lock()
	defer hs.mu.Unlock()
	last := map[string]uint64{}
	for _, e := range hs.events {
		k := e.Host + "/" + string(e.Session)
		if e.Seq != last[k]+1 {
			hs.t.Errorf("event %s %s of session %s has Seq %d after %d", e.Host, e.Kind, e.Session, e.Seq, last[k])
		}
		last[k] = e.Seq
	}
}

// mark returns the number of events so far, for since and await.
func (hs *harness) mark() int {
	hs.mu.Lock()
	defer hs.mu.Unlock()
	return len(hs.events)
}

// since returns the events of session id from index from on.
func (hs *harness) since(from int, id ID) []Event {
	hs.mu.Lock()
	defer hs.mu.Unlock()
	var es []Event
	for _, e := range hs.events[from:] {
		if e.Session == id {
			es = append(es, e)
		}
	}
	return es
}

// await waits for an event of session id from index from on that match
// accepts.
func (hs *harness) await(from int, id ID, what string, match func(Event) bool) Event {
	hs.t.Helper()
	for deadline := time.Now().Add(waitLimit); ; time.Sleep(5 * time.Millisecond) {
		for _, e := range hs.since(from, id) {
			if match(e) {
				return e
			}
		}
		if time.Now().After(deadline) {
			hs.t.Fatalf("timed out waiting for %s; events: %s", what, describe(hs.since(from, id)))
		}
	}
}

func (hs *harness) awaitKind(from int, id ID, k EventKind) Event {
	hs.t.Helper()
	return hs.await(from, id, string(k), func(e Event) bool { return e.Kind == k })
}

func (hs *harness) awaitInput(from int, id ID, commandID, phase string) Event {
	hs.t.Helper()
	return hs.await(from, id, "input "+commandID+" "+phase, func(e Event) bool {
		return e.Kind == EvInput && e.CommandID == commandID && e.Phase == phase
	})
}

func (hs *harness) awaitState(from int, id ID, s arbiter.ProgramState) Event {
	hs.t.Helper()
	return hs.await(from, id, "status "+s.String(), func(e Event) bool { return e.Kind == EvStatus && e.State == s })
}

// none fails if an event of session id from index from on matches.
func (hs *harness) none(from int, id ID, what string, match func(Event) bool) {
	hs.t.Helper()
	for _, e := range hs.since(from, id) {
		if match(e) {
			hs.t.Fatalf("unexpected %s: %s", what, describe([]Event{e}))
		}
	}
}

func describe(es []Event) string {
	var b strings.Builder
	for _, e := range es {
		fmt.Fprintf(&b, "\n\t%d %s", e.Seq, e.Kind)
		for _, f := range []string{e.State.String(), e.Msg, e.CommandID, e.Phase, e.Notice, e.Message} {
			if f != "" && f != "unknown" {
				fmt.Fprintf(&b, " %s", f)
			}
		}
		if e.Exit != nil {
			fmt.Fprintf(&b, " %+v", *e.Exit)
		}
	}
	return b.String()
}

// sid returns a session ID no other process on this host uses, since the tag
// sweep kills by it.
func sid(name string) ID {
	return ID("t" + strconv.Itoa(os.Getpid()) + "-" + name)
}

// start starts session id with preset (claude or codex, which run the fake)
// and returns its fake agent.
func (hs *harness) start(id ID, preset string) *fake {
	hs.t.Helper()
	hs.mu.Lock()
	hs.tags = append(hs.tags, tag(id))
	hs.mu.Unlock()
	if err := hs.h.Start(context.Background(), StartRequest{Session: id, Preset: preset, Cwd: hs.work}); err != nil {
		hs.t.Fatalf("Start %s: %v", id, err)
	}
	return hs.next(id)
}

// next returns the next fake agent of session id that connects.
func (hs *harness) next(id ID) *fake {
	hs.t.Helper()
	select {
	case f := <-fakesOf(id):
		f.t = hs.t
		return f
	case <-time.After(waitLimit):
		hs.t.Fatalf("no fake agent of %s connected", id)
		return nil
	}
}

// ready makes f's program enable bracketed paste and report idle, and waits
// for ready.
func (hs *harness) ready(id ID, f *fake) {
	hs.t.Helper()
	m := hs.mark()
	f.out("\x1b[?2004h")
	f.report("state=idle")
	hs.awaitKind(m, id, EvReady)
}

func (hs *harness) send(id ID, commandID, text string) {
	hs.t.Helper()
	if ok, err := hs.h.Send(context.Background(), id, commandID, text); !ok || err != nil {
		hs.t.Fatalf("Send(%s, %s) = %v, %v", id, commandID, ok, err)
	}
}

func (hs *harness) terminate(id ID) {
	hs.t.Helper()
	if err := hs.h.Terminate(context.Background(), id); err != nil {
		hs.t.Fatalf("Terminate %s: %v", id, err)
	}
}

func (hs *harness) record(id ID) record {
	hs.t.Helper()
	b, err := os.ReadFile(filepath.Join(hs.dir, "sessions", string(id)+".json"))
	if err != nil {
		hs.t.Fatal(err)
	}
	var rec record
	if err := json.Unmarshal(b, &rec); err != nil {
		hs.t.Fatal(err)
	}
	return rec
}

var fakes = struct {
	sync.Mutex
	by map[ID]chan *fake
}{by: map[ID]chan *fake{}}

// fakesOf returns the channel the fake agents of session id arrive on.
func fakesOf(id ID) chan *fake {
	fakes.Lock()
	defer fakes.Unlock()
	c := fakes.by[id]
	if c == nil {
		c = make(chan *fake, 16)
		fakes.by[id] = c
	}
	return c
}

// acceptFakes takes the control connections of every fake agent and hands
// each to its session, which its tag names.
func acceptFakes(ln net.Listener) {
	for {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		go func() {
			dec := json.NewDecoder(c)
			f := &fake{conn: c, enc: json.NewEncoder(c), replies: make(chan fakeMsg, 16), gone: make(chan struct{})}
			if dec.Decode(&f.hello) != nil {
				c.Close()
				return
			}
			id, _ := f.env("TUIDOC_SESSION_ID")
			fakesOf(ID(id)) <- f
			f.read(dec)
		}()
	}
}

// fake is the test's side of one fake agent.
type fake struct {
	t       *testing.T
	conn    net.Conn
	hello   fakeMsg
	replies chan fakeMsg
	gone    chan struct{} // closed when the fake's connection ends

	wmu sync.Mutex
	enc *json.Encoder

	mu sync.Mutex
	in []fakeMsg // what the fake read from its terminal
}

func (f *fake) read(dec *json.Decoder) {
	defer close(f.gone)
	defer f.conn.Close()
	for {
		var m fakeMsg
		if dec.Decode(&m) != nil {
			return
		}
		if m.Type == "stdin" {
			f.mu.Lock()
			f.in = append(f.in, m)
			f.mu.Unlock()
			continue
		}
		f.replies <- m
	}
}

func (f *fake) do(op fakeOp) {
	f.t.Helper()
	f.wmu.Lock()
	defer f.wmu.Unlock()
	if err := f.enc.Encode(op); err != nil {
		f.t.Fatalf("fake %d: %v", f.hello.PID, err)
	}
}

// reply waits for the fake's answer of type typ.
func (f *fake) reply(typ string) fakeMsg {
	f.t.Helper()
	select {
	case m := <-f.replies:
		if m.Type != typ {
			f.t.Fatalf("fake answered %+v, want %s", m, typ)
		}
		return m
	case <-time.After(waitLimit):
		f.t.Fatalf("fake %d did not answer %s", f.hello.PID, typ)
		return fakeMsg{}
	}
}

// out makes the fake's program write s to its terminal.
func (f *fake) out(s string) { f.t.Helper(); f.do(fakeOp{Op: "write", Data: []byte(s)}) }

// report makes the program report OSC 7501 fields, as Claude Code does.
func (f *fake) report(fields string) { f.t.Helper(); f.out("\x1b]7501;" + fields + ":app=fake\x07") }

// stdin returns what the fake read from its terminal so far.
func (f *fake) stdin() []byte {
	f.mu.Lock()
	defer f.mu.Unlock()
	var b []byte
	for _, m := range f.in {
		b = append(b, m.Data...)
	}
	return b
}

// reads returns the fake's terminal reads so far.
func (f *fake) reads() []fakeMsg {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.in)
}

// awaitStdin waits until what the fake read contains s.
func (f *fake) awaitStdin(s string) {
	f.t.Helper()
	for deadline := time.Now().Add(waitLimit); !bytes.Contains(f.stdin(), []byte(s)); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			f.t.Fatalf("fake read %q, never %q", f.stdin(), s)
		}
	}
}

// env returns the value of name in the fake's environment.
func (f *fake) env(name string) (string, bool) {
	for _, kv := range f.hello.Env {
		if k, v, _ := strings.Cut(kv, "="); k == name {
			return v, true
		}
	}
	return "", false
}

// tagged returns the processes, zombies aside, whose environment holds entry.
func tagged(t *testing.T, entry string) []int {
	t.Helper()
	dirs, err := os.ReadDir("/proc")
	if err != nil {
		t.Fatal(err)
	}
	var pids []int
	for _, d := range dirs {
		pid, err := strconv.Atoi(d.Name())
		if err != nil {
			continue
		}
		env, err := os.ReadFile("/proc/" + d.Name() + "/environ")
		if err == nil && slices.Contains(strings.Split(string(env), "\x00"), entry) {
			pids = append(pids, pid)
		}
	}
	return pids
}

// procState returns the state letter of process pid, "" once it is gone.
func procState(pid int) string {
	stat, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return ""
	}
	return strings.Fields(string(stat[bytes.LastIndexByte(stat, ')')+1:]))[0]
}

// inSession returns the live processes of session sid.
func inSession(t *testing.T, sid int) []int {
	t.Helper()
	dirs, err := os.ReadDir("/proc")
	if err != nil {
		t.Fatal(err)
	}
	var pids []int
	for _, d := range dirs {
		stat, err := os.ReadFile("/proc/" + d.Name() + "/stat")
		if err != nil {
			continue
		}
		f := strings.Fields(string(stat[bytes.LastIndexByte(stat, ')')+1:]))
		if f[3] == strconv.Itoa(sid) && f[0] != "Z" && f[0] != "X" {
			pid, _ := strconv.Atoi(d.Name())
			pids = append(pids, pid)
		}
	}
	return pids
}
