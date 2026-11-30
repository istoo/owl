//go:build windows

package pidexists

import "syscall"

const (
	synchronize = 0x00100000
	waitTimeout = 0x00000102
)

// Exists reports whether pid is a process now. Opening its handle with
// SYNCHRONIZE and waiting on it without a timeout tells: a process that
// has ended is signaled at once, one still running is not. A process
// this user may not open reads as absent, as it did in the checks this
// replaces.
func Exists(pid int) bool {
	h, err := syscall.OpenProcess(synchronize, false, uint32(pid))
	if err != nil {
		return false
	}
	defer syscall.CloseHandle(h)
	ev, _ := syscall.WaitForSingleObject(h, 0)
	return ev == waitTimeout
}
