package library

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// An MCP server's Chinese message cut at a byte count lost half a
// character and showed in the health row as "…".
func TestTailLastKeepsWholeCharacters(t *testing.T) {
	line := strings.Repeat("a", 299) + "签" + "tail"
	if utf8.ValidString(line[:300]) {
		t.Fatal("the fixture's cut is not inside a character")
	}
	s := &tail{}
	s.buf = []byte(line)
	if got := s.last(); !utf8.ValidString(got) {
		t.Fatalf("last cut a character in two: %q", got)
	}
}

func TestSnippetKeepsWholeCharacters(t *testing.T) {
	line := strings.Repeat("a", 119) + "签" + "tail"
	if utf8.ValidString(line[:120]) {
		t.Fatal("the fixture's cut is not inside a character")
	}
	if got := snippet([]byte(line)); !utf8.ValidString(got) {
		t.Fatalf("snippet cut a character in two: %q", got)
	}
}
