package testenv

import (
	"log"
	"strings"
	"testing"
)

// CaptureLog keeps what the test logs, and puts the logger back when the
// test ends: the line after the subtest neither reaches the buffer nor
// keeps the subtest's flags.
func TestCaptureLogPutsTheLoggerBack(t *testing.T) {
	flags := log.Flags()
	var got *LogBuffer
	t.Run("capture", func(t *testing.T) {
		got = CaptureLog(t)
		if log.Flags() != 0 {
			t.Errorf("flags inside the capture are %d, want 0", log.Flags())
		}
		log.Print("a line the test logged")
		if !strings.Contains(got.String(), "a line the test logged") {
			t.Errorf("the capture holds %q", got.String())
		}
	})
	if log.Flags() != flags {
		t.Errorf("flags after the capture are %d, want %d", log.Flags(), flags)
	}
	before := got.Len()
	log.Print("a line after the capture")
	if got.Len() != before {
		t.Errorf("the logger still writes into the test's buffer: %q", got.String())
	}
}
