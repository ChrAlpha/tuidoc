// Package pty runs a program on a Linux pseudo-terminal and owns the lifetime
// of the process tree it spawns.
//
// The terminal master is driven by the runtime netpoller, so Read and Write
// honour deadlines and Shutdown interrupts them. The program leads a new
// session with the terminal as its controlling tty. Shutdown hangs the
// terminal up, gives the program a grace period to exit and kills what is left
// of its process group and session. A process that left the session is found
// by an entry it inherited in its environment instead: see KillTagged.
package pty

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/creack/pty"
)

// Size is a terminal size in character cells.
type Size struct {
	Cols, Rows uint16
}

// Command describes a program to run on a terminal.
type Command struct {
	// Path names the program; a name without a slash is looked up in PATH,
	// as by exec.Command.
	Path string
	// Args are the arguments after the program name.
	Args []string
	// Dir is the working directory; empty means the caller's.
	Dir string
	// Env is the environment; nil means the caller's.
	Env []string
	// Size is the initial terminal size; a zero dimension defaults to
	// 80 columns or 24 rows.
	Size Size
}

// ExitStatus reports how a program ended.
type ExitStatus struct {
	// Code is the exit code, or -1 if a signal killed the program.
	Code int `json:"code"`
	// Signal is the signal that killed the program, or 0.
	Signal syscall.Signal `json:"signal"`
}

// Terminal is a program running on a pseudo-terminal. Read returns what the
// program writes to the terminal and Write types into it.
//
// A Terminal must be shut down with Shutdown. Until then an exited
// program stays an unreaped zombie, so its PID, which is also the ID of its
// session and process group, cannot be reused by an unrelated process that
// Shutdown would then kill.
type Terminal struct {
	master *os.File
	proc   *os.Process

	done    chan struct{}
	status  ExitStatus
	waitErr error

	shutdownOnce sync.Once
	shutdownErr  error
}

// Start runs c on a new terminal.
func Start(c Command) (*Terminal, error) {
	cmd := exec.Command(c.Path, c.Args...)
	cmd.Dir, cmd.Env = c.Dir, c.Env
	// Setctty makes the terminal on fd 0 the controlling tty of the new
	// session, so the kernel delivers SIGWINCH, SIGINT and SIGHUP through it.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}

	master, slave, err := open()
	if err != nil {
		return nil, err
	}
	defer slave.Close() // the program holds its own copies
	size := c.Size
	if size.Cols == 0 {
		size.Cols = 80
	}
	if size.Rows == 0 {
		size.Rows = 24
	}
	if err := setSize(master, size); err != nil {
		master.Close()
		return nil, err
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
	if err := cmd.Start(); err != nil {
		master.Close()
		return nil, fmt.Errorf("pty: %w", err)
	}

	t := &Terminal{master: master, proc: cmd.Process, done: make(chan struct{})}
	go func() {
		t.status, t.waitErr = waitExited(t.proc.Pid)
		close(t.done)
	}()
	return t, nil
}

// open allocates a terminal pair. pty.Open calls Fd on the master, which
// switches an *os.File to blocking mode for good: deadlines stop working and
// Close no longer interrupts a pending Read. The master is therefore replaced
// by a non-blocking duplicate, which os.NewFile registers with the netpoller.
func open() (master, slave *os.File, err error) {
	m, s, err := pty.Open()
	if err != nil {
		return nil, nil, fmt.Errorf("pty: %w", err)
	}
	defer m.Close()
	fd, _, errno := syscall.Syscall(syscall.SYS_FCNTL, m.Fd(), syscall.F_DUPFD_CLOEXEC, 0)
	if errno != 0 {
		s.Close()
		return nil, nil, fmt.Errorf("pty: %w", os.NewSyscallError("fcntl", errno))
	}
	if err := syscall.SetNonblock(int(fd), true); err != nil {
		syscall.Close(int(fd))
		s.Close()
		return nil, nil, fmt.Errorf("pty: %w", os.NewSyscallError("fcntl", err))
	}
	return os.NewFile(fd, m.Name()), s, nil
}

// setSize sets the window size of the terminal. Control holds the descriptor
// open for the ioctl, so a concurrent Close cannot redirect it to a recycled
// descriptor number.
func setSize(master *os.File, s Size) error {
	ws := pty.Winsize{Rows: s.Rows, Cols: s.Cols}
	conn, err := master.SyscallConn()
	if err != nil {
		return fmt.Errorf("pty: %w", err)
	}
	var errno syscall.Errno
	if err := conn.Control(func(fd uintptr) {
		_, _, errno = syscall.Syscall(syscall.SYS_IOCTL, fd, syscall.TIOCSWINSZ, uintptr(unsafe.Pointer(&ws)))
	}); err != nil {
		return fmt.Errorf("pty: %w", err)
	}
	if errno != 0 {
		return fmt.Errorf("pty: %w", os.NewSyscallError("ioctl", errno))
	}
	return nil
}

// Read reads terminal output. It returns io.EOF once no process holds the
// terminal open any more, and an error wrapping os.ErrClosed after Shutdown.
func (t *Terminal) Read(p []byte) (int, error) {
	n, err := t.master.Read(p)
	if errors.Is(err, syscall.EIO) {
		// Linux fails master reads with EIO once every slave descriptor is closed.
		err = io.EOF
	}
	return n, err
}

// Write writes terminal input.
func (t *Terminal) Write(p []byte) (int, error) {
	return t.master.Write(p)
}

// SetWriteDeadline sets the deadline for pending and future Write calls; a
// Write that reaches it fails with an error wrapping os.ErrDeadlineExceeded.
// The zero time means no deadline.
func (t *Terminal) SetWriteDeadline(d time.Time) error {
	return t.master.SetWriteDeadline(d)
}

// Pid returns the process ID of the program, which is also the ID of its
// session and process group.
func (t *Terminal) Pid() int {
	return t.proc.Pid
}

// Done returns a channel that is closed when the program exits. Other
// processes of the tree may still be running.
func (t *Terminal) Done() <-chan struct{} {
	return t.done
}

// Wait waits for the program to exit and returns how it ended. It returns the
// same result on every call.
func (t *Terminal) Wait() (ExitStatus, error) {
	<-t.done
	return t.status, t.waitErr
}

// Shutdown ends the program and every process of its session. It closes the
// terminal, which interrupts pending Read and Write calls and makes the kernel
// hang up the session: the program gets SIGHUP. Shutdown then waits up to grace
// for the program to exit, kills its process group and every other process of
// its session, and reaps it. It returns once the program has exited, with the
// same result on every call; later calls do not wait for their own grace.
func (t *Terminal) Shutdown(grace time.Duration) error {
	t.shutdownOnce.Do(func() {
		err := t.master.Close()
		select {
		case <-t.done:
		case <-time.After(grace):
		}
		err = errors.Join(err, killSession(t.proc.Pid))
		<-t.done
		if _, werr := t.proc.Wait(); werr != nil {
			err = errors.Join(err, fmt.Errorf("pty: %w", werr))
		}
		t.shutdownErr = err
	})
	return t.shutdownErr
}
