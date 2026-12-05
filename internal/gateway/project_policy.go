package gateway

import (
	"context"
	"net/http"
	"strings"

	"github.com/istoo/owl/internal/provider"
	"github.com/istoo/owl/internal/settings"
)

// ProjectHeader names the local project or git worktree directory a request
// originated from, allowing owl to automatically apply project-scoped routing,
// session cost caps, and redaction overrides.
const (
	ProjectHeader       = "X-Owl-Project"
	LegacyProjectHeader = "X-Magpie-Project"
)

type projectPolicyKey struct{}

// projectDirOf extracts the project directory declared on r, if any.
// Only honored for local requests so remote callers cannot probe local paths.
func projectDirOf(r *http.Request) string {
	if r == nil || !local(r) {
		return ""
	}
	for _, h := range []string{ProjectHeader, LegacyProjectHeader} {
		if v := strings.TrimSpace(r.Header.Get(h)); v != "" {
			return v
		}
	}
	return ""
}

// applyProjectPolicy resolves the project/worktree policy for r (if any),
// attaches it to r's context, optionally rewrites the requested model, and
// returns the effective session cost cap (combining global and project caps).
func applyProjectPolicy(r *http.Request, from provider.Protocol, body []byte) (*http.Request, []byte, float64) {
	s := settings.Shared()
	capUSD := s.SessionCostCap
	dir := projectDirOf(r)
	if dir == "" {
		return r, body, capUSD
	}
	pol, ok := s.ProjectPolicyFor(dir)
	if !ok {
		return r, body, capUSD
	}
	r = r.WithContext(context.WithValue(r.Context(), projectPolicyKey{}, pol))
	if pol.SessionCostCap > 0 && (capUSD <= 0 || pol.SessionCostCap < capUSD) {
		capUSD = pol.SessionCostCap
	}
	if pol.Model != "" && from != provider.Gemini {
		body = rewriteModel(body, pol.Model)
	}
	return r, body, capUSD
}

func projectPolicyOf(ctx context.Context) (settings.ProjectPolicy, bool) {
	pol, ok := ctx.Value(projectPolicyKey{}).(settings.ProjectPolicy)
	return pol, ok
}
