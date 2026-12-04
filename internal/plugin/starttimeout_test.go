package plugin

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The test binary stands in for a host that starts and never answers
// init when OWL_TEST_STUCK_HOST=1: the shape of a start held past its
// deadline, as the Bun exec was on 12-02 (#53).
func init() {
	if os.Getenv("OWL_TEST_STUCK_HOST") != "1" {
		return
	}
	time.Sleep(10 * time.Minute)
	os.Exit(0)
}

// A host start that runs out of time says what it gave up on and where
// that host stuck, before it is stopped (#53). Without the hook the test
// sees only "starting plugins: context deadline exceeded".
func TestStartTimeoutSaysWhereItStuck(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(dir, ".local", "share"))
	t.Cleanup(Settle)

	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	was := bunCommand
	bunCommand = func(ctx context.Context, bun, dir string, args ...string) *exec.Cmd {
		cmd := exec.Command(self)
		cmd.Env = append(os.Environ(), "OWL_TEST_STUCK_HOST=1")
		return cmd
	}
	t.Cleanup(func() { bunCommand = was })

	var said bytes.Buffer
	restore := WatchStartTimeoutsForTest(&said)
	t.Cleanup(restore)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if _, _, err := startOn(ctx, "bun"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("startOn = %v, want the start's deadline", err)
	}
	log := said.String()
	t.Logf("the timeout log:\n%s", log)
	for _, want := range []string{
		"a host start ran out of time",
		"goroutines of the test process",
		"TestStartTimeoutSaysWhereItStuck",
	} {
		if !strings.Contains(log, want) {
			t.Fatalf("the timeout log has no %q:\n%s", want, log)
		}
	}
}
