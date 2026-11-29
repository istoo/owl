package gateway

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// Each of these writes a whole map whose reader takes a file it can't
// parse as none. The unparsable file is copied aside first (P41).

func sweepBad(t *testing.T, p string) []byte {
	t.Helper()
	bad := []byte("{not json")
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, bad, 0o600); err != nil {
		t.Fatal(err)
	}
	return bad
}

func sweepKept(t *testing.T, p string, bad []byte, v any) {
	t.Helper()
	names, err := filepath.Glob(p + ".bad-*")
	if err != nil || len(names) != 1 {
		t.Fatalf(".bad copies of %s = %v, %v", filepath.Base(p), names, err)
	}
	if kept, err := os.ReadFile(names[0]); err != nil || !slices.Equal(kept, bad) {
		t.Fatalf("kept aside %q, %v; want %q", kept, err, bad)
	}
	after, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(after, v); err != nil {
		t.Fatalf("%s after the write: %q, %v", filepath.Base(p), after, err)
	}
}

func TestSaveSticksKeepsUnparsedFile(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	// what the package holds is put back as it was: the code writes
	// into sticks.m without checking it, and a nil one left behind
	// panicked a later test under the lock (a CI timeout, 2026-11-29)
	sticks.Lock()
	wasM, wasFrom, wasMod := sticks.m, sticks.from, sticks.mod
	wasFailedFrom, wasFailedAt := sticks.failedFrom, sticks.failedAt
	sticks.m = map[string]stick{}
	sticks.from, sticks.mod = "", time.Time{}
	sticks.failedFrom, sticks.failedAt = "", time.Time{}
	sticks.Unlock()
	t.Cleanup(func() {
		sticks.Lock()
		sticks.m, sticks.from, sticks.mod = wasM, wasFrom, wasMod
		sticks.failedFrom, sticks.failedAt = wasFailedFrom, wasFailedAt
		sticks.Unlock()
	})
	p := sticksPath()
	bad := sweepBad(t, p)
	sticks.Lock()
	sticks.m = map[string]stick{"scope|conv": {who: "a@x.com", at: time.Now()}}
	sticks.Unlock()
	saveSticks()
	var m map[string]savedStick
	sweepKept(t, p, bad, &m)
	if m["scope|conv"].Who != "a@x.com" {
		t.Fatalf("written: %+v", m)
	}
}

func TestSaveCheckpointsKeepsUnparsedFile(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	// what the package holds is put back as it was: the code writes
	// into checkpoints.m without checking it, and a nil one left behind
	// panicked a later test under the lock (a CI timeout, 2026-11-29)
	checkpoints.Lock()
	wasM, wasFrom, wasMod := checkpoints.m, checkpoints.from, checkpoints.mod
	wasFailedFrom, wasFailedAt := checkpoints.failedFrom, checkpoints.failedAt
	checkpoints.m = map[string]checkpointWriter{}
	checkpoints.from, checkpoints.mod = "", time.Time{}
	checkpoints.failedFrom, checkpoints.failedAt = "", time.Time{}
	checkpoints.Unlock()
	t.Cleanup(func() {
		checkpoints.Lock()
		checkpoints.m, checkpoints.from, checkpoints.mod = wasM, wasFrom, wasMod
		checkpoints.failedFrom, checkpoints.failedAt = wasFailedFrom, wasFailedAt
		checkpoints.Unlock()
	})
	p := checkpointsPath()
	bad := sweepBad(t, p)
	checkpoints.Lock()
	checkpoints.m = map[string]checkpointWriter{"k": {Who: "a@x.com", Provider: "openai", Model: "m", At: time.Now()}}
	checkpoints.Unlock()
	saveCheckpoints()
	var m map[string]checkpointWriter
	sweepKept(t, p, bad, &m)
	if m["k"].Who != "a@x.com" {
		t.Fatalf("written: %+v", m)
	}
}

func TestSaveRestsKeepsUnparsedFile(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	restingUntil.Lock()
	restingUntil.m = map[string]time.Time{}
	restingUntil.note = map[string]Rest{}
	restingUntil.lifted = map[string]time.Time{}
	restingUntil.Unlock()
	t.Cleanup(func() {
		restingUntil.Lock()
		restingUntil.m = map[string]time.Time{}
		restingUntil.note = map[string]Rest{}
		restingUntil.lifted = map[string]time.Time{}
		restingUntil.Unlock()
	})
	p := restsPath()
	bad := sweepBad(t, p)
	until := time.Now().Add(time.Hour)
	restingUntil.Lock()
	restingUntil.m["p"] = until
	restingUntil.note["p"] = Rest{Why: failCredit, By: "credit", Failures: 1, Until: until}
	restingUntil.Unlock()
	restsSaving.Lock()
	restsSaving.path, restsSaving.last = "", ""
	restsSaving.Unlock()
	saveRests()
	var m map[string]savedRest
	sweepKept(t, p, bad, &m)
	if _, ok := m["p"]; !ok || m["p"].Failures != 1 {
		t.Fatalf("written: %+v", m)
	}
}
