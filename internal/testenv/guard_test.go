package testenv

import (
	"fmt"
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

// notThroughTestenv names a package with tests that may stay without
// testenv's home and per-package checks, and why. Keep it empty when every
// package is covered: an entry is a hole the checks don't see.
var notThroughTestenv = map[string]string{}

// testenvEntryPoints are the testenv calls that run a package's tests in a
// home of their own (or, for CheckHere, at least the per-package checks).
var testenvEntryPoints = map[string]bool{
	"Main": true, "Run": true, "RunIn": true, "CheckHere": true,
}

// TestEveryTestedPackageGoesThroughTestenv holds every package with a test
// file to a TestMain that calls one of testenv's entry points: otherwise
// its tests read and write the real home, and the per-package checks
// (eagerHere, docsIndexHere, layersHere) never run for it. The walk is the
// one Go uses: directories named testdata, vendor or starting with . or _
// are not packages, and a nested go.mod starts another module.
//
// A TestMain is read, not grepped: a comment that names testenv.Run, or a
// call to something else named Run, is not enough.
func TestEveryTestedPackageGoesThroughTestenv(t *testing.T) {
	root, module, ok := findModule(mustGetwd(t))
	if !ok || module != owlModule {
		t.Fatalf("this test must run inside %s", owlModule)
	}
	seen := map[string]bool{}
	var missing []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			return nil
		}
		if p != root {
			name := d.Name()
			if name == "testdata" || name == "vendor" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
				return fs.SkipDir
			}
			if _, err := os.Stat(filepath.Join(p, "go.mod")); err == nil {
				return fs.SkipDir
			}
		}
		files, err := testFiles(p)
		if err != nil {
			return err
		}
		if len(files) == 0 {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		seen[rel] = true
		if _, exempt := notThroughTestenv[rel]; exempt {
			return nil
		}
		calls, err := hasTestenvTestMain(files, rel == "internal/testenv")
		if err != nil {
			return err
		}
		if !calls {
			missing = append(missing, rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(missing)
	var problems []string
	for _, pkg := range missing {
		problems = append(problems, fmt.Sprintf("%s has tests but no TestMain calling testenv.Main, Run, RunIn or CheckHere: its tests would use the real home, and its per-package checks never run", pkg))
	}
	for rel, why := range notThroughTestenv {
		switch {
		case !seen[rel]:
			problems = append(problems, fmt.Sprintf("%s is exempt (%s) but is not a package with tests: drop it", rel, why))
		default:
			files, err := testFiles(filepath.Join(root, filepath.FromSlash(rel)))
			if err != nil {
				t.Fatal(err)
			}
			calls, err := hasTestenvTestMain(files, rel == "internal/testenv")
			if err != nil {
				t.Fatal(err)
			}
			if calls {
				problems = append(problems, fmt.Sprintf("%s needs no exemption (%s): it calls testenv; drop it", rel, why))
			}
		}
	}
	if len(problems) > 0 {
		sort.Strings(problems)
		t.Fatalf("every package with tests runs through internal/testenv:\n\t%s", strings.Join(problems, "\n\t"))
	}
}

// mustGetwd is os.Getwd for the test: go test runs a package's tests in its
// own folder, and without one there is nothing to check.
func mustGetwd(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// testFiles lists dir's *_test.go files.
func testFiles(dir string) ([]string, error) {
	es, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range es {
		if !e.IsDir() && strings.HasSuffix(e.Name(), "_test.go") {
			out = append(out, filepath.Join(dir, e.Name()))
		}
	}
	sort.Strings(out)
	return out, nil
}

// hasTestenvTestMain says whether one of files declares TestMain and calls
// testenv's entry points inside it. A package that is internal/testenv
// calls them unqualified, as it can't import itself.
func hasTestenvTestMain(files []string, inTestenv bool) (bool, error) {
	fset := token.NewFileSet()
	for _, path := range files {
		f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return false, err
		}
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Recv != nil || fd.Name.Name != "TestMain" || fd.Body == nil {
				continue
			}
			if callsTestenv(fd.Body, inTestenv) {
				return true, nil
			}
		}
	}
	return false, nil
}

// callsTestenv says whether body calls testenv.Main, Run, RunIn or
// CheckHere; inTestenv also accepts them unqualified, for that package's
// own TestMain.
func callsTestenv(body *ast.BlockStmt, inTestenv bool) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		switch fn := call.Fun.(type) {
		case *ast.SelectorExpr:
			if id, ok := fn.X.(*ast.Ident); ok && id.Name == "testenv" && testenvEntryPoints[fn.Sel.Name] {
				found = true
			}
		case *ast.Ident:
			if inTestenv && testenvEntryPoints[fn.Name] {
				found = true
			}
		}
		return !found
	})
	return found
}
