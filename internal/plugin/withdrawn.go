package plugin

import (
	"context"
	"fmt"
	"slices"
)

// Withdrawal is an official package owl no longer allows installing:
// Antigravity subscription proxy packages violate Google's Terms of Service
// (clauses (a) and (b)) and risk suspending Antigravity access.
// Users who already have one listed see a warning to remove it; everyone
// else (and any reinstall/migration) is turned away at Add/AddExact.
type Withdrawal struct {
	// ID and Name are the provider the package serves
	ID   string `json:"id"`
	Name string `json:"name"`
	// Instead is the compliant alternative to use in its place (optional)
	Instead string `json:"instead,omitempty"`
	// Package is an optional replacement plugin package (empty when none)
	Package string `json:"package,omitempty"`
}

// withdrawn, by package name.
var withdrawn = map[string]Withdrawal{
	// Google Antigravity ToS forbids using Antigravity OAuth credentials
	// outside the official Antigravity runtime (clause (a)), and forbids
	// repurposing the Antigravity harness (e.g. `agy acp`) as a raw model
	// proxy for an external agent loop or inference backend (clause (b)).
	"@magpie-community/opencode-antigravity-auth": {ID: "antigravity", Name: "Antigravity", Instead: "Gemini API key or official Antigravity"},
	"@magpie-community/opencode-agy-cli-auth":     {ID: "agy-cli", Name: "Antigravity (local agy CLI)", Instead: "Gemini API key or official Antigravity"},
}

// WithdrawnKept are the withdrawn packages this owl still has listed,
// on or off: their users, who are told the risk.
func WithdrawnKept() []Withdrawal {
	var out []Withdrawal
	for _, e := range Load().Plugins {
		if w, ok := withdrawn[PackageName(e.Spec)]; ok && !slices.Contains(out, w) {
			out = append(out, w)
		}
	}
	return out
}

// IsWithdrawn reports whether spec names a withdrawn package.
func IsWithdrawn(spec string) bool {
	_, ok := withdrawn[PackageName(spec)]
	return ok
}

type keepWithdrawnKey struct{}

// KeepWithdrawn is retained for API compatibility with non-Antigravity
// movers; withdrawn packages are still refused unless explicitly allowed
// by future policy.
func KeepWithdrawn(ctx context.Context) context.Context {
	return context.WithValue(ctx, keepWithdrawnKey{}, true)
}

// RefuseWithdrawn turns away any install of a withdrawn package, even if
// requested via KeepWithdrawn or already listed in plugins.json.
func RefuseWithdrawn(ctx context.Context, spec string) error {
	if IsPath(spec) {
		return nil
	}
	name := PackageName(spec)
	w, ok := withdrawn[name]
	if !ok {
		return nil
	}
	if w.Package != "" {
		return fmt.Errorf("%s is no longer installed: its vendor suspends accounts it sees used this way. Use %s instead: owl plugin add %s", name, w.Instead, w.Package)
	}
	return fmt.Errorf("%s is blocked: proxying Antigravity subscriptions violates Google's Terms of Service and risks suspending Antigravity access. Use a %s instead", name, w.Instead)
}
