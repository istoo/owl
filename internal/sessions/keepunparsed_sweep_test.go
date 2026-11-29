package sessions

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// ccFamiliesSave writes the whole kept-group map over a file its reader
// takes as nothing kept when it can't parse; that file is copied aside
// first (P41).
func TestCCFamiliesSaveKeepsUnparsedFile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	ccFamilies.path, ccFamilies.groups, ccFamilies.dirty = "", nil, false
	t.Cleanup(func() {
		ccFamilyWrites.Wait()
		ccFamilies.path, ccFamilies.groups, ccFamilies.dirty = "", nil, false
	})
	p := ccFamiliesPath()
	bad := []byte("{not json")
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, bad, 0o600); err != nil {
		t.Fatal(err)
	}
	ccFamilies.path = p
	ccFamilies.groups = map[string]*ccFamilyOut{"sig": {Seen: ccToday()}}
	ccFamilies.dirty = true
	ccFamiliesSave()
	ccFamilyWrites.Wait()
	names, err := filepath.Glob(p + ".bad-*")
	if err != nil || len(names) != 1 {
		t.Fatalf(".bad copies of cc-families.json = %v, %v", names, err)
	}
	if kept, err := os.ReadFile(names[0]); err != nil || !slices.Equal(kept, bad) {
		t.Fatalf("kept aside %q, %v; want %q", kept, err, bad)
	}
	after, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var f ccFamilyFile
	if err := json.Unmarshal(after, &f); err != nil || f.Groups["sig"] == nil {
		t.Fatalf("written over: %q, %v", after, err)
	}
}
