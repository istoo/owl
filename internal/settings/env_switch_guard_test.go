package settings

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

// otherHomes are the places outside this package that name one of the
// switches, and why. The key is "file:owner", the file under the
// repository root and the function or package-level var/const holding
// the literal.
var otherHomes = map[string]string{
	"internal/gateway/claude_subscription.go:var claudeEnvVars":   "names the variables owl hands a WSL Claude Code, of which DO_NOT_TRACK is Claude Code's own",
	"internal/gateway/claude_subscription.go:var claudeQuietVars": "names the variables that keep Claude Code from fetching its flags; DO_NOT_TRACK is Claude Code's own",
}

// TestEnvSwitchesHaveOneHome fails on a string literal naming one of
// owl's own privacy switches outside internal/settings: DO_NOT_TRACK,
// OWL_NO_STATS, or a name starting OWL_OTEL_. The two stats switches were
// written out in internal/stats and internal/provider, and the OTel
// variable names in internal/settings and internal/gui, each pair free to
// drift; settings reads the switches and lists the names now, and this
// test keeps a second copy from growing back. A site that means another
// app's variable, or a different question, goes in otherHomes with why;
// one that no longer holds a literal fails too, so the list cannot rot.
func TestEnvSwitchesHaveOneHome(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	check := func(path string) {
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Errorf("%s: %v", path, err)
			return
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			t.Fatal(err)
		}
		rel = filepath.ToSlash(rel)
		spans := ownerSpans(f)
		for _, lit := range switchLits(f) {
			key := rel + ":" + ownerAt(spans, lit.Pos())
			if otherHomes[key] == "" && !strings.HasPrefix(rel, "internal/settings/") {
				t.Errorf("%s:%d: names %s; read owl's switches and OTel names through internal/settings, or add %q to otherHomes with why",
					rel, fset.Position(lit.Pos()).Line, lit.Value, key)
			}
			seen[key] = true
		}
	}

	// owl's entry point, outside internal/, build/ and plugins/
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() && strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go") {
			check(filepath.Join(root, name))
		}
	}
	for _, dir := range []string{"internal", "build", "plugins"} {
		base := filepath.Join(root, dir)
		err := filepath.WalkDir(base, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if strings.HasPrefix(d.Name(), ".") || d.Name() == "node_modules" || d.Name() == "testdata" {
					return filepath.SkipDir
				}
				return nil
			}
			if strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go") {
				check(path)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	var stale []string
	for key, why := range otherHomes {
		if !seen[key] {
			stale = append(stale, key+" ("+why+")")
		}
	}
	sort.Strings(stale)
	for _, key := range stale {
		t.Errorf("otherHomes lists %s, which no longer holds one of the literals: remove it", key)
	}
}

// switchLits are the string literals in f that name one of the switches.
func switchLits(f *ast.File) []*ast.BasicLit {
	var out []*ast.BasicLit
	ast.Inspect(f, func(n ast.Node) bool {
		lit, ok := n.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return true
		}
		s, err := strconv.Unquote(lit.Value)
		if err != nil {
			return true
		}
		if s == "DO_NOT_TRACK" || s == "OWL_NO_STATS" || strings.HasPrefix(s, "OWL_OTEL_") {
			out = append(out, lit)
		}
		return true
	})
	return out
}

// owner is a function or package-level value's extent, to name what holds
// a literal.
type owner struct {
	start, end token.Pos
	name       string
}

// ownerSpans are f's top-level functions and var/const declarations.
func ownerSpans(f *ast.File) []owner {
	var out []owner
	for _, d := range f.Decls {
		switch x := d.(type) {
		case *ast.FuncDecl:
			if x.Body != nil {
				out = append(out, owner{x.Pos(), x.End(), funcName(x)})
			}
		case *ast.GenDecl:
			for _, spec := range x.Specs {
				vs, ok := spec.(*ast.ValueSpec)
				if !ok || len(vs.Names) == 0 {
					continue
				}
				kind := "var"
				if x.Tok == token.CONST {
					kind = "const"
				}
				out = append(out, owner{vs.Pos(), vs.End(), kind + " " + vs.Names[0].Name})
			}
		}
	}
	return out
}

// ownerAt is the innermost owner holding pos, or "<package>" for a
// literal outside every declaration.
func ownerAt(spans []owner, pos token.Pos) string {
	name := "<package>"
	var size token.Pos
	for _, s := range spans {
		if s.start <= pos && pos < s.end {
			if n := s.end - s.start; size == 0 || n < size {
				size, name = n, s.name
			}
		}
	}
	return name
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
