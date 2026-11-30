package pidexists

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

// kept are the functions that still ask the system whether a process
// exists without going through Exists, keyed "path:function" so the Unix
// and Windows files of one function stay apart. Each is a different
// question from "is there a process with this pid": one that no longer
// does that is stale.
var kept = map[string]string{
	"internal/update/proc_unix.go:alive": "treats EPERM as gone, because it waits for owl's own old process: a pid a different user has taken over means its process has ended. It also reads its parent as present even after the process table lets the pid go.",
}

// TestProcessExistenceHasOneCheck fails on a function in non-test code
// that asks the system whether a process exists on its own: kill(pid, 0)
// through syscall or x/sys/unix, or WaitForSingleObject(h, 0) on a
// Windows handle. Four packages wrote this check four times; they all go
// through Exists now. A function that asks a different question goes in
// kept with why.
func TestProcessExistenceHasOneCheck(t *testing.T) {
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
		rel = filepath.ToSlash(rel)
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			if !asksExistence(fd.Body) {
				continue
			}
			key := rel + ":" + funcName(fd)
			seen[key] = true
			if kept[key] == "" {
				t.Errorf("%s:%d: %s asks the system whether a process exists; use pidexists.Exists, or add it to kept with the reason it asks a different question",
					rel, fset.Position(fd.Pos()).Line, funcName(fd))
			}
		}
	}

	for _, dir := range []string{"internal", "build", "plugins"} {
		base := filepath.Join(root, dir)
		err = filepath.WalkDir(base, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if path != base && (strings.HasPrefix(d.Name(), ".") || d.Name() == "node_modules") {
					return filepath.SkipDir
				}
				if filepath.ToSlash(path) == filepath.ToSlash(filepath.Join(root, "internal", "pidexists")) {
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
	for key := range kept {
		if !seen[key] {
			stale = append(stale, key)
		}
	}
	sort.Strings(stale)
	for _, key := range stale {
		t.Errorf("kept entry %s is stale: no function there asks the system whether a process exists; remove the entry", key)
	}
}

// asksExistence is whether body contains kill(pid, 0) through syscall or
// x/sys/unix, or WaitForSingleObject(h, 0).
func asksExistence(body *ast.BlockStmt) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || len(call.Args) < 2 {
			return true
		}
		switch sel.Sel.Name {
		case "Kill":
			id, ok := sel.X.(*ast.Ident)
			if ok && (id.Name == "syscall" || id.Name == "unix") && isZero(call.Args[1]) {
				found = true
				return false
			}
		case "WaitForSingleObject":
			if isZero(call.Args[1]) {
				found = true
				return false
			}
		}
		return true
	})
	return found
}

// isZero is whether e is an integer literal of 0, written any way Go
// allows (0, 0x0, 0_0).
func isZero(e ast.Expr) bool {
	for {
		p, ok := e.(*ast.ParenExpr)
		if !ok {
			break
		}
		e = p.X
	}
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.INT {
		return false
	}
	n, err := strconv.ParseInt(lit.Value, 0, 64)
	return err == nil && n == 0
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
