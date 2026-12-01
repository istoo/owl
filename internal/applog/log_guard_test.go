package applog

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

// logOwners are the functions that may set the standard logger's output,
// keyed "file:function" from the repository root. applog owns it: every
// other surface gets applog.UseLog or applog.Scrubbed, which mask each
// line first. An entry that no longer sets it fails too, so the list
// cannot rot.
var logOwners = map[string]string{
	"internal/applog/applog.go:Start":  "applog opens app.log and sends the logger to it and to a masked stderr",
	"internal/applog/applog.go:Stop":   "applog puts the logger back to stderr for a test's teardown",
	"internal/applog/writer.go:UseLog": "applog sends the logger to a writer that masks each line",
}

// TestLogOutputHasOneWriter fails on non-test code outside applog that
// sets the standard logger's output, makes a logger of its own, or
// imports log/slog. A logger of its own, or slog, would go to its own
// sink unmasked, and the process's log would no longer be the one
// applog masks. The product's other surfaces (the app, `owl serve`, `owl
// web`, the TUI, the background serve) all log through the standard
// logger.
func TestLogOutputHasOneWriter(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}

	check := func(path string, src []byte) {
		rel, err := filepath.Rel(root, path)
		if err != nil {
			t.Fatal(err)
		}
		rel = filepath.ToSlash(rel)
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, src, 0)
		if err != nil {
			t.Errorf("%s: %v", rel, err)
			return
		}

		// what each local name of an import is: log, slog, or an alias
		pkgs := map[string]string{}
		for _, im := range f.Imports {
			p, err := strconv.Unquote(im.Path.Value)
			if err != nil {
				continue
			}
			name := filepath.Base(p)
			if im.Name != nil {
				name = im.Name.Name
			}
			pkgs[name] = p
			if p == "log/slog" {
				t.Errorf("%s imports log/slog: owl's log is the standard logger, which applog masks; use it", rel)
			}
		}

		var spans []funcSpan
		ast.Inspect(f, func(n ast.Node) bool {
			if fd, ok := n.(*ast.FuncDecl); ok {
				spans = append(spans, funcSpan{fd.Pos(), fd.End(), funcName(fd)})
			}
			return true
		})
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			id, ok := sel.X.(*ast.Ident)
			if !ok {
				return true
			}
			switch pkgs[id.Name] {
			case "log":
				if sel.Sel.Name != "SetOutput" && sel.Sel.Name != "New" {
					return true
				}
				fn := enclosing(spans, call.Pos())
				key := rel + ":" + fn
				if _, ok := logOwners[key]; ok {
					seen[key] = true
					return true
				}
				t.Errorf("%s:%s calls log.%s; the standard logger's output is applog's alone (applog.UseLog masks each line), and a logger of its own goes unmasked: %s",
					rel, fn, sel.Sel.Name, fset.Position(call.Pos()).String())
			case "log/slog":
				t.Errorf("%s:%s uses slog; owl's log is the standard logger, which applog masks", rel, enclosing(spans, call.Pos()))
			}
			return true
		})
	}

	// owl's own packages: the root, internal/, build/ and plugins/. The
	// vendored third_party tree answers to its own upstream.
	dirs := []string{root, filepath.Join(root, "internal"), filepath.Join(root, "build"), filepath.Join(root, "plugins")}
	for _, dir := range dirs {
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if dir == root && path != root {
					return filepath.SkipDir // top-level folders are listed above
				}
				switch d.Name() {
				case "node_modules", "testdata", "third_party":
					return filepath.SkipDir
				}
				if strings.HasPrefix(d.Name(), ".") {
					return filepath.SkipDir
				}
				return nil
			}
			name := d.Name()
			if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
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

	var stale []string
	for key := range logOwners {
		if !seen[key] {
			stale = append(stale, key)
		}
	}
	sort.Strings(stale)
	for _, key := range stale {
		t.Errorf("logOwners lists %s, which no longer sets the standard logger's output: remove it (%s)", key, logOwners[key])
	}
}

// funcSpan is a function's extent, to name the function holding a call.
type funcSpan struct {
	start, end token.Pos
	name       string
}

// enclosing is the name of the innermost function of spans holding pos,
// or "<package>" outside every function.
func enclosing(spans []funcSpan, pos token.Pos) string {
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
// one.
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
