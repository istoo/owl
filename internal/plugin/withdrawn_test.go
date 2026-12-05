package plugin

import (
	"context"
	"strings"
	"testing"
)

// Both Antigravity subscription proxy packages violate Google Antigravity's
// Terms of Service (clauses (a) and (b)): Add, AddExact, and even KeepWithdrawn
// turn them away, and Market filters them out of listings. A user who still
// has one in plugins.json sees it in WithdrawnKept so the UI warns them to
// remove it.
func TestWithdrawnGivenToNobodyNew(t *testing.T) {
	storeSandbox(t)
	ctx := context.Background()
	for _, pkg := range []string{
		"@magpie-community/opencode-antigravity-auth",
		"@magpie-community/opencode-agy-cli-auth",
	} {
		for _, spec := range []string{pkg, pkg + "@0.1.18", "npm:" + pkg} {
			_, err := Add(ctx, spec)
			if err == nil || !strings.Contains(err.Error(), "Terms of Service") {
				t.Fatalf("Add(%q) = %v, want ToS withdrawal refusal", spec, err)
			}
		}
		if err := RefuseWithdrawn(KeepWithdrawn(ctx), pkg); err == nil {
			t.Fatalf("KeepWithdrawn(%q) = nil, want withdrawn package refused", pkg)
		}
	}
	if len(Load().Plugins) != 0 {
		t.Fatalf("a turned-away add listed %v", Load().Plugins)
	}
	if got := WithdrawnKept(); len(got) != 0 {
		t.Fatalf("WithdrawnKept with nothing listed = %v", got)
	}

	const oldPkg = "@magpie-community/opencode-antigravity-auth"
	const agyPkg = "@magpie-community/opencode-agy-cli-auth"
	writeList(t, `{"plugins":[{"spec":"`+oldPkg+`@latest","off":true},{"spec":"`+agyPkg+`@latest"}]}`)
	if err := RefuseWithdrawn(ctx, oldPkg); err == nil {
		t.Fatalf("RefuseWithdrawn(%q) = nil for listed withdrawn package, want refusal", oldPkg)
	}
	if err := RefuseWithdrawn(ctx, agyPkg); err == nil {
		t.Fatalf("RefuseWithdrawn(%q) = nil for listed agy-cli package, want refusal", agyPkg)
	}
	got := WithdrawnKept()
	if len(got) != 2 || got[0].ID != "antigravity" || got[1].ID != "agy-cli" {
		t.Fatalf("WithdrawnKept = %+v, want antigravity and agy-cli", got)
	}
}

// AddExact (another computer's plugins.json, a sync or a backup) is turned
// away too: a spec written as a package's own name cannot install a blocked
// Antigravity proxy package (H39).
func TestWithdrawnGivenToNobodyNewByAddExact(t *testing.T) {
	storeSandbox(t)
	for _, pkg := range []string{
		"@magpie-community/opencode-antigravity-auth",
		"@magpie-community/opencode-agy-cli-auth",
	} {
		for _, spec := range []string{pkg, pkg + "@0.1.18"} {
			if _, err := AddExact(context.Background(), spec); err == nil || !strings.Contains(err.Error(), "Terms of Service") {
				t.Fatalf("AddExact(%q) = %v, want ToS withdrawal refusal", spec, err)
			}
		}
	}
	if len(Load().Plugins) != 0 {
		t.Fatalf("a turned-away add listed %v", Load().Plugins)
	}
}

// parseMarket hides withdrawn packages from community market listings even if
// an upstream registry still publishes them.
func TestMarketFiltersWithdrawnPackages(t *testing.T) {
	raw := []byte(`{"version":1,"plugins":[
		{"package":"@magpie-community/opencode-antigravity-auth","name":"Antigravity","community":true},
		{"package":"@magpie-community/opencode-agy-cli-auth","name":"Antigravity (local agy CLI)","community":true},
		{"package":"@magpie-community/opencode-zed-auth","name":"Zed","community":true}
	]}`)
	got, err := parseMarket(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Package != "@magpie-community/opencode-zed-auth" {
		t.Fatalf("parseMarket = %+v, want only non-withdrawn packages", got)
	}
}
