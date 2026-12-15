package pty

import (
	"bytes"
	"errors"
	"io"
	"os"
	"regexp"
	"runtime"
	"syscall"
	"testing"
	"time"
)

// start starts c and closes the terminal when the test ends.
func start(t *testing.T, c Command) *Terminal {
	t.Helper()
	term, err := Start(c)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() {
		if err := term.Shutdown(0); err != nil {
			t.Errorf("Shutdown: %v", err)
		}
	})
	return term
}

func send(t *testing.T, term *Terminal, input string) {
	t.Helper()
	if _, err := io.WriteString(term, input); err != nil {
		t.Fatalf("Write: %v", err)
	}
}

// expect reads terminal output until it matches pattern and returns the
// submatches. The terminal echoes shell input, so pattern must match only what
// the command computes, not the command line itself.
func expect(t *testing.T, term *Terminal, pattern string) []string {
	t.Helper()
	re := regexp.MustCompile(pattern)
	if err := term.master.SetReadDeadline(time.Now().Add(10 * time.Second)); err != nil {
		t.Fatalf("SetReadDeadline: %v", err)
	}
	defer term.master.SetReadDeadline(time.Time{})
	var out []byte
	buf := make([]byte, 4096)
	for {
		n, err := term.Read(buf)
		out = append(out, buf[:n]...)
		if m := re.FindStringSubmatch(string(out)); m != nil {
			return m
		}
		if err != nil {
			t.Fatalf("reading until %q: %v\noutput: %q", pattern, err, out)
		}
	}
}

// readAll reads terminal output until io.EOF.
func readAll(t *testing.T, term *Terminal) string {
	t.Helper()
	if err := term.master.SetReadDeadline(time.Now().Add(10 * time.Second)); err != nil {
		t.Fatalf("SetReadDeadline: %v", err)
	}
	out, err := io.ReadAll(term)
	if err != nil {
		t.Fatalf("reading until EOF: %v\noutput: %q", err, out)
	}
	return string(out)
}

func wait(t *testing.T, term *Terminal) ExitStatus {
	t.Helper()
	select {
	case <-term.Done():
	case <-time.After(10 * time.Second):
		t.Fatal("program did not exit")
	}
	st, err := term.Wait()
	if err != nil {
		t.Fatalf("Wait: %v", err)
	}
	return st
}

func TestInteractiveShell(t *testing.T) {
	term := start(t, Command{Path: "sh"})
	send(t, term, "echo $((6*7))\n")
	expect(t, term, `\b42\b`)
	send(t, term, "exit 3\n")
	readAll(t, term)

	want := ExitStatus{Code: 3}
	if st := wait(t, term); st != want {
		t.Fatalf("Wait = %+v, want %+v", st, want)
	}
	if st, err := term.Wait(); st != want || err != nil {
		t.Fatalf("second Wait = %+v, %v; want %+v, nil", st, err, want)
	}
}

func TestExitStatus(t *testing.T) {
	for _, tc := range []struct {
		name   string
		script string
		output string
		want   ExitStatus
	}{
		{"exit", "echo out; echo err >&2; exit 7", "out\r\nerr\r\n", ExitStatus{Code: 7}},
		{"signal", "kill -TERM $$", "", ExitStatus{Code: -1, Signal: syscall.SIGTERM}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			term := start(t, Command{Path: "sh", Args: []string{"-c", tc.script}})
			if out := readAll(t, term); out != tc.output {
				t.Errorf("output = %q, want %q", out, tc.output)
			}
			if st := wait(t, term); st != tc.want {
				t.Errorf("Wait = %+v, want %+v", st, tc.want)
			}
		})
	}
}

// TestShutdownGrace runs a program that ends on the hangup after a second spent
// as if flushing its work. Shutdown gives it that second; Shutdown(0)
// does not. The program's background job ignores the hangup, so only
// the kill that follows the wait ends it, also when the program has exited by
// itself.
func TestShutdownGrace(t *testing.T) {
	const grace = 10 * time.Second
	killed := ExitStatus{Code: -1, Signal: syscall.SIGKILL}
	for _, tc := range []struct {
		name     string
		shutdown func(*Terminal) error
		want     ExitStatus
	}{
		// Exit code 7 shows that the program ended by itself: no SIGKILL reached it.
		{"Shutdown(grace)", func(term *Terminal) error { return term.Shutdown(grace) }, ExitStatus{Code: 7}},
		{"Shutdown(0)", func(term *Terminal) error { return term.Shutdown(0) }, killed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			term := start(t, Command{Path: "sh", Args: []string{"-c", "trap 'sleep 1; exit 7' HUP; (trap '' HUP; exec sleep 60) & echo BG=$!; wait"}})
			bg := atoi(t, expect(t, term, `BG=(\d+)\s`)[1])
			eventually(t, "the background job runs sleep", func() bool { return execedSleep(t, bg) })
			begin := time.Now()
			if err := tc.shutdown(term); err != nil {
				t.Fatalf("shutdown: %v", err)
			}
			if elapsed := time.Since(begin); elapsed >= grace {
				t.Errorf("shutdown returned after %v, want before the %v grace ends", elapsed, grace)
			}
			if st, err := term.Wait(); st != tc.want || err != nil {
				t.Errorf("Wait = %+v, %v; want %+v", st, err, tc.want)
			}
			if running(t, bg) {
				t.Errorf("background job %d still running after shutdown", bg)
			}
			// Every later call returns the same result at once, whatever its grace.
			if err := term.Shutdown(time.Hour); err != nil {
				t.Errorf("later Shutdown: %v", err)
			}
		})
	}
}

