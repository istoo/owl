package provider

// P60's guard: provider and agent non-test code reaches macOS' keychain
// through internal/provider/keychain.go only. A `security` run elsewhere,
// or a keychain verb spelled on its own, would be a second implementation
// that may put a secret in the process arguments (another local user's ps
// sees them).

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

// keychainRunsKept names a run outside keychain.go that is allowed, and
// why. A key no longer found fails the test, so an exception can't
// outlive what it excused.
var keychainRunsKept = map[string]string{}

var keychainVerbs = map[string]bool{
	"find-generic-password":   true,
	"add-generic-password":    true,
	"delete-generic-password": true,
}

func TestKeychainRunsOnlyInItsFile(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	allowed := filepath.ToSlash(filepath.Join("internal", "provider", "keychain.go"))
	seen := map[string]bool{}
	for _, dir := range []string{"provider", "agent"} {
		base := filepath.Join(root, "internal", dir)
		err := filepath.WalkDir(base, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if path != base && strings.HasPrefix(d.Name(), ".") {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			rel = filepath.ToSlash(rel)
			if rel == allowed {
				return nil
			}
			fset := token.NewFileSet()
			f, err := parser.ParseFile(fset, path, src, 0)
			if err != nil {
				return err
			}
			for _, d := range f.Decls {
				fn, ok := d.(*ast.FuncDecl)
				if !ok || fn.Body == nil {
					continue
				}
				ast.Inspect(fn.Body, func(n ast.Node) bool {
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
						if !runsSecurity(n) {
							return true
						}
						flag(t, fset, rel, fn, n.Pos(), seen, "runs security")
					}
					return true
				})
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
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

func flag(t *testing.T, fset *token.FileSet, rel string, fn *ast.FuncDecl, pos token.Pos, seen map[string]bool, what string) {
	t.Helper()
	key := rel + ":" + fn.Name.Name
	seen[key] = true
	if keychainRunsKept[key] == "" {
		t.Errorf("%s:%d: %s %s; use keychainFind, keychainPut or keychainDelete, or add it to keychainRunsKept with why",
			rel, fset.Position(pos).Line, fn.Name.Name, what)
	}
}

// runsSecurity says whether call is proc.Command/CommandContext or
// exec.Command/CommandContext with "security" as its first argument.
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
	return err == nil && s == "security"
}
