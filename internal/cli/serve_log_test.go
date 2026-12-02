package cli

import (
	"bytes"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/istoo/owl/internal/applog"
)

// TestServeLogMasksItsSecrets: `owl serve` sends what the gateway logs to
// stderr, and stderr is a terminal, serve.log or journald. A key a
// vendor's error carries must not read there.
func TestServeLogMasksItsSecrets(t *testing.T) {
	var out bytes.Buffer
	was := log.Writer()
	t.Cleanup(func() { _ = os.RemoveAll(applog.ServeCrashPath()) })
	t.Cleanup(func() { log.SetOutput(was) })
	t.Cleanup(applog.Stop)
	serveLog(&out)
	const key = "sk-ant-api03-abcdefghijklmnopqrstuv"
	log.Printf("claude: a run failed: Authorization: Bearer %s", key)
	got := out.String()
	if strings.Contains(got, key) {
		t.Errorf("stderr got the key: %q", got)
	}
	if !strings.Contains(got, "claude: a run failed") {
		t.Errorf("stderr lost the line: %q", got)
	}
}

// TestServeLogReplaysTheCrash: `owl serve`'s panic trace goes to a crash
// file of its own, and the next start adds it to serve's log, masked. A
// launchd-managed serve writes stderr to serve.log, so that is the log
// the trace reaches.
func TestServeLogReplaysTheCrash(t *testing.T) {
	was := log.Writer()
	t.Cleanup(func() { _ = os.RemoveAll(applog.ServeCrashPath()) })
	t.Cleanup(func() { log.SetOutput(was) })
	t.Cleanup(applog.Stop)
	_ = os.Remove(applog.ServeCrashPath())
	if err := os.MkdirAll(filepath.Dir(applog.ServeCrashPath()), 0o700); err != nil {
		t.Fatal(err)
	}
	const key = "sk-ant-api03-abcdefghijklmnopqrstuv"
	if err := os.WriteFile(applog.ServeCrashPath(), []byte("panic: token "+key+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	serveLog(&out)
	got := out.String()
	if strings.Contains(got, key) {
		t.Errorf("serve's log got the key: %q", got)
	}
	for _, want := range []string{"the previous run crashed; its trace, masked:", "[REDACTED:API_KEY]"} {
		if !strings.Contains(got, want) {
			t.Errorf("serve's log has no %q: %q", want, got)
		}
	}
}
