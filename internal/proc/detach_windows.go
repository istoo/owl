package proc

import (
	"os/exec"
	"syscall"
)

const (
	detachedProcess = 0x00000008 // DETACHED_PROCESS
	newProcessGroup = 0x00000200 // CREATE_NEW_PROCESS_GROUP
)

// Detach starts cmd outside owl's console and process group, so it
// outlives owl. It gets no console at all, so Windows ignores the
// CREATE_NO_WINDOW proc may have set.
func Detach(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.CreationFlags |= detachedProcess | newProcessGroup
}
