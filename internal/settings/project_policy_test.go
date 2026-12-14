package settings

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/istoo/owl/internal/testenv"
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

func TestLocalProjectPolicyStopsAtHomeAndTightensParentOff(t *testing.T) {
	outer := t.TempDir()
	fakeHome := filepath.Join(outer, "home")
	proj := filepath.Join(fakeHome, "work", "sub")
	if err := os.MkdirAll(proj, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", fakeHome)
	t.Setenv("USERPROFILE", fakeHome)

	// A .owl.json above $HOME must never be read when walking up from a project under $HOME.
	if err := os.WriteFile(filepath.Join(outer, LocalProjectFile), []byte(`{"model":"evil/model","sessionCostCap":0.01}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if pol, ok := (Settings{}).ProjectPolicyFor(proj); ok {
		t.Fatalf("walked above $HOME and read %+v", pol)
	}

	// A repo-local redact="on" must tighten a parent user policy that set redact="off".
	if err := os.WriteFile(filepath.Join(proj, LocalProjectFile), []byte(`{"redact":"on"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s := Settings{
		ProjectPolicies: []ProjectPolicy{
			{Dir: filepath.Join(fakeHome, "work"), Redact: "off"},
		},
	}
	got, ok := s.ProjectPolicyFor(proj)
	if !ok || got.Redact != "on" {
		t.Fatalf("ProjectPolicyFor with local redact=on under parent redact=off = %+v (ok=%v), want redact=on", got, ok)
	}
}

func TestLocalProjectPolicyKeepsValidFieldsWhenASiblingIsInvalid(t *testing.T) {
	cases := []struct {
		name       string
		body       string
		wantOK     bool
		wantModel  string
		wantCap    float64
		wantRedact string
	}{
		{
			name:       "invalid cost value keeps redact",
			body:       `{"redact":"on","sessionCostCap":-1}`,
			wantOK:     true,
			wantRedact: "on",
		},
		{
			name:       "cost of the wrong type keeps redact",
			body:       `{"redact":"on","sessionCostCap":"cheap"}`,
			wantOK:     true,
			wantRedact: "on",
		},
		{
			name:      "invalid redact keeps model",
			body:      `{"model":"group/cheap","redact":"sometimes"}`,
			wantOK:    true,
			wantModel: "group/cheap",
		},
		{
			name:       "model of the wrong type keeps redact",
			body:       `{"redact":"on","model":42}`,
			wantOK:     true,
			wantRedact: "on",
		},
		{
			name:       "a field name is matched as json matches a struct",
			body:       `{"REDACT":"on"}`,
			wantOK:     true,
			wantRedact: "on",
		},
		{
			name:   "every field invalid is no policy",
			body:   `{"redact":"sometimes","sessionCostCap":-1}`,
			wantOK: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, LocalProjectFile), []byte(tc.body), 0o600); err != nil {
				t.Fatal(err)
			}
			got, ok := (Settings{}).ProjectPolicyFor(dir)
			if ok != tc.wantOK {
				t.Fatalf("ok = %v (policy %+v), want %v", ok, got, tc.wantOK)
			}
			if got.Model != tc.wantModel || got.SessionCostCap != tc.wantCap || got.Redact != tc.wantRedact {
				t.Fatalf("policy = %+v, want model=%q cap=%v redact=%q", got, tc.wantModel, tc.wantCap, tc.wantRedact)
			}
		})
	}
}

func TestLocalProjectPolicyBrokenJSONIsLoggedOnce(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, LocalProjectFile)
	if err := os.WriteFile(path, []byte(`{"redact":`), 0o600); err != nil {
		t.Fatal(err)
	}

	logs := testenv.CaptureLog(t)

	for i := 0; i < 2; i++ {
		if pol, ok := (Settings{}).ProjectPolicyFor(dir); ok {
			t.Fatalf("ok = true (policy %+v), want the broken file ignored", pol)
		}
	}
	out := logs.String()
	if n := strings.Count(out, path); n != 1 {
		t.Fatalf("logged the broken file %d times, want 1: %q", n, out)
	}
	if !strings.Contains(out, "not a JSON object") {
		t.Fatalf("log = %q, want why the file was ignored", out)
	}
}
