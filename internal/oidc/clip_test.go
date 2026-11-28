package oidc

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// A long value is shortened at a character's start, never inside one: an
// issuer or claim in Chinese stays readable in the error and the log.
func TestClipKeepsWholeCharacters(t *testing.T) {
	s := "ab" + strings.Repeat("签", 60) // byte 100 falls inside a character
	got := clip(s)
	if !utf8.ValidString(got) {
		t.Fatalf("clip cut a character in two: %q", got)
	}
	if !strings.HasSuffix(got, "…") || len(got) > 100+len("…") {
		t.Fatalf("clip(%d bytes) = %d bytes %q, want at most 100 and an ellipsis", len(s), len(got), got)
	}
	if short := "签名"; clip(short) != short {
		t.Fatalf("a short value changed: %q", clip(short))
	}
}
