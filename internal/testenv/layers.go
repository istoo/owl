package testenv

import (
	"bufio"
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// layersFile is the one authority for owl's dependency direction: a
// `tier N name` line starts a tier, and each following line is a package
// path. A package imports only packages at its own tier or below.
const layersFile = "docs/architecture/layers.txt"

// owlModule stops the upward search for go.mod in layersHere.
const owlModule = "github.com/istoo/owl"

// LayerViolations checks every package under root against
// docs/architecture/layers.txt and lists each import of a package at a
// higher tier, and each package the table doesn't name. The package's own
// test and layersHere check the package a change runs; this is the whole
// tree, for TestLayersHold.
//
// Every non-test .go file counts, whatever its build tags: a Windows-only
// import is still a dependency, and the platform a test mentions must not
// decide whether the rule is checked. An error means the check could not
// be made (the tree, go.mod or the table could not be read or parsed), and
// is never a pass.
func LayerViolations(root string) ([]string, error) {
	module, err := goModModule(filepath.Join(root, "go.mod"))
	if err != nil {
		return nil, err
	}
	tiers, err := parseLayers(root)
	if err != nil {
		return nil, err
	}
	pkgs, err := modulePackages(root)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, pkg := range sortedKeys(pkgs) {
		from, ok := tiers[pkg]
		if !ok {
			// layerTableProblems names it; an import can't be judged
			// against a tier that isn't there.
			continue
		}
		imports, err := packageImports(pkgs[pkg], module)
		if err != nil {
			return nil, err
		}
		for _, imp := range imports {
			to, ok := tiers[imp]
			if !ok {
				out = append(out, fmt.Sprintf("%s imports %s, which is not in %s", pkg, imp, layersFile))
				continue
			}
			if to > from {
				out = append(out, layerViolation(pkg, from, imp, to))
			}
		}
	}
	return out, nil
}

// layerTableProblems holds the table itself: every package under root must
// be listed, and every path it names must be a package. It is separate
// from the direction check so TestLayersHold can name both kinds, and so
// a package's own run reports its own absence in layersHere.
func layerTableProblems(root string) ([]string, error) {
	if _, err := goModModule(filepath.Join(root, "go.mod")); err != nil {
		return nil, err
	}
	tiers, err := parseLayers(root)
	if err != nil {
		return nil, err
	}
	pkgs, err := modulePackages(root)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, pkg := range sortedKeys(pkgs) {
		if _, ok := tiers[pkg]; !ok {
			out = append(out, fmt.Sprintf("%s is a package but is not in %s: give it a tier", pkg, layersFile))
		}
	}
	table := make([]string, 0, len(tiers))
	for pkg := range tiers {
		table = append(table, pkg)
	}
	sort.Strings(table)
	for _, pkg := range table {
		if _, ok := pkgs[pkg]; !ok {
			out = append(out, fmt.Sprintf("%s names %s, which is not a package", layersFile, pkg))
		}
	}
	return out, nil
}

// layersHere checks the package being tested against the same table. go
// test runs a package's tests in its own folder, so this fails the run of
// the package that added the import. TestLayersHold checks every package,
// but a change runs its own packages, and that guard has been missed
// before (TestNoEagerPackageRegexps, which eagerHere also covers for this
// reason).
func layersHere() error {
	dir, err := os.Getwd()
	if err != nil {
		return nil
	}
	root, module, ok := findModule(dir)
	if !ok || module != owlModule {
		return nil
	}
	tiers, err := parseLayers(root)
	if err != nil {
		return fmt.Errorf("%s: %v", layersFile, err)
	}
	rel, err := filepath.Rel(root, dir)
	if err != nil {
		return nil
	}
	pkg := filepath.ToSlash(rel)
	from, ok := tiers[pkg]
	if !ok {
		return fmt.Errorf("%s is not in %s: give it a tier", pkg, layersFile)
	}
	imports, err := packageImports(dir, module)
	if err != nil {
		return err
	}
	var bad []string
	for _, imp := range imports {
		to, ok := tiers[imp]
		if !ok {
			bad = append(bad, fmt.Sprintf("%s imports %s, which is not in %s", pkg, imp, layersFile))
			continue
		}
		if to > from {
			bad = append(bad, layerViolation(pkg, from, imp, to))
		}
	}
	if len(bad) == 0 {
		return nil
	}
	return fmt.Errorf("a package imports only packages at its own tier or below (%s):\n\t%s", layersFile, strings.Join(bad, "\n\t"))
}

// layerViolation says which package reached over its tier, both tiers, and
// the two ways out.
func layerViolation(pkg string, from int, imp string, to int) string {
	return fmt.Sprintf("%s (tier %d) imports %s (tier %d): move the shared part down to a lower tier, or change a tier in %s and say why in the commit", pkg, from, imp, to, layersFile)
}

// parseLayers reads the tier of each package from root's layers.txt. A
// table that can't be read or parsed is an error, not an empty table.
func parseLayers(root string) (map[string]int, error) {
	f, err := os.Open(filepath.Join(root, filepath.FromSlash(layersFile)))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	tiers := map[string]int{}
	tier := -1
	sc := bufio.NewScanner(f)
	for line := 1; sc.Scan(); line++ {
		s := strings.TrimSpace(sc.Text())
		if s == "" || strings.HasPrefix(s, "#") {
			continue
		}
		fields := strings.Fields(s)
		if fields[0] == "tier" {
			if len(fields) < 2 {
				return nil, fmt.Errorf("%s:%d: a tier line needs a number", layersFile, line)
			}
			n, err := strconv.Atoi(fields[1])
			if err != nil || n < 0 {
				return nil, fmt.Errorf("%s:%d: tier %q is not a tier number", layersFile, line, fields[1])
			}
			tier = n
			continue
		}
		if tier < 0 {
			return nil, fmt.Errorf("%s:%d: %s comes before any tier line", layersFile, line, s)
		}
		if len(fields) != 1 {
			return nil, fmt.Errorf("%s:%d: %q is not one package path", layersFile, line, s)
		}
		if _, dup := tiers[fields[0]]; dup {
			return nil, fmt.Errorf("%s:%d: %s is listed twice", layersFile, line, fields[0])
		}
		tiers[fields[0]] = tier
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return tiers, nil
}

// goModModule is the module path declared in the go.mod at path.
func goModModule(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	module, ok := moduleLine(b)
	if !ok {
		return "", fmt.Errorf("%s has no module line", path)
	}
	return module, nil
}

// moduleLine takes the module path from a go.mod's bytes.
func moduleLine(b []byte) (string, bool) {
	for _, line := range strings.Split(string(b), "\n") {
		s := strings.TrimSpace(line)
		if s == "" || strings.HasPrefix(s, "//") {
			continue
		}
		f := strings.Fields(s)
		if len(f) == 2 && f[0] == "module" {
			return f[1], true
		}
		return "", false
	}
	return "", false
}

// findModule walks up from dir to the module that holds it.
func findModule(dir string) (root, module string, ok bool) {
	for {
		if b, err := os.ReadFile(filepath.Join(dir, "go.mod")); err == nil {
			m, ok := moduleLine(b)
			if !ok {
				return "", "", false
			}
			return dir, m, true
		}
		up := filepath.Dir(dir)
		if up == dir {
			return "", "", false
		}
		dir = up
	}
}

// modulePackages maps each package path under root to its folder. A folder
// is a package when it holds a .go file, other than a generator marked
// `//go:build ignore`; a nested go.mod starts another module, not this
// one. Folders are found by walking, so the set doesn't change with the
// platform a test runs on.
func modulePackages(root string) (map[string]string, error) {
	pkgs := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			return nil
		}
		if p != root {
			switch name := d.Name(); {
			case name == "testdata", name == "node_modules", name == "vendor", strings.HasPrefix(name, "."):
				return fs.SkipDir
			}
			if _, err := os.Stat(filepath.Join(p, "go.mod")); err == nil {
				return fs.SkipDir
			}
		}
		ok, err := hasPackageFiles(p)
		if err != nil {
			return err
		}
		if !ok {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		pkgs[filepath.ToSlash(rel)] = p
		return nil
	})
	return pkgs, err
}

