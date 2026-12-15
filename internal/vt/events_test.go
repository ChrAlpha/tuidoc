package vt_test

import (
	"encoding/json"
	"testing"

	"github.com/ChrAlpha/tuidoc/internal/vt"
)

// recorder is a terminal with both events.
type recorder struct {
	*vt.Terminal
	replies  string
	statuses []vt.ProgramStatus
}

func newRecorder(t *testing.T) *recorder {
	t.Helper()
	r := &recorder{}
	tm, err := vt.New(vt.Options{
		Size: vt.Size{Cols: 80, Rows: 24},
		Events: vt.Events{
			Reply:         func(b []byte) { r.replies += string(b) },
			ProgramStatus: func(s vt.ProgramStatus) { r.statuses = append(r.statuses, s) },
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	r.Terminal = tm
	return r
}

// asks writes output and checks the reply, which is written at once.
func (r *recorder) asks(t *testing.T, output, want string) {
	t.Helper()
	r.replies = ""
	_, _ = r.Write([]byte(output))
	if r.replies != want {
		t.Fatalf("%q: reply %q, want %q", output, r.replies, want)
	}
}

// Queries are answered by the terminal itself, so that a program runs without
// a client attached.
func TestLocalReplies(t *testing.T) {
	r := newRecorder(t)
	const support = "?:states=idle,working,done,blocked,error:kinds=permission,question,auth"
	r.asks(t, "\x1b[c", "\x1b[?62;22c")
	r.asks(t, "\x1b[0c", "\x1b[?62;22c")
	r.asks(t, "\x1b[>0q", "\x1bP>|vtcore\x1b\\")
	r.asks(t, "\x1b]7501;?\x1b\\", "\x1b]7501;"+support+"\x1b\\")
	r.asks(t, "\x1b]7501;?\x07", "\x1b]7501;"+support+"\x07")
	r.asks(t, "\x1b[6n", "\x1b[1;1R")
	// Split anywhere, the answers come once the queries are complete.
	r.asks(t, "\x1b]75", "")
	r.asks(t, "01;?", "")
	r.asks(t, "\x1b\\\x1b[", "\x1b]7501;"+support+"\x1b\\")
	r.asks(t, "c", "\x1b[?62;22c")
	if len(r.statuses) != 0 {
		t.Fatalf("queries reported %+v", r.statuses)
	}

	// Without ProgramStatus, programs are told nothing about the protocol.
	var replies string
	tm, err := vt.New(vt.Options{
		Size:   vt.Size{Cols: 80, Rows: 24},
		Events: vt.Events{Reply: func(b []byte) { replies += string(b) }},
	})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = tm.Write([]byte("\x1b]7501;?\x1b\\\x1b[>q"))
	if want := "\x1bP>|vtcore\x1b\\"; replies != want {
		t.Fatalf("reply %q, want %q", replies, want)
	}
}

func TestProgramStatus(t *testing.T) {
	r := newRecorder(t)
	for _, c := range []struct {
		in   string
		want vt.ProgramStatus
	}{
		{"state=idle", vt.ProgramStatus{State: vt.ProgramIdle}},
		// "UnVubmluZyB0ZXN0cw==" is "Running tests".
		{"state=working:app=claude-code:progress=40:msg=UnVubmluZyB0ZXN0cw==",
			vt.ProgramStatus{State: vt.ProgramWorking, App: "claude-code", Progress: 40, HasProgress: true, Msg: "Running tests"}},
		{"state=working", vt.ProgramStatus{State: vt.ProgramWorking}},
		{"state=done:id=task/1", vt.ProgramStatus{State: vt.ProgramDone, ID: "task/1"}},
		// "QXBwcm92ZT8" is "Approve?", without padding.
		{"state=blocked:kind=permission:title=QXBwcm92ZT8", vt.ProgramStatus{State: vt.ProgramBlocked, Kind: vt.BlockedPermission, Title: "Approve?"}},
		{"state=blocked:kind=question:progress=10", vt.ProgramStatus{State: vt.ProgramBlocked, Kind: vt.BlockedQuestion, Progress: 10, HasProgress: true}},
		{"state=blocked:kind=auth", vt.ProgramStatus{State: vt.ProgramBlocked, Kind: vt.BlockedAuth}},
		{"state=blocked", vt.ProgramStatus{State: vt.ProgramBlocked, Kind: vt.BlockedUnsaid}},
		// A kind and a progress only belong to some states.
		{"state=error:kind=auth:progress=5", vt.ProgramStatus{State: vt.ProgramError}},
		{"state=clear:id=task", vt.ProgramStatus{State: vt.ProgramClear, ID: "task"}},
		{"state=clear", vt.ProgramStatus{State: vt.ProgramClear}},
	} {
		r.statuses = nil
		_, _ = r.Write([]byte("\x1b]7501;" + c.in + "\x07"))
		if len(r.statuses) != 1 || r.statuses[0] != c.want {
			t.Fatalf("%q: %+v, want %+v", c.in, r.statuses, c.want)
		}
	}

	// Reports that break the protocol are dropped whole: an unknown state, a
	// text that is not base64 or has a control character ("YQpi" is "a\nb"),
	// and a malformed id.
	r.statuses = nil
	for _, in := range []string{"state=sleeping", "", "state=done:msg=Y", "state=done:msg=YQpi", "state=idle:id=a//b"} {
		_, _ = r.Write([]byte("\x1b]7501;" + in + "\x1b\\"))
	}
	if len(r.statuses) != 0 {
		t.Fatalf("invalid reports gave %+v", r.statuses)
	}

	// A full reset clears every record.
	_, _ = r.Write([]byte("\x1bc"))
	if len(r.statuses) != 1 || r.statuses[0] != (vt.ProgramStatus{State: vt.ProgramClear}) {
		t.Fatalf("reset gave %+v", r.statuses)
	}
}

// A kind goes on the wire by its name in the protocol.
func TestBlockedKindMarshalText(t *testing.T) {
	for k, want := range map[vt.BlockedKind]string{
		vt.BlockedUnsaid:     `""`,
		vt.BlockedPermission: `"permission"`,
		vt.BlockedQuestion:   `"question"`,
		vt.BlockedAuth:       `"auth"`,
	} {
		if got, err := json.Marshal(k); err != nil || string(got) != want {
			t.Fatalf("%d: %s %v, want %s", k, got, err, want)
		}
	}
}
