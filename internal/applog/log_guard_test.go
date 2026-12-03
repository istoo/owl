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
	"internal/applog/applog.go:start":    "applog opens the app's or serve's log and sends the logger to it and to a masked stderr",
	"internal/applog/applog.go:Stop":     "applog puts the logger back to stderr for a test's teardown",
	"internal/applog/writer.go:UseLog":   "applog sends the logger to a writer that masks each line",
	"internal/testenv/log.go:CaptureLog": "tests capture the logger in a buffer and put it back when the test ends; it is not a surface a user reads",
}

// testLogOutputAllowed names a _test.go file that may set the standard
// logger's output itself, with why, keyed from the repository root. Every
// other test captures it with testenv.CaptureLog, which puts the output
// and its flags back when the test ends. An entry with no live call fails
// too, so the list cannot rot.
var testLogOutputAllowed = map[string]string{
	"internal/gui/quiet_restart_windows_test.go": "restartDrawNew runs as the restarted app in the test binary's child, where there is no *testing.T to clean up; it keeps the log for its own checks and the child exits with it",
}

// TestTestsCaptureLogThroughTestenv fails on a _test.go file that calls
// log.SetOutput: the package's log output is one process-wide value, and a
// test that sets it without testenv.CaptureLog leaves it for the next test
// (or the next goroutine) to write into.
func TestTestsCaptureLogThroughTestenv(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	dirs := []string{root, filepath.Join(root, "internal"), filepath.Join(root, "build"), filepath.Join(root, "plugins")}
	for _, dir := range dirs {
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if dir == root && path != root {
					return filepath.SkipDir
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
			if !strings.HasSuffix(d.Name(), "_test.go") {
				return nil
			}
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				t.Fatal(err)
			}
			rel = filepath.ToSlash(rel)
			fset := token.NewFileSet()
			f, err := parser.ParseFile(fset, path, b, 0)
			if err != nil {
				t.Errorf("%s: %v", rel, err)
				return nil
			}
			logs := map[string]bool{}
			for _, im := range f.Imports {
				p, err := strconv.Unquote(im.Path.Value)
				if err != nil {
					continue
				}
				name := filepath.Base(p)
				if im.Name != nil {
					name = im.Name.Name
				}
				if p == "log" {
					logs[name] = true
				}
			}
			ast.Inspect(f, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok || sel.Sel.Name != "SetOutput" {
					return true
				}
				id, ok := sel.X.(*ast.Ident)
				if !ok || !logs[id.Name] {
					return true
				}
				if _, ok := testLogOutputAllowed[rel]; ok {
					seen[rel] = true
					return true
				}
				pos := fset.Position(call.Pos())
				t.Errorf("%s:%d:%d sets the standard logger's output; use testenv.CaptureLog, which puts it back when the test ends", rel, pos.Line, pos.Column)
				return true
			})
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	var stale []string
	for file := range testLogOutputAllowed {
		if !seen[file] {
			stale = append(stale, file)
		}
	}
	sort.Strings(stale)
	for _, file := range stale {
		t.Errorf("testLogOutputAllowed lists %s, which no longer sets the logger's output: remove it (%s)", file, testLogOutputAllowed[file])
	}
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

// logAccountAllowed names the functions whose log lines may print an
// account as it is, keyed "file:function" from the repository root, with
// why. An entry that no longer prints one fails, so the list cannot rot.
// The list is empty: every account in a log line goes through
// redact.LogAccount.
var logAccountAllowed = map[string]string{}

// TestLogsNameAccountsMasked fails on a log line that prints an account
// as it is: a .User field, a .user one, a mail field, or a variable named
// user. redact.LogAccount around it is what a log line uses instead, so
// app.log, serve.log and journald keep an email's domain and no more
// (#P47). fmt.Errorf is not checked: its text may be shown to the user,
// who must see their own account whole.
func TestLogsNameAccountsMasked(t *testing.T) {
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
		// the local names of the standard logger and of redact
		logs, redacts := map[string]bool{}, map[string]bool{}
		for _, im := range f.Imports {
			p, err := strconv.Unquote(im.Path.Value)
			if err != nil {
				continue
			}
			name := filepath.Base(p)
			if im.Name != nil {
				name = im.Name.Name
			}
			switch p {
			case "log":
				logs[name] = true
			case "github.com/istoo/owl/internal/redact":
				redacts[name] = true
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
			if !ok || !logs[id.Name] || !isPrint(sel.Sel.Name) {
				return true
			}
			fn := enclosing(spans, call.Pos())
			for _, arg := range call.Args {
				for _, ref := range accountRefs(arg, redacts) {
					key := rel + ":" + fn
					if _, ok := logAccountAllowed[key]; ok {
						seen[key] = true
						continue
					}
					pos := fset.Position(ref.Pos())
					t.Errorf("%s:%d logs an account as it is; wrap it in redact.LogAccount", rel, pos.Line)
				}
			}
			return true
		})
	}

	dirs := []string{root, filepath.Join(root, "internal"), filepath.Join(root, "build"), filepath.Join(root, "plugins")}
	for _, dir := range dirs {
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if dir == root && path != root {
					return filepath.SkipDir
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
	for key := range logAccountAllowed {
		if !seen[key] {
			stale = append(stale, key)
		}
	}
	sort.Strings(stale)
	for _, key := range stale {
		t.Errorf("logAccountAllowed lists %s, which no longer prints an account: remove it (%s)", key, logAccountAllowed[key])
	}
}

func isPrint(name string) bool {
	switch name {
	case "Print", "Printf", "Println", "Fatal", "Fatalf", "Fatalln", "Panic", "Panicf", "Panicln":
		return true
	}
	return false
}

// accountRefs are the nodes of a log call's argument that name an account
// as it is, leaving out what redact.LogAccount wraps.
func accountRefs(n ast.Node, redacts map[string]bool) []ast.Node {
	type span struct{ start, end token.Pos }
	var covered []span
	ast.Inspect(n, func(x ast.Node) bool {
		if call, ok := x.(*ast.CallExpr); ok {
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "LogAccount" {
				if id, ok := sel.X.(*ast.Ident); ok && redacts[id.Name] {
					covered = append(covered, span{call.Pos(), call.End()})
				}
			}
		}
		return true
	})
	inside := func(pos token.Pos) bool {
		for _, s := range covered {
			if s.start <= pos && pos < s.end {
				return true
			}
		}
		return false
	}
	// an ident that is a selector's field was reported with its selector
	sel := map[*ast.Ident]bool{}
	ast.Inspect(n, func(x ast.Node) bool {
		if se, ok := x.(*ast.SelectorExpr); ok {
			sel[se.Sel] = true
		}
		return true
	})
	var out []ast.Node
	ast.Inspect(n, func(x ast.Node) bool {
		switch v := x.(type) {
		case *ast.SelectorExpr:
			switch v.Sel.Name {
			case "User", "user", "Email", "email":
				if !inside(v.Pos()) {
					out = append(out, v)
				}
			}
		case *ast.Ident:
			if v.Name == "user" && !sel[v] && !inside(v.Pos()) {
				out = append(out, v)
			}
		}
		return true
	})
	return out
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
