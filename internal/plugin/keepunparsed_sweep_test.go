package plugin

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// writeBunState writes the whole Bun state over a file its reader takes
// as nothing kept when it can't parse; that file is copied aside first
// (P41).
func TestWriteBunStateKeepsUnparsedFile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	p := bunStatePath()
	bad := []byte("{not json")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, bad, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeBunState(bunState{Current: "1.4.3", Previous: "1.4.2"}); err != nil {
		t.Fatal(err)
	}
	names, err := filepath.Glob(p + ".bad-*")
	if err != nil || len(names) != 1 {
		t.Fatalf(".bad copies of bun/state.json = %v, %v", names, err)
	}
	if kept, err := os.ReadFile(names[0]); err != nil || !slices.Equal(kept, bad) {
		t.Fatalf("kept aside %q, %v; want %q", kept, err, bad)
	}
	after, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var st bunState
	if err := json.Unmarshal(after, &st); err != nil || st.Current != "1.4.3" {
		t.Fatalf("written over: %q, %v", after, err)
	}
}
