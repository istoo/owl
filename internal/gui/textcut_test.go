package gui

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"
)

// A vendor's Chinese refusal cut at a byte count lost half a character and
// showed in the Memory tab as "…".
func TestDistillErrorKeepsWholeCharacters(t *testing.T) {
	msg := strings.Repeat("a", 299) + "签" + "tail"
	if utf8.ValidString(msg[:300]) {
		t.Fatal("the fixture's cut is not inside a character")
	}
	body, err := json.Marshal(map[string]any{"error": map[string]any{"message": msg}})
	if err != nil {
		t.Fatal(err)
	}
	got := distillError(500, body).Error()
	if !utf8.ValidString(got) {
		t.Fatalf("distillError cut a character in two: %q", got)
	}
	if want := "500: " + strings.Repeat("a", 299) + "…"; got != want {
		t.Fatalf("distillError = %q, want %q", got, want)
	}
}
