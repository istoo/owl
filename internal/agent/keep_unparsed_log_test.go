package agent

import (
	"bytes"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/istoo/owl/internal/provider"
)

// unkeptFile leaves a file that doesn't parse in a folder that refuses new
// files, so lastgood can neither keep it aside (KeepBad) nor let the write
// go on.
func unkeptFile(t *testing.T, path string) {
	t.Helper()
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`[]`), 0o600); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		t.Skip("a folder's mode doesn't stop a new file on Windows")
	}
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o700) })
	probe := filepath.Join(dir, "probe-keep-unparsed")
	if f, err := os.Create(probe); err == nil {
		f.Close()
		os.Remove(probe)
		t.Skip("the filesystem does not enforce the read-only folder")
	}
}

// failedKeepLines runs f and gives the log lines that name the file: one
// line when lastgood alone reports the failure, two when the caller logs it
// again.
func failedKeepLines(t *testing.T, name string, f func()) []string {
	t.Helper()
	var buf bytes.Buffer
	old := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(old)
	f()
	var got []string
	for _, line := range strings.Split(buf.String(), "\n") {
		if strings.Contains(line, name) {
			got = append(got, line)
		}
	}
	return got
}

// A file applied.json's writer can't keep aside is reported once, by
// lastgood, which knows what stopped it; the caller writes no second line.
func TestAppliedSaveLogsAFailureOnce(t *testing.T) {
	stashHome(t)
	unkeptFile(t, appliedPath())
	lines := failedKeepLines(t, "applied.json", func() {
		appliedSave(map[string]applied{"codex": {}})
	})
	if len(lines) != 1 {
		t.Fatalf("applied.json's failure logged %d lines, want 1:\n%s", len(lines), strings.Join(lines, "\n"))
	}
}

// The stash's writer reports a file it can't keep aside once too.
func TestStashWriteLogsAFailureOnce(t *testing.T) {
	stashHome(t)
	unkeptFile(t, provider.StashPath())
	lines := failedKeepLines(t, "stash.json", func() {
		if err := stashWrite(map[string]string{"codex.was": "theirs"}); err == nil {
			t.Fatal("a file not kept aside let the write go on")
		}
	})
	if len(lines) != 1 {
		t.Fatalf("stash.json's failure logged %d lines, want 1:\n%s", len(lines), strings.Join(lines, "\n"))
	}
}

// wsl.json's writer reports it once.
func TestWSLSaveLogsAFailureOnce(t *testing.T) {
	stashHome(t)
	unkeptFile(t, wslStatePath())
	wsl.Lock()
	wsl.dirty = true
	wsl.Unlock()
	t.Cleanup(func() {
		wsl.Lock()
		wsl.dirty = false
		wsl.Unlock()
	})
	lines := failedKeepLines(t, "wsl.json", func() {
		wsl.Lock()
		wslSaveLocked()
		wsl.Unlock()
	})
	if len(lines) != 1 {
		t.Fatalf("wsl.json's failure logged %d lines, want 1:\n%s", len(lines), strings.Join(lines, "\n"))
	}
}
