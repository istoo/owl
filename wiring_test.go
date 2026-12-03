package main

import (
	"io/fs"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/istoo/owl/internal/agent"
	"github.com/istoo/owl/internal/claudecode"
	"github.com/istoo/owl/internal/codexcat"
	"github.com/istoo/owl/internal/gwaddr"
	"github.com/istoo/owl/internal/mcpwire"
	"github.com/istoo/owl/internal/provider"
	"github.com/istoo/owl/internal/search"
	"github.com/istoo/owl/internal/testenv"
)

// TestWiringIsInInitOrListed holds a lower package's hook to the one way
// it is wired: the package that supplies the implementation registers it
// in its init (agent's init for the gateway's stand-in model, library's
// for the MCP hub). The few sites outside init are in testenv.wiringAllowed
// with why — the version build flag, a command's arguments, S3's config,
// the ordered serving list — and a listed site that is gone fails too.
// Each package that runs its tests through testenv checks its own files
// as well (testenv.wiringHere).
func TestWiringIsInInitOrListed(t *testing.T) {
	seen := map[string]bool{}
	var bad []string
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != "." && (strings.HasPrefix(d.Name(), ".") || d.Name() == "testdata" || d.Name() == "node_modules" || d.Name() == "site" || d.Name() == "third_party") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		for _, s := range testenv.CrossPackageWiring(".", path) {
			seen[s.File+" "+s.Var] = true
			if _, ok := testenv.WiringAllowed(s); !ok {
				bad = append(bad, s.String()+" is set outside init and is not listed in testenv.wiringAllowed")
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for key := range testenv.ListedWiring() {
		if !seen[key] {
			bad = append(bad, "listed but absent: "+key)
		}
	}
	for _, b := range bad {
		t.Error(b)
	}
}

// TestLowerPackageHooksAreWired holds the chosen way to its effect: the
// package that supplies an implementation registers the hook in its init,
// so the one binary that runs every command (and the app in it) has them
// before any command does anything. The CLI's explicit wiring in run()
// comes after commands that return early (owl statusline, owl mcp …), which
// is why a pure implementation's hook is not left to it.
func TestLowerPackageHooksAreWired(t *testing.T) {
	for _, c := range []struct {
		name string
		ok   bool
	}{
		{"provider.StandIn", provider.StandIn != nil},
		{"provider.SetToGroup", provider.SetToGroup != nil},
		{"provider.ClassifierStandIn", provider.ClassifierStandIn != nil},
		{"provider.CodexOwnOnly", provider.CodexOwnOnly != nil},
		{"provider.CodexSideModel", provider.CodexSideModel != nil},
		{"provider.CodexModelNow", provider.CodexModelNow != nil},
		{"provider.CodexSideSet", provider.CodexSideSet != nil},
		{"codexcat.CodexDesktopChanged", codexcat.CodexDesktopChanged != nil},
		{"codexcat.CodexDesktopCatalog", codexcat.CodexDesktopCatalog != nil},
		{"agent.CodexDesktopList", agent.CodexDesktopList != nil},
		{"claudecode.LetGoIdleClaudeCode", claudecode.LetGoIdleClaudeCode != nil},
		{"gwaddr.LANURLs", gwaddr.LANURLs != nil},
		{"mcpwire.MCPHub", mcpwire.MCPHub != nil},
		{"mcpwire.RunMCP", mcpwire.RunMCP != nil},
		{"mcpwire.SharedLibrary", mcpwire.SharedLibrary != nil},
		{"provider.SharedAgentModels", provider.SharedAgentModels != nil},
		{"search.Spent", search.Spent != nil},
	} {
		if !c.ok {
			t.Errorf("%s is not wired by the supplying package's init", c.name)
		}
	}
}

// TestProviderHooksAreTheAgentsFunctions holds each hook the agent
// supplies to the one implementation: a request reads provider.StandIn,
// and it is agent.StandIn, not a copy that can drift from it.
func TestProviderHooksAreTheAgentsFunctions(t *testing.T) {
	for _, c := range []struct {
		name string
		hook any
		fn   any
	}{
		{"provider.StandIn", provider.StandIn, agent.StandIn},
		{"provider.SetToGroup", provider.SetToGroup, agent.SetToGroup},
		{"provider.ClassifierStandIn", provider.ClassifierStandIn, agent.ClassifierStandIn},
		{"provider.CodexOwnOnly", provider.CodexOwnOnly, agent.CodexOwnOnly},
		{"provider.CodexModelNow", provider.CodexModelNow, agent.CodexModelNow},
		{"provider.CodexSideModel", provider.CodexSideModel, agent.CodexSideModel},
		{"provider.CodexSideSet", provider.CodexSideSet, agent.CodexSideSet},
	} {
		if c.hook == nil {
			t.Errorf("%s is not set by the agent's init", c.name)
			continue
		}
		if reflect.ValueOf(c.hook).Pointer() != reflect.ValueOf(c.fn).Pointer() {
			t.Errorf("%s is not agent's function", c.name)
		}
	}
}
