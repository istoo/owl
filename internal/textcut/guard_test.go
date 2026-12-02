package textcut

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

// handCut are the cuts that may stay by hand, keyed "package.function" as
// the package's folder names it, each with why it isn't textcut.Clip or
// textcut.ClipTail. An entry whose function no longer has such a cut is
// stale.
var handCut = map[string]string{
	"internal/provider.Mask":              "a secret's first four bytes shown with its last four: an API key is ASCII, and this is a mask, not text a vendor answered",
	"internal/provider.factoryKeyName":    "a key's first seven bytes shown with its last four: an API key is ASCII",
	"internal/gateway.logOpenCodeRefusal": "the first 8 bytes of an x-opencode-session header value: an opaque session id, an identifier and not text a vendor answered",
}

// TestTextCutsGoThroughTextcut fails on text cut at a byte count and
// joined with a truncation mark ("…" or "...") anywhere but through
// textcut.Clip: a multi-byte character split there reached the user as
// "…" (Volcengine's and Zhipu's Chinese answers). A function that already
// backs its cut off to a character's start (a utf8.RuneStart loop, or a
// "& 0xC0 == 0x80" continuation test) is left alone: it does what the
// helper does. Its only approximation is per function: a cut is judged
// safe if the function holds such a check, not if that check guards that
// cut.
//
// The shape is narrow, like the other guards: a slice with only its end
// (`s[:n]`, not `s[i:]`) in a `+` chain with an ellipsis literal. A
// conversion (`string(r[:n]) + "…"`) is over runes already and is not
// flagged, nor is an id, path or hash joined with a plain literal. A
// format's %.Ns precision is not flagged: for %s it counts runes, not
// bytes, so it cannot split a character (fmt's documented width and
// precision; see TestFormatPrecisionCountsRunes).
func TestTextCutsGoThroughTextcut(t *testing.T) {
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
		pkg := filepath.ToSlash(filepath.Dir(rel))
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			key := pkg + "." + funcName(fd)
			safe := hasRuneCheck(fd.Body)
			visited := map[ast.Node]bool{}
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				be, ok := n.(*ast.BinaryExpr)
				if !ok || be.Op != token.ADD || visited[be] {
					return true
				}
				var ops []ast.Expr
				flattenAdd(be, &ops, visited)
				var cut *ast.SliceExpr
				marked := false
				for _, op := range ops {
					if sl, ok := op.(*ast.SliceExpr); ok && sl.Low == nil && sl.High != nil && !sl.Slice3 && cut == nil {
						cut = sl
					}
					if lit, ok := op.(*ast.BasicLit); ok && lit.Kind == token.STRING {
						if s, err := strconv.Unquote(lit.Value); err == nil && (strings.Contains(s, "…") || s == "...") {
							marked = true
						}
					}
				}
				if cut == nil || !marked || safe {
					return true
				}
				seen[key] = true
				if handCut[key] == "" {
					t.Errorf("%s:%d: %s cuts text at a byte count and joins it; use textcut.Clip, or add it to handCut with why it is a different question",
						rel, fset.Position(cut.Pos()).Line, key)
				}
				return true
			})
		}
	}

	for _, dir := range []string{"internal", "build", "plugins"} {
		base := filepath.Join(root, dir)
		if _, err := os.Stat(base); err != nil {
			continue
		}
		err := filepath.WalkDir(base, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				name := d.Name()
				if name == "node_modules" || name == "testdata" || (strings.HasPrefix(name, ".") && path != base) {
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
	for key := range handCut {
		if !seen[key] {
			stale = append(stale, key)
		}
	}
	sort.Strings(stale)
	for _, key := range stale {
		t.Errorf("handCut entry %s is stale: no function there cuts text by hand; remove the entry", key)
	}
}

// flattenAdd appends e's +-chain operands to ops and marks every +
// BinaryExpr it walks as visited, so the chain is judged once.
func flattenAdd(e ast.Expr, ops *[]ast.Expr, visited map[ast.Node]bool) {
	if b, ok := e.(*ast.BinaryExpr); ok && b.Op == token.ADD {
		visited[b] = true
		flattenAdd(b.X, ops, visited)
		flattenAdd(b.Y, ops, visited)
		return
	}
	*ops = append(*ops, e)
}

// hasRuneCheck says body backs a cut off to a character's start already:
// it calls utf8.RuneStart or tests a byte with & 0xC0.
func hasRuneCheck(body *ast.BlockStmt) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.CallExpr:
			if sel, ok := x.Fun.(*ast.SelectorExpr); ok {
				if id, ok := sel.X.(*ast.Ident); ok && id.Name == "utf8" && sel.Sel.Name == "RuneStart" {
					found = true
				}
			}
		case *ast.BasicLit:
			if x.Kind == token.INT && (x.Value == "0xC0" || x.Value == "0xc0") {
				found = true
			}
		}
		return true
	})
	return found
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
	if ix, ok := typ.(*ast.IndexExpr); ok {
		if id, ok := ix.X.(*ast.Ident); ok {
			return id.Name + "." + fd.Name.Name
		}
	}
	return fd.Name.Name
}
