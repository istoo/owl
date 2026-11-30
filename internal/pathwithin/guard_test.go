package pathwithin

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

// handChecked are the functions that still compare paths by hand, keyed
// "package.function" (a method "package.Type.Method"). Each says why it is
// not Within: it returns a relative path, not only whether one is inside,
// or it reads a path as something other than a path (a repository's
// slash-separated tree, a model id). An entry whose function no longer
// has such a check is stale.
var handChecked = map[string]string{
	"internal/library.relUnder": "returns dir's path from root with / separators, for a stored skill's folder; it tries the paths as written and with links followed, and the answer is the relative path, not only yes or no",
}

// TestPathWithinHasOneCheck fails on a hand-written containment check:
// a function that calls filepath.Rel and compares the result with "..",
// or that builds a prefix from a variable and a path separator
// ("x + string(filepath.Separator)"). Both are within's job; what is not
// unified is listed in handChecked with why.
//
// The shapes are deliberately narrow. A check that compares two strings
// for a leading ".." without filepath.Rel (a manifest entry's own
// cleaning) is not flagged: it judges one relative name, not two paths.
// A "/" prefix is not flagged either: those are repository paths and
// model ids, where a path separator is not the question.
func TestPathWithinHasOneCheck(t *testing.T) {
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
		pkg := filepath.ToSlash(filepath.Dir(rel))
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			var hasRel, hasDotDot, prefixSep bool
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.CallExpr:
					if sel, ok := n.Fun.(*ast.SelectorExpr); ok {
						if x, ok := sel.X.(*ast.Ident); ok && x.Name == "filepath" && sel.Sel.Name == "Rel" {
							hasRel = true
						}
						if x, ok := sel.X.(*ast.Ident); ok && x.Name == "strings" && sel.Sel.Name == "HasPrefix" && len(n.Args) == 2 {
							if isVarPlusSeparator(n.Args[1]) {
								prefixSep = true
							}
						}
					}
				case *ast.BasicLit:
					if n.Kind == token.STRING {
						if s, err := strconv.Unquote(n.Value); err == nil && isDotDot(s) {
							hasDotDot = true
						}
					}
				}
				return true
			})
			if !(hasRel && hasDotDot) && !prefixSep {
				continue
			}
			key := pkg + "." + funcName(fd)
			seen[key] = true
			if handChecked[key] == "" {
				t.Errorf("%s:%d: %s compares paths by hand; use pathwithin.Within, or add it to handChecked with why it is a different question",
					filepath.ToSlash(rel), fset.Position(fd.Pos()).Line, funcName(fd))
			}
		}
	}

	internal := filepath.Join(root, "internal")
	err = filepath.WalkDir(internal, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != internal && (strings.HasPrefix(d.Name(), ".") || d.Name() == "node_modules") {
				return filepath.SkipDir
			}
			if filepath.ToSlash(path) == filepath.ToSlash(filepath.Join(internal, "pathwithin")) {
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

	// the root package, owl's entry point, outside internal/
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
	for key := range handChecked {
		if !seen[key] {
			stale = append(stale, key)
		}
	}
	sort.Strings(stale)
	for _, key := range stale {
		t.Errorf("handChecked entry %s is stale: no function there compares paths by hand; remove the entry", key)
	}
}

// isDotDot says s is a check for the parent folder, not a name that
// starts with two dots.
func isDotDot(s string) bool {
	return s == ".." || strings.HasPrefix(s, "../") || strings.HasPrefix(s, `..\`)
}

// isVarPlusSeparator says e is "x + sep" where x is a path and sep is
// filepath.Separator's (or os.PathSeparator's) string, the raw prefix a
// hand-written containment check builds. A literal on the left
// (".." + sep) is a relative-name check and is not flagged.
func isVarPlusSeparator(e ast.Expr) bool {
	b, ok := e.(*ast.BinaryExpr)
	if !ok || b.Op != token.ADD {
		return false
	}
	sep := func(x ast.Expr) bool {
		call, ok := x.(*ast.CallExpr)
		if !ok || len(call.Args) != 1 {
			return false
		}
		id, ok := call.Fun.(*ast.Ident)
		if !ok || id.Name != "string" {
			return false
		}
		sel, ok := call.Args[0].(*ast.SelectorExpr)
		if !ok {
			return false
		}
		ident, ok := sel.X.(*ast.Ident)
		return ok && (ident.Name == "filepath" || ident.Name == "os") &&
			(sel.Sel.Name == "Separator" || sel.Sel.Name == "PathSeparator")
	}
	_, lit := b.X.(*ast.BasicLit)
	if sep(b.Y) && !lit {
		return true
	}
	_, lit = b.Y.(*ast.BasicLit)
	return sep(b.X) && !lit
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
