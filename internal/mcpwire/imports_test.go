package mcpwire

import (
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
)

// TestImportsContractOnly keeps this package below its callers: it reads
// the plugin runtime's tool type for the two plugin-tool hooks, and
// nothing of owl's beyond the lazy regexp the tool prefix trims with. It
// must never import the gateway or the library it is the contract
// between; layers.txt holds the direction, and this says the rest.
func TestImportsContractOnly(t *testing.T) {
	ents, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	allowed := map[string]bool{
		"github.com/istoo/owl/internal/lazyre": true,
		"github.com/istoo/owl/internal/plugin": true,
	}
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
			p := strings.Trim(imp.Path.Value, `"`)
			if strings.HasPrefix(p, "github.com/istoo/owl/") && !allowed[p] {
				t.Errorf("%s imports %s; this package holds the contract alone", name, p)
			}
		}
	}
}
