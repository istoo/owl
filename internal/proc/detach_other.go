//go:build !windows

package proc

import (
	"os/exec"
	"syscall"
)

// Detach puts cmd in a session of its own, so it outlives the owl that
// started it: owl's exit, the end of its process group, and its terminal
// closing (a relaunch under launchd, an uninstall removing owl's files)
// all leave cmd running.
func Detach(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setsid = true
}
