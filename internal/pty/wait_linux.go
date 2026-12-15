//go:build amd64 || arm64

package pty

import (
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

// waitExited blocks until the child pid has exited and returns how it ended
// without reaping it (WNOWAIT), so the PID stays reserved until Shutdown.
func waitExited(pid int) (ExitStatus, error) {
	const pPID = 1 // P_PID
	var info siginfo
	errno := syscall.EINTR
	for errno == syscall.EINTR {
		_, _, errno = syscall.Syscall6(syscall.SYS_WAITID, pPID, uintptr(pid),
			uintptr(unsafe.Pointer(&info)), syscall.WEXITED|syscall.WNOWAIT, 0, 0)
	}
	if errno != 0 {
		return ExitStatus{}, fmt.Errorf("pty: %w", os.NewSyscallError("waitid", errno))
	}
	if info.code == cldExited {
		return ExitStatus{Code: int(info.status)}, nil
	}
	return ExitStatus{Code: -1, Signal: syscall.Signal(info.status)}, nil
}

// cldExited is the si_code of a child that exited on its own. The other codes
// waitid reports for WEXITED, CLD_KILLED and CLD_DUMPED, mean a signal killed it.
const cldExited = 1

// siginfo is the SIGCHLD view of the kernel's siginfo_t that waitid fills in,
// as laid out on amd64 and arm64.
type siginfo struct {
	signo, errno, code int32
	_                  int32 // the union below is 8-byte aligned
	pid                int32
	uid                uint32
	status             int32
	_                  [128 - 7*4]byte
}
