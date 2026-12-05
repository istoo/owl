package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestProjectPolicyResolutionAndLocalTightening(t *testing.T) {
	root := t.TempDir()
	work := filepath.Join(root, "corp")
	tree := filepath.Join(work, "wt-feature")
	sub := filepath.Join(tree, "pkg", "api")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tree, ".git"), []byte("gitdir: ../.git/worktrees/wt-feature\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Repo-local .owl.json tries to weaken redact to "off" and raise cap to $50,
	// while proposing a fallback model.
	if err := os.WriteFile(filepath.Join(tree, LocalProjectFile), []byte(`{"model":"deepseek/deepseek-chat","sessionCostCap":50,"redact":"off"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	s := Settings{
		ProjectPolicies: []ProjectPolicy{
			{Dir: work, Model: "group/corp-safe", SessionCostCap: 2.5, Redact: "on"},
		},
	}

	got, ok := s.ProjectPolicyFor(sub)
	if !ok {
		t.Fatal("expected policy match for subdirectory")
	}
	if got.Model != "group/corp-safe" {
		t.Fatalf("Model = %q, want user policy group/corp-safe", got.Model)
	}
	if got.SessionCostCap != 2.5 {
		t.Fatalf("SessionCostCap = %v, want 2.5 (local file must not raise cap)", got.SessionCostCap)
	}
	if got.Redact != "on" {
		t.Fatalf("Redact = %q, want on (local file must not weaken redaction)", got.Redact)
	}

	// A tighter local cap ($1.0) DOES tighten the user policy.
	if err := os.WriteFile(filepath.Join(tree, LocalProjectFile), []byte(`{"sessionCostCap":1.0,"redact":"on"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got2, ok := s.ProjectPolicyFor(sub)
	if !ok || got2.SessionCostCap != 1.0 {
		t.Fatalf("tightened cap = %v (ok=%v), want 1.0", got2.SessionCostCap, ok)
	}

	// Standalone local .owl.json without a user policy still cannot force redact="off".
	solo := t.TempDir()
	if err := os.WriteFile(filepath.Join(solo, LocalProjectFile), []byte(`{"model":"group/cheap","redact":"off"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got3, ok := (Settings{}).ProjectPolicyFor(solo)
	if !ok || got3.Model != "group/cheap" || got3.Redact != "" {
		t.Fatalf("standalone local policy = %+v (ok=%v), want model=group/cheap redact=''", got3, ok)
	}
}