// hasPackageFiles says whether dir is a package: it holds a .go file that
// is not a `//go:build ignore` generator. A test-only package counts (go
// list names it, and the table must name it too), though its tests import
// nothing the rule judges.
func hasPackageFiles(dir string) (bool, error) {
	es, err := os.ReadDir(dir)
	if err != nil {
		return false, err
	}
	for _, e := range es {
		n := e.Name()
		if e.IsDir() || !strings.HasSuffix(n, ".go") {
			continue
		}
		if ignoredFile(filepath.Join(dir, n)) {
			continue
		}
		return true, nil
	}
	return false, nil
}

// ignoredFile says whether a .go file carries the `ignore` build tag,
// which keeps a generator out of the package set as Go's own `./...`
// does.
func ignoredFile(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		s := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(s, "package ") {
			return false
		}
		if s == "//go:build ignore" || s == "// +build ignore" {
			return true
		}
	}
	return false
}

// packageImports lists the module's own packages that the package in dir
// imports, as paths from the module root ("." for the root package). Every
// non-test .go file counts, again whatever its build tags; test imports
// don't, since a test may know more than the package it tests.
func packageImports(dir, module string) ([]string, error) {
	es, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	set := map[string]bool{}
	fset := token.NewFileSet()
	for _, e := range es {
		n := e.Name()
		if e.IsDir() || !strings.HasSuffix(n, ".go") || strings.HasSuffix(n, "_test.go") {
			continue
		}
		p := filepath.Join(dir, n)
		f, err := parser.ParseFile(fset, p, nil, parser.ImportsOnly|parser.SkipObjectResolution)
		if err != nil {
			return nil, fmt.Errorf("%s: %v", p, err)
		}
		for _, imp := range f.Imports {
			v, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				return nil, fmt.Errorf("%s: %v", p, err)
			}
			switch {
			case v == module:
				set["."] = true
			case strings.HasPrefix(v, module+"/"):
				set[strings.TrimPrefix(v, module+"/")] = true
			}
		}
	}
	out := make([]string, 0, len(set))
	for p := range set {
		out = append(out, p)
	}
	sort.Strings(out)
	return out, nil
}

// sortedKeys is a package map's keys in order, so a failure reads the same
// each run.
func sortedKeys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
