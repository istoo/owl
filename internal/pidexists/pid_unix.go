//go:build !windows

package pidexists

import (
	"errors"
	"syscall"
)

// Exists reports whether pid is a process now. A process run by another
// user answers EPERM rather than nil; that is a process all the same.
//
// pid 0 and negative pids go to the system unchanged, as they did in the
// checks this replaces: 0 names this process's group and -1 every process
// this user may signal, so both read as present when the call answers
// nil, while a group with no member reads as absent.
func Exists(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}
