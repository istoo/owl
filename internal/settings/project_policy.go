package settings

import (
	"encoding/json"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/istoo/owl/internal/pathwithin"
	"github.com/istoo/owl/internal/steady"
)

// ProjectPolicy overrides gateway routing, session cost cap, and redaction
// for requests originating from a specific project folder or git worktree.
type ProjectPolicy struct {
	// Dir is the absolute project or worktree directory this policy applies to.
	Dir string `json:"dir"`
	// Model, when non-empty, rewrites the requested model to this model or
	// routing group (e.g. "group/work-safe" or "vertex/gemini-2.5-pro").
	Model string `json:"model,omitempty"`
	// SessionCostCap overrides Settings.SessionCostCap for sessions in this
	// project when > 0 (USD).
	SessionCostCap float64 `json:"sessionCostCap,omitempty"`
	// Redact forces redaction "on" or "off" for this project (empty inherits
	// global settings). A repo-local .owl.json can tighten ("on") but never
	// weaken ("off") a stricter global or user-configured policy.
	Redact string `json:"redact,omitempty"`
}

// LocalProjectFile is the optional repo-level policy filename discovered by
// walking up from a project directory.
const LocalProjectFile = ".owl.json"

// ProjectPolicyFor resolves the effective ProjectPolicy for dir:
//  1. Longest-prefix match in Settings.ProjectPolicies (user-owned, full authority).
//  2. Optional .owl.json found in dir or an ancestor (capped at git root / home),
//     which can supply Model, tighten SessionCostCap (lower non-zero ceiling),
//     and force Redact="on", but can never disable redaction ("off") or raise a
//     user-configured SessionCostCap.
func (s Settings) ProjectPolicyFor(dir string) (ProjectPolicy, bool) {
	dir = strings.TrimSpace(dir)
	if dir == "" || !filepath.IsAbs(dir) {
		return ProjectPolicy{}, false
	}
	dir = filepath.Clean(dir)

	var best ProjectPolicy
	bestLen := -1
	for _, p := range s.ProjectPolicies {
		root := filepath.Clean(strings.TrimSpace(p.Dir))
		if root == "" || !filepath.IsAbs(root) {
			continue
		}
		if pathwithin.Within(dir, root) && len(root) > bestLen {
			best = p
			best.Dir = root
			bestLen = len(root)
		}
	}
	found := bestLen >= 0

	if local, ok := loadLocalProjectPolicy(dir); ok {
		if !found {
			// Local file alone can never turn redaction off.
			if strings.EqualFold(local.Redact, "off") {
				local.Redact = ""
			}
			return local, true
		}
		if best.Model == "" && local.Model != "" {
			best.Model = local.Model
		}
		if local.SessionCostCap > 0 && (best.SessionCostCap <= 0 || local.SessionCostCap < best.SessionCostCap) {
			best.SessionCostCap = local.SessionCostCap
		}
		if strings.EqualFold(local.Redact, "on") {
			best.Redact = "on"
		}
	}
	return best, found
}

