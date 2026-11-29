package gui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// saveLiked writes the whole list over a file its reader takes as none
// when it can't parse; that file is copied aside first (P41).
func TestSaveLikedKeepsUnparsedFile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	p := likedPath()
	bad := []byte("{not json")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, bad, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := saveLiked([]string{"a/b"}); err != nil {
		t.Fatal(err)
	}
	names, err := filepath.Glob(p + ".bad-*")
	if err != nil || len(names) != 1 {
		t.Fatalf(".bad copies of plugin-likes.json = %v, %v", names, err)
	}
	if kept, err := os.ReadFile(names[0]); err != nil || !slices.Equal(kept, bad) {
		t.Fatalf("kept aside %q, %v; want %q", kept, err, bad)
	}
	after, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var l []string
	if err := json.Unmarshal(after, &l); err != nil || !slices.Equal(l, []string{"a/b"}) {
		t.Fatalf("written over: %q, %v", after, err)
	}
}
