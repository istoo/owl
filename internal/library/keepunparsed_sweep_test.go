package library

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// writeCards writes the whole card map over a file its reader takes as no
// cards when it can't parse; that file is copied aside first (P41).
func TestWriteCardsKeepsUnparsedFile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	p := cardsPath()
	bad := []byte("{not json")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, bad, 0o600); err != nil {
		t.Fatal(err)
	}
	writeCards(map[string]hubCard{"s": {Title: "a server"}})
	names, err := filepath.Glob(p + ".bad-*")
	if err != nil || len(names) != 1 {
		t.Fatalf(".bad copies of mcp-hub-servers.json = %v, %v", names, err)
	}
	if kept, err := os.ReadFile(names[0]); err != nil || !slices.Equal(kept, bad) {
		t.Fatalf("kept aside %q, %v; want %q", kept, err, bad)
	}
	after, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]hubCard
	if err := json.Unmarshal(after, &m); err != nil || m["s"].Title != "a server" {
		t.Fatalf("written over: %q, %v", after, err)
	}
}

// writeBiliState writes the whole file list over a file its reader takes
// as none when it can't parse; that file is copied aside first (P41).
func TestWriteBiliStateKeepsUnparsedFile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	p := biliStateFile()
	bad := []byte("{not json")
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, bad, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeBiliState(map[string][]biliFile{"a/b": {{Path: "/p", After: ptrString("x")}}}); err != nil {
		t.Fatal(err)
	}
	names, err := filepath.Glob(p + ".bad-*")
	if err != nil || len(names) != 1 {
		t.Fatalf(".bad copies of bili-plugins.json = %v, %v", names, err)
	}
	if kept, err := os.ReadFile(names[0]); err != nil || !slices.Equal(kept, bad) {
		t.Fatalf("kept aside %q, %v; want %q", kept, err, bad)
	}
	after, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string][]biliFile
	if err := json.Unmarshal(after, &m); err != nil || len(m["a/b"]) != 1 {
		t.Fatalf("written over: %q, %v", after, err)
	}
}

func ptrString(s string) *string { return &s }
