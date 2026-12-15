package pty

import (
	"bytes"
	"fmt"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	// killTimeout bounds how long a kill waits for the processes it killed to
	// vanish.
	killTimeout = 2 * time.Second
	// killPoll is how often it looks again.
	killPoll = 10 * time.Millisecond
)

// killSession SIGKILLs the process group sid and then every process of the
// session sid until none of them is left running. The group kill is atomic;
// the sweep then finds session members that shell job control moved to other
// process groups. A process that calls setsid leaves the session and escapes
// it: KillTagged finds such processes.
func killSession(sid int) error {
	_ = syscall.Kill(-sid, syscall.SIGKILL)
	return sweepUntilNone(fmt.Sprintf("processes of session %d", sid), func() (int, error) {
		return sweepSession(sid)
	})
}

// KillTagged SIGKILLs every process whose environment holds one of entries,
// such as "TUIDOC_SESSION_ID=s-01", as an exact entry, and scans /proc again
// until it finds none of them running; after 2 s it gives up with an error.
// It never signals the caller, and it reaches only the processes whose
// environment the caller may read: for a caller that is not root, those of its
// own user. A process escapes it by starting with an environment that lacks
// the entries, or by changing its user.
func KillTagged(entries ...string) error {
	tags := make(map[string]bool, len(entries))
	for _, e := range entries {
		tags[e] = true
	}
	return sweepUntilNone("tagged processes", func() (int, error) {
		return sweepTagged(tags)
	})
}

// sweepUntilNone calls sweep, which SIGKILLs the processes it finds and returns
// how many of them are still running, until it finds none or killTimeout has
// passed. what names the processes in the error for survivors.
func sweepUntilNone(what string, sweep func() (alive int, err error)) error {
	deadline := time.Now().Add(killTimeout)
	for {
		alive, err := sweep()
		if err != nil || alive == 0 {
			return err
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("pty: %d %s survived SIGKILL", alive, what)
		}
		time.Sleep(killPoll)
	}
}

// sweepSession SIGKILLs every process of session sid and returns how many of
// them are still running, that is, not zombies.
func sweepSession(sid int) (alive int, err error) {
	pids, err := processes()
	if err != nil {
		return 0, err
	}
	session := strconv.Itoa(sid)
	for _, pid := range pids {
		stat, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
		if err != nil {
			continue // exited since the listing
		}
		fields := statFields(stat)
		if fields[3] != session {
			continue
		}
		_ = syscall.Kill(pid, syscall.SIGKILL)
		if state := fields[0]; state != "Z" && state != "X" {
			alive++
		}
	}
	return alive, nil
}

// sweepTagged SIGKILLs every process but the caller whose environment holds an
// entry of tags and returns how many it found running. The caller is skipped
// because it may carry an entry itself, inherited from whatever started it.
// Each process is held by a pidfd (os.FindProcess, Linux 5.4 and later), taken
// before its environment is read and used to signal it, so a PID reused in
// between is never signalled.
func sweepTagged(tags map[string]bool) (alive int, err error) {
	pids, err := processes()
	if err != nil {
		return 0, err
	}
	self := os.Getpid()
	for _, pid := range pids {
		if pid == self {
			continue
		}
		p, _ := os.FindProcess(pid) // never fails on Linux
		env, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/environ")
		// A zombie's environment reads empty; another user's is unreadable.
		if err == nil && tagged(env, tags) && p.Kill() == nil {
			alive++
		}
		_ = p.Release()
	}
	return alive, nil
}

// tagged reports whether env, the NUL-separated entries of an environment,
// holds an entry of tags.
func tagged(env []byte, tags map[string]bool) bool {
	for e := range bytes.SplitSeq(env, []byte{0}) {
		if tags[string(e)] {
			return true
		}
	}
	return false
}

// processes returns the IDs of the processes listed in /proc.
func processes() ([]int, error) {
	proc, err := os.Open("/proc")
	if err != nil {
		return nil, fmt.Errorf("pty: %w", err)
	}
	defer proc.Close()
	names, err := proc.Readdirnames(-1)
	if err != nil {
		return nil, fmt.Errorf("pty: %w", err)
	}
	pids := make([]int, 0, len(names))
	for _, name := range names {
		if pid, err := strconv.Atoi(name); err == nil {
			pids = append(pids, pid)
		}
	}
	return pids, nil
}

// statFields splits /proc/<pid>/stat after the command name, which is in
// parentheses and may itself contain spaces and ')'. fields[0] is the state,
// fields[2] the process group and fields[3] the session.
func statFields(stat []byte) []string {
	return strings.Fields(string(stat[bytes.LastIndexByte(stat, ')')+1:]))
}
