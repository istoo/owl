package agent

import (
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
)

// TestAgentImportsNoGateway keeps the dependency the layering table allows
// but this package must not have: the agent is a higher tier than the
// gateway, so layers.txt cannot say no, and the web search's selection is
// now in internal/search (batch 82). A file here that imports the gateway
// again would make the whole gateway part of every agent build and every
// CLI command that touches one.
func TestAgentImportsNoGateway(t *testing.T) {
	ents, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	const gateway = "github.com/istoo/owl/internal/gateway"
	fset := token.NewFileSet()
	for _, e := range ents {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range f.Imports {
			if strings.Trim(imp.Path.Value, `"`) == gateway {
				t.Errorf("%s imports the gateway; the web search's selection is in internal/search", name)
			}
		}
	}
}
