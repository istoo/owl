package lograte

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// A plugin's Chinese log line cut at a byte count lost half a character
// and showed in app.log as "…".
func TestClipKeepsWholeCharacters(t *testing.T) {
	l := &Limiter{MaxBytes: 200}
	s := strings.Repeat("a", 199) + "签" + "tail"
	if utf8.ValidString(s[:200]) {
		t.Fatal("the fixture's cut is not inside a character")
	}
	if got := l.Clip(s); !utf8.ValidString(got) {
		t.Fatalf("Clip cut a character in two: %q", got)
	}
	if got := (&Limiter{}).Clip(s); got != s {
		t.Fatalf("a limiter with no bound changed %q", got)
	}
}
