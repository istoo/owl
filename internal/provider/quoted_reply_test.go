package provider

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// QuotedReply keeps the head of a reply past quotedReplyMax for an error.
// A cut inside a Chinese character's bytes reached the reader as "…"; it
// now backs off to the character's start, with no mark added.
func TestQuotedReplyKeepsWholeCharacters(t *testing.T) {
	raw := []byte(strings.Repeat("签", 22000)) // 66000 bytes, past 64 KiB
	if utf8.ValidString(string(raw[:quotedReplyMax])) {
		t.Fatal("the fixture's cut is not inside a character")
	}
	got := QuotedReply(raw)
	if !utf8.ValidString(got) {
		t.Fatalf("QuotedReply cut a character in two: %q", got[len(got)-8:])
	}
	if len(got) > quotedReplyMax {
		t.Fatalf("QuotedReply returned %d bytes, past its %d", len(got), quotedReplyMax)
	}
}
