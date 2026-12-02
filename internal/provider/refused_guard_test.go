package provider

// Refused is one field holding three encodings (refused.go). This guard
// keeps the single entry: a savedLogin's Refused is read or written only
// in refused.go, so no rule can take another kind's value. It is
// type-checked because another struct in this package has a Refused field
// (copilot_auto.go's AutoPick, the candidate list's own words), which is
// not savedLogin's and is left alone.
//
// The imports are not resolved: every identifier this guard needs is
// declared in this package, and a stand-in package for each import
// (provider_import_standin) leaves those declarations typed. A name the
// stand-in can't type comes back without a type, and is not savedLogin.

import (
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"go/types"
	"path/filepath"
	"strings"
	"testing"
)

const refusedEntryFile = "refused.go"

// provider_import_standin stands in for every imported package, so the
// check reads the types declared here without the module cache or the Go
// command (a test home has neither). Names from an import get no type.
type provider_import_standin struct{}

func (provider_import_standin) Import(path string) (*types.Package, error) {
	name := filepath.Base(path)
	if !token.IsIdentifier(name) {
		name = "pkg"
	}
	return types.NewPackage(path, name), nil
}

func TestSavedLoginRefusedHasOneEntry(t *testing.T) {
	fset := token.NewFileSet()
	names, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	var files []*ast.File
	src := map[*ast.File]string{}
	for _, name := range names {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		if ok, err := build.Default.MatchFile(".", name); err != nil || !ok {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
		src[f] = name
	}
	const path = "github.com/istoo/owl/internal/provider"
	conf := types.Config{
		Importer: provider_import_standin{},
		// Only the declarations this package makes are needed; what an
		// import names is deliberately unknown.
		Error: func(error) {},
	}
	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}}
	pkg, err := conf.Check(path, fset, files, info)
	if err != nil && pkg == nil {
		t.Fatalf("type-checking the package: %v", err)
	}
	if o := pkg.Scope().Lookup("savedLogin"); o == nil {
		t.Fatal("no savedLogin in the package: the guard names a type that moved")
	}

	// savedLoginType says e is a savedLogin, or a pointer to one: the
	// receiver of a field selector, or of a struct literal.
	savedLoginType := func(e ast.Expr) bool {
		tv, ok := info.Types[e]
		if !ok || tv.Type == nil {
			return false
		}
		typ := types.Unalias(tv.Type)
		for {
			p, ok := typ.(*types.Pointer)
			if !ok {
				break
			}
			typ = types.Unalias(p.Elem())
		}
		named, ok := typ.(*types.Named)
		if !ok {
			return false
		}
		o := named.Obj()
		return o.Name() == "savedLogin" && o.Pkg() != nil && o.Pkg().Path() == path
	}

	inEntry := 0 // the entry file's own reads of the field, which prove the type check found them
	for _, f := range files {
		name := src[f]
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.SelectorExpr:
				if n.Sel.Name != "Refused" || !savedLoginType(n.X) {
					return true
				}
				if name == refusedEntryFile {
					inEntry++
					return true
				}
				t.Errorf("%s: savedLogin.Refused read or written outside %s; use its getters and setters",
					fset.Position(n.Pos()), refusedEntryFile)
			case *ast.CompositeLit:
				if name == refusedEntryFile || !savedLoginType(n) {
					return true
				}
				for _, el := range n.Elts {
					kv, ok := el.(*ast.KeyValueExpr)
					if !ok {
						continue
					}
					if id, ok := kv.Key.(*ast.Ident); ok && id.Name == "Refused" {
						t.Errorf("%s: savedLogin.Refused set in a literal outside %s; use its setters",
							fset.Position(kv.Pos()), refusedEntryFile)
					}
				}
			}
			return true
		})
	}
	if inEntry == 0 {
		t.Errorf("%s has no savedLogin.Refused read: the field or the guard's name of it moved", refusedEntryFile)
	}
}
