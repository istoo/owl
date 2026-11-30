package testenv

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/istoo/owl/internal/pathwithin"
)

// A cleanup must put a package-level value back as the package had it. A
// cleanup that writes nil (or zero) over a map, slice, pointer or func the
// package starts with non-nil leaves the next test a value the production
// code may write into without checking: gateway's sticks.m went nil in
// TestSaveSticksKeepsUnparsedFile's cleanup, the next test that answered a
// request panicked on "assignment to entry in nil map" with the lock held,
// and the run hung to its timeout (2026-11-29, 733a388ff). Keep what the
// package held and put it back.
//
// CleanupZero is one such assignment: a nil or zero literal written in a
// t.Cleanup function, a deferred function, or a function passed to either,
// to a package-level var, or a field of one, whose initializer (or the
// package's init or TestMain) makes it non-nil. Only the assignments the
// cleanup makes itself are read; a helper it calls is not followed.
type CleanupZero struct {
	File string // relative to the directory given, slash-separated
	Line int
	Col  int
	Var  string // "sticks.m", "npxInstall"
}

func (s CleanupZero) String() string { return fmt.Sprintf("%s:%d:%d %s", s.File, s.Line, s.Col, s.Var) }

// cleanupZerosAllowed are the sites still doing it, each with why. An
// entry with no live assignment fails the guard too. No site needs one
// today: every cleanup that writes a package-level value puts back what
// it found.
var cleanupZerosAllowed = map[string]string{}

// initValue is how a package's initializer leaves a value.
type initValue struct {
	whole bool            // the var itself is non-nil
	field map[string]bool // fields a struct or &struct literal makes non-nil
}

func nonZeroValue(v ast.Expr) bool {
	switch x := v.(type) {
	case *ast.CompositeLit:
		return true
	case *ast.FuncLit:
		return true
	case *ast.UnaryExpr:
		return x.Op == token.AND
	case *ast.CallExpr:
		return true
	case *ast.BasicLit:
		return x.Value != `""` && x.Value != "0" && x.Value != "false"
	case *ast.Ident:
		return x.Name != "nil" && x.Name != "false"
	}
	return false
}

// initOf is what v, a var's initializer, makes non-nil.
func initOf(v ast.Expr) initValue {
	info := initValue{field: map[string]bool{}}
	switch x := v.(type) {
	case *ast.CompositeLit:
		if _, isMap := x.Type.(*ast.MapType); isMap {
			info.whole = true
		}
		if at, ok := x.Type.(*ast.ArrayType); ok && at.Len == nil {
			info.whole = true
		}
		for _, el := range x.Elts {
			if kv, ok := el.(*ast.KeyValueExpr); ok {
				if id, ok := kv.Key.(*ast.Ident); ok && nonZeroValue(kv.Value) {
					info.field[id.Name] = true
				}
			}
		}
	case *ast.UnaryExpr:
		if x.Op == token.AND {
			if cl, ok := x.X.(*ast.CompositeLit); ok {
				inner := initOf(cl)
				inner.whole = true // the pointer itself is non-nil
				return inner
			}
		}
		info.whole = nonZeroValue(v)
	default:
		info.whole = nonZeroValue(v)
	}
	return info
}

// earlyAssignments records the package-level vars an init or TestMain
// function leaves non-nil.
func earlyAssignments(f *ast.File, out map[string]initValue) {
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Body == nil || (fn.Name.Name != "init" && fn.Name.Name != "TestMain") {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			a, ok := n.(*ast.AssignStmt)
			if !ok {
				return true
			}
			for i, l := range a.Lhs {
				e := a.Rhs[0]
				if len(a.Rhs) == len(a.Lhs) {
					e = a.Rhs[i]
				}
				switch y := l.(type) {
				case *ast.Ident:
					info, known := out[y.Name]
					if !known {
						continue
					}
					info.whole = nonZeroValue(e)
					out[y.Name] = info
				case *ast.SelectorExpr:
					id, ok := y.X.(*ast.Ident)
					if !ok {
						continue
					}
					info, known := out[id.Name]
					if !known {
						continue
					}
					info.field[y.Sel.Name] = nonZeroValue(e)
					out[id.Name] = info
				}
			}
			return true
		})
	}
}

