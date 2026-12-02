package claudecode

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// A release's Chinese notice cut at a byte count lost half a character and
// showed as "…".
func TestShortKeepsWholeCharacters(t *testing.T) {
	s := strings.Repeat("a", 59) + "签" + "tail"
	if utf8.ValidString(s[:60]) {
		t.Fatal("the fixture's cut is not inside a character")
	}
	if got := short(s); !utf8.ValidString(got) {
		t.Fatalf("short cut a character in two: %q", got)
	}
}
