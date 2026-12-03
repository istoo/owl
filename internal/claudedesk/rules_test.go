package claudedesk

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/istoo/owl/internal/provider"
)

// A tier file that is there and unreadable is unknown picks, not no picks:
// what is written stays, and the list is not rewritten. No file is no picks.
func TestUnreadableTiersAreUnknown(t *testing.T) {
	freshHome(t)
	if got := Tiers(); len(got) != 0 {
		t.Fatalf("no file: %v", got)
	}
	if _, ok := BehavesAs(); !ok {
		t.Fatal("no file read as unknown picks")
	}
	if on, ok := Discovers(); !ok || on {
		t.Fatalf("no file: %v %v", on, ok)
	}
	if err := os.MkdirAll(filepath.Dir(TiersPath()), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(TiersPath(), []byte(`{"sonnet":`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok := BehavesAs(); ok {
		t.Fatal("a file that doesn't parse read as known picks")
	}
	if on, ok := Discovers(); ok || on {
		t.Fatalf("a file that doesn't parse: %v %v", on, ok)
	}
	if _, ok := InferenceModels(); ok {
		t.Fatal("a file that doesn't parse read as known picks")
	}
}

// Accepts is Desktop's own filter, and both Claude models and models listed
// by an alias pass it while another vendor's name does not.
func TestAccepts(t *testing.T) {
	for id, want := range map[string]bool{
		"claude-sonnet-4-5": true, "anthropic/claude-x": true, "opus": true, "sonnet-4.5": true,
		"anthropic/owl-0000000000": true, "mythos-owl-0000000000": true, "claude-owl-0000000000": true,
		"anthropic/deepseek/deepseek-flash": false, "anthropic/kimi-k2": false, "anthropic/gpt-5": false,
		"anthropic/openai/codex-mini": false, "fake/m1": false, "deepseek/claude-distill": false,
	} {
		if got := Accepts(id); got != want {
			t.Errorf("Accepts(%q) = %v", id, got)
		}
	}
}

// The alias forms owl lists and reads back: every one AliasAsked names, and
// the number's ten digits are what makes one.
func TestAliasForms(t *testing.T) {
	sub := "sub/claude-opus-5-5"
	n := AliasNumber(sub)
	for _, id := range []string{
		"anthropic/owl-" + n, "mythos-owl-" + n, ScienceAlias + n,
		"owl-" + n + ".anthropic.claude-opus-5-5", "owl-" + n + ".anthropic.claude-opus-5-5[1m]",
	} {
		if !AliasAsked(id) {
			t.Errorf("AliasAsked(%q) = false", id)
		}
		if got := aliasDigits(id); got != n {
			t.Errorf("aliasDigits(%q) = %q, want %q", id, got, n)
		}
	}
	for _, id := range []string{"claude-opus-5-5", "gpt-6", "owl", "mythos-5", "anthropic/owl-12"} {
		if AliasAsked(id) {
			t.Errorf("AliasAsked(%q) = true", id)
		}
	}
}

// An entry with reasoning levels is listed by an id with its number, and a
// model outside the tier file's picks carries no number: the Providers page
// says one only where Desktop's menu names a row after its own catalog.
func TestIDsAndNumbers(t *testing.T) {
	claude := provider.Entry{ID: "a/claude-opus-5-5", Model: "claude-opus-5-5", Efforts: []string{"low"}}
	if got, want := ID(claude), "owl-"+AliasNumber(claude.ID)+".anthropic.claude-opus-5-5"; got != want {
		t.Errorf("ID(claude) = %q, want %q", got, want)
	}
	if got := Number(claude); got != AliasNumber(claude.ID) {
		t.Errorf("Number(claude) = %q", got)
	}
	for _, e := range []provider.Entry{
		{ID: "a/glm-5.3", Model: "glm-5.3", Efforts: []string{"low"}},
		{ID: "a/glm-5.3", Model: "glm-5.3"},
		{ID: "a/claude-opus-5-5", Model: "claude-opus-5-5"},
		{ID: "group/opus", Model: "claude-opus-5-5", Group: "opus", Efforts: []string{"low"}},
	} {
		if got := Number(e); got != "" {
			t.Errorf("%s (listed as %s): Number = %q", e.ID, ID(e), got)
		}
	}
}
