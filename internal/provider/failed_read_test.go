package provider

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Both files are owl's own, written through steady.WriteFile, and each was
// read once: a first look that failed was recorded as read, so the same
// path was never looked at again, though a later read would have worked.

func providerFailedReadHome(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	was := fileLookRetry.Load()
	fileLookRetry.Store(0)
	t.Cleanup(func() { fileLookRetry.Store(was) })
}

func TestPlugIconsUnreadableFileReadAgain(t *testing.T) {
	providerFailedReadHome(t)
	forget := func() {
		plugIcons.Lock()
		plugIcons.from, plugIcons.loaded = "", false
		plugIcons.failedFrom, plugIcons.failedAt = "", time.Time{}
		plugIcons.kept = map[string]string{}
		plugIcons.tried, plugIcons.seen = map[string]time.Time{}, map[string]time.Time{}
		plugIcons.Unlock()
	}
	forget()
	t.Cleanup(forget)
	path := plugIconsPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	// a directory where the file belongs: a read that fails, as a file
	// being renamed over on Windows does
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if got := keptPluginIcons(); len(got) != 0 {
		t.Fatalf("a path that couldn't be read kept %v", got)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"h":"file:abc"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got := keptPluginIcons()
	if len(got) != 1 || got[0] != "abc" {
		t.Fatalf("plugin-icons.json was never read again: a read that failed stood as its path (got %v)", got)
	}
}

func TestLastQuotasUnreadableFileReadAgain(t *testing.T) {
	providerFailedReadHome(t)
	forget := func() {
		lastQuotas.Lock()
		lastQuotas.m, lastQuotas.loaded = nil, false
		lastQuotas.failedFrom, lastQuotas.failedAt = "", time.Time{}
		lastQuotas.Unlock()
	}
	forget()
	t.Cleanup(forget)
	path := lastQuotasPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	lastQuotas.Lock()
	lastQuotas.load()
	_, ok := lastQuotas.m["p/u"]
	lastQuotas.Unlock()
	if ok {
		t.Fatal("a file that doesn't parse was read as a reading")
	}
	good, err := json.Marshal(map[string]lastQuota{"p/u": {At: time.Now()}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, good, 0o600); err != nil {
		t.Fatal(err)
	}
	lastQuotas.Lock()
	lastQuotas.load()
	_, ok = lastQuotas.m["p/u"]
	lastQuotas.Unlock()
	if !ok {
		t.Fatal("quotas.json was never read again: a read that failed stood as its path")
	}
}
