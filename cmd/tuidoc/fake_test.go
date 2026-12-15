package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"unsafe"
)

// The test binary doubles as the agent. TestMain puts "claude" and "codex"
// links to it first in PATH, so the presets start it unchanged; fakeEnv, which
// the harness sets in the console's environment, makes it a fake agent driven
// over the test's control socket.
const fakeEnv = "TUIDOC_FAKE"

func TestMain(m *testing.M) {
	if os.Getenv(fakeEnv) != "" {
		os.Exit(fakeMain())
	}
	os.Exit(runTests(m))
}

func runTests(m *testing.M) int {
	exe, err := os.Executable()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	bin, err := os.MkdirTemp("", "console-bin")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	defer os.RemoveAll(bin)
	for _, name := range []string{"claude", "codex"} {
		if err := os.Symlink(exe, filepath.Join(bin, name)); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
	}
	os.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	// A race-enabled fake would sleep 1 s on exit.
	os.Setenv("GORACE", strings.TrimSpace(os.Getenv("GORACE")+" atexit_sleep_ms=0"))
	return m.Run()
}

// fakeMsg goes from the fake to the test.
type fakeMsg struct {
	Type string   `json:"type"` // hello, stdin or winsize
	Argv []string `json:"argv,omitempty"`
	Data []byte   `json:"data,omitempty"`
	Err  string   `json:"err,omitempty"`
}

// fakeOp goes from the test to the fake.
type fakeOp struct {
	Op   string `json:"op"` // write or winsize
	Data []byte `json:"data,omitempty"`
}

// fakeMain is the fake agent. It says hello with its argv, reports what it
// reads from its terminal, and does what the test asks: write output (OSC
// 7501 among it) or report its terminal's size.
// It ends on the hang-up, as a TUI does.
func fakeMain() int {
	if err := makeRaw(0); err != nil {
		return 101
	}
	c, err := net.Dial("unix", os.Getenv(fakeEnv))
	if err != nil {
		return 102
	}
	var mu sync.Mutex
	enc := json.NewEncoder(c)
	send := func(m fakeMsg) {
		mu.Lock()
		defer mu.Unlock()
		_ = enc.Encode(m)
	}
	send(fakeMsg{Type: "hello", Argv: os.Args})
	go func() {
		buf := make([]byte, 64<<10)
		for {
			n, err := os.Stdin.Read(buf)
			if n > 0 {
				send(fakeMsg{Type: "stdin", Data: bytes.Clone(buf[:n])})
			}
			if err != nil {
				return
			}
		}
	}()
	dec := json.NewDecoder(c)
	for {
		var op fakeOp
		if dec.Decode(&op) != nil {
			return 0 // the test is gone
		}
		switch op.Op {
		case "write":
			_, _ = os.Stdout.Write(op.Data)
		case "winsize":
			var ws struct{ Rows, Cols, X, Y uint16 }
			msg := fakeMsg{Type: "winsize"}
			if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, 0, syscall.TIOCGWINSZ, uintptr(unsafe.Pointer(&ws))); e != 0 {
				msg.Err = e.Error()
			}
			msg.Data = fmt.Appendf(nil, "%dx%d", ws.Rows, ws.Cols)
			send(msg)
		}
	}
}

// makeRaw puts the terminal on fd into raw mode, as an agent's TUI does: no
// echo, no line editing, no signals from keys, no output processing.
func makeRaw(fd int) error {
	var t syscall.Termios
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), syscall.TCGETS, uintptr(unsafe.Pointer(&t))); e != 0 {
		return e
	}
	t.Iflag &^= syscall.IGNBRK | syscall.BRKINT | syscall.PARMRK | syscall.ISTRIP | syscall.INLCR | syscall.IGNCR | syscall.ICRNL | syscall.IXON
	t.Oflag &^= syscall.OPOST
	t.Lflag &^= syscall.ECHO | syscall.ECHONL | syscall.ICANON | syscall.ISIG | syscall.IEXTEN
	t.Cflag &^= syscall.CSIZE | syscall.PARENB
	t.Cflag |= syscall.CS8
	t.Cc[syscall.VMIN], t.Cc[syscall.VTIME] = 1, 0
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), syscall.TCSETS, uintptr(unsafe.Pointer(&t))); e != 0 {
		return e
	}
	return nil
}
