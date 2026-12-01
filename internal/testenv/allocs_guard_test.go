package testenv

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// directAllocs are the test files that still call testing.AllocsPerRun
// itself, keyed by file, and why. Elsewhere a run's allocations are read
// through Allocs: AllocsPerRun counts every goroutine's, so a stray one an
// earlier test left running reads as f's own (TestCCUsageReadInPlace read 4
// for a decode that makes 1 in a full macOS CI run). An entry that no
// longer calls it fails too, so the list cannot rot.
var directAllocs = map[string]string{
	"internal/testenv/allocs_test.go": "the helper's own test contrasts raw AllocsPerRun with Allocs: the stray goroutine must show in one and not the other",
}

// TestAllocsThroughTestenv fails on a package's test that calls
// testing.AllocsPerRun. What it counts is the whole process's allocations:
// another goroutine a test left finishing (a server's conn, a sweep, a
// timer's closure) adds its own to f's, which is why a full CI run read 4
// for a decode that makes 1. testenv.Allocs keeps the lowest of a few
// rounds, so f's own allocations are what a bound sees. A file that must
// count the process's total goes in directAllocs with why.
func TestAllocsThroughTestenv(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path == root {
				return nil
			}
			name := d.Name()
			if name == ".git" || name == "node_modules" || name == "testdata" || name == "vendor" ||
				strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
				return fs.SkipDir
			}
			// a nested go.mod starts another module, whose code owl does
			// not keep
			if _, err := os.Stat(filepath.Join(path, "go.mod")); err == nil {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			t.Fatal(err)
		}
		rel = filepath.ToSlash(rel)
		raw, err := callsRawAllocs(path)
		if err != nil {
			t.Errorf("%s: %v", rel, err)
			return nil
		}
		if !raw {
			return nil
		}
		seen[rel] = true
		if directAllocs[rel] == "" {
			t.Errorf("%s calls testing.AllocsPerRun; use testenv.Allocs, which leaves out another goroutine's allocations, or add the file to directAllocs with why", rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for rel, why := range directAllocs {
		if !seen[rel] {
			t.Errorf("directAllocs lists %s, which no longer calls testing.AllocsPerRun: remove it (%s)", rel, why)
		}
	}
}

// callsRawAllocs says whether the file at path calls testing.AllocsPerRun.
func callsRawAllocs(path string) (bool, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		return false, err
	}
	found := false
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "AllocsPerRun" {
			return true
		}
		if id, ok := sel.X.(*ast.Ident); ok && id.Name == "testing" {
			found = true
		}
		return !found
	})
	return found, nil
}
