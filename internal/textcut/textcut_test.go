package textcut

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
)

// A cut in the middle of a multi-byte character leaves invalid UTF-8, the
// "…" a user saw from a Chinese vendor answer. Clip and ClipTail back off
// to where the character begins.
func TestCutAtACharacter(t *testing.T) {
	// each character here is three bytes; 10 bytes puts that cut inside
	// the fourth.
	const cn = "一二三四五"
	cases := []struct {
		name string
		got  string
		want string
	}{
		{"clip", Clip(cn, 10, "…"), "一二三…"},
		{"clip-short", Clip("abc", 10, "…"), "abc"},
		{"clip-exact", Clip("abcd", 4, "…"), "abcd"},
		{"clip-tail", ClipTail(cn, 10, "…"), "…三四五"},
		{"clip-tail-short", ClipTail("abc", 10, "…"), "abc"},
	}
	for _, c := range cases {
		if !utf8.ValidString(c.got) {
			t.Errorf("%s: %q is not valid UTF-8", c.name, c.got)
		}
		if c.got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, c.got, c.want)
		}
	}
}

// ASCII is a byte and a character at once: the budget and the suffix read
// exactly as a hand-written s[:n] + tail, which is what every caller had.
func TestASCIICutIsUnchanged(t *testing.T) {
	s := "0123456789abcdef"
	if got, want := Clip(s, 8, "…"), s[:8]+"…"; got != want {
		t.Fatalf("Clip = %q, want %q", got, want)
	}
	if got, want := ClipTail(s, 8, "…"), "…"+s[len(s)-8:]; got != want {
		t.Fatalf("ClipTail = %q, want %q", got, want)
	}
}

// A format's %.Ns on %s counts runes, not bytes (fmt's documented width
// and precision), so it cannot split a Chinese character; a byte budget of
// the same N would. The gateway's four %.200s sites are safe for that
// reason, which is why the guard does not flag them.
func TestFormatPrecisionCountsRunes(t *testing.T) {
	s := strings.Repeat("a", 199) + "签" + "tail"
	got := fmt.Sprintf("%.200s", s)
	if !utf8.ValidString(got) {
		t.Fatalf("a format precision split a character: %q", got)
	}
	if n := utf8.RuneCountInString(got); n != 200 {
		t.Fatalf("%%.200s kept %d runes, want 200", n)
	}
	if len(got) <= 200 {
		t.Fatalf("a byte cut would stop at 200; a rune cut kept %d bytes", len(got))
	}
}

// A cut that lands on a character's first byte keeps it whole.
func TestCutAtACharacterStart(t *testing.T) {
	const cn = "ab签ef" // the cut at 5 bytes is "签"'s start
	if got, want := Clip(cn, 5, "…"), "ab签…"; got != want {
		t.Fatalf("Clip = %q, want %q", got, want)
	}
	if got, want := ClipTail(cn, 5, "…"), "…签ef"; got != want {
		t.Fatalf("ClipTail = %q, want %q", got, want)
	}
}