// packageInit is what each of a package's top-level values starts as: its
// var initializer, or an assignment in an init or TestMain (test files'
// TestMain included).
func packageInit(dir string) map[string]initValue {
	out := map[string]initValue{}
	ents, _ := os.ReadDir(dir)
	fset := token.NewFileSet()
	files := make([]*ast.File, 0, len(ents))
	for _, e := range ents {
		n := e.Name()
		if e.IsDir() || !strings.HasSuffix(n, ".go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(dir, n), nil, parser.SkipObjectResolution)
		if err != nil {
			continue
		}
		files = append(files, f)
		if strings.HasSuffix(n, "_test.go") {
			continue
		}
		for _, d := range f.Decls {
			gd, ok := d.(*ast.GenDecl)
			if !ok || gd.Tok != token.VAR {
				continue
			}
			for _, sp := range gd.Specs {
				vs, ok := sp.(*ast.ValueSpec)
				if !ok {
					continue
				}
				for i, nm := range vs.Names {
					if i < len(vs.Values) {
						out[nm.Name] = initOf(vs.Values[i])
					} else if _, seen := out[nm.Name]; !seen {
						out[nm.Name] = initValue{field: map[string]bool{}}
					}
				}
			}
		}
	}
	// init and TestMain run after the var initializers and before any
	// test, in every file; a TestMain's zero is the value a test starts
	// with, so its assignment settles the question either way.
	for _, f := range files {
		earlyAssignments(f, out)
	}
	return out
}

func zeroValue(v ast.Expr) bool {
	switch x := v.(type) {
	case *ast.Ident:
		return x.Name == "nil"
	case *ast.BasicLit:
		return x.Value == `""` || x.Value == "0" || x.Value == "false"
	}
	return false
}

// CleanupZeros lists the nil/zero writes in cleanups of dir's test files
// to a package-level var or field the package starts non-zero. File is
// relative to dir, slash-separated. A file that doesn't parse lists
// nothing: that is the compiler's to judge.
func CleanupZeros(dir string) []CleanupZero {
	inits := packageInit(dir)
	if len(inits) == 0 {
		return nil
	}
	ents, _ := os.ReadDir(dir)
	var out []CleanupZero
	for _, e := range ents {
		n := e.Name()
		if e.IsDir() || !strings.HasSuffix(n, "_test.go") {
			continue
		}
		out = append(out, cleanupZerosIn(dir, filepath.Join(dir, n), inits)...)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].File != out[j].File {
			return out[i].File < out[j].File
		}
		return out[i].Line < out[j].Line
	})
	return out
}

func cleanupZerosIn(dir, path string, inits map[string]initValue) []CleanupZero {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
	if err != nil {
		return nil
	}
	// functions a cleanup or defer calls by name
	named := map[string]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.CallExpr:
			if sel, ok := x.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Cleanup" && len(x.Args) == 1 {
				if id, ok := x.Args[0].(*ast.Ident); ok {
					named[id.Name] = true
				}
			}
		case *ast.DeferStmt:
			if id, ok := x.Call.Fun.(*ast.Ident); ok {
				named[id.Name] = true
			}
		}
		return true
	})
	rel, err := filepath.Rel(dir, path)
	if err != nil {
		rel = path
	}
	rel = filepath.ToSlash(rel)
	var out []CleanupZero
	var walk func(nd ast.Node, cleanup bool)
	walk = func(nd ast.Node, cleanup bool) {
		switch x := nd.(type) {
		case *ast.FuncDecl:
			walk(x.Body, cleanup || named[x.Name.Name])
			return
		case *ast.FuncLit:
			walk(x.Body, cleanup)
			return
		case *ast.CallExpr:
			c := cleanup
			if sel, ok := x.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Cleanup" && len(x.Args) == 1 {
				if _, ok := x.Args[0].(*ast.FuncLit); ok {
					c = true
				}
			}
			walk(x.Fun, c)
			for _, a := range x.Args {
				walk(a, c)
			}
			return
		case *ast.DeferStmt:
			c := cleanup
			if _, ok := x.Call.Fun.(*ast.FuncLit); ok {
				c = true
			}
			walk(x.Call, c)
			return
		case *ast.AssignStmt:
			if cleanup {
				for i, l := range x.Lhs {
					e := x.Rhs[0]
					if len(x.Rhs) == len(x.Lhs) {
						e = x.Rhs[i]
					}
					if !zeroValue(e) {
						continue
					}
					base, field := "", ""
					switch y := l.(type) {
					case *ast.Ident:
						base = y.Name
					case *ast.SelectorExpr:
						if id, ok := y.X.(*ast.Ident); ok {
							base = id.Name
							field = y.Sel.Name
						}
					}
					info, ok := inits[base]
					if !ok {
						continue
					}
					if (field == "" && !info.whole) || (field != "" && !info.field[field]) {
						continue
					}
					name := base
					if field != "" {
						name += "." + field
					}
					p := fset.Position(l.Pos())
					out = append(out, CleanupZero{File: rel, Line: p.Line, Col: p.Column, Var: name})
				}
			}
			for _, r := range x.Rhs {
				walk(r, cleanup)
			}
			return
		}
		walkChildren(nd, cleanup, walk)
	}
	walkChildren(f, false, walk)
	return out
}

