package pidexists

import (
	"os"
	"os/exec"
	"runtime"
	"testing"
)

// This process is a process.
func TestCurrentProcessExists(t *testing.T) {
	if !Exists(os.Getpid()) {
		t.Fatalf("pid %d, this process, reads as absent", os.Getpid())
	}
}

// A child that has ended and been waited for is gone. Its pid can in
// principle be reused by then, as with any pid check; the window is a
// test process ending and this line running.
func TestWaitedChildDoesNotExist(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	cmd.Env = os.Environ()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	pid := cmd.Process.Pid
	if err := cmd.Wait(); err != nil {
		t.Fatalf("the child: %v", err)
	}
	if Exists(pid) {
		t.Fatalf("pid %d, a child that has ended and been waited for, reads as present", pid)
	}
}

// pid 0 and negative pids read as they did before the checks were
// gathered here, which is what the move set out to keep. On Unix kill 0
// asks this process's group and -1 every process this user may signal, so
// both answer nil; a group with no member answers ESRCH. On Windows
// OpenProcess refuses them all.
func TestNonPositivePidsAsBefore(t *testing.T) {
	if runtime.GOOS == "windows" {
		for _, pid := range []int{0, -1} {
			if Exists(pid) {
				t.Errorf("pid %d reads as present on Windows; OpenProcess refuses it", pid)
			}
		}
		return
	}
	if !Exists(0) {
		t.Error("pid 0, this process's group, reads as absent")
	}
	if !Exists(-1) {
		t.Error("pid -1, every process this user may signal, reads as absent")
	}
	// larger than any pid a system gives out, so no process group has it
	if Exists(-1 << 30) {
		t.Error("a process group with no member reads as present")
	}
}
