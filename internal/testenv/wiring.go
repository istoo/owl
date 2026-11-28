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

// A lower package calls up through a package-level variable (a hook) when
// it must not import the package that knows how: the gateway asks the
// agent package for a stand-in model, the provider package asks access to
// move a model. The implementation package registers itself in its init,
// beside the function it supplies, so importing it is all a caller does.
// The composition root (main, internal/cli, internal/gui) is the one
// place that sets a hook from something only a running process knows: a
// build flag, a command's arguments, S3's config or the window it serves.
// Those few sites are listed below with why; a new assignment outside an
// init that is not listed fails the guard, and a listed site that no
// longer exists fails it too.

// internalPrefix marks the module's own packages; an assignment to one
// is a hook. Standard library and third-party variables are not.
const internalPrefix = "github.com/istoo/owl/internal/"

// WiringSite is one assignment, outside a package's init, to an exported
// variable of another package in this module.
type WiringSite struct {
	File string // relative to the module root, slash-separated
	Line int
	Col  int
	Var  string // "gateway.StandIn"
}

func (s WiringSite) String() string { return fmt.Sprintf("%s:%d:%d %s", s.File, s.Line, s.Col, s.Var) }

// wiringAllowed are the explicit sites that are not self-registration.
// The key is "file var"; an entry with no live assignment fails the guard.
var wiringAllowed = map[string]string{
	"internal/agent/mark.go edit.Mark":                    "MarkWritten sets it only when a run writes config; tests of an agent's exact bytes run without the comment",
	"internal/cli/main.go gateway.Version":                "the version comes from the build flag (main.version)",
	"internal/cli/main.go update.GUI":                     "whether the build has a GUI is a build tag",
	"internal/cli/main.go catalog.Changed":                "run() sets it and restores it around one command, so a CLI test's run leaves it as found",
	"internal/cli/main.go gateway.WhileServing":           "the ordered list of work only the serving process does, assembled where the process starts",
	"internal/cli/main.go gateway.ArchiveBucket":          "the bucket is read from sync's config when the archive is written, not at launch",
	"internal/cli/main.go gateway.Serves":                 "how this process was started, from its command-line arguments",
	"internal/cli/gui_on.go gui.OpenView":                 "the command line opens the window on a view",
	"internal/cli/gui_on.go gui.OpenUninstall":            "Uninstall starts the window on Settings › Uninstall",
	"internal/cli/gui_on.go gui.OpenPanel":                "the command line opens the quick panel",
	"internal/cli/gui_on.go gui.Started":                  "the GUI's signal handler is installed when the app is started",
	"internal/gui/backend.go gateway.Window":              "this process shows the routing it serves",
	"internal/gui/dev_on.go gateway.Handover":             "make dev hands over to a new backend",
	"internal/gui/installdir_windows.go update.AskFolder": "Windows' installer asks where to install, unless no one can answer",
	"internal/gui/quota_alert_notify.go gateway.OnMasked": "set while the tray's quota alerts are armed",
	"internal/gui/quota_alert_notify.go gateway.TurnDone": "set while the tray's quota alerts are armed",
	"internal/oidc/oidctest/oidctest.go oidc.Client":      "a test helper stands the client in and restores it in cleanup",
	"main.go notices.Text":                                "the binary's embedded THIRD_PARTY_NOTICES",
}

// CrossPackageWiring lists the assignments outside init to another
// package's exported variable in the Go file at path. File is path
// relative to base, slash-separated. A file that doesn't parse lists
// nothing: that is the compiler's to judge.
func CrossPackageWiring(base, path string) []WiringSite {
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
	inits := map[*ast.BlockStmt]bool{}
	for _, d := range f.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Name.Name == "init" && fn.Body != nil {
			inits[fn.Body] = true
		}
	}
	rel, err := filepath.Rel(base, path)
	if err != nil {
		rel = path
	}
	rel = filepath.ToSlash(rel)
	var sites []WiringSite
	ast.Inspect(f, func(n ast.Node) bool {
		if b, ok := n.(*ast.BlockStmt); ok && inits[b] {
			return false // assignments here are the chosen way
		}
		a, ok := n.(*ast.AssignStmt)
		if !ok {
			return true
		}
		for _, l := range a.Lhs {
			sel, ok := l.(*ast.SelectorExpr)
			if !ok {
				continue
			}
			id, ok := sel.X.(*ast.Ident)
			if !ok || !strings.HasPrefix(imports[id.Name], internalPrefix) {
				continue
			}
			p := fset.Position(sel.Pos())
			sites = append(sites, WiringSite{File: rel, Line: p.Line, Col: p.Column, Var: id.Name + "." + sel.Sel.Name})
		}
		return true
	})
	sort.Slice(sites, func(i, j int) bool { return sites[i].Line < sites[j].Line })
	return sites
}

// WiringAllowed reports whether site is one of the listed explicit
// sites, and why.
func WiringAllowed(site WiringSite) (string, bool) {
	reason, ok := wiringAllowed[site.File+" "+site.Var]
	return reason, ok
}

// ListedWiring returns the explicit sites the guard allows, by "file
// var", with why. The caller returns a copy to whoever reads it.
func ListedWiring() map[string]string {
	out := make(map[string]string, len(wiringAllowed))
	for k, v := range wiringAllowed {
		out[k] = v
	}
	return out
}

// wiringHere is CrossPackageWiring over the package being tested, and the
// listed sites of that package that are gone. testenv.Run calls it after
// the tests, so the package that adds an explicit assignment fails its
// own run, a -run of one test included; the root package checks the whole
// tree too.
func wiringHere() error {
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
		for _, s := range CrossPackageWiring(root, filepath.Join(dir, f)) {
			key := s.File + " " + s.Var
			seen[key] = true
			if _, ok := wiringAllowed[key]; !ok {
				bad = append(bad, s.String())
			}
		}
	}
	for key := range wiringAllowed {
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
	return fmt.Errorf("wiring outside init is registered in init, or listed in testenv.wiringAllowed with why:\n\t%s", strings.Join(bad, "\n\t"))
}

// moduleRoot is the folder holding go.mod above the working folder.
func moduleRoot() (string, bool) {
	dir, err := os.Getwd()
	if err != nil {
		return "", false
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}
