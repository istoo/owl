package retryafter

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// handParsed are the functions that still mention the Retry-After header
// and parse a number or time in the same body, but parse something else
// there (a Unix reset stamp), keyed "package.function". The Retry-After
// value itself is read through Parse. Each entry says which other field
// the parse is for; one that no longer does is stale.
var handParsed = map[string]string{
	"internal/gateway.retryAfter":      "also parses the ratelimit reset headers' Unix seconds and durations; its Retry-After value goes through retryafter.Parse",
	"internal/davsync.githubError":     "parses X-RateLimit-Reset as Unix seconds when Retry-After gave it no wait",
	"internal/ghtoken.LimitedBy":       "parses X-RateLimit-Reset as Unix seconds, which it prefers over Retry-After",
	"internal/provider.copilotToSHeld": "parses X-Ratelimit-Reset as Unix seconds when Retry-After is absent and none remain; its Retry-After value goes through retryafter.Parse",
}

// TestRetryAfterHasOneParser fails on a function that both names the
// Retry-After header as a string literal and converts a number or time in
// the same body. RFC 9110's Retry-After is delta-seconds or an HTTP-date,
// and six hand-written readings of it disagreed on what each accepted;
// one package, retryafter, reads it now. A function here that parses a
// different field beside the header goes in handParsed with why.
//
// The guard lives with the package it protects rather than in steady's
// atomic-write guard: it is this package's invariant that every reader of
// the header goes through Parse, and an entry here names the caller that
// still looks like a second reader.
func TestRetryAfterHasOneParser(t *testing.T) {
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
			var names, parses bool
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.BasicLit:
					if n.Kind == token.STRING {
						if s, err := strconv.Unquote(n.Value); err == nil && s == "Retry-After" {
							names = true
						}
					}
				case *ast.CallExpr:
					sel, ok := n.Fun.(*ast.SelectorExpr)
					if !ok {
						return true
					}
					x, ok := sel.X.(*ast.Ident)
					if !ok {
						return true
					}
					switch x.Name + "." + sel.Sel.Name {
					case "strconv.Atoi", "strconv.ParseInt", "strconv.ParseFloat", "http.ParseTime":
						parses = true
					}
				}
				return true
			})
			if !names || !parses {
				continue
			}
			key := pkg + "." + funcName(fd)
			seen[key] = true
			if handParsed[key] == "" {
				t.Errorf("%s:%d: %s names Retry-After and parses a number or time in the same body; read the header through retryafter.Parse, or add it to handParsed with the reason it parses another field",
					filepath.ToSlash(rel), fset.Position(fd.Pos()).Line, funcName(fd))
			}
		}
	}

	internal := filepath.Join(root, "internal")
	err = filepath.WalkDir(internal, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != internal && (strings.HasPrefix(d.Name(), ".") || d.Name() == "node_modules") {
				return filepath.SkipDir
			}
			if filepath.ToSlash(path) == filepath.ToSlash(filepath.Join(internal, "retryafter")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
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

	// the root package: owl's entry point, outside internal/
	es, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range es {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		check(filepath.Join(root, name), b)
	}

	var stale []string
	for key := range handParsed {
		if !seen[key] {
			stale = append(stale, key)
		}
	}
	sort.Strings(stale)
	for _, key := range stale {
		t.Errorf("handParsed entry %s is stale: no function there names Retry-After and parses a number or time; remove the entry", key)
	}
}

// funcName is the function's name, with its receiver's type when it has
// one, so a method and a function of the same name stay apart.
func funcName(fd *ast.FuncDecl) string {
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
