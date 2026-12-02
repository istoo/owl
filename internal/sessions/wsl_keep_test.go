package sessions

import (
	"bytes"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// sessions-wsl.json is the listing of session files in WSL distros, kept
// so a stopped distro is not started to list it again. A file that doesn't
// parse is read as no listing, and the next list writes that over it.
func TestUnreadWSLSessionListKeptAside(t *testing.T) {
	p := wslListHome(t)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	half := `{"Ubuntu":{"home":"/home/me","files":[{"agent":"claude","key":"s1","path":"/home/me/.claude/projects/a/s1.jsonl","size":1,"mod":"2026-10-01T00:00:00Z"}]`
	if err := os.WriteFile(p, []byte(half), 0o644); err != nil {
		t.Fatal(err)
	}
	wslFiles("claude")
	wslSettle()
	kept := keptWSLAside(t, p)
	if string(kept) != half {
		t.Fatalf("the file kept aside isn't the one that was there: %s", kept)
	}
}

// JSON that isn't the listing map is not a listing either.
func TestUnreadWSLSessionListArrayKeptAside(t *testing.T) {
	p := wslListHome(t)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	arr := []byte(`[]`)
	if err := os.WriteFile(p, arr, 0o644); err != nil {
		t.Fatal(err)
	}
	wslFiles("claude")
	wslSettle()
	if kept := keptWSLAside(t, p); string(kept) != string(arr) {
		t.Fatalf("the file kept aside isn't the one that was there: %s", kept)
	}
}

// A listing that can't be kept aside is reported once, by lastgood, which
// knows what stopped it; the listing's writer writes no second line.
func TestWSLListLogsAFailureOnce(t *testing.T) {
	p := wslListHome(t)
	dir := filepath.Dir(p)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(`[]`), 0o644); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		t.Skip("a folder's mode doesn't stop a new file on Windows")
	}
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o700) })
	probe := filepath.Join(dir, "probe-wsl-list")
	if f, err := os.Create(probe); err == nil {
		f.Close()
		os.Remove(probe)
		t.Skip("the filesystem does not enforce the read-only folder")
	}
	prevListed := WSLListed
	WSLListed = nil
	t.Cleanup(func() { WSLListed = prevListed })

	wslSess.Lock()
	wslSess.gen = 0
	wslSess.lists = map[string]*wslListing{"Ubuntu": {Home: "/home/me", Running: true}}
	wslSess.kept = nil
	wslSess.Unlock()

	var logs bytes.Buffer
	old := log.Writer()
	log.SetOutput(&logs)
	defer log.SetOutput(old)
	wslList(0, make(chan struct{}))

	var lines []string
	for _, line := range strings.Split(logs.String(), "\n") {
		if strings.Contains(line, "sessions-wsl.json") {
			lines = append(lines, line)
		}
	}
	if len(lines) != 1 {
		t.Fatalf("sessions-wsl.json's failure logged %d lines, want 1:\n%s", len(lines), strings.Join(lines, "\n"))
	}
}

func wslListHome(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", filepath.Join(dir, "home"))
	t.Setenv("USERPROFILE", filepath.Join(dir, "home"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config"))
	prevHomes, prevOff, prevRun := WSLHomes, WSLOff, WSLRunning
	WSLHomes = func() []WSLHome { return nil }
	WSLOff = nil
	WSLRunning = nil
	t.Cleanup(func() {
		wslSettle()
		WSLHomes, WSLOff, WSLRunning = prevHomes, prevOff, prevRun
		Reset()
	})
	Reset()
	return wslListPath()
}

func keptWSLAside(t *testing.T, path string) []byte {
	t.Helper()
	matches, err := filepath.Glob(path + ".bad-*")
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 {
		t.Fatalf("kept aside %d copies, want 1: %v", len(matches), matches)
	}
	b, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatal(err)
	}
	return b
}
