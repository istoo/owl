package gui

import (
	"bufio"
	"fmt"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/MoeForge/moejs/syntax"
)

// The page is a set of classic scripts sharing one global scope, plus the
// ES modules app.js imports. CI runs Go tests and not the GUI browser
// suite, so a name a script reads but nothing defines is a ReferenceError
// only a browser or a user meets. This test parses every script and
// reports each read that resolves to no binding, is not a top-level name
// of a classic script, not a property assigned on window/globalThis, and
// not a browser or JavaScript built-in listed in testdata/jsglobals.txt.
//
// A name that is genuinely a browser API goes in that file, one per line;
// anything else is either defined by the page (status/statusErr are the
// usual error helpers) or is a bug. Each allowlist name must also appear in
// testdata/browser_globals.txt, generated from Chromium and WebKit, so a
// page name (toast, once) cannot be whitelisted into silence. A bug another
// change already owns goes in testdata/jsundef_pending.txt as "file name",
// and must still match, so its fix removes the entry.
func TestAssetsReferenceNoUndefinedGlobal(t *testing.T) {
	scripts, err := loadPageScripts()
	if err != nil {
		t.Fatal(err)
	}
	allowed, err := readGlobalAllowlist("testdata/jsglobals.txt")
	if err != nil {
		t.Fatal(err)
	}
	browser, err := readGlobalAllowlist("testdata/browser_globals.txt")
	if err != nil {
		t.Fatal(err)
	}
	if len(browser) == 0 {
		t.Fatal("testdata/browser_globals.txt names no globals; regenerate it")
	}
	if notBrowser := globalsOutsideBrowser(allowed, browser); len(notBrowser) > 0 {
		t.Errorf("testdata/jsglobals.txt lists %s, which Chromium and WebKit do not provide as a global. "+
			"A page name belongs in a classic script's top level or on window; an error is reported with status/statusErr.",
			strings.Join(notBrowser, ", "))
	}

	// Parse every script. A syntax error fails the test: it means the
	// parser could not check the rest of that file.
	type pageScript struct {
		name   string
		file   *syntax.File
		node   syntax.Node
		scope  *syntax.Scope
		global bool // a classic script's top-level names are page globals
	}
	parsed := make([]pageScript, 0, len(scripts))
	for _, s := range scripts {
		if s.module {
			m, err := syntax.ParseModule(s.name, s.src, syntax.Options{})
			if err != nil {
				t.Errorf("%s: %v", s.name, err)
				continue
			}
			parsed = append(parsed, pageScript{s.name, m.File, m, m.Scope, false})
			continue
		}
		sc, err := syntax.ParseScript(s.name, s.src, syntax.Options{})
		if err != nil {
			t.Errorf("%s: %v", s.name, err)
			continue
		}
		parsed = append(parsed, pageScript{s.name, sc.File, sc, sc.Scope, true})
	}
	if t.Failed() {
		// Without a parse for every file, the defined set is incomplete
		// and the report would be noise.
		return
	}

	// A name is defined when a classic script declares it at the top
	// level, or any script assigns it as a property of window/globalThis.
	// The scope pass already binds a declaration's own references, so this
	// set only fills in the cross-script lookups.
	defined := map[string]bool{}
	for _, p := range parsed {
		if p.global {
			for _, b := range p.scope.Bindings {
				defined[b.Name] = true
			}
		}
		syntax.Inspect(p.node, func(n syntax.Node) bool {
			if name, ok := windowAssigned(n); ok {
				defined[name] = true
			}
			return true
		})
	}

	// Report each unresolved read. A name in the pending list is a bug
	// already known and being fixed elsewhere; the list's entries must
	// still match, so an entry left after its fix fails the test.
	type finding struct {
		file      string
		line, col int
		name      string
	}
	var found []finding
	for _, p := range parsed {
		skip := nonReferenceIdents(p.node)
		syntax.Inspect(p.node, func(n syntax.Node) bool {
			id, ok := n.(*syntax.Ident)
			if !ok || id.Binding != nil || skip[id] {
				return true
			}
			if defined[id.Name] || allowed[id.Name] {
				return true
			}
			line, col := p.file.Position(id.Pos)
			found = append(found, finding{p.name, line, col, id.Name})
			return true
		})
	}
	pending, err := readPending("testdata/jsundef_pending.txt")
	if err != nil {
		t.Fatal(err)
	}
	usedPending := map[string]bool{}
	var reports []string
	for _, f := range found {
		key := f.file + "\x00" + f.name
		if _, ok := pending[key]; ok {
			usedPending[key] = true
			continue
		}
		reports = append(reports, fmt.Sprintf("%s:%d:%d: %s", f.file, f.line, f.col, f.name))
	}
	sort.Strings(reports)
	if len(reports) > 0 {
		t.Errorf("%d global name(s) a script reads are defined nowhere:\n  %s\n"+
			"Define it at a top level, use an existing global (status/statusErr report errors), or list a real browser API in testdata/jsglobals.txt.",
			len(reports), strings.Join(reports, "\n  "))
	}
	var stalePending []string
	for key, p := range pending {
		if !usedPending[key] {
			stalePending = append(stalePending, p.file+" "+p.name)
		}
	}
	sort.Strings(stalePending)
	if len(stalePending) > 0 {
		t.Errorf("testdata/jsundef_pending.txt still lists names the scripts no longer read; drop %s",
			strings.Join(stalePending, ", "))
	}

	// The allowlist is an allowlist, not a record: a name the scripts no
	// longer use goes, so a stale entry cannot hide a later bug.
	used := map[string]bool{}
	for _, p := range parsed {
		syntax.Inspect(p.node, func(n syntax.Node) bool {
			if id, ok := n.(*syntax.Ident); ok {
				used[id.Name] = true
			}
			return true
		})
	}
	var stale []string
	for name := range allowed {
		if !used[name] {
			stale = append(stale, name)
		}
	}
	sort.Strings(stale)
	if len(stale) > 0 {
		t.Errorf("testdata/jsglobals.txt names globals no script uses; drop %s", strings.Join(stale, ", "))
	}
}