func loadLocalProjectPolicy(dir string) (ProjectPolicy, bool) {
	home, _ := os.UserHomeDir()
	if home != "" {
		home = filepath.Clean(home)
	}
	inHome := home != "" && pathwithin.Within(dir, home)
	tmpDir := filepath.Clean(os.TempDir())
	isSharedParent := func(p string) bool {
		c := filepath.Clean(p)
		return c == tmpDir || c == "/tmp" || c == "/var/tmp" || filepath.Dir(c) == c
	}

	cur := dir
	for depth := 0; depth < 16; depth++ {
		if cur != dir && isSharedParent(cur) {
			break
		}
		p := filepath.Join(cur, LocalProjectFile)
		if b, err := steady.ReadFile(p); err == nil {
			pol, ok := parseLocalProjectPolicy(p, b)
			if !ok {
				return ProjectPolicy{}, false
			}
			pol.Dir = cur
			return pol, true
		}
		// Stop walking past a git repository boundary or $HOME.
		if _, err := os.Stat(filepath.Join(cur, ".git")); err == nil {
			break
		}
		if inHome && filepath.Clean(cur) == home {
			break
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
	return ProjectPolicy{}, false
}

// notedPolicyProblems are .owl.json files read as broken, by path and
// problem, so a project's request does not repeat the same log line.
var notedPolicyProblems sync.Map

func notePolicyProblem(path, problem string) {
	if _, was := notedPolicyProblems.LoadOrStore(path+"\x00"+problem, true); !was {
		log.Printf("settings: %s: %s", path, problem)
	}
}

// parseLocalProjectPolicy reads a .owl.json's fields one at a time so a bad
// value only drops that field: a repo-local file may tighten what the user
// set, and a tightening owl can still read must not be thrown away because a
// sibling field has a typo, an unsupported value or the wrong type. Each
// dropped field, and a body that is not a JSON object at all, is logged once
// with the file's path and why. ok is false when no field could take effect.
func parseLocalProjectPolicy(path string, b []byte) (ProjectPolicy, bool) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil {
		notePolicyProblem(path, fmt.Sprintf("ignoring the local project policy, not a JSON object: %v", err))
		return ProjectPolicy{}, false
	}
	var pol ProjectPolicy
	if v, ok := policyRaw(raw, "model"); ok {
		var model string
		if err := json.Unmarshal(v, &model); err != nil {
			notePolicyProblem(path, fmt.Sprintf("ignoring %q: %v", "model", err))
		} else {
			pol.Model = strings.TrimSpace(model)
		}
	}
	if v, ok := policyRaw(raw, "sessionCostCap"); ok {
		var cap float64
		if err := json.Unmarshal(v, &cap); err != nil {
			notePolicyProblem(path, fmt.Sprintf("ignoring %q: %v", "sessionCostCap", err))
		} else if err := (ProjectPolicy{SessionCostCap: cap}).Check(); err != nil {
			notePolicyProblem(path, fmt.Sprintf("ignoring %q: %v", "sessionCostCap", err))
		} else {
			pol.SessionCostCap = cap
		}
	}
	if v, ok := policyRaw(raw, "redact"); ok {
		var redact string
		if err := json.Unmarshal(v, &redact); err != nil {
			notePolicyProblem(path, fmt.Sprintf("ignoring %q: %v", "redact", err))
		} else {
			redact = strings.ToLower(strings.TrimSpace(redact))
			if err := (ProjectPolicy{Redact: redact}).Check(); err != nil {
				notePolicyProblem(path, fmt.Sprintf("ignoring %q: %v", "redact", err))
			} else {
				pol.Redact = redact
			}
		}
	}
	if pol.Model == "" && pol.SessionCostCap <= 0 && pol.Redact == "" {
		return ProjectPolicy{}, false
	}
	return pol, true
}

// policyRaw finds name in raw as encoding/json would match a struct field:
// the exact key first, else a case-insensitive one (chosen the same way
// whatever order the map is read in).
func policyRaw(raw map[string]json.RawMessage, name string) (json.RawMessage, bool) {
	if v, ok := raw[name]; ok {
		return v, true
	}
	var match string
	for k := range raw {
		if strings.EqualFold(k, name) && (match == "" || k > match) {
			match = k
		}
	}
	if match == "" {
		return nil, false
	}
	return raw[match], true
}

// Check validates a single ProjectPolicy entry.
func (p ProjectPolicy) Check() error {
	if p.Dir != "" && !filepath.IsAbs(strings.TrimSpace(p.Dir)) {
		return fmt.Errorf("project policy dir must be an absolute path, not %q", p.Dir)
	}
	if math.IsNaN(p.SessionCostCap) || math.IsInf(p.SessionCostCap, 0) || p.SessionCostCap < 0 {
		return fmt.Errorf("project policy sessionCostCap must be >= 0, not %v", p.SessionCostCap)
	}
	switch strings.ToLower(strings.TrimSpace(p.Redact)) {
	case "", "on", "off":
	default:
		return fmt.Errorf("project policy redact must be on, off, or empty, not %q", p.Redact)
	}
	return nil
}
