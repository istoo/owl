package gwaddr

import (
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
)

// TestImportsSettingsOnly keeps this package below everything that could
// import it: it reads Settings, and nothing else of owl's, so every layer
// may use it. layers.txt also holds the direction; this says the rest of
// the package's imports are the standard library.
func TestImportsSettingsOnly(t *testing.T) {
	ents, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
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
			if strings.HasPrefix(p, "github.com/istoo/owl/") && p != "github.com/istoo/owl/internal/settings" {
				t.Errorf("%s imports %s; this package reads Settings alone", name, p)
			}
		}
	}
}
