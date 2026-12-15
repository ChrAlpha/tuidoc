package pty

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"syscall"
	"testing"
	"testing/synctest"
	"time"
)

// procStat returns the fields of /proc/<pid>/stat after the command name, or
// nil once the process is gone.
func procStat(t *testing.T, pid int) []string {
	t.Helper()
	stat, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatalf("reading stat of %d: %v", pid, err)
	}
	return statFields(stat)
}

// execedSleep reports whether pid has replaced itself with sleep, which in these
// tests happens after it has set up its signal dispositions.
func execedSleep(t *testing.T, pid int) bool {
	t.Helper()
	comm, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/comm")
	return err == nil && string(comm) == "sleep\n"
}

func running(t *testing.T, pid int) bool {
	t.Helper()
	f := procStat(t, pid)
	return f != nil && f[0] != "Z" && f[0] != "X"
}

func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !cond(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting until %s", what)
		}
	}
}

func atoi(t *testing.T, s string) int {
	t.Helper()
	n, err := strconv.Atoi(s)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestStatFields(t *testing.T) {
	// The command name may contain spaces and ')' that mimic the fields after it.
	f := statFields([]byte("4242 (x) S 1 1 1) R 100 200 300 0 -1\n"))
	if f[0] != "R" || f[2] != "200" || f[3] != "300" {
		t.Fatalf("statFields = %q, want state R, process group 200, session 300", f)
	}
}

func TestCloseKillsProcessTree(t *testing.T) {
	term := start(t, Command{Path: "sh"})
	// Job control moves the background job into a process group of its own,
	// out of reach of the group kill, and ignoring SIGHUP lets it outlive the
	// terminal hangup: only the session sweep can kill it.
	send(t, term, "set -m; (trap '' HUP; exec sleep 60) & echo BG=$!\n")
	bg := atoi(t, expect(t, term, `BG=(\d+)`)[1])
	sid := strconv.Itoa(term.Pid())
	eventually(t, "the background job runs sleep in its own process group", func() bool {
		f := procStat(t, bg)
		return execedSleep(t, bg) && f[2] != sid && f[3] == sid
	})

	if err := term.Shutdown(0); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	if running(t, bg) {
		t.Fatalf("background job %d still running after Shutdown", bg)
	}
}

func TestCloseAfterExitKillsOrphans(t *testing.T) {
	term := start(t, Command{Path: "sh", Args: []string{"-c", "(trap '' HUP; exec sleep 60) & echo BG=$!; read line"}})
	bg := atoi(t, expect(t, term, `BG=(\d+)`)[1])
	// Let the shell exit only once the orphan ignores the SIGHUP its exit sends.
	eventually(t, "the orphan runs sleep", func() bool { return execedSleep(t, bg) })
	send(t, term, "\n")
	if st := wait(t, term); st != (ExitStatus{}) {
		t.Fatalf("Wait = %+v, want exit 0", st)
	}
	// The exited program stays a zombie, which keeps its PID, the session ID
	// Shutdown sweeps, from being reused.
	if f := procStat(t, term.Pid()); f == nil || f[0] != "Z" {
		t.Fatalf("exited program has stat %q, want a zombie", f)
	}
	if !running(t, bg) {
		t.Fatalf("orphan %d not running before Shutdown", bg)
	}

	if err := term.Shutdown(0); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	if running(t, bg) {
		t.Fatalf("orphan %d still running after Shutdown", bg)
	}
	if st, err := term.Wait(); st != (ExitStatus{}) || err != nil {
		t.Fatalf("Wait after Shutdown = %+v, %v; want exit 0", st, err)
	}
}

func TestSweepUntilNone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// It sweeps again until a sweep finds none left running.
		alive := []int{2, 1, 0}
		sweeps := 0
		err := sweepUntilNone("processes", func() (int, error) {
			sweeps++
			return alive[sweeps-1], nil
		})
		if err != nil || sweeps != 3 {
			t.Errorf("sweepUntilNone = %v after %d sweeps; want nil after 3", err, sweeps)
		}

		// It gives up once killTimeout has passed.
		begin := time.Now()
		err = sweepUntilNone("tagged processes", func() (int, error) { return 1, nil })
		if elapsed := time.Since(begin); elapsed < killTimeout || elapsed > killTimeout+killPoll {
			t.Errorf("gave up after %v, want %v", elapsed, killTimeout)
		}
		if want := "pty: 1 tagged processes survived SIGKILL"; err == nil || err.Error() != want {
			t.Errorf("error = %v, want %q", err, want)
		}

		// A failed sweep ends it at once.
		failed := errors.New("no /proc")
		if err := sweepUntilNone("processes", func() (int, error) { return 0, failed }); err != failed {
			t.Errorf("error = %v, want %v", err, failed)
		}
	})
}

// testEntry returns an environment entry that no process outside the test
// carries, not even one of the same test run by another test binary.
func testEntry(t *testing.T) string {
	return fmt.Sprintf("PTY_TEST_TAG=%d-%s", os.Getpid(), t.Name())
}

