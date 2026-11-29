package provider

import (
	"testing"
	"time"
)

// TestIsolatePutsFakesBackAfterReadsEnd: a read a test leaves running
// (goRead) reads the fakes isolate set, so isolate's cleanup waits for it
// before it puts the package's values back. Under -race a cleanup that
// writes them while the read is still out is a data race (a full -race
// run's TestClaudeAllSignedOutStaysListed, 2026-11-29).
func TestIsolatePutsFakesBackAfterReadsEnd(t *testing.T) {
	t.Run("left running", func(t *testing.T) {
		isolate(t)
		goRead(func() {
			time.Sleep(50 * time.Millisecond)
			_ = claudeKeychain
		})
	})
}
