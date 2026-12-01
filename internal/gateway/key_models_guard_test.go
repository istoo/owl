package gateway

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// keyRefFiltered are the functions outside key_models.go that still call
// modelAllowed: each keeps a list, a card or a count to what a held key
// may be shown or told, rather than refusing a request, so keyRefuses — a
// refusal — is not its shape. An entry whose function no longer calls it
// is stale.
var keyRefFiltered = map[string]string{
	"internal/gateway.drawerObjects":     "filters the image models a held key is shown, one entry at a time",
	"internal/gateway.videomakerObjects": "filters the video models a held key is shown, one entry at a time",
	"internal/gateway.newQuotaScope":     "counts whether a held key may use every model of a provider, for the quotas it may be told",
	"internal/gateway.videoModelHeld":    "answers whether a video the key asks after by id was made by a model it may use, where the model may be unknown",
}

// TestKeyModelCheckHasOneOwner fails on a non-test call to modelAllowed or
// groupGiven outside key_models.go: a route that refuses a request asks
// keyRefuses, which judges a routing group by groupGiven and a model by
// modelAllowed. Before, the same check was written three ways (group and
// model, model alone, and the advisor's keyAllows), and a route written
// the wrong way let a held key reach a model it wasn't given (#882's
// class). The list-filter and quota uses that need modelAllowed alone are
// listed in keyRefFiltered with why.
func TestKeyModelCheckHasOneOwner(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	check := func(path string, src []byte) {
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, src, 0)
		if err != nil {
			t.Errorf("%s: %v", path, err)
			return
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			t.Fatal(err)
		}
		pkg := filepath.ToSlash(filepath.Dir(rel))
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			var calls []token.Pos
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				id, ok := call.Fun.(*ast.Ident)
				if !ok {
					return true
				}
				if id.Name == "modelAllowed" || id.Name == "groupGiven" {
					calls = append(calls, call.Pos())
				}
				return true
			})
			if len(calls) == 0 {
				continue
			}
			key := pkg + "." + modelCheckFuncName(fd)
			seen[key] = true
			if keyRefFiltered[key] == "" {
				t.Errorf("%s:%d: %s calls modelAllowed or groupGiven; a refusal asks keyRefuses, or add it to keyRefFiltered with the reason it keeps a list or a count instead",
					filepath.ToSlash(rel), fset.Position(calls[0]).Line, modelCheckFuncName(fd))
			}
		}
	}

	dir := filepath.Join(root, "internal", "gateway")
	err = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != dir && (strings.HasPrefix(d.Name(), ".") || d.Name() == "node_modules" || d.Name() == "testdata") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") || filepath.Base(path) == "key_models.go" {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		check(path, b)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	var stale []string
	for key := range keyRefFiltered {
		if !seen[key] {
			stale = append(stale, key)
		}
	}
	sort.Strings(stale)
	for _, key := range stale {
		t.Errorf("keyRefFiltered entry %s is stale: its function no longer calls modelAllowed; remove the entry", key)
	}
}

// modelCheckFuncName is the function's name, with its receiver's type when
// it has one, so a method and a function of the same name stay apart.
func modelCheckFuncName(fd *ast.FuncDecl) string {
	if fd.Recv == nil || len(fd.Recv.List) == 0 {
		return fd.Name.Name
	}
	typ := fd.Recv.List[0].Type
	if star, ok := typ.(*ast.StarExpr); ok {
		typ = star.X
	}
	if id, ok := typ.(*ast.Ident); ok {
		return id.Name + "." + fd.Name.Name
	}
	return fd.Name.Name
}
