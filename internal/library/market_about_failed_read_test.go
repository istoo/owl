package library

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// about.json holds what each market skill says of itself, fetched from
// skills.sh and kept, so a page doesn't ask for the same descriptions
// again. It was read once: a first look that failed was recorded as read,
// and the file was never looked at again.

func TestCachedAboutUnreadableFileReadAgain(t *testing.T) {
	sandbox(t)
	was := aboutLookRetry.Load()
	aboutLookRetry.Store(0)
	t.Cleanup(func() { aboutLookRetry.Store(was) })
	forget := func() {
		abouts.Lock()
		abouts.m, abouts.loaded = map[string]string{}, false
		abouts.failedFrom, abouts.failedAt = "", time.Time{}
		abouts.Unlock()
	}
	forget()
	t.Cleanup(forget)
	p := marketCache("about.json")
	if p == "" {
		t.Skip("no cache folder in this sandbox")
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	// a directory where the file belongs: a read that fails, as a file
	// being renamed over on Windows does
	if err := os.Mkdir(p, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := cachedAbout(); len(got) != 0 {
		t.Fatalf("a path that couldn't be read kept %v", got)
	}
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	good, err := json.Marshal(map[string]string{"o/r/pdf": "Reads PDFs"})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, good, 0o644); err != nil {
		t.Fatal(err)
	}
	if got := cachedAbout(); got["o/r/pdf"] != "Reads PDFs" {
		t.Fatalf("about.json was never read again: a read that failed stood as its path (got %v)", got)
	}
}

// cachedAbout reads an about.json that doesn't parse as no descriptions, so
// the next write of the fetched ones alone would lose what it held. It is
// copied aside first (P41).
func TestSaveAboutKeepsUnparsedFile(t *testing.T) {
	sandbox(t)
	forget := func() {
		abouts.Lock()
		abouts.m, abouts.loaded = map[string]string{}, false
		abouts.failedFrom, abouts.failedAt = "", time.Time{}
		abouts.Unlock()
	}
	forget()
	t.Cleanup(forget)
	p := marketCache("about.json")
	if p == "" {
		t.Skip("no cache folder in this sandbox")
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	bad := []byte("{not json")
	if err := os.WriteFile(p, bad, 0o644); err != nil {
		t.Fatal(err)
	}
	abouts.Lock()
	abouts.m = map[string]string{"o/r/new": "New"}
	saveAboutLocked()
	abouts.Unlock()
	badNames, err := filepath.Glob(p + ".bad-*")
	if err != nil || len(badNames) != 1 {
		t.Fatalf(".bad copies of about.json = %v, %v", badNames, err)
	}
	if kept, err := os.ReadFile(badNames[0]); err != nil || !slices.Equal(kept, bad) {
		t.Fatalf("kept aside %q, %v; want %q", kept, err, bad)
	}
	after, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]string
	if err := json.Unmarshal(after, &m); err != nil || m["o/r/new"] != "New" {
		t.Fatalf("written over: %q, %v", after, err)
	}
}
