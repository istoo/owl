package gateway

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
)

// TestGatewayExportsNoContractNames keeps the address, token, version and
// path contract in internal/gwaddr. A name added back here, even as a
// forwarding alias, would let callers keep importing the whole gateway
// for it (ADR 0003: no old and new side by side).
func TestGatewayExportsNoContractNames(t *testing.T) {
	moved := map[string]bool{
		"DefaultAddr": true, "Token": true, "TokenFor": true, "Version": true,
		"Addr": true, "SavedURL": true, "URL": true, "Port": true,
		"CodexPath": true, "AgentPath": true, "AgentURL": true,
	}
	ents, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	fset := token.NewFileSet()
	for _, e := range ents {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch d := n.(type) {
			case *ast.FuncDecl:
				if d.Recv == nil {
					if moved[d.Name.Name] {
						found = append(found, name+": func "+d.Name.Name)
					}
					return false
				}
			case *ast.GenDecl:
				for _, s := range d.Specs {
					switch s := s.(type) {
					case *ast.ValueSpec:
						for _, id := range s.Names {
							if moved[id.Name] {
								found = append(found, name+": "+id.Name)
							}
						}
					case *ast.TypeSpec:
						if moved[s.Name.Name] {
							found = append(found, name+": type "+s.Name.Name)
						}
					}
				}
				return false
			}
			return true
		})
	}
	if len(found) > 0 {
		t.Errorf("gateway exports the moved contract again: %s\ncallers use internal/gwaddr", strings.Join(found, ", "))
	}
}