func walkChildren(n ast.Node, cleanup bool, walk func(ast.Node, bool)) {
	switch x := n.(type) {
	case *ast.File:
		for _, d := range x.Decls {
			walk(d, cleanup)
		}
	case *ast.BlockStmt:
		for _, s := range x.List {
			walk(s, cleanup)
		}
	case *ast.IfStmt:
		if x.Init != nil {
			walk(x.Init, cleanup)
		}
		walk(x.Body, cleanup)
		if x.Else != nil {
			walk(x.Else, cleanup)
		}
	case *ast.ForStmt:
		if x.Init != nil {
			walk(x.Init, cleanup)
		}
		walk(x.Body, cleanup)
	case *ast.RangeStmt:
		walk(x.Body, cleanup)
	case *ast.ExprStmt:
		walk(x.X, cleanup)
	case *ast.ReturnStmt:
		for _, r := range x.Results {
			walk(r, cleanup)
		}
	case *ast.GoStmt:
		walk(x.Call, cleanup)
	case *ast.LabeledStmt:
		walk(x.Stmt, cleanup)
	case *ast.SwitchStmt:
		walk(x.Body, cleanup)
	case *ast.TypeSwitchStmt:
		walk(x.Init, cleanup)
		walk(x.Assign, cleanup)
		walk(x.Body, cleanup)
	case *ast.CaseClause:
		for _, s := range x.Body {
			walk(s, cleanup)
		}
	case *ast.SelectStmt:
		walk(x.Body, cleanup)
	case *ast.CommClause:
		if x.Comm != nil {
			walk(x.Comm, cleanup)
		}
		for _, s := range x.Body {
			walk(s, cleanup)
		}
	}
}

// CleanupZeroAllowed reports whether site, in the package at pkg (both
// slash-separated, pkg relative to the module root), is one of the listed
// sites, and why.
func CleanupZeroAllowed(pkg string, site CleanupZero) (string, bool) {
	return cleanupZeroAllowedIn(cleanupZerosAllowed, pkg, site)
}

func cleanupZeroAllowedIn(allowed map[string]string, pkg string, site CleanupZero) (string, bool) {
	reason, ok := allowed[pkg+"/"+site.File+" "+site.Var]
	return reason, ok
}

// ListedCleanupZeros returns the allowed sites, by "file var", with why.
func ListedCleanupZeros() map[string]string {
	out := make(map[string]string, len(cleanupZerosAllowed))
	for k, v := range cleanupZerosAllowed {
		out[k] = v
	}
	return out
}

// cleanupZeroHere fails when a cleanup in the package being tested writes
// nil or zero over a package-level value the package starts non-zero,
// unless listed with why.
func cleanupZeroHere() error {
	root, ok := moduleRoot()
	if !ok {
		return nil
	}
	dir, err := os.Getwd()
	if err != nil {
		return nil
	}
	if !pathwithin.Within(dir, root) {
		return nil
	}
	rel, err := filepath.Rel(root, dir)
	if err != nil {
		return nil
	}
	rel = filepath.ToSlash(rel)
	bad := cleanupZeroProblems(CleanupZeros(dir), cleanupZerosAllowed, rel)
	if len(bad) == 0 {
		return nil
	}
	return fmt.Errorf("a test cleanup wrote nil or zero over a package-level value the package starts non-zero; keep what it held and put that back, or list it in testenv.cleanupZerosAllowed with why:\n\t%s", strings.Join(bad, "\n\t"))
}

// cleanupZeroProblems names the sites that aren't allowed, and the allowed
// entries with no live site. rel is the package's folder, slash-separated.
func cleanupZeroProblems(sites []CleanupZero, allowed map[string]string, rel string) []string {
	var bad []string
	seen := map[string]bool{}
	for _, s := range sites {
		key := rel + "/" + s.File + " " + s.Var
		seen[key] = true
		if _, ok := cleanupZeroAllowedIn(allowed, rel, s); !ok {
			bad = append(bad, rel+"/"+s.String())
		}
	}
	for key := range allowed {
		i := strings.LastIndex(key, " ")
		if i < 0 || filepath.Dir(filepath.FromSlash(key[:i])) != filepath.FromSlash(rel) {
			continue
		}
		if !seen[key] {
			bad = append(bad, "listed but absent: "+key)
		}
	}
	sort.Strings(bad)
	return bad
}
