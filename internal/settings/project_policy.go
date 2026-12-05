package settings

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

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
//   1. Longest-prefix match in Settings.ProjectPolicies (user-owned, full authority).
//   2. Optional .owl.json found in dir or an ancestor (capped at git root / home),
//      which can supply Model, tighten SessionCostCap (lower non-zero ceiling),
//      and force Redact="on", but can never disable redaction ("off") or raise a
//      user-configured SessionCostCap.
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
		if strings.EqualFold(local.Redact, "on") && best.Redact == "" {
			best.Redact = "on"
		}
	}
	return best, found
}

func loadLocalProjectPolicy(dir string) (ProjectPolicy, bool) {
	cur := dir
	for depth := 0; depth < 16; depth++ {
		p := filepath.Join(cur, LocalProjectFile)
		if b, err := steady.ReadFile(p); err == nil {
			var pol ProjectPolicy
			if json.Unmarshal(b, &pol) == nil {
				pol.Dir = cur
				pol.Model = strings.TrimSpace(pol.Model)
				pol.Redact = strings.ToLower(strings.TrimSpace(pol.Redact))
				if pol.Check() == nil && (pol.Model != "" || pol.SessionCostCap > 0 || pol.Redact != "") {
					return pol, true
				}
			}
			return ProjectPolicy{}, false
		}
		// Stop walking past a git repository boundary.
		if _, err := os.Stat(filepath.Join(cur, ".git")); err == nil {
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
