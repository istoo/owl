//go:build windows

package proc

import "testing"

func TestDetachStartsTheProgramOutsideOwl(t *testing.T) {
	cmd := Command("cmd", "/c", "ver")
	Detach(cmd)
	if cmd.SysProcAttr == nil ||
		cmd.SysProcAttr.CreationFlags&detachedProcess == 0 ||
		cmd.SysProcAttr.CreationFlags&newProcessGroup == 0 {
		t.Fatalf("Detach did not set DETACHED_PROCESS|CREATE_NEW_PROCESS_GROUP: %+v", cmd.SysProcAttr)
	}
}
