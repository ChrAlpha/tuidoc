package session

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/ChrAlpha/tuidoc/internal/arbiter"
	"github.com/ChrAlpha/tuidoc/internal/vt"
)

func b64(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

// Started; the program's OSC 7501 query is answered; a first root
// report that is blocked gives no ready; the first root report that is not
// blocked does.
func TestStartAndReady(t *testing.T) {
	hs := newHarness(t)
	id := sid("ready")
	m := hs.mark()
	f := hs.start(id, "claude")
	if e := hs.awaitKind(m, id, EvStarted); e.PID != f.hello.PID {
		t.Errorf("started %+v, want PID %d", e, f.hello.PID)
	}
	f.out("\x1b]7501;?\x07\x1b[c") // Claude Code's probe round: the query, then DA1
	f.awaitStdin("\x1b[?62;22c")
	if !bytes.Contains(f.stdin(), []byte("\x1b]7501;?:states=idle,working,done,blocked,error")) {
		t.Errorf("the OSC 7501 query got no answer: %q", f.stdin())
	}
	f.report("state=blocked:kind=permission:msg=" + b64("trust this folder"))
	if e := hs.awaitState(m, id, arbiter.StateBlocked); e.Blocked != vt.BlockedPermission || e.Msg != "trust this folder" {
		t.Errorf("status %+v, want blocked permission %q", e, "trust this folder")
	}
	if infos := hs.h.Sessions(); len(infos) != 1 || !infos[0].Running || infos[0].Ready || infos[0].State != arbiter.StateBlocked {
		t.Errorf("Sessions() = %+v, want running, not ready, blocked", infos)
	}
	// The arbiter hears of the program from ready on, so before it a
	// stop finds no state to stop.
	in := len(f.stdin())
	if sent, err := hs.h.Stop(context.Background(), id); sent || err != nil {
		t.Errorf("Stop before ready = %v, %v; want false, nil", sent, err)
	}
	f.report("state=idle")
	idle := hs.awaitState(m, id, arbiter.StateIdle)
	ready := hs.awaitKind(m, id, EvReady)
	hs.none(m, id, "a second ready", func(e Event) bool { return e.Kind == EvReady && e.Seq != ready.Seq })
	if ready.Seq < idle.Seq {
		t.Errorf("ready (Seq %d) came before the idle report (Seq %d)", ready.Seq, idle.Seq)
	}
	if infos := hs.h.Sessions(); len(infos) != 1 || !infos[0].Ready || infos[0].State != arbiter.StateIdle || infos[0].PID != f.hello.PID {
		t.Errorf("Sessions() = %+v, want ready, idle", infos)
	}
	if len(f.stdin()) != in {
		t.Errorf("the program read %q after the probe answers", f.stdin()[in:])
	}
}

// The program's environment is the Host's, the user's CLI configuration
// included, with a real TERM and the session tag. The preset's arguments and
// variables are added.
func TestChildEnvironment(t *testing.T) {
	for k, v := range map[string]string{
		"CLAUDE_CONFIG_DIR": "/sentinel/claude", "CODEX_HOME": "/sentinel/codex", "XDG_DATA_DIRS": "/sentinel", "TERM": "dumb",
	} {
		t.Setenv(k, v)
	}
	hs := newHarness(t)
	claude := sid("env-claude")
	f := hs.start(claude, "claude")
	want := map[string]string{
		"TUIDOC_SESSION_ID":                    string(claude),
		"TERM":                                 "xterm-256color",
		"PATH":                                 os.Getenv("PATH"),
		"XDG_DATA_DIRS":                        "/sentinel",
		"CLAUDE_CONFIG_DIR":                    "/sentinel/claude",
		"CODEX_HOME":                           "/sentinel/codex",
		"CLAUDE_CODE_DISABLE_ALTERNATE_SCREEN": "1",
	}
	for k, v := range want {
		if got, ok := f.env(k); got != v || !ok {
			t.Errorf("%s = %q, %v; want %q", k, got, ok, v)
		}
	}
	if n := len(slices.DeleteFunc(slices.Clone(f.hello.Env), func(kv string) bool { return !strings.HasPrefix(kv, "TERM=") })); n != 1 {
		t.Errorf("%d TERM entries, want 1", n)
	}
	if !slices.Contains(f.hello.Argv, "--verbose") {
		t.Errorf("argv %q lacks the claude preset's --verbose", f.hello.Argv)
	}
	if rec := hs.record(claude); rec != (record{Session: claude, Preset: "claude", Cwd: hs.work}) {
		t.Errorf("record %+v", rec)
	}

	codex := sid("env-codex")
	g := hs.start(codex, "codex")
	if !slices.Contains(g.hello.Argv, `tui.alternate_screen="never"`) {
		t.Errorf("codex argv %q lacks the preset's inline screen", g.hello.Argv)
	}
	if got, _ := g.env("TUIDOC_SESSION_ID"); got != string(codex) {
		t.Errorf("codex TUIDOC_SESSION_ID = %q", got)
	}
}

// A message sent while the program works is held; at rest it is
// typed in one write, the bracketed paste immediately followed by Enter;
// typed, then started; another send before the outcome is busy.
func TestDeliveryWaitsUntilAtRest(t *testing.T) {
	hs := newHarness(t)
	id := sid("deliver")
	f := hs.start(id, "claude")
	hs.ready(id, f)
	m := hs.mark()
	f.report("state=working")
	hs.awaitState(m, id, arbiter.StateWorking)
	hs.send(id, "c1", "hello world")
	time.Sleep(300 * time.Millisecond)
	if in := f.stdin(); len(in) != 0 {
		t.Fatalf("typed %q while the program works", in)
	}
	f.report("state=idle")
	const delivery = "\x1b[200~hello world\x1b[201~\r"
	f.awaitStdin(delivery)
	if reads := f.reads(); len(reads) != 1 || string(reads[0].Data) != delivery {
		t.Errorf("the program read %q in %d reads, want %q in one", f.stdin(), len(reads), delivery)
	}
	if ok, err := hs.h.Send(context.Background(), id, "c2", "next"); ok || !errors.Is(err, ErrBusy) {
		t.Errorf("a send before the outcome = %v, %v; want ErrBusy", ok, err)
	}
	f.report("state=working")
	started := hs.awaitInput(m, id, "c1", PhaseStarted)
	if typed := hs.awaitInput(m, id, "c1", PhaseTyped); typed.Seq > started.Seq {
		t.Errorf("typed (Seq %d) after started (Seq %d)", typed.Seq, started.Seq)
	}
	if ok, err := hs.h.Send(context.Background(), id, "c1", "hello world"); ok || err != nil {
		t.Errorf("sending the last typed command again = %v, %v; want false, nil", ok, err)
	}
}

// A blocked child record with no root record is status blocked, and
// nothing is typed while it stays blocked, even after ready.
func TestChildRecordBlocks(t *testing.T) {
	hs := newHarness(t)
	id := sid("child")
	m := hs.mark()
	f := hs.start(id, "codex")
	f.out("\x1b[?2004h\x1b]7501;state=blocked:app=codex:kind=permission:id=startup/trust\x1b\\")
	if e := hs.awaitState(m, id, arbiter.StateBlocked); e.Blocked != vt.BlockedPermission {
		t.Errorf("status %+v, want blocked permission", e)
	}
	hs.send(id, "c1", "hi")
	f.out("\x1b]7501;state=idle:app=codex\x1b\\") // ready, but the child still blocks
	hs.awaitKind(m, id, EvReady)
	time.Sleep(500 * time.Millisecond)
	if in := f.stdin(); len(in) != 0 {
		t.Fatalf("typed %q into a blocked program", in)
	}
	hs.none(m, id, "a status other than blocked", func(e Event) bool { return e.Kind == EvStatus && e.State != arbiter.StateBlocked })
	f.out("\x1b]7501;state=clear:app=codex:id=startup/trust\x1b\\")
	hs.awaitState(m, id, arbiter.StateIdle)
	f.awaitStdin("\x1b[200~hi\x1b[201~\r")
}

// The stop key goes in only while the program works or is blocked,
// once per status report, as CSI 27 u under kitty flag 1 and ESC without; a
// stop releases a held message untyped.
func TestStop(t *testing.T) {
	hs := newHarness(t)
	id := sid("stop")
	ctx := context.Background()
	f := hs.start(id, "claude")
	hs.ready(id, f)
	stop := func(want bool) {
		t.Helper()
		if sent, err := hs.h.Stop(ctx, id); sent != want || err != nil {
			t.Fatalf("Stop = %v, %v; want %v", sent, err, want)
		}
	}
	stop(false) // at rest
	time.Sleep(300 * time.Millisecond)
	if in := f.stdin(); len(in) != 0 {
		t.Fatalf("a stop at rest wrote %q", in)
	}

	m := hs.mark()
	f.out("\x1b[>1u") // kitty keyboard flag 1: disambiguate escape codes
	f.report("state=working")
	hs.awaitState(m, id, arbiter.StateWorking)
	stop(true)
	f.awaitStdin("\x1b[27u")
	stop(false) // no report since the last stop
	time.Sleep(300 * time.Millisecond)
	if in := string(f.stdin()); in != "\x1b[27u" {
		t.Fatalf("the program read %q, want exactly one CSI 27 u", in)
	}

	m = hs.mark()
	f.report("state=working:msg=" + b64("running a tool")) // a report re-arms the stop
	hs.await(m, id, "status with msg", func(e Event) bool { return e.Kind == EvStatus && e.Msg == "running a tool" })
	hs.send(id, "c1", "steer")
	stop(true)
	hs.awaitInput(m, id, "c1", PhaseDropped)
	f.report("state=idle")
	hs.awaitState(m, id, arbiter.StateIdle)
	time.Sleep(500 * time.Millisecond)
	if in := string(f.stdin()); in != "\x1b[27u\x1b[27u" {
		t.Fatalf("the program read %q, want two stop keys and no paste", in)
	}

	m = hs.mark()
	f.out("\x1b[<u") // pop the kitty flags
	f.report("state=working")
	hs.awaitState(m, id, arbiter.StateWorking)
	stop(true)
	f.awaitStdin("\x1b[27u\x1b[27u\x1b")
	time.Sleep(100 * time.Millisecond)
	if in := string(f.stdin()); in != "\x1b[27u\x1b[27u\x1b" {
		t.Errorf("the program read %q, want a bare ESC last", in)
	}
}

// A delivery the program never reports on resolves not_started after
// 5 s, and the next message waits for a report.
func TestOutcomeWithoutReport(t *testing.T) {
	hs := newHarness(t)
	id := sid("noreport")
	f := hs.start(id, "claude")
	hs.ready(id, f)
	m := hs.mark()
	hs.send(id, "c1", "one")
	typed := hs.awaitInput(m, id, "c1", PhaseTyped)
	f.awaitStdin("one\x1b[201~\r")
	ns := hs.awaitInput(m, id, "c1", PhaseNotStarted)
	if d := ns.At.Sub(typed.At); d < 5*time.Second || d > 7*time.Second {
		t.Errorf("not_started %v after typed, want 5 s", d)
	}
	hs.send(id, "c2", "two")
	time.Sleep(time.Second)
	if bytes.Contains(f.stdin(), []byte("two")) {
		t.Fatal("the next message was typed before a report")
	}
	f.report("state=idle") // the same state again still counts as a report
	f.awaitStdin("two\x1b[201~\r")
}

// Terminate hangs up; a program that honours SIGHUP exits within the
// grace, one that ignores it is killed after 10 s together with its session
// and its tagged setsid grandchild; a held message is dropped at once, and
// during the grace sends and stops return ErrNotRunning; the record stays.
func TestTerminate(t *testing.T) {
	t.Run("honours SIGHUP", func(t *testing.T) {
		t.Parallel()
		hs := newHarness(t)
		id := sid("term-hup")
		m := hs.mark()
		f := hs.start(id, "claude")
		hs.ready(id, f)
		rec := hs.record(id)
		begin := time.Now()
		hs.terminate(id)
		if d := time.Since(begin); d > 5*time.Second {
			t.Errorf("Terminate took %v", d)
		}
		exited := hs.awaitKind(m, id, EvExited)
		if exited.Exit == nil || exited.Exit.Signal != syscall.SIGHUP {
			t.Errorf("exited %+v, want SIGHUP", exited.Exit)
		}
		// Exit drops the status records.
		if e := hs.awaitState(m, id, arbiter.StateUnknown); e.Seq != exited.Seq-1 {
			t.Errorf("status unknown (Seq %d) does not precede exited (Seq %d)", e.Seq, exited.Seq)
		}
		if got := hs.record(id); got != rec {
			t.Errorf("record %+v, want %+v", got, rec)
		}
		if infos := hs.h.Sessions(); len(infos) != 1 || infos[0].Running {
			t.Errorf("Sessions() = %+v, want one stopped session", infos)
		}
	})
	t.Run("ignores SIGHUP", func(t *testing.T) {
		t.Parallel()
		hs := newHarness(t)
		id := sid("term.nohup")
		m := hs.mark()
		f := hs.start(id, "claude")
		f.do(fakeOp{Op: "grandchild"})
		gc := f.reply("grandchild")
		if gc.Err != "" {
			t.Fatal(gc.Err)
		}
		hs.ready(id, f)
		f.report("state=working")
		hs.awaitState(m, id, arbiter.StateWorking)
		hs.send(id, "c1", "held")
		rec := hs.record(id)
		ctx := context.Background()
		begin := time.Now()
		terminated := make(chan error, 1)
		go func() { terminated <- hs.h.Terminate(ctx, id) }()
		hs.awaitInput(m, id, "c1", PhaseDropped)
		if state := procState(f.hello.PID); state == "" || state == "Z" {
			t.Errorf("the program has ended (%q) when the held message is dropped, want it in its grace", state)
		}
		if ok, err := hs.h.Send(ctx, id, "c2", "late"); ok || !errors.Is(err, ErrNotRunning) {
			t.Errorf("a send during the grace = %v, %v; want ErrNotRunning", ok, err)
		}
		if sent, err := hs.h.Stop(ctx, id); sent || !errors.Is(err, ErrNotRunning) {
			t.Errorf("a stop during the grace = %v, %v; want ErrNotRunning", sent, err)
		}
		if err := <-terminated; err != nil {
			t.Fatalf("Terminate: %v", err)
		}
		if d := time.Since(begin); d < 10*time.Second || d > 15*time.Second {
			t.Errorf("Terminate took %v, want the 10 s grace", d)
		}
		if e := hs.awaitKind(m, id, EvExited); e.Exit == nil || e.Exit.Signal != syscall.SIGKILL {
			t.Errorf("exited %+v, want SIGKILL", e.Exit)
		}
		hs.none(m, id, "an input event for c2", func(e Event) bool { return e.Kind == EvInput && e.CommandID == "c2" })
		if pids := tagged(t, tag(id)); len(pids) > 0 {
			t.Errorf("tagged processes %v survived, grandchild %d", pids, gc.PID)
		}
		if pids := inSession(t, f.hello.PID); len(pids) > 0 {
			t.Errorf("processes %v of the program's session survived", pids)
		}
		if got := hs.record(id); got != rec {
			t.Errorf("record %+v, want %+v", got, rec)
		}
	})
}

// From the moment its program exits by itself, a session takes no input, as
// when it is not running: a send and a stop return ErrNotRunning, so the
// caller keeps the message, and nothing is typed.
func TestInputAfterExit(t *testing.T) {
	hs := newHarness(t)
	id := sid("afterexit")
	ctx := context.Background()
	f := hs.start(id, "claude")
	hs.ready(id, f)
	m := hs.mark()
	f.do(fakeOp{Op: "exit"})
	hs.awaitState(m, id, arbiter.StateUnknown) // the Host has seen the exit and is ending the run
	if ok, err := hs.h.Send(ctx, id, "c1", "late"); ok || !errors.Is(err, ErrNotRunning) {
		t.Errorf("a send after the program exited = %v, %v; want ErrNotRunning", ok, err)
	}
	if sent, err := hs.h.Stop(ctx, id); sent || !errors.Is(err, ErrNotRunning) {
		t.Errorf("a stop after the program exited = %v, %v; want ErrNotRunning", sent, err)
	}
	hs.awaitKind(m, id, EvExited)
	hs.none(m, id, "an input event", func(e Event) bool { return e.Kind == EvInput })
}

func TestEventJSON(t *testing.T) {
	at := time.Date(2026, 12, 10, 20, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		e    Event
		want string
	}{
		{Event{Session: "s-01", Host: "h", Seq: 3, At: at, Kind: EvStatus, State: arbiter.StateBlocked, Blocked: vt.BlockedPermission, Msg: "trust this folder"},
			`{"session":"s-01","host":"h","seq":3,"at":"2026-12-10T20:00:00Z","kind":"status","state":"blocked","blocked":"permission","msg":"trust this folder"}`},
		{Event{Session: "s-01", Host: "h", Seq: 4, At: at, Kind: EvInput, CommandID: "c1", Phase: PhaseTyped},
			`{"session":"s-01","host":"h","seq":4,"at":"2026-12-10T20:00:00Z","kind":"input","command_id":"c1","phase":"typed"}`},
		{Event{Session: "s-01", Host: "h", Seq: 5, At: at, Kind: EvStarted, PID: 42},
			`{"session":"s-01","host":"h","seq":5,"at":"2026-12-10T20:00:00Z","kind":"started","pid":42}`},
	} {
		if b, err := json.Marshal(tc.e); err != nil || string(b) != tc.want {
			t.Errorf("JSON %s (%v), want %s", b, err, tc.want)
		}
	}
}

// AttachTerminal paints the current screen and continues the output
// without gap or overlap; a newer attach replaces the older; a person's keys
// hold deliveries, a focus report does not, and Enter ends the draft; the
// program's terminal has the view's size.
func TestTerminal(t *testing.T) {
	hs := newHarness(t)
	id := sid("term")
	f := hs.start(id, "claude")
	f.out("\x1b[1;31mhello\x1b[0m\r\n\x1b[?25lworld")
	hs.ready(id, f) // the output before the report has been read

	var mu sync.Mutex
	var got1, got2 []chunk
	collect := func(dst *[]chunk) func(uint64, []byte) {
		return func(off uint64, data []byte) {
			mu.Lock()
			defer mu.Unlock()
			*dst = append(*dst, chunk{off, data})
		}
	}
	v1, detach1, err := hs.h.AttachTerminal(id, collect(&got1))
	if err != nil {
		t.Fatal(err)
	}
	if v1.Rows != Size.Rows || v1.Cols != Size.Cols {
		t.Errorf("view %dx%d, want %dx%d", v1.Rows, v1.Cols, Size.Rows, Size.Cols)
	}
	fresh, err := vt.New(vt.Options{Size: vt.Size{Cols: int(v1.Cols), Rows: int(v1.Rows)}})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = fresh.Write(v1.Paint)
	if p := fresh.PaintANSI(); !bytes.Equal(p, v1.Paint) {
		t.Errorf("a fresh terminal fed the paint paints\n%q\nnot\n%q", p, v1.Paint)
	}

	m := hs.mark()
	f.out("more output")
	f.report("state=working")
	hs.awaitState(m, id, arbiter.StateWorking)
	v2, detach2, err := hs.h.AttachTerminal(id, collect(&got2))
	if err != nil {
		t.Fatal(err)
	}
	m = hs.mark()
	f.out("for the second")
	f.report("state=idle")
	hs.awaitState(m, id, arbiter.StateIdle)
	detach1() // stale: the second stays attached
	m = hs.mark()
	f.report("state=working")
	hs.awaitState(m, id, arbiter.StateWorking)
	detach2()
	m = hs.mark()
	f.out("detached")
	f.report("state=idle")
	hs.awaitState(m, id, arbiter.StateIdle)

	// contiguous returns what cs hold and the offset after them, failing on
	// a gap or an overlap.
	contiguous := func(name string, cs []chunk, from uint64) (string, uint64) {
		var b []byte
		for _, c := range cs {
			if c.off != from {
				t.Errorf("%s: chunk at offset %d, want %d", name, c.off, from)
			}
			from += uint64(len(c.data))
			b = append(b, c.data...)
		}
		return string(b), from
	}
	mu.Lock()
	s1, end1 := contiguous("first consumer", got1, v1.Offset)
	s2, _ := contiguous("second consumer", got2, v2.Offset)
	mu.Unlock()
	if end1 != v2.Offset {
		t.Errorf("first consumer got output up to %d, the second attached at %d", end1, v2.Offset)
	}
	if !strings.HasPrefix(s1, "more output") || strings.Contains(s1, "for the second") {
		t.Errorf("first consumer got %q", s1)
	}
	if !strings.HasPrefix(s2, "for the second") || !strings.Contains(s2, "state=working") || strings.Contains(s2, "detached") {
		t.Errorf("second consumer got %q", s2)
	}

	if err := hs.h.TerminalKeys(id, []byte("\x1b[I")); err != nil { // a focus report
		t.Fatal(err)
	}
	f.awaitStdin("\x1b[I")
	hs.send(id, "c1", "after focus")
	f.awaitStdin("\x1b[I\x1b[200~after focus\x1b[201~\r")
	m = hs.mark()
	f.report("state=working")
	f.report("state=idle")
	hs.awaitState(m, id, arbiter.StateIdle)
	if err := hs.h.TerminalKeys(id, []byte("abc")); err != nil {
		t.Fatal(err)
	}
	f.awaitStdin("abc")
	hs.send(id, "c2", "after keys")
	time.Sleep(time.Second)
	if bytes.Contains(f.stdin(), []byte("after keys")) {
		t.Error("a delivery went into a person's draft")
	}
	enter := time.Now()
	if err := hs.h.TerminalKeys(id, []byte("\r")); err != nil {
		t.Fatal(err)
	}
	f.awaitStdin("after keys\x1b[201~\r")
	if d := time.Since(enter); d > 5*time.Second {
		t.Errorf("the delivery came %v after the person's Enter, want the 3 s notes quiet", d)
	}

	f.do(fakeOp{Op: "winsize"})
	if ws := f.reply("winsize"); string(ws.Data) != fmt.Sprintf("%dx%d", Size.Rows, Size.Cols) || ws.Err != "" {
		t.Errorf("the program's terminal is %s (%s), want %dx%d", ws.Data, ws.Err, Size.Rows, Size.Cols)
	}
}

// chunk is one piece of output a terminal consumer got.
type chunk struct {
	off  uint64
	data []byte
}

// A program that sends a query and then floods its terminal without
// reading its input is drained.
func TestDrainsFlood(t *testing.T) {
	hs := newHarness(t)
	id := sid("flood.noread")
	f := hs.start(id, "claude")
	m := hs.mark()
	f.do(fakeOp{Op: "flood", N: 4 << 20})
	select {
	case r := <-f.replies:
		if r.Type != "flooded" {
			t.Fatalf("fake answered %+v", r)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("the flood did not drain within 15 s")
	}
	f.report("state=idle")
	hs.awaitKind(m, id, EvReady)
}

// A new Host kills a process tagged with a recorded session before
// it returns.
func TestNewHostSweepsRecordedSessions(t *testing.T) {
	hs := newHarness(t)
	id := sid("sweep")
	hs.start(id, "claude")
	hs.close()
	leftover := exec.Command("sleep", "600")
	leftover.Env = append(os.Environ(), tag(id))
	leftover.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := leftover.Start(); err != nil {
		t.Fatal(err)
	}
	hs.open()
	state := procState(leftover.Process.Pid)
	_ = leftover.Process.Kill() // in case NewHost left it running
	_ = leftover.Wait()
	if state != "Z" {
		t.Errorf("the tagged process is %q when NewHost returns, want killed", state)
	}
}

// The events of one session have consecutive Seq, also when several
// goroutines emit at once. Every harness checks it on cleanup; here two
// sessions report fast.
func TestEventSeq(t *testing.T) {
	hs := newHarness(t)
	ids := []ID{sid("seq-a"), sid("seq-b")}
	m := hs.mark()
	var fs []*fake
	for _, id := range ids {
		f := hs.start(id, "codex")
		fs = append(fs, f)
	}
	for _, f := range fs {
		var b strings.Builder
		b.WriteString("\x1b[?2004h")
		for i := range 50 {
			b.WriteString("\x1b]7501;state=working:app=codex:msg=" + b64(strings.Repeat("x", i+1)) + "\x1b\\")
		}
		f.out(b.String())
		f.report("state=idle")
	}
	for _, id := range ids {
		hs.awaitKind(m, id, EvReady)
		hs.send(id, "c1", "go")
	}
	for i, id := range ids {
		fs[i].awaitStdin("go\x1b[201~\r")
		fs[i].report("state=working")
		hs.awaitInput(m, id, "c1", PhaseStarted)
	}
	hs.checkSeq()
}

// A unit that does not finish within 10 s fails with notice input_stalled;
// the delivery resolves not_started and the session stays up. Meanwhile a
// reply waits for the writer outside the vt lock, so an attach does not wait.
func TestInputStalled(t *testing.T) {
	t.Parallel()
	hs := newHarness(t)
	id := sid("stall.noread")
	f := hs.start(id, "claude")
	hs.ready(id, f)
	m := hs.mark()
	hs.send(id, "c1", strings.Repeat("y", 1<<20)) // more than the terminal buffers
	typed := hs.awaitInput(m, id, "c1", PhaseTyped)
	time.Sleep(300 * time.Millisecond) // the paste takes the writer
	f.out("\x1b[c")                    // a query: its reply waits for the writer
	time.Sleep(300 * time.Millisecond) // the pump reads it
	begin := time.Now()
	if _, _, err := hs.h.AttachTerminal(id, func(uint64, []byte) {}); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(begin); d > time.Second {
		t.Errorf("AttachTerminal waited %v behind a stalled write", d)
	}
	stalled := hs.await(m, id, "input_stalled", func(e Event) bool { return e.Kind == EvNotice && e.Notice == NoticeInputStalled })
	if d := stalled.At.Sub(typed.At); d < 10*time.Second || d > 12*time.Second {
		t.Errorf("input_stalled %v after typed, want 10 s", d)
	}
	hs.awaitInput(m, id, "c1", PhaseNotStarted)
	if infos := hs.h.Sessions(); len(infos) != 1 || !infos[0].Running {
		t.Errorf("Sessions() = %+v, want it still running", infos)
	}
}

// A start checks the preset, the cwd and the record, and a session exists
// once its program has started.
func TestStartChecks(t *testing.T) {
	hs := newHarness(t)
	ctx := context.Background()
	id := sid("checks")
	req := func(preset, cwd string) StartRequest {
		return StartRequest{Session: id, Preset: preset, Cwd: cwd}
	}
	if err := hs.h.Start(ctx, req("no-such-cli", hs.work)); err == nil {
		t.Error("an unknown preset started")
	}
	missing, file := filepath.Join(hs.work, "missing"), filepath.Join(hs.work, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, cwd := range []string{missing, file} {
		if err := hs.h.Start(ctx, req("claude", cwd)); err == nil ||
			!strings.HasPrefix(err.Error(), "session: cwd: ") || !strings.Contains(err.Error(), cwd) {
			t.Errorf("a start in %s: %v, want an error that names the cwd", cwd, err)
		}
	}
	if _, err := os.Stat(filepath.Join(hs.dir, "sessions", string(id)+".json")); !errors.Is(err, os.ErrNotExist) || len(hs.h.Sessions()) != 0 {
		t.Errorf("a failed first start left a session: %v, %+v", err, hs.h.Sessions())
	}
	if err := hs.h.Start(ctx, req("claude", hs.work)); err != nil {
		t.Fatal(err)
	}
	hs.next(id)
	for _, r := range []StartRequest{req("codex", hs.work), req("claude", hs.base)} {
		if err := hs.h.Start(ctx, r); err == nil {
			t.Errorf("start as %s in %s of a session recorded as claude in %s succeeded", r.Preset, r.Cwd, hs.work)
		}
	}
	other := sid("checks-none")
	if _, err := hs.h.Send(ctx, other, "c1", "x"); !errors.Is(err, ErrNotRunning) {
		t.Errorf("send to an unknown session: %v", err)
	}
	if _, err := hs.h.Send(ctx, id, "", "x"); !errors.Is(err, ErrEmptyCommandID) {
		t.Errorf("send without a command ID: %v", err)
	}
	hs.close()
	if err := hs.h.Start(ctx, req("claude", hs.work)); err == nil {
		t.Error("a start after Close succeeded")
	}
	if err := hs.h.TerminalKeys(id, []byte("x")); !errors.Is(err, ErrNotRunning) {
		t.Errorf("keys after Close: %v", err)
	}
}
