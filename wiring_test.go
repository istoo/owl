package main

import (
	"io/fs"
	"path/filepath"
	"strings"
	"testing"

	"github.com/istoo/owl/internal/agent"
	"github.com/istoo/owl/internal/gateway"
	"github.com/istoo/owl/internal/mcpwire"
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
		{"gateway.StandIn", gateway.StandIn != nil},
		{"gateway.SetToGroup", gateway.SetToGroup != nil},
		{"gateway.ClassifierStandIn", gateway.ClassifierStandIn != nil},
		{"gateway.CodexOwnOnly", gateway.CodexOwnOnly != nil},
		{"gateway.CodexSideModel", gateway.CodexSideModel != nil},
		{"gateway.CodexModelNow", gateway.CodexModelNow != nil},
		{"gateway.CodexSideSet", gateway.CodexSideSet != nil},
		{"gateway.CodexDesktopChanged", gateway.CodexDesktopChanged != nil},
		{"agent.CodexDesktopList", agent.CodexDesktopList != nil},
		{"mcpwire.MCPHub", mcpwire.MCPHub != nil},
		{"mcpwire.RunMCP", mcpwire.RunMCP != nil},
		{"mcpwire.SharedLibrary", mcpwire.SharedLibrary != nil},
		{"gateway.SharedAgentModels", gateway.SharedAgentModels != nil},
	} {
		if !c.ok {
			t.Errorf("%s is not wired by the supplying package's init", c.name)
		}
	}
}
