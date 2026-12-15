package session

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

// The test binary doubles as the agent. TestMain puts "claude" and "codex"
// links to it first in PATH, so the presets start it unchanged, and points
// fakeEnv at a control socket, which makes it a fake agent driven over that
// socket. A fake whose session ID holds ".nohup" ignores SIGHUP, and one whose
// ID holds ".noread" never reads its terminal.
const fakeEnv = "TUIDOC_FAKE" // the control socket of the tests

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
	bin, err := os.MkdirTemp("", "session-bin")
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
	ln, err := net.Listen("unix", filepath.Join(bin, "ctl.sock"))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	defer ln.Close()
	go acceptFakes(ln)
	os.Setenv(fakeEnv, ln.Addr().String())
	os.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	// A race-enabled fake would sleep 1 s on exit.
	os.Setenv("GORACE", strings.TrimSpace(os.Getenv("GORACE")+" atexit_sleep_ms=0"))
	return m.Run()
}

// fakeMsg goes from the fake to the test.
type fakeMsg struct {
	Type string   `json:"type"` // hello, stdin, grandchild, flooded or winsize
	PID  int      `json:"pid,omitempty"`
	Argv []string `json:"argv,omitempty"`
	Env  []string `json:"env,omitempty"`
	At   int64    `json:"at,omitempty"` // UnixNano of a stdin read
	Data []byte   `json:"data,omitempty"`
	Err  string   `json:"err,omitempty"`
}

// fakeOp goes from the test to the fake.
type fakeOp struct {
	Op   string `json:"op"` // write, grandchild, flood, winsize or exit
	Data []byte `json:"data,omitempty"`
	N    int    `json:"n,omitempty"`
}

// fakeMain is the fake agent: it says hello with its argv and environment,
// reports what it reads from its terminal with timestamps, and does what the
// test asks: write output (OSC 7501 among it), start a setsid grandchild,
// flood its terminal, report its terminal's size, or exit.
func fakeMain() int {
	id := os.Getenv("TUIDOC_SESSION_ID")
	if strings.Contains(id, ".nohup") {
		signal.Ignore(syscall.SIGHUP)
	}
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
	send(fakeMsg{Type: "hello", PID: os.Getpid(), Argv: os.Args, Env: os.Environ()})
	if !strings.Contains(id, ".noread") {
		go func() {
			buf := make([]byte, 64<<10)
			for {
				n, err := os.Stdin.Read(buf)
				if n > 0 {
					send(fakeMsg{Type: "stdin", At: time.Now().UnixNano(), Data: bytes.Clone(buf[:n])})
				}
				if err != nil {
					return
				}
			}
		}()
	}
	dec := json.NewDecoder(c)
	for {
		var op fakeOp
		if dec.Decode(&op) != nil {
			return 0 // the test is gone
		}
		switch op.Op {
		case "write":
			_, _ = os.Stdout.Write(op.Data)
		case "grandchild":
			cmd := exec.Command("sleep", "600")
			cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
			msg := fakeMsg{Type: "grandchild"}
			if err := cmd.Start(); err != nil {
				msg.Err = err.Error()
			} else {
				msg.PID = cmd.Process.Pid
			}
			send(msg)
		case "flood":
			_, _ = os.Stdout.Write([]byte("\x1b[c")) // a query nobody reads the answer to
			line := append(bytes.Repeat([]byte("x"), 1023), '\n')
			for n := 0; n < op.N; n += len(line) {
				_, _ = os.Stdout.Write(line)
			}
			send(fakeMsg{Type: "flooded"})
		case "winsize":
			var ws struct{ Rows, Cols, X, Y uint16 }
			msg := fakeMsg{Type: "winsize"}
			if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, 0, syscall.TIOCGWINSZ, uintptr(unsafe.Pointer(&ws))); e != 0 {
				msg.Err = e.Error()
			}
			msg.Data = fmt.Appendf(nil, "%dx%d", ws.Rows, ws.Cols)
			send(msg)
		case "exit":
			return op.N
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
