package maskrec

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// flushChecked writes each day's whole count map over a file its reader
// takes as nothing counted when it can't parse; that file is copied aside
// first (P41).
func TestFlushCheckedKeepsUnparsedFile(t *testing.T) {
	was := Dir
	dir := t.TempDir()
	Dir = func() string { return dir }
	t.Cleanup(func() { Dir = was })
	const day = "2026-11-29"
	p := checkedPath(Dir(), day)
	bad := []byte("{not json")
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, bad, 0o600); err != nil {
		t.Fatal(err)
	}
	checked.mu.Lock()
	checked.days = map[string]map[string]*tally{day: {"codex": {Looked: 3, Masked: 1}}}
	checked.dirty = map[string]bool{day: true}
	checked.timer = nil
	checked.mu.Unlock()
	t.Cleanup(func() {
		checked.mu.Lock()
		checked.days, checked.dirty, checked.timer = nil, nil, nil
		checked.mu.Unlock()
	})
	flushChecked()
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
	var m map[string]*tally
	if err := json.Unmarshal(after, &m); err != nil || m["codex"].Looked != 3 {
		t.Fatalf("written over: %q, %v", after, err)
	}
}
