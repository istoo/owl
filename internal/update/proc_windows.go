package update

import (
	"os"
	"syscall"

	"github.com/istoo/owl/internal/pidexists"
	"github.com/istoo/owl/internal/proc"
)

const (
	suspended = 0x00000004
	noWindow  = 0x08000000
)

// alive reports whether pid is still running, as pidexists.Exists does on
// Windows too: there is no wait for owl's own old process here, so the
// Unix file's EPERM rule has nothing to say.
func alive(pid int) bool { return pidexists.Exists(pid) }

// Reexec starts exe with args and env in this console and returns, for
// the caller to exit: Windows can't run another program in a process's
// place, so the new version goes on printing where this one did.
func Reexec(exe string, args, env []string) error {
	cmd := proc.Command(exe, args...)
	cmd.Env = env
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return proc.StartReaped(cmd)
}

// trialStart starts path suspended and ends it at once: Windows checks a
// program when it creates its process, so one Smart App Control or
// another application control policy won't run fails here, and none of
// one it will run runs.
func trialStart(path string) error {
	cmd := proc.Command(path)
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.CreationFlags |= suspended | noWindow
	if err := cmd.Start(); err != nil {
		return err
	}
	cmd.Process.Kill()
	cmd.Wait()
	return nil
}
