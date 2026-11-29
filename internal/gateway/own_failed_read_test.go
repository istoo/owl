package gateway

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// The files below are owl's own, not another owl's mirror: the model
// Desktop or Science last picked, and the model each Codex subagent thread
// was spawned on. Each is read when the path changes or, before, never
// again once a first look had recorded it, even when that look failed.

func TestDesktopPickedUnreadableFileReadAgain(t *testing.T) {
	fresh(t)
	noMirrorRetry(t)
	forget := func() {
		desktopPicked.Lock()
		desktopPicked.model, desktopPicked.from, desktopPicked.at = "", "", time.Time{}
		desktopPicked.failedFrom, desktopPicked.failedAt = "", time.Time{}
		desktopPicked.Unlock()
	}
	forget()
	t.Cleanup(forget)
	path := desktopPickedPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	// a directory where the file belongs: a read that fails, as a file
	// being renamed over on Windows does
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	desktopPicked.Lock()
	loadPicked()
	picked := desktopPicked.model
	desktopPicked.Unlock()
	if picked != "" {
		t.Fatalf("a path that couldn't be read picked %q", picked)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("claude-opus-4-8\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	desktopPicked.Lock()
	loadPicked()
	picked = desktopPicked.model
	desktopPicked.Unlock()
	if picked != "claude-opus-4-8" {
		t.Fatalf("claude-desktop.model was never read again: a read that failed stood as its path (got %q)", picked)
	}
}

func TestSciencePickedUnreadableFileReadAgain(t *testing.T) {
	fresh(t)
	noMirrorRetry(t)
	forget := func() {
		sciencePicked.Lock()
		sciencePicked.model, sciencePicked.from = "", ""
		sciencePicked.failedFrom, sciencePicked.failedAt = "", time.Time{}
		sciencePicked.Unlock()
	}
	forget()
	t.Cleanup(forget)
	path := sciencePickedPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	sciencePicked.Lock()
	loadSciencePicked()
	picked := sciencePicked.model
	sciencePicked.Unlock()
	if picked != "" {
		t.Fatalf("a path that couldn't be read picked %q", picked)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("claude-opus-4-8\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	sciencePicked.Lock()
	loadSciencePicked()
	picked = sciencePicked.model
	sciencePicked.Unlock()
	if picked != "claude-opus-4-8" {
		t.Fatalf("claude-science.model was never read again: a read that failed stood as its path (got %q)", picked)
	}
}

func TestCodexSpawnsUnreadableFileReadAgain(t *testing.T) {
	fresh(t)
	noMirrorRetry(t)
	var c codexSpawns
	path := codexSpawnsPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if got := c.keep("t1", "m1"); got != "" {
		t.Fatalf("a path that couldn't be read moved a subagent to %q", got)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	good, err := json.Marshal(map[string]codexSpawn{"t1": {Model: "mX", At: time.Now()}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, good, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := c.keep("t1", "m1"); got != "mX" {
		t.Fatalf("codex-subagents.json was never read again: a read that failed stood as its path (got %q)", got)
	}
}
