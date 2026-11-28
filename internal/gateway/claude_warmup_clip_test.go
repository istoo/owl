package gateway

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// What Claude Code answered, shortened for an error the user reads, is cut
// at a character's start: a Chinese reply keeps no half character.
func TestClaudeClipKeepsWholeCharacters(t *testing.T) {
	s := "x" + strings.Repeat("额度", 60) // the 300th byte falls inside a character
	got := clip(s)
	if !utf8.ValidString(got) {
		t.Fatalf("clip cut a character in two: %q", got)
	}
	if !strings.HasSuffix(got, "…") || len(got) > 300+len("…") {
		t.Fatalf("clip(%d bytes) = %d bytes, want at most 300 and an ellipsis", len(s), len(got))
	}
}
