//go:build linux

package netproxy

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/istoo/owl/internal/dialguard"
)

// A guard installed (testenv.Offline) means the desktop's system proxy is
// not read: gsettings (or kioslaverc) would carry owl's loopback dial out
// to a real vendor, where the dial guard can't see it (#57). The fake
// gsettings writes a marker when it runs.
func TestSystemProxyNotReadUnderGuard(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, "asked")
	script := "#!/bin/sh\nprintf x > '" + marker + "'\ncat <<'OWL_EOF'\n" + gnomeClash + "OWL_EOF\n"
	if err := os.WriteFile(filepath.Join(dir, "gsettings"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":/bin:/usr/bin")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CURRENT_DESKTOP", "GNOME")
	resetSystemCache(t)
	// A read an earlier test left in flight resolves its tool when it
	// execs, which resetSystemCache has now waited past; whatever marker
	// it left was written before the guard, not under it.
	_ = os.Remove(marker)

	restore := dialguard.Set(func(string) error { return errors.New("refused") })
	t.Cleanup(restore)
	if p := System(); p.URL != "" {
		t.Fatalf("a system proxy was read under a guard: %+v", p)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("gsettings was executed under a guard")
	}

	// without the guard the fake is read
	restore()
	resetSystemCache(t)
	if p := System(); p.URL != "http://127.0.0.1:7897" {
		t.Fatalf("without a guard the fake gsettings should be read: %+v", p)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("without a guard gsettings was not executed: %v", err)
	}
}
