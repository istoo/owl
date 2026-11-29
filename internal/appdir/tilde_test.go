package appdir

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// Tilde writes ~ for the home folder only up to a separator: a sibling
// whose name starts with the home's (/Users/x and /Users/xy) is left whole,
// not shown as ~y.
func TestTildeStopsAtTheHomeFolder(t *testing.T) {
	home := filepath.Join(t.TempDir(), "x")
	t.Setenv(homeVar(), home)
	sep := string(filepath.Separator)
	for _, c := range []struct{ in, want string }{
		{home, "~"},
		{home + sep + "a" + sep + "b", "~" + sep + "a" + sep + "b"},
		{home + "y" + sep + "a", home + "y" + sep + "a"},
		{filepath.Dir(home), filepath.Dir(home)},
	} {
		if got := Tilde(c.in); got != c.want {
			t.Errorf("Tilde(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// With the home's variable unset or relative there is no home to write ~
// for, and the path is shown as it is.
func TestTildeWithNoHome(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("USERPROFILE")
	}
	t.Setenv(homeVar(), "rel")
	if got := Tilde("rel/a"); got != "rel/a" {
		t.Errorf("Tilde with a relative home = %q", got)
	}
}

// ownTildes are the places that write ~ for a home folder other than this
// computer's user's, and why. The key is "file:function", the file under
// the repository root.
var ownTildes = map[string]string{
	"internal/library/piext.go:shown": "the home of the machine Pi runs on (a WSL distro or a remote host), in its POSIX form",
}

// TestHomeWrittenTildeThroughAppdir fails on a "~" + … outside appdir:
// seven copies of Tilde, three of them showing /Users/xy as ~y, were
// merged into it. A site that means another machine's home goes in
// ownTildes with why; an entry that no longer matches fails too.
func TestHomeWrittenTildeThroughAppdir(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	appdir := filepath.Join(root, "internal", "appdir")
	seen := map[string]bool{}
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != root && (path == appdir || strings.HasPrefix(d.Name(), ".") || d.Name() == "node_modules" || d.Name() == "testdata" || d.Name() == "third_party" || d.Name() == "site") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		for _, decl := range f.Decls {
			fd, ok := decl.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				b, ok := n.(*ast.BinaryExpr)
				if !ok || b.Op != token.ADD {
					return true
				}
				lit, ok := b.X.(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					return true
				}
				if v, err := strconv.Unquote(lit.Value); err != nil || v != "~" {
					return true
				}
				key := rel + ":" + fd.Name.Name
				if _, ok := ownTildes[key]; ok {
					seen[key] = true
					return true
				}
				t.Errorf(`%s writes "~" + … itself: use appdir.Tilde, or list it in ownTildes with why`, key)
				return true
			})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for k := range ownTildes {
		if !seen[k] {
			t.Errorf("ownTildes lists %s, which no longer writes ~ itself: take it out", k)
		}
	}
}
