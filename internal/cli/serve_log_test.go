package cli

import (
	"bytes"
	"log"
	"strings"
	"testing"
)

// TestServeLogMasksItsSecrets: `owl serve` sends what the gateway logs to
// stderr, and stderr is a terminal, serve.log or journald. A key a
// vendor's error carries must not read there.
func TestServeLogMasksItsSecrets(t *testing.T) {
	var out bytes.Buffer
	was := log.Writer()
	t.Cleanup(func() { log.SetOutput(was) })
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
