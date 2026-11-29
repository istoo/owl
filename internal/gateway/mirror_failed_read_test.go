package gateway

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Each mirror file here is the other owl's: what memory has is authoritative
// for this one, and the file is read when a key is missed and its mtime
// changed. A read that failed or a file that doesn't parse is unknown, not
// read at that mtime. Before, affinity.json's from and mod were recorded
// before the read, so a failed read stood as read until the file changed:
// a conversation handed over lost its answerer, and never asked the file
// again.

func noMirrorRetry(t *testing.T) {
	t.Helper()
	was := mirrorRetry.Load()
	mirrorRetry.Store(0)
	t.Cleanup(func() { mirrorRetry.Store(was) })
}

func TestStickUnreadableFileReadAgain(t *testing.T) {
	fresh(t)
	noMirrorRetry(t)
	forget := func() {
		sticks.Lock()
		sticks.m, sticks.from, sticks.mod = map[string]stick{}, "", time.Time{}
		sticks.failedFrom, sticks.failedAt = "", time.Time{}
		sticks.Unlock()
	}
	forget()
	t.Cleanup(forget)
	path := sticksPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	at := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatal(err)
	}
	sticks.Lock()
	_, ok := stickOf("conv")
	sticks.Unlock()
	if ok {
		t.Fatal("a file that doesn't parse answered a conversation")
	}
	good, err := json.Marshal(map[string]savedStick{"conv": {Rest: "a", Who: "a", At: time.Now()}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, good, 0o600); err != nil {
		t.Fatal(err)
	}
	// the mtime the failed read saw: only the content is new
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatal(err)
	}
	sticks.Lock()
	st, ok := stickOf("conv")
	sticks.Unlock()
	if !ok || st.who != "a" {
		t.Fatalf("affinity.json was never read again: got %+v, %v", st, ok)
	}
}

func TestCheckpointUnreadableFileReadAgain(t *testing.T) {
	fresh(t)
	noMirrorRetry(t)
	forget := func() {
		checkpoints.Lock()
		checkpoints.m, checkpoints.from, checkpoints.mod = map[string]checkpointWriter{}, "", time.Time{}
		checkpoints.failedFrom, checkpoints.failedAt = "", time.Time{}
		checkpoints.Unlock()
	}
	forget()
	t.Cleanup(forget)
	const enc = "gAAAAB-sealed"
	path := checkpointsPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	at := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatal(err)
	}
	checkpoints.Lock()
	_, ok := checkpointFor(enc)
	checkpoints.Unlock()
	if ok {
		t.Fatal("a file that doesn't parse named a compaction's writer")
	}
	good, err := json.Marshal(map[string]checkpointWriter{checkpointKey(enc): {Who: "a", Provider: "fake", At: time.Now()}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, good, 0o600); err != nil {
		t.Fatal(err)
	}
	// the mtime the failed read saw: only the content is new
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatal(err)
	}
	checkpoints.Lock()
	cp, ok := checkpointFor(enc)
	checkpoints.Unlock()
	if !ok || cp.Who != "a" {
		t.Fatalf("compactions.json was never read again: got %+v, %v", cp, ok)
	}
}

func TestShelfUnreadableFileReadAgain(t *testing.T) {
	fresh(t)
	noMirrorRetry(t)
	path := shelfPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	shelfRead.Delete(path)
	shelfIO.Lock()
	shelfRetry.path, shelfRetry.at = "", time.Time{}
	shelfIO.Unlock()
	t.Cleanup(func() {
		shelfRead.Delete(path)
		shelfIO.Lock()
		shelfRetry.path, shelfRetry.at = "", time.Time{}
		shelfIO.Unlock()
	})
	dir := t.TempDir()
	projects := filepath.Join(dir, "projects", "p")
	if err := os.MkdirAll(projects, 0o700); err != nil {
		t.Fatal(err)
	}
	const sid = "s1"
	if err := os.WriteFile(filepath.Join(projects, sid+".jsonl"), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	at := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatal(err)
	}
	b := newSubscriptionBridge()
	b.loadShelf()
	b.mu.Lock()
	n := len(b.shelf)
	b.mu.Unlock()
	if n != 0 {
		t.Fatalf("a file that doesn't parse shelved %d session(s)", n)
	}
	e := shelfEntry{Session: sid, Sessions: []string{projects}, Key: "k1", At: time.Now()}
	good, err := json.Marshal(shelfFile{Version: shelfFileVersion, Saved: time.Now(), Entries: []shelfEntry{e}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, good, 0o600); err != nil {
		t.Fatal(err)
	}
	// the mtime the failed read saw: only the content is new
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatal(err)
	}
	b.loadShelf()
	b.mu.Lock()
	n = len(b.shelf)
	b.mu.Unlock()
	if n == 0 {
		t.Fatal("claude-shelf.json was never read again: a read that failed stood as its mtime")
	}
}
