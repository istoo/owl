package gateway

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/istoo/owl/internal/provider"
)

// A vendor's Chinese answer cut at a byte count lost half a character and
// showed as "…". Each fixture places the cut inside a character's bytes,
// which the old s[:n] sliced in two.
func TestVendorSaidKeepsWholeCharacters(t *testing.T) {
	text := strings.Repeat("a", 299) + "签" + "tail"
	if utf8.ValidString(text[:300]) {
		t.Fatal("the fixture's cut is not inside a character")
	}
	if got := vendorSaid(text); !utf8.ValidString(got) {
		t.Fatalf("vendorSaid cut a character in two: %q", got)
	}
}

func TestPolicyRefusalKeepsWholeCharacters(t *testing.T) {
	msg := strings.Repeat("答", 334) // 1002 bytes
	if utf8.ValidString(msg[:1000]) {
		t.Fatal("the fixture's cut is not inside a character")
	}
	raw := []byte(`{"error":{"type":"censorship_blocked","message":"` + msg + `"}}`)
	note, ok := policyRefusal(raw)
	if !ok {
		t.Fatal("the fixture is not read as a policy refusal")
	}
	if !utf8.ValidString(note) {
		t.Fatalf("policyRefusal cut a character in two: %q", note)
	}
}

func TestTooLongUnsaidKeepsWholeCharacters(t *testing.T) {
	factory := provider.PluginForTest("factory", "factory")
	factory.Name, factory.Contexts = "Factory", map[string]int{"m": 100}
	msg := strings.Repeat("答", 70) // 210 bytes
	if utf8.ValidString(msg[:200]) {
		t.Fatal("the fixture's cut is not inside a character")
	}
	body := []byte(`{"error":{"message":"` + msg + `"}}`)
	said, ok := tooLongUnsaid(factory, "m", 1000, 0, 413, body)
	if !ok {
		t.Fatal("the fixture is not read as too long")
	}
	if !utf8.ValidString(said) {
		t.Fatalf("tooLongUnsaid cut a character in two: %q", said)
	}
}

func TestCompactFailKeepsWholeCharacters(t *testing.T) {
	f := &compactFails{}
	why := strings.Repeat("a", 299) + "签" + "tail"
	if utf8.ValidString(why[:300]) {
		t.Fatal("the fixture's cut is not inside a character")
	}
	f.failed("k", 500, why)
	if got := f.m["k"].why; !utf8.ValidString(got) {
		t.Fatalf("failed cut a character in two: %q", got)
	}
}

func TestImageMCPSaidKeepsWholeCharacters(t *testing.T) {
	data := []byte(strings.Repeat("a", 499) + "签" + "tail")
	if utf8.ValidString(string(data)[:500]) {
		t.Fatal("the fixture's cut is not inside a character")
	}
	if got := imageMCPSaid(data); !utf8.ValidString(got) {
		t.Fatalf("imageMCPSaid cut a character in two: %q", got)
	}
}

func TestBrowserRecSayKeepsWholeCharacters(t *testing.T) {
	v := strings.Repeat("a", 76) + "签" + "tail" // 83 bytes
	if utf8.ValidString(v[:77]) {
		t.Fatal("the fixture's cut is not inside a character")
	}
	out := browserRecSay(1, "click", map[string]any{"url": v})
	if !utf8.ValidString(out) {
		t.Fatalf("browserRecSay cut a character in two: %q", out)
	}
	if !strings.HasSuffix(out, "...") {
		t.Fatalf("browserRecSay = %q, want the same \"...\" suffix", out)
	}
}

func TestItemTextKeepsWholeCharacters(t *testing.T) {
	out := strings.Repeat("a", 1999) + "签" + "簽" + strings.Repeat("c", 1998)
	if utf8.ValidString(out[:2000]) {
		t.Fatal("the head cut is not inside a character")
	}
	if utf8.ValidString(out[len(out)-2000:]) {
		t.Fatal("the tail cut is not inside a character")
	}
	_, text := itemText(map[string]any{"type": "function_call_output", "output": out})
	if !utf8.ValidString(text) {
		t.Fatalf("itemText cut a character in two: %q", text)
	}
	if !strings.Contains(text, "\n…\n") {
		t.Fatalf("itemText = %q, want the same middle mark", text)
	}
}
