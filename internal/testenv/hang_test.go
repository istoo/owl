package testenv

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A test binary that runs past the interval leaves every goroutine's
// stack, naming the test it runs for, where a run killed from outside can
// still read it (#55).
func TestWatchHangWritesEveryGoroutine(t *testing.T) {
	dir := t.TempDir()
	stop := WatchHang(dir, 50*time.Millisecond)
	defer stop()
	path := filepath.Join(dir, fmt.Sprintf("owl-test-goroutines-%d.txt", os.Getpid()))

	deadline := time.Now().Add(10 * time.Second)
	for {
		b, err := os.ReadFile(path)
		if err == nil && strings.Contains(string(b), "TestWatchHangWritesEveryGoroutine") {
			if !strings.Contains(string(b), "has run for") {
				t.Fatalf("the goroutines file has no header:\n%s", b)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("no goroutines written in 10s (last error %v)", err)
		}
		time.Sleep(10 * time.Millisecond)
	}

	stop()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("the goroutines file stayed after stop: %v", err)
	}
}
