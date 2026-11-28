package appdir

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// rawEnvReads are the few places that mean the raw value of a folder
// variable, and why. Every other read of one goes through appdir.Getenv or
// appdir.LookupEnv, which ignore a relative path, and on the desktop app
// read the login shell's value too. The key is "file:function", the file
// under the repository root.
var rawEnvReads = map[string]string{
	"internal/settings/settings.go:pathNow": "the raw variables are the key saying whether the environment changed since Path was last built",
}

// TestFolderVarsReadThroughAppdir fails on a read of a folder variable
// (pathVars) with os.Getenv, os.LookupEnv or syscall.Getenv that skips what
// appdir adds: a relative path reads as unset, the desktop app reads the
// login shell's value, and on Windows an agent's variable follows the
// registry. A site that means the raw value goes in rawEnvReads with why;
// an entry that no longer matches a read fails too, so the list cannot rot.
func TestFolderVarsReadThroughAppdir(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	vars := pathVars()

	var files []string
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if name := e.Name(); strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go") {
			files = append(files, filepath.Join(root, name))
		}
	}
	appdir := filepath.Join(root, "internal", "appdir")
	err = filepath.WalkDir(filepath.Join(root, "internal"), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path == appdir {
				// The implementation of the rule: it reads each variable
				// raw and applies rooted itself.
				return filepath.SkipDir
			}
			if strings.HasPrefix(d.Name(), ".") || d.Name() == "node_modules" || d.Name() == "testdata" {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go") {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	seen := map[string]bool{}
	for _, path := range files {
		rel, err := filepath.Rel(root, path)
		if err != nil {
			t.Fatal(err)
		}
		rel = filepath.ToSlash(rel)
		reads, err := folderVarReads(path, vars)
		if err != nil {
			t.Fatalf("%s: %v", rel, err)
		}
		for _, r := range reads {
			key := rel + ":" + r.fn
			if _, ok := rawEnvReads[key]; ok {
				seen[key] = true
				continue
			}
			t.Errorf("%s: %s reads %q directly; use appdir.Getenv or appdir.LookupEnv, which ignore a relative path, or add %q to rawEnvReads with why", rel, r.fn, r.name, key)
		}
	}
	for key, why := range rawEnvReads {
		if !seen[key] {
			t.Errorf("rawEnvReads lists %s, which no longer reads a folder variable directly: remove it (%s)", key, why)
		}
	}
}

type folderRead struct{ name, fn string }

// funcSpan is a function's extent, to name the function holding a call.
type funcSpan struct {
	start, end token.Pos
	name       string
}

// folderVarReads are the reads of a pathVars name by a literal argument in
// the file at path, each with the function it is in.
func folderVarReads(path string, vars map[string]bool) ([]folderRead, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		return nil, err
	}
	var spans []funcSpan
	var reads []folderRead
	ast.Inspect(f, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncDecl:
			spans = append(spans, funcSpan{x.Pos(), x.End(), x.Name.Name})
		case *ast.CallExpr:
			if name, ok := folderVarCall(x, vars); ok {
				reads = append(reads, folderRead{name, enclosingFunc(spans, x.Pos())})
			}
		}
		return true
	})
	return reads, nil
}

// folderVarCall is the folder variable x reads by a literal argument, if
// it is os.Getenv, os.LookupEnv or syscall.Getenv.
func folderVarCall(x *ast.CallExpr, vars map[string]bool) (string, bool) {
	sel, ok := x.Fun.(*ast.SelectorExpr)
	if !ok {
		return "", false
	}
	pkg, ok := sel.X.(*ast.Ident)
	if !ok || (pkg.Name != "os" && pkg.Name != "syscall") {
		return "", false
	}
	if sel.Sel.Name != "Getenv" && sel.Sel.Name != "LookupEnv" {
		return "", false
	}
	if len(x.Args) == 0 {
		return "", false
	}
	lit, ok := x.Args[0].(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	name, err := strconv.Unquote(lit.Value)
	if err != nil {
		return "", false
	}
	if !folderVar(vars, name) {
		return "", false
	}
	return name, true
}

// folderVar says whether name is a folder variable. Names are compared
// without case: Windows reads a variable whatever its case, so AppData is
// APPDATA there.
func folderVar(vars map[string]bool, name string) bool {
	if vars[name] {
		return true
	}
	for v := range vars {
		if strings.EqualFold(v, name) {
			return true
		}
	}
	return false
}

// enclosingFunc is the name of the innermost function of spans holding pos,
// or "<package>" for a read outside every function.
func enclosingFunc(spans []funcSpan, pos token.Pos) string {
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
