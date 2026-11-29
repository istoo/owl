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
)

// A test must not take over a process-wide value that production reads
// from another goroutine: a swap races that read, and -race finds it at a
// time of its own choosing (provider -race on 2026-11-29, where a plugin host's background refresh
// read time.Local under os.Stat and http.DefaultClient's transport while
// tests replaced them). The value under test is passed in instead (a
// clock, a client, a zone carried by a time.Time), or set once before any
// test starts, in TestMain or an init, which this guard skips.

// GlobalSwap is one assignment, outside init and TestMain, to a value
// shared by the process.
type GlobalSwap struct {
	File string // relative to the module root, slash-separated
	Line int
	Col  int
	Var  string // "time.Local", "http.DefaultClient.Transport"
}

func (s GlobalSwap) String() string { return fmt.Sprintf("%s:%d:%d %s", s.File, s.Line, s.Col, s.Var) }

// globalSwapsAllowed are the sites still doing it, each with why. An
// entry with no live assignment fails the guard too. The provider
// package's tests route their requests through routeTo (an atomic route),
// and its check-in test carries the zone in the value it passes.
var globalSwapsAllowed = map[string]string{
	"internal/netproxy/netproxy.go http.DefaultClient.Transport":                      "Install wires the default client once, before owl serves anything: the production equivalent of a test's TestMain",
	"internal/netproxy/http2_health_test.go http.DefaultClient.Transport":             "the test calls Install itself and puts back what it found; recorded for batch 27",
	"internal/usage/settled_version_test.go time.Local":                               "a package not changed in this batch: the fixture is built under UTC, recorded for batch 27",
	"internal/usage/gateway_fold_test.go time.Local":                                  "a package not changed in this batch: the zone is swapped and put back mid-test, recorded for batch 27",
	"internal/gateway/account_proxy_test.go http.DefaultClient.Transport":             "a package not changed in this batch: a proxy test's own transport, recorded for batch 27",
	"internal/gateway/proxy_test.go http.DefaultClient.Transport":                     "a package not changed in this batch: a proxy test's own transport, recorded for batch 27",
	"internal/gateway/search_proxy_test.go http.DefaultClient.Transport":              "a package not changed in this batch: a proxy test's own transport, recorded for batch 27",
	"internal/gateway/decide_ark_test.go http.DefaultClient.Transport":                "a package not changed in this batch: a decision test's own transport, recorded for batch 27",
	"internal/gateway/decide_openrouter_variant_test.go http.DefaultClient.Transport": "a package not changed in this batch: a decision test's own transport, recorded for batch 27",
	"internal/plugin/download_proxy_test.go http.DefaultClient.Transport":             "a package not changed in this batch: the test installs the proxy and restores the client, recorded for batch 27",
}

// GlobalSwaps lists the assignments outside init and TestMain to time.Local
// or http.DefaultClient.Transport in the Go file at path. File is path
// relative to base, slash-separated. A file that doesn't parse lists
// nothing: that is the compiler's to judge.
func GlobalSwaps(base, path string) []GlobalSwap {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
	if err != nil {
		return nil
	}
	imports := map[string]string{}
	for _, imp := range f.Imports {
		p := strings.Trim(imp.Path.Value, `"`)
		name := p[strings.LastIndex(p, "/")+1:]
		if imp.Name != nil {
			name = imp.Name.Name
		}
		imports[name] = p
	}
	// init and TestMain run before any test, so an assignment there is the
	// one safe place: nothing reads the value concurrently yet.
	early := map[*ast.BlockStmt]bool{}
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || fn.Body == nil {
			continue
		}
		if fn.Name.Name == "init" || fn.Name.Name == "TestMain" {
			early[fn.Body] = true
		}
	}
	rel, err := filepath.Rel(base, path)
	if err != nil {
		rel = path
	}
	rel = filepath.ToSlash(rel)
	var sites []GlobalSwap
	ast.Inspect(f, func(n ast.Node) bool {
		if b, ok := n.(*ast.BlockStmt); ok && early[b] {
			return false
		}
		a, ok := n.(*ast.AssignStmt)
		if !ok {
			return true
		}
		for _, l := range a.Lhs {
			name, ok := sharedValue(l, imports)
			if !ok {
				continue
			}
			p := fset.Position(l.Pos())
			sites = append(sites, GlobalSwap{File: rel, Line: p.Line, Col: p.Column, Var: name})
		}
		return true
	})
	sort.Slice(sites, func(i, j int) bool { return sites[i].Line < sites[j].Line })
	return sites
}

// sharedValue names l when it is time.Local or http.DefaultClient's
// transport, "" and false otherwise.
func sharedValue(l ast.Expr, imports map[string]string) (string, bool) {
	sel, ok := l.(*ast.SelectorExpr)
	if !ok {
		return "", false
	}
	if id, ok := sel.X.(*ast.Ident); ok && imports[id.Name] == "time" && sel.Sel.Name == "Local" {
		return "time.Local", true
	}
	owner, ok := sel.X.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Transport" || owner.Sel.Name != "DefaultClient" {
		return "", false
	}
	id, ok := owner.X.(*ast.Ident)
	if !ok || imports[id.Name] != "net/http" {
		return "", false
	}
	return "http.DefaultClient.Transport", true
}

