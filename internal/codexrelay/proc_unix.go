//go:build !windows

package codexrelay

import "syscall"

// alive reports whether pid is still running.
func alive(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || err == syscall.EPERM
}
