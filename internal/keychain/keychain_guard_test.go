package keychain

// The guard for P60/P58: owl reaches macOS' keychain through this package
// only. A `security` run elsewhere, or a keychain verb spelled on its
// own, would be a second implementation that may put a secret in the
// process arguments (another local user's ps sees them). internal/
// claudetui/waiting.go recognizes the verb in another process's argv and
// runs nothing; it is listed below with that reason.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// keychainRunsKept names a run or a verb outside this package that is
// allowed, and why. A key no longer found fails the test, so an exception
// can't outlive what it excused.
var keychainRunsKept = map[string]string{
	"internal/claudetui/waiting.go:keychainRead": "recognizes `security find-generic-password` in another process's argv to say what a stuck Claude Code waits on; it runs no security",
}

var keychainVerbs = map[string]bool{
	"find-generic-password":    true,
	"add-generic-password":     true,
	"delete-generic-password":  true,
	"find-internet-password":   true,
	"add-internet-password":    true,
	"delete-internet-password": true,
}

func TestKeychainRunsOnlyInItsPackage(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	base := filepath.Join(root, "internal")
	seen := map[string]bool{}
	err = filepath.WalkDir(base, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != base && (strings.HasPrefix(d.Name(), ".") || d.Name() == "testdata") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if strings.HasPrefix(rel, "internal/keychain/") {
			return nil
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		for _, decl := range f.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if d.Body != nil {
					inspect(t, fset, rel, d.Name.Name, d.Body, seen)
				}
			case *ast.GenDecl:
				inspect(t, fset, rel, "(package)", d, seen)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var stale []string
	for key := range keychainRunsKept {
		if !seen[key] {
			stale = append(stale, key)
		}
	}
	sort.Strings(stale)
	for _, key := range stale {
		t.Errorf("keychainRunsKept[%q] = %q: no such run any more", key, keychainRunsKept[key])
	}
}

func inspect(t *testing.T, fset *token.FileSet, rel, fn string, node ast.Node, seen map[string]bool) {
	t.Helper()
	ast.Inspect(node, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.BasicLit:
			if n.Kind != token.STRING {
				return true
			}
			s, err := strconv.Unquote(n.Value)
			if err != nil || !keychainVerbs[s] {
				return true
			}
			flag(t, fset, rel, fn, n.Pos(), seen, "names "+s)
		case *ast.CallExpr:
			if runsSecurity(n) {
				flag(t, fset, rel, fn, n.Pos(), seen, "runs security")
			}
		}
		return true
	})
}

func flag(t *testing.T, fset *token.FileSet, rel, fn string, pos token.Pos, seen map[string]bool, what string) {
	t.Helper()
	key := rel + ":" + fn
	seen[key] = true
	if keychainRunsKept[key] == "" {
		t.Errorf("%s:%d: %s %s; use internal/keychain, or add it to keychainRunsKept with why",
			rel, fset.Position(pos).Line, fn, what)
	}
}

// runsSecurity says whether call is proc.Command/CommandContext or
// exec.Command/CommandContext with `security` as its program.
func runsSecurity(call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || (sel.Sel.Name != "Command" && sel.Sel.Name != "CommandContext") {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	if !ok || (pkg.Name != "proc" && pkg.Name != "exec") {
		return false
	}
	if len(call.Args) == 0 {
		return false
	}
	lit, ok := call.Args[0].(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return false
	}
	s, err := strconv.Unquote(lit.Value)
	return err == nil && filepath.Base(s) == "security"
}
