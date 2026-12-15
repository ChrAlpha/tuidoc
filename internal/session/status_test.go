package session

import (
	"fmt"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/ChrAlpha/tuidoc/internal/arbiter"
	"github.com/ChrAlpha/tuidoc/internal/vt"
)

func rep(state vt.ProgramState, id string) vt.ProgramStatus {
	return vt.ProgramStatus{State: state, ID: id, Msg: id}
}

func blocked(id string, kind vt.BlockedKind) vt.ProgramStatus {
	return vt.ProgramStatus{State: vt.ProgramBlocked, ID: id, Kind: kind, Msg: "blocked " + id}
}

func TestEffectiveState(t *testing.T) {
	for _, tc := range []struct {
		name    string
		reports []vt.ProgramStatus
		want    effective
	}{
		{"nothing reported", nil, effective{}},
		{"root", []vt.ProgramStatus{rep(vt.ProgramIdle, ""), rep(vt.ProgramWorking, "")}, effective{arbiter.StateWorking, 0, ""}},
		{"root error", []vt.ProgramStatus{rep(vt.ProgramError, "")}, effective{arbiter.StateError, 0, ""}},
		{"children alone", []vt.ProgramStatus{rep(vt.ProgramWorking, "a")}, effective{}},
		{"a blocked child blocks", []vt.ProgramStatus{rep(vt.ProgramIdle, ""), blocked("startup/trust", vt.BlockedPermission)},
			effective{arbiter.StateBlocked, vt.BlockedPermission, "blocked startup/trust"}},
		{"a blocked child alone blocks", []vt.ProgramStatus{blocked("startup/trust", vt.BlockedAuth)},
			effective{arbiter.StateBlocked, vt.BlockedAuth, "blocked startup/trust"}},
		{"the blocked root first", []vt.ProgramStatus{blocked("a", vt.BlockedAuth), blocked("", vt.BlockedQuestion)},
			effective{arbiter.StateBlocked, vt.BlockedQuestion, "blocked "}},
		{"the child reported longest ago first", []vt.ProgramStatus{blocked("b", vt.BlockedAuth), blocked("a", vt.BlockedQuestion)},
			effective{arbiter.StateBlocked, vt.BlockedAuth, "blocked b"}},
		{"a report replaces its record", []vt.ProgramStatus{rep(vt.ProgramIdle, ""), blocked("a", vt.BlockedAuth), rep(vt.ProgramDone, "a")},
			effective{arbiter.StateIdle, 0, ""}},
		{"clear with an ID drops the record and its descendants", []vt.ProgramStatus{
			rep(vt.ProgramDone, ""), blocked("a", vt.BlockedAuth), blocked("a/b", vt.BlockedAuth), rep(vt.ProgramClear, "a"),
		}, effective{arbiter.StateDone, 0, ""}},
		{"clear with an ID keeps a sibling with the same prefix", []vt.ProgramStatus{
			rep(vt.ProgramIdle, ""), blocked("ab", vt.BlockedQuestion), rep(vt.ProgramClear, "a"),
		}, effective{arbiter.StateBlocked, vt.BlockedQuestion, "blocked ab"}},
		{"clear without an ID drops everything", []vt.ProgramStatus{rep(vt.ProgramIdle, ""), blocked("a", vt.BlockedAuth), rep(vt.ProgramClear, "")},
			effective{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var rs records
			for _, r := range tc.reports {
				rs.apply(r)
			}
			if got := rs.effective(); got != tc.want {
				t.Errorf("effective = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestRecordsAreBounded(t *testing.T) {
	var rs records
	rs.apply(rep(vt.ProgramIdle, ""))
	rs.apply(blocked("first", vt.BlockedAuth))
	for i := range 300 {
		rs.apply(rep(vt.ProgramWorking, fmt.Sprint(i)))
		if i == 100 {
			rs.apply(blocked("first", vt.BlockedAuth)) // reported again: now among the newest
		}
	}
	if n := len(rs.children); n != 255 {
		t.Fatalf("%d child records beside the root, want 255", n)
	}
	ids := make([]string, len(rs.children))
	for i, c := range rs.children {
		ids[i] = c.ID
	}
	if slices.Contains(ids, "45") || !slices.Contains(ids, "46") || !slices.Contains(ids, "first") || ids[len(ids)-1] != "299" {
		t.Errorf("kept %v, want the 255 reported last", ids)
	}
	rs.apply(rep(vt.ProgramClear, "first"))
	if got := rs.effective(); got.State != arbiter.StateIdle {
		t.Errorf("effective = %+v, want idle", got)
	}
}

func TestKeyClassification(t *testing.T) {
	for _, tc := range []struct {
		keys        string
		opens, ends bool
	}{
		{"abc", true, false},
		{"\x1b[A", true, false}, // Up recalls a prompt into the composer
		{"\x15", true, false},   // Ctrl+U clears one line only
		{"\x1b", true, false},
		{"\r", true, true},
		{"hello\r", true, true},
		{"\x03", true, true},
		{"\x1b[13u", true, true},
		{"\x1b[99;5u", true, true},
		{"\x1b[I", false, false},
		{"\x1b[O\x1b[I", false, false},
		{"\x1b[<0;10;5M\x1b[<0;10;5m", false, false}, // SGR mouse press and release
		{"\x1b[<35;120;40M", false, false},
		{"\x1b[M !!", false, false},     // X10 mouse
		{"\x1b[32;10;5M", false, false}, // URXVT mouse
		{"\x1b[I\x1b[<0;1;1M", false, false},
		{"\x1b[Ia", true, false},
		{"\x1b[<0;10;5Mq", true, false},
		{"\x1b[<0;10", true, false}, // not a whole report
		{"\x1b[M !", true, false},
		{"", false, false},
	} {
		if opens, ends := opensDraft([]byte(tc.keys)), opensDraft([]byte(tc.keys)) && endsDraft([]byte(tc.keys)); opens != tc.opens || ends != tc.ends {
			t.Errorf("keys %q: opens %v, ends %v; want %v, %v", tc.keys, opens, ends, tc.opens, tc.ends)
		}
	}
}

// statusRun is a run without a program, for the status logic alone.
func statusRun(t *testing.T) (*run, func() []Event) {
	var mu sync.Mutex
	var events []Event
	h := &Host{incarnation: "test", cfg: Config{Sink: func(e Event) {
		mu.Lock()
		defer mu.Unlock()
		events = append(events, e)
	}}}
	s := &session{h: h, id: "s"}
	r := newRun(s)
	r.log = testLog(t)
	s.run = r
	r.readyTimer = time.AfterFunc(readyWait, r.readyTimedOut)
	return r, func() []Event {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(events)
	}
}

func kinds(es []Event) []string {
	var ks []string
	for _, e := range es {
		k := string(e.Kind)
		switch e.Kind {
		case EvStatus:
			k += " " + e.State.String()
		case EvNotice:
			k += " " + e.Notice
		}
		ks = append(ks, k)
	}
	return ks
}

// The ready timer tells once, 60 s after the launch, that no root report
// other than blocked came; blocked root reports and child records do not
// make a program ready.
func TestReadyTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r, events := statusRun(t)
		defer r.arb.Close()
		r.apply(blocked("", vt.BlockedPermission))
		r.apply(rep(vt.ProgramIdle, "startup/update"))
		time.Sleep(60*time.Second - time.Nanosecond)
		synctest.Wait()
		if got := kinds(events()); !slices.Equal(got, []string{"status blocked"}) {
			t.Fatalf("events before 60 s: %v", got)
		}
		time.Sleep(time.Nanosecond)
		synctest.Wait()
		time.Sleep(time.Hour)
		r.apply(rep(vt.ProgramIdle, ""))
		want := []string{"status blocked", "notice ready_timeout", "status idle", "ready"}
		if got := kinds(events()); !slices.Equal(got, want) {
			t.Errorf("events %v, want %v", got, want)
		}
	})
	synctest.Test(t, func(t *testing.T) {
		r, events := statusRun(t)
		defer r.arb.Close()
		time.Sleep(59 * time.Second)
		r.apply(rep(vt.ProgramWorking, ""))
		time.Sleep(time.Hour)
		synctest.Wait()
		if got, want := kinds(events()), []string{"status working", "ready"}; !slices.Equal(got, want) {
			t.Errorf("events %v, want %v", got, want)
		}
	})
}
