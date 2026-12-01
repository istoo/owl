package middleware

import (
	"bytes"
	"log"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/istoo/owl/internal/lograte"
)

// A middleware that logs on every event writes lograte.LinesAMinute lines a
// minute, each in the shape it has always had; a new minute starts with its
// lines again, and no count of the held-back ones is added to them.
func TestSayHoldsItsMinute(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var logs bytes.Buffer
		old := log.Writer()
		log.SetOutput(&logs)
		t.Cleanup(func() { log.SetOutput(old) })

		m := &mw{name: "loud", log: &lograte.Limiter{PerMinute: lograte.LinesAMinute, MaxBytes: lograte.LineBytes}}
		for range 1000 {
			m.say("info", "hello")
		}
		lines := func() []string {
			return strings.Split(strings.TrimSpace(logs.String()), "\n")
		}
		if got := lines(); len(got) != lograte.LinesAMinute {
			t.Fatalf("1000 say calls wrote %d lines, want %d:\n%.300s", len(got), lograte.LinesAMinute, logs.String())
		}
		if want := "middleware loud [info]: hello"; !strings.Contains(lines()[0], want) {
			t.Errorf("the line is %q, want %q in it", lines()[0], want)
		}

		time.Sleep(time.Minute)
		m.say("warn", "again")
		got := lines()
		if len(got) != lograte.LinesAMinute+1 {
			t.Fatalf("the next minute's line left %d lines, want %d", len(got), lograte.LinesAMinute+1)
		}
		want := "middleware loud [warn]: again"
		if last := got[len(got)-1]; !strings.Contains(last, want) || strings.Contains(last, "more like it") {
			t.Errorf("the next minute's line is %q, want %q and no count", last, want)
		}
	})
}

// A long line is kept to lograte.LineBytes, as it was when the middleware
// cut it itself.
func TestSayClipsItsLine(t *testing.T) {
	var logs bytes.Buffer
	old := log.Writer()
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(old) })

	m := &mw{name: "long", log: &lograte.Limiter{PerMinute: lograte.LinesAMinute, MaxBytes: lograte.LineBytes}}
	m.say("info", strings.Repeat("x", lograte.LineBytes+100))
	if want := strings.Repeat("x", lograte.LineBytes) + "…\n"; !strings.HasSuffix(logs.String(), want) {
		t.Errorf("the line wasn't cut at %d bytes", lograte.LineBytes)
	}
}