// GlobalSwapAllowed reports whether site is one of the listed sites, and
// why.
func GlobalSwapAllowed(site GlobalSwap) (string, bool) {
	reason, ok := globalSwapsAllowed[site.File+" "+site.Var]
	return reason, ok
}

// ListedGlobalSwaps returns the allowed sites, by "file var", with why.
func ListedGlobalSwaps() map[string]string {
	out := make(map[string]string, len(globalSwapsAllowed))
	for k, v := range globalSwapsAllowed {
		out[k] = v
	}
	return out
}

// globalSwapHere is GlobalSwaps over the package being tested, and the
// listed sites of that package that are gone.
func globalSwapHere() error {
	root, ok := moduleRoot()
	if !ok {
		return nil
	}
	dir, err := os.Getwd()
	if err != nil {
		return nil
	}
	rel, err := filepath.Rel(root, dir)
	if err != nil || strings.HasPrefix(rel, "..") {
		return nil
	}
	rel = filepath.ToSlash(rel)
	files, _ := filepath.Glob("*.go")
	var bad []string
	seen := map[string]bool{}
	for _, f := range files {
		for _, s := range GlobalSwaps(root, filepath.Join(dir, f)) {
			key := s.File + " " + s.Var
			seen[key] = true
			if _, ok := globalSwapsAllowed[key]; !ok {
				bad = append(bad, s.String())
			}
		}
	}
	for key := range globalSwapsAllowed {
		i := strings.LastIndex(key, " ")
		if i < 0 || filepath.Dir(filepath.FromSlash(key[:i])) != filepath.FromSlash(rel) {
			continue
		}
		if !seen[key] {
			bad = append(bad, "listed but absent: "+key)
		}
	}
	if len(bad) == 0 {
		return nil
	}
	sort.Strings(bad)
	return fmt.Errorf("a test swapped a process-wide value production reads in the background; pass the value in instead, or set it once in init/TestMain, or list it in testenv.globalSwapsAllowed with why:\n\t%s", strings.Join(bad, "\n\t"))
}

// localZoneAllowed is testenv's own call: Zone is the one seam a test takes
// the process's zone through (localzone), and it is a non-test file so that
// other packages' tests reach it.
var localZoneAllowed = map[string]string{
	"internal/testenv/testenv.go localzone.SetLocal": "Zone is the seam tests take the zone through; it never touches time.Local",
}

// LocalZoneSet is one call to localzone.SetLocal in a non-test file.
type LocalZoneSet struct {
	File string // relative to the module root, slash-separated
	Line int
	Col  int
}

func (s LocalZoneSet) String() string {
	return fmt.Sprintf("%s:%d:%d localzone.SetLocal", s.File, s.Line, s.Col)
}

// LocalZoneSets lists calls to localzone.SetLocal in the Go file at path: a
// call this way in production would take the process's zone over, as
// assigning time.Local did (a test's swap of it raced every time.Now).
func LocalZoneSets(base, path string) []LocalZoneSet {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
	if err != nil {
		return nil
	}
	imports := map[string]string{}
	for _, imp := range f.Imports {
		p := strings.Trim(imp.Path.Value, `"`)
		name := p[strings.LastIndex(p, "/")+1:]
		if imp.Name != nil {
			name = imp.Name.Name
		}
		imports[name] = p
	}
	rel, err := filepath.Rel(base, path)
	if err != nil {
		rel = path
	}
	rel = filepath.ToSlash(rel)
	var out []LocalZoneSet
	ast.Inspect(f, func(n ast.Node) bool {
		c, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := c.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "SetLocal" {
			return true
		}
		id, ok := sel.X.(*ast.Ident)
		if !ok || imports[id.Name] != "github.com/istoo/owl/internal/localzone" {
			return true
		}
		p := fset.Position(sel.Pos())
		out = append(out, LocalZoneSet{File: rel, Line: p.Line, Col: p.Column})
		return true
	})
	return out
}

// localZoneHere fails when a package's non-test code calls
// localzone.SetLocal, unless listed with why.
func localZoneHere() error {
	root, ok := moduleRoot()
	if !ok {
		return nil
	}
	dir, err := os.Getwd()
	if err != nil {
		return nil
	}
	rel, err := filepath.Rel(root, dir)
	if err != nil || strings.HasPrefix(rel, "..") {
		return nil
	}
	rel = filepath.ToSlash(rel)
	files, _ := filepath.Glob("*.go")
	var bad []string
	seen := map[string]bool{}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		for _, s := range LocalZoneSets(root, filepath.Join(dir, f)) {
			key := s.File + " localzone.SetLocal"
			seen[key] = true
			if _, ok := localZoneAllowed[key]; !ok {
				bad = append(bad, s.String())
			}
		}
	}
	for key := range localZoneAllowed {
		i := strings.LastIndex(key, " ")
		if i < 0 || filepath.Dir(filepath.FromSlash(key[:i])) != filepath.FromSlash(rel) {
			continue
		}
		if !seen[key] {
			bad = append(bad, "listed but absent: "+key)
		}
	}
	if len(bad) == 0 {
		return nil
	}
	sort.Strings(bad)
	return fmt.Errorf("production code took the process's zone over; a test sets it through testenv.Zone (localzone.SetLocal), and only testenv does:\n\t%s", strings.Join(bad, "\n\t"))
}
