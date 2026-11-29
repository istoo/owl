package testenv

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// A stand-in's first run that never ends (macOS's first-run check held
// internal/routes' nine at _dyld_start for 49 minutes, 11-29) is killed
// once the wait's limit is up, so RemovePrograms and Zone return.
func TestStuckFirstRunIsKilled(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("stand-ins are run first on macOS only")
	}
	settleWarming(warmLimit) // the package's own stand-ins first
	p := filepath.Join(t.TempDir(), "stuck")
	if err := os.WriteFile(p, []byte("#!/bin/sh\nexec sleep 600\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	warming.Add(1)
	go warm(p)
	// wait for the run to be under way, so the limit is what ends it
	for start := time.Now(); ; time.Sleep(5 * time.Millisecond) {
		warmers.Lock()
		n := len(warmers.m)
		warmers.Unlock()
		if n == 1 {
			break
		}
		if time.Since(start) > 30*time.Second {
			t.Fatal("the stuck program's run never started")
		}
	}
	done := make(chan struct{})
	go func() { settleWarming(50 * time.Millisecond); close(done) }()
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("settleWarming still waits on a first run that never ends")
	}
	if ran(p) {
		t.Error("a killed first run was noted as run")
	}
}