// TestSweepTagged checks the count that makes KillTagged scan again: a sweep
// counts each tagged process it kills, and a sweep after they are gone counts
// none.
func TestSweepTagged(t *testing.T) {
	entry := testEntry(t)
	cmd := exec.Command("sleep", "60")
	cmd.Env = append(os.Environ(), entry)
	if err := cmd.Start(); err != nil {
		t.Fatalf("starting the tagged process: %v", err)
	}
	tags := map[string]bool{entry: true}
	if alive, err := sweepTagged(tags); alive != 1 || err != nil {
		t.Errorf("sweepTagged = %d, %v; want 1, nil", alive, err)
	}
	if err := cmd.Wait(); cmd.ProcessState.Sys().(syscall.WaitStatus).Signal() != syscall.SIGKILL {
		t.Fatalf("tagged process ended with %v, want SIGKILL", err)
	}
	if alive, err := sweepTagged(tags); alive != 0 || err != nil {
		t.Errorf("sweepTagged once the tagged process is gone = %d, %v; want 0, nil", alive, err)
	}
}

func TestShutdownKillsAfterGrace(t *testing.T) {
	// Both the program and its background job ignore the hangup, and job
	// control moves the job into a process group of its own: the group kill
	// reaches the program, only the session sweep reaches the job.
	term := start(t, Command{Path: "sh", Args: []string{"-c", "trap '' HUP; set -m; sleep 60 & echo BG=$!; exec sleep 60"}})
	bg := atoi(t, expect(t, term, `BG=(\d+)\s`)[1])
	sid := strconv.Itoa(term.Pid())
	eventually(t, "both run sleep, the background job in its own process group", func() bool {
		f := procStat(t, bg)
		return execedSleep(t, term.Pid()) && execedSleep(t, bg) && f[2] != sid && f[3] == sid
	})

	const grace = 500 * time.Millisecond
	begin := time.Now()
	if err := term.Shutdown(grace); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	if elapsed := time.Since(begin); elapsed < grace {
		t.Errorf("Shutdown returned after %v, before the %v grace ended", elapsed, grace)
	}
	if st, want := wait(t, term), (ExitStatus{Code: -1, Signal: syscall.SIGKILL}); st != want {
		t.Errorf("Wait = %+v, want %+v", st, want)
	}
	if running(t, bg) {
		t.Errorf("background job %d still running after Shutdown", bg)
	}
}

func TestKillTagged(t *testing.T) {
	entry := testEntry(t)
	t.Cleanup(func() { _ = KillTagged(entry) })
	// The program starts a setsid grandchild and a double-forked process that
	// also left the session. Both carry the entry they inherited and outlive
	// the session kill, like a Claude Code tool shell.
	term := start(t, Command{
		Path: "sh",
		Args: []string{"-c", "setsid sleep 60 & echo SETSID=$!; setsid sh -c 'sleep 60 & echo DAEMON=$!'; exec sleep 60"},
		Env:  append(os.Environ(), entry),
	})
	m := expect(t, term, `SETSID=(\d+)\s[\s\S]*DAEMON=(\d+)\s`)
	tagged := []int{atoi(t, m[1]), atoi(t, m[2])}
	// A process of the same user whose entries only resemble the tag.
	other := exec.Command("sleep", "60")
	other.Env = append(os.Environ(), entry+"x", "X"+entry)
	if err := other.Start(); err != nil {
		t.Fatalf("starting the untagged process: %v", err)
	}
	t.Cleanup(func() {
		_ = other.Process.Kill()
		_ = other.Wait()
	})
	sid := strconv.Itoa(term.Pid())
	for _, pid := range tagged {
		eventually(t, fmt.Sprintf("process %d runs sleep outside the session", pid), func() bool {
			f := procStat(t, pid)
			return execedSleep(t, pid) && f[3] != sid
		})
	}
	eventually(t, "the untagged process runs sleep", func() bool { return execedSleep(t, other.Process.Pid) })

	if err := term.Shutdown(0); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	for _, pid := range tagged {
		if !running(t, pid) {
			t.Fatalf("process %d did not outlive the session kill", pid)
		}
	}
	if err := KillTagged(entry); err != nil {
		t.Fatalf("KillTagged: %v", err)
	}
	for _, pid := range tagged {
		if running(t, pid) {
			t.Errorf("tagged process %d still running after KillTagged", pid)
		}
	}
	if !running(t, other.Process.Pid) {
		t.Errorf("KillTagged killed process %d, which does not carry the entry", other.Process.Pid)
	}
}

// TestKillTaggedSparesCaller runs KillTagged in a child of the test that
// carries the entry itself.
func TestKillTaggedSparesCaller(t *testing.T) {
	if entry := os.Getenv("PTY_TEST_SWEEP"); entry != "" {
		if err := KillTagged(entry); err != nil {
			t.Fatalf("KillTagged: %v", err)
		}
		return
	}
	entry := testEntry(t)
	child := exec.Command(os.Args[0], "-test.run=^TestKillTaggedSparesCaller$")
	child.Env = append(os.Environ(), entry, "PTY_TEST_SWEEP="+entry)
	if out, err := child.CombinedOutput(); err != nil {
		t.Fatalf("child carrying the entry: %v\n%s", err, out)
	}
}
