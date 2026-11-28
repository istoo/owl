//go:build !windows

package proc

import (
	"syscall"
	"testing"
)

func TestDetachPutsTheProgramInItsOwnSession(t *testing.T) {
	cmd := Command("true")
	Detach(cmd)
	if cmd.SysProcAttr == nil || !cmd.SysProcAttr.Setsid {
		t.Fatalf("Detach left the program in owl's session: %+v", cmd.SysProcAttr)
	}
}

func TestDetachKeepsFlagsAlreadySet(t *testing.T) {
	cmd := Command("true")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	Detach(cmd)
	if cmd.SysProcAttr == nil || !cmd.SysProcAttr.Setsid || !cmd.SysProcAttr.Setpgid {
		t.Fatalf("Detach replaced the attributes instead of adding its own: %+v", cmd.SysProcAttr)
	}
}
