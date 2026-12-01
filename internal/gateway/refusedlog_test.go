package gateway

import (
	"bytes"
	"log"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// A client that keeps asking the same path for the same reason fills one
// log line a minute, whatever port each connection came from, and the next
// line says how many were held back.
func TestRefusedLoggedOncePerMinute(t *testing.T) {
	refusedLog.Lock()
	refusedLog.last = nil
	refusedLog.Unlock()

	var logs bytes.Buffer
	old := log.Writer()
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(old) })

	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	first := httptest.NewRequest("GET", "/v1/messages", nil)
	first.RemoteAddr = "192.0.2.9:40001"
	for range 1000 {
		logRefusedAt(first, refusalSource(first), "not on the allow list", now)
	}
	// the same client on a new connection: the port is not part of who it is
	again := httptest.NewRequest("GET", "/v1/messages", nil)
	again.RemoteAddr = "192.0.2.9:40002"
	logRefusedAt(again, refusalSource(again), "not on the allow list", now)

	lines := func() []string {
		s := strings.TrimSpace(logs.String())
		if s == "" {
			return nil
		}
		return strings.Split(s, "\n")
	}
	if got := lines(); len(got) != 1 {
		t.Fatalf("1001 refusals inside a minute wrote %d lines, want 1:\n%s", len(got), logs.String())
	}

	logRefusedAt(again, refusalSource(again), "not on the allow list", now.Add(time.Minute))
	got := lines()
	if len(got) != 2 {
		t.Fatalf("the refusal after the minute wrote %d lines, want 2:\n%s", len(got), logs.String())
	}
	if want := "refused GET /v1/messages from 192.0.2.9: not on the allow list"; !strings.Contains(got[1], want) {
		t.Errorf("the line after the minute is %q, want %q", got[1], want)
	}
	if want := "and 1000 times more like it since the last line"; !strings.Contains(got[1], want) {
		t.Errorf("the line after the minute doesn't say %q: %q", want, got[1])
	}
}