func TestStartEnvAndDir(t *testing.T) {
	dir := t.TempDir()
	term := start(t, Command{
		Path: "sh",
		Args: []string{"-c", `printf '%s|%s' "$PTY_TEST" "$PWD"`},
		Dir:  dir,
		Env:  []string{"PTY_TEST=value"},
	})
	if out, want := readAll(t, term), "value|"+dir; out != want {
		t.Fatalf("output = %q, want %q", out, want)
	}
}

func TestStartMissingProgram(t *testing.T) {
	if _, err := Start(Command{Path: "pty-test-no-such-program"}); err == nil {
		t.Fatal("Start succeeded for a missing program")
	}
}

func TestDefaultSize(t *testing.T) {
	term := start(t, Command{Path: "stty", Args: []string{"size"}})
	if out, want := readAll(t, term), "24 80\r\n"; out != want {
		t.Fatalf("stty size = %q, want %q", out, want)
	}
}

func TestStartSize(t *testing.T) {
	term := start(t, Command{Path: "sh", Size: Size{Cols: 100, Rows: 30}})
	send(t, term, "stty size\n")
	expect(t, term, `\b30 100\b`)
}

func TestReadDeadline(t *testing.T) {
	term := start(t, Command{Path: "cat"})
	if err := term.master.SetReadDeadline(time.Now().Add(100 * time.Millisecond)); err != nil {
		t.Fatalf("SetReadDeadline: %v", err)
	}
	if n, err := term.Read(make([]byte, 64)); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("Read on an idle terminal = %d, %v; want os.ErrDeadlineExceeded", n, err)
	}
	// The terminal stays usable once the deadline is lifted.
	send(t, term, "ping\n")
	expect(t, term, "ping")
}

// fillInput writes complete lines to a terminal whose program never reads, so
// the line discipline runs out of room and Write blocks. Partial lines would
// not do: canonical mode discards input past a full buffer instead.
var fillInput = bytes.Repeat([]byte("x\n"), 1<<20)

func TestWriteDeadline(t *testing.T) {
	term := start(t, Command{Path: "sleep", Args: []string{"60"}})
	if err := term.SetWriteDeadline(time.Now().Add(100 * time.Millisecond)); err != nil {
		t.Fatalf("SetWriteDeadline: %v", err)
	}
	n, err := term.Write(fillInput)
	if !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("Write = %d, %v; want os.ErrDeadlineExceeded", n, err)
	}
	if n >= len(fillInput) {
		t.Fatalf("Write wrote %d of %d bytes before its deadline", n, len(fillInput))
	}
}

// testCloseInterrupts runs op, which must block on an idle terminal, closes
// the terminal and checks that op fails with os.ErrClosed and that no
// goroutine outlives the terminal.
func testCloseInterrupts(t *testing.T, op func(*Terminal) error) {
	before := runtime.NumGoroutine()
	term, err := Start(Command{Path: "sleep", Args: []string{"60"}})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	errc := make(chan error, 1)
	go func() { errc <- op(term) }()
	time.Sleep(100 * time.Millisecond) // let op block

	if err := term.Shutdown(0); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	select {
	case err := <-errc:
		if !errors.Is(err, os.ErrClosed) {
			t.Fatalf("op interrupted by Shutdown returned %v, want os.ErrClosed", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Shutdown did not interrupt op")
	}
	if err := term.Shutdown(0); err != nil {
		t.Fatalf("second Shutdown: %v", err)
	}

	deadline := time.Now().Add(5 * time.Second)
	for runtime.NumGoroutine() > before {
		if time.Now().After(deadline) {
			buf := make([]byte, 1<<20)
			t.Fatalf("%d goroutines left, %d before Start:\n%s",
				runtime.NumGoroutine(), before, buf[:runtime.Stack(buf, true)])
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestCloseUnblocksRead(t *testing.T) {
	testCloseInterrupts(t, func(term *Terminal) error {
		_, err := term.Read(make([]byte, 64))
		return err
	})
}

func TestCloseUnblocksWrite(t *testing.T) {
	testCloseInterrupts(t, func(term *Terminal) error {
		_, err := term.Write(fillInput)
		return err
	})
}
