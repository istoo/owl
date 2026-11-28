package library

import (
	"testing"

	"github.com/istoo/owl/internal/agent"
)

// Every built-in agent is a target (targetOf) or says on itself
// (agent.Agent.NoLibrary) why the Library gives it nothing. OpenBot was
// added with neither, so it was in no picker of the Library (SSNQT on X):
// TestEveryAgentInLibrary fails a new agent until it gets one.
func TestEveryAgentInLibrary(t *testing.T) {
	sandbox(t)
	for _, a := range agent.All() {
		if a.WSL != "" || a.Plugin != "" {
			continue // a distro's twin and a plugin's agent have their own
		}
		tg := targetOf(a)
		switch {
		case tg == nil && a.NoLibrary == "":
			t.Errorf("%s (%s): no place in the Library; give it a target in targetOf, or set NoLibrary on the agent", a.ID, a.Name)
		case tg != nil && a.NoLibrary != "":
			t.Errorf("%s: says NoLibrary (%q) but has a target", a.ID, a.NoLibrary)
		case tg != nil && tg.Skills == "" && tg.MCP == nil && tg.Instructions == "":
			t.Errorf("%s: a target with nothing in it", a.ID)
		}
	}
}