// windowAssigned returns the property name of a `window.X = ...` or
// `globalThis.X = ...` assignment, with X a name or a string literal.
func windowAssigned(n syntax.Node) (string, bool) {
	a, ok := n.(*syntax.AssignExpr)
	if !ok {
		return "", false
	}
	m, ok := a.Target.(*syntax.MemberExpr)
	if !ok {
		return "", false
	}
	obj, ok := m.Object.(*syntax.Ident)
	if !ok || (obj.Name != "window" && obj.Name != "globalThis") {
		return "", false
	}
	switch prop := m.Prop.(type) {
	case *syntax.Ident:
		if !m.Computed {
			return prop.Name, true
		}
	case *syntax.StringLit:
		if m.Computed {
			return prop.Value, true
		}
	}
	return "", false
}

// pageScriptSrc is one script file and how the page loads it.
type pageScriptSrc struct {
	name   string // path under assets/, as reported
	src    string
	module bool // an ES module, loaded with import()
}

// loadPageScripts finds every .js under assets and decides how the page
// runs it: index.html's <script src> and the classic scripts app.js adds
// with a <script> element share the page's global scope; the files app.js
// imports are ES modules, with a scope of their own. A file loaded neither
// way fails the test, so a new script cannot skip the guard.
func loadPageScripts() ([]pageScriptSrc, error) {
	fsys := staticFS()
	var names []string
	err := fs.WalkDir(fsys, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(name, ".js") {
			names = append(names, name)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(names)
	raw := map[string]string{}
	for _, name := range names {
		b, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, err
		}
		raw[name] = string(b)
	}
	html, err := fs.ReadFile(fsys, "index.html")
	if err != nil {
		return nil, err
	}

	srcTag := regexp.MustCompile(`<script[^>]*\bsrc=["']([^"']+\.js)["']`)
	srcSet := regexp.MustCompile(`\.src\s*=\s*["']([^"']+\.js)["']`)
	importCall := regexp.MustCompile(`\bimport\(\s*["']([^"']+\.js)["']\s*\)`)
	staticImport := regexp.MustCompile(`\b(?:import|export)\b[^;\n]*?\bfrom\s*["']([^"']+\.js)["']|\bimport\s+["']([^"']+\.js)["']`)

	classic := map[string]bool{}
	for _, m := range srcTag.FindAllStringSubmatch(string(html), -1) {
		if p := localScriptPath("index.html", m[1]); p != "" {
			classic[p] = true
		}
	}
	modules := map[string]bool{}
	for name, src := range raw {
		for _, m := range srcSet.FindAllStringSubmatch(src, -1) {
			if p := localScriptPath(name, m[1]); p != "" {
				classic[p] = true
			}
		}
		for _, m := range importCall.FindAllStringSubmatch(src, -1) {
			if p := localScriptPath(name, m[1]); p != "" {
				modules[p] = true
			}
		}
		for _, m := range staticImport.FindAllStringSubmatch(src, -1) {
			ref := m[1]
			if ref == "" {
				ref = m[2]
			}
			if p := localScriptPath(name, ref); p != "" {
				modules[p] = true
			}
		}
	}

	var out []pageScriptSrc
	var unclassified []string
	for _, name := range names {
		if classic[name] && modules[name] {
			return nil, fmt.Errorf("%s is loaded both as a classic script and as a module", name)
		}
		switch {
		case classic[name]:
			out = append(out, pageScriptSrc{name: name, src: raw[name]})
		case modules[name]:
			out = append(out, pageScriptSrc{name: name, src: raw[name], module: true})
		default:
			unclassified = append(unclassified, name)
		}
	}
	if len(unclassified) > 0 {
		return nil, fmt.Errorf("scripts loaded neither by a <script> tag nor import(); teach this test how the page runs them: %s",
			strings.Join(unclassified, ", "))
	}
	return out, nil
}

// localScriptPath resolves a script's address against the file that names
// it; "" for another origin or the host's own runtime.
func localScriptPath(from, ref string) string {
	if strings.HasPrefix(ref, "http:") || strings.HasPrefix(ref, "https:") || strings.HasPrefix(ref, "//") || strings.HasPrefix(ref, "/") {
		return ""
	}
	return path.Clean(path.Join(path.Dir(from), ref))
}

// nonReferenceIdents collects the identifiers that look like names but are
// not reads: non-computed member and property names, labels, and the
// operand of typeof, which asks whether a name exists and is meant to
// find none. Assignment targets stay: an update or a compound assignment
// of an undefined name throws, and a plain `x = 1` in sloppy code makes a
// global nobody declared.
func nonReferenceIdents(node syntax.Node) map[*syntax.Ident]bool {
	skip := map[*syntax.Ident]bool{}
	syntax.Inspect(node, func(n syntax.Node) bool {
		switch n := n.(type) {
		case *syntax.MemberExpr:
			if !n.Computed {
				if id, ok := n.Prop.(*syntax.Ident); ok {
					skip[id] = true
				}
			}
		case *syntax.Property:
			if !n.Computed {
				if id, ok := n.Key.(*syntax.Ident); ok {
					skip[id] = true
				}
			}
		case *syntax.ClassMember:
			if !n.Computed {
				if id, ok := n.Key.(*syntax.Ident); ok {
					skip[id] = true
				}
			}
		case *syntax.PatternProp:
			if !n.Computed {
				if id, ok := n.Key.(*syntax.Ident); ok {
					skip[id] = true
				}
			}
		case *syntax.Function:
			// A declaration's or named expression's own name is its
			// binding; a method's or getter's is the property name.
			// Neither is a read.
			if n.Name != nil {
				skip[n.Name] = true
			}
		case *syntax.Class:
			if n.Name != nil {
				skip[n.Name] = true
			}
		case *syntax.LabeledStmt:
			skip[n.Label] = true
		case *syntax.BreakStmt:
			if n.Label != nil {
				skip[n.Label] = true
			}
		case *syntax.ContinueStmt:
			if n.Label != nil {
				skip[n.Label] = true
			}
		case *syntax.UnaryExpr:
			if n.Op == syntax.KwTypeof {
				if id, ok := n.X.(*syntax.Ident); ok {
					skip[id] = true
				}
			}
		}
		return true
	})
	return skip
}

// pendingUndef is one bug the guard knows about but that another change
// owns: a file and the global it reads undefined.
type pendingUndef struct {
	file, name string
}

// readPending reads "file name # why" per line; blank lines and comments
// are ignored.
func readPending(name string) (map[string]pendingUndef, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	out := map[string]pendingUndef{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if i := strings.IndexByte(line, '#'); i >= 0 {
			line = strings.TrimSpace(line[:i])
		}
		fields := strings.Fields(line)
		if len(fields) != 2 {
			return nil, fmt.Errorf("%s: want \"file name\", got %q", name, line)
		}
		out[fields[0]+"\x00"+fields[1]] = pendingUndef{file: fields[0], name: fields[1]}
	}
	return out, sc.Err()
}

// readGlobalAllowlist reads one global name per line; blank lines and #
// comments are ignored.
func readGlobalAllowlist(name string) (map[string]bool, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	out := map[string]bool{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		out[line] = true
	}
	return out, sc.Err()
}

// globalsOutsideBrowser returns the allowlist names that browser_globals.txt
// does not name, sorted. An allowlist is only for what the runtime provides,
// so a page name here would quiet the guard for a real ReferenceError.
func globalsOutsideBrowser(allowed, browser map[string]bool) []string {
	var out []string
	for name := range allowed {
		if !browser[name] {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

func TestGlobalAllowlistNamesAreBrowserGlobals(t *testing.T) {
	allowed := map[string]bool{"Date": true, "toast": true, "window": true}
	browser := map[string]bool{"Date": true, "window": true}
	if got, want := globalsOutsideBrowser(allowed, browser), []string{"toast"}; !slices.Equal(got, want) {
		t.Errorf("outside the browser: got %v, want %v", got, want)
	}
	if got := globalsOutsideBrowser(map[string]bool{"Date": true}, browser); len(got) != 0 {
		t.Errorf("a name the browser provides was reported: %v", got)
	}
	if got := globalsOutsideBrowser(nil, browser); len(got) != 0 {
		t.Errorf("an empty allowlist was reported: %v", got)
	}
}
