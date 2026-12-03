package search

import (
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
)

// TestImportsKnowledgeOnly keeps this package below its callers: it reads
// providers, the catalog, Settings, whether a provider is a Google sign-in
// (media, which holds that account knowledge) and whether plugins/search
// serves web search (gwtool, tier 0), and nothing else of owl's. It must
// never import the gateway whose requests it answers, nor an agent it names
// the searcher for.
func TestImportsKnowledgeOnly(t *testing.T) {
	ents, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	allowed := map[string]bool{
		"github.com/istoo/owl/internal/catalog":  true,
		"github.com/istoo/owl/internal/gwtool":   true,
		"github.com/istoo/owl/internal/media":    true,
		"github.com/istoo/owl/internal/provider": true,
		"github.com/istoo/owl/internal/settings": true,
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
				t.Errorf("%s imports %s; this package holds the web search's selection alone", name, p)
			}
		}
	}
}
