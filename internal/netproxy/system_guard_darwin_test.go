//go:build darwin

package netproxy

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/istoo/owl/internal/dialguard"
)

// A guard installed (testenv.Offline) means the machine's system proxy is
// not read: scutil would carry owl's loopback dial out to a real vendor,
// where the dial guard can't see it (#57). The fake here writes a marker
// when it runs, which is what makes this red were the check dropped.
func TestSystemProxyNotReadUnderGuard(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, "asked")
	script := "#!/bin/sh\nprintf x > '" + marker + "'\ncat <<'OWL_EOF'\n" +
		"<dictionary> {\n  HTTPEnable : 1\n  HTTPPort : 7890\n  HTTPProxy : 127.0.0.1\n}\n" +
		"OWL_EOF\n"
	if err := os.WriteFile(filepath.Join(dir, "scutil"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":/bin:/usr/bin")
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
		t.Fatal("scutil was executed under a guard")
	}

	// without the guard the fake is read: the check above is the guard,
	// not a fake scutil that was never found
	restore()
	resetSystemCache(t)
	if p := System(); p.URL != "http://127.0.0.1:7890" {
		t.Fatalf("without a guard the fake scutil should be read: %+v", p)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("without a guard scutil was not executed: %v", err)
	}
}
