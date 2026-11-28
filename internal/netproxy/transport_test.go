package netproxy

import (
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

// handBuilt are the transports built by hand outside this package, keyed
// by the function (or var) that builds them, with why they must not go
// through Transport: each one is deliberately off owl's proxy dispatch.
var handBuilt = map[string]string{
	"claudebridge.RunMCP":                    "the tools/call callback is owl on this computer, never through a proxy: the agent's own *_PROXY would send it where the LAN gateway isn't (#2440)",
	"mcpauth.protectedTransport":             "a sign-in's direct transport has Proxy nil and a dial guard that refuses a private address; Dispatch would let the request's ctx name another proxy (#H28)",
	"mcpauth.guardedSignInTransport.proxied": "each proxied sign-in request pins the proxy's and the target's addresses, with its own TLS name and no connection kept, so it can share no pool",
	"provider.guardClient":                   "the icon client's dial is wrapped in publicDial to refuse private addresses, and it keeps http.DefaultTransport's own Proxy rather than Func",
	"provider.proveClient":                   "a remote owl's proof is asked straight at the address dialled, with no proxy by design",
}

// TestNoHandBuiltTransport fails on a transport built by hand outside this
// package: cloning http.DefaultTransport, setting Func and dispatching it
// is Transport's job, so the proxy, the connection pools and the probes
// stay in step. A hand-built one that is meant to stay outside that is
// named in handBuilt with why; an entry that no longer exists fails too.
func TestNoHandBuiltTransport(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		t.Fatalf("the repository root isn't above this package: %v", err)
	}
	found := map[string]string{} // site to the first place it was seen
	seen := map[string]bool{}
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch name := d.Name(); {
			case path == filepath.Join(root, "internal", "netproxy"):
				return filepath.SkipDir
			case strings.HasPrefix(name, "."), name == "node_modules", name == "vendor", name == "third_party", name == "testdata":
				return filepath.SkipDir
			}
			return nil
		}
		name := d.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		pkg, sites := handBuiltIn(filepath.ToSlash(path), src)
		for _, site := range sites {
			key := pkg + "." + site
			seen[key] = true
			if _, ok := handBuilt[key]; !ok {
				if _, dup := found[key]; !dup {
					found[key] = filepath.ToSlash(path)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var bad []string
	for key, file := range found {
		bad = append(bad, key+" ("+file+")")
	}
	sort.Strings(bad)
	if len(bad) > 0 {
		t.Fatalf("transports built by hand outside netproxy, not named in handBuilt:\n  %s\nbuild them with netproxy.Transport, or name them in handBuilt with why",
			strings.Join(bad, "\n  "))
	}
	var stale []string
	for key := range handBuilt {
		if !seen[key] {
			stale = append(stale, key)
		}
	}
	sort.Strings(stale)
	if len(stale) > 0 {
		t.Fatalf("handBuilt names transports that no longer exist:\n  %s", strings.Join(stale, "\n  "))
	}
}

// handBuiltIn is the package name and each function (or var) in src that
// builds a transport by hand: a clone of http.DefaultTransport.
func handBuiltIn(path string, src []byte) (string, []string) {
	f, err := parser.ParseFile(token.NewFileSet(), path, src, parser.SkipObjectResolution)
	if err != nil {
		return "", nil
	}
	var stack []ast.Node
	var sites []string
	ast.Inspect(f, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		stack = append(stack, n)
		call, ok := n.(*ast.CallExpr)
		if !ok || !cloneOfDefaultTransport(call) {
			return true
		}
		if site := enclosing(stack); site != "" {
			sites = append(sites, site)
		}
		return true
	})
	return f.Name.Name, sites
}

// cloneOfDefaultTransport says call is
// http.DefaultTransport.(*http.Transport).Clone().
func cloneOfDefaultTransport(call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Clone" {
		return false
	}
	ta, ok := sel.X.(*ast.TypeAssertExpr)
	if !ok {
		return false
	}
	pkgSel, ok := ta.X.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	id, ok := pkgSel.X.(*ast.Ident)
	return ok && id.Name == "http" && pkgSel.Sel.Name == "DefaultTransport"
}

// enclosing is the function (a method by its receiver) or package-level
// var the node at the top of stack belongs to; a function literal belongs
// to the function around it.
func enclosing(stack []ast.Node) string {
	for i := len(stack) - 1; i >= 0; i-- {
		switch n := stack[i].(type) {
		case *ast.FuncDecl:
			if n.Recv != nil && len(n.Recv.List) > 0 {
				recv := n.Recv.List[0].Type
				if star, ok := recv.(*ast.StarExpr); ok {
					recv = star.X
				}
				if id, ok := recv.(*ast.Ident); ok {
					return id.Name + "." + n.Name.Name
				}
			}
			return n.Name.Name
		case *ast.ValueSpec:
			if len(n.Names) > 0 {
				return n.Names[0].Name
			}
		}
	}
	return ""
}
