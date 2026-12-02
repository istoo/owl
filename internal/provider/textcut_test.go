package provider

import (
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

// A vendor's Chinese answer cut at a byte count lost half a character and
// showed as "…". Each fixture below places the cut inside "签"'s three
// bytes, which the old s[:n] sliced in two.
func TestVendorSaidKeepsWholeCharacters(t *testing.T) {
	msg := strings.Repeat("a", 199) + "签" + "tail"
	if utf8.ValidString(msg[:200]) {
		t.Fatal("the fixture's cut is not inside a character")
	}
	got := vendorSaid([]byte(`{"message":`+strconv.Quote(msg)+`}`), "400")
	if !utf8.ValidString(got) {
		t.Fatalf("vendorSaid cut a character in two: %q", got)
	}
	if want := "400: " + strings.Repeat("a", 199) + "…"; got != want {
		t.Fatalf("vendorSaid = %q, want %q", got, want)
	}
}

func TestVolcHeadKeepsWholeCharacters(t *testing.T) {
	raw := []byte(strings.Repeat("a", 299) + "签" + "tail")
	s := strings.TrimSpace(QuotedReply(raw))
	if len(s) <= 300 {
		t.Fatalf("the fixture is %d bytes, not past the cut", len(s))
	}
	if utf8.ValidString(s[:300]) {
		t.Fatal("the fixture's cut is not inside a character")
	}
	if got := volcHead(raw); !utf8.ValidString(got) {
		t.Fatalf("volcHead cut a character in two: %q", got)
	}
}
