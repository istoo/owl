package testenv

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// Every hand-built transport or dialer in the tree is either the one
// dialguard wraps or named in dialAllowed with why. dialHere checks the
// package a change runs; this checks every package, including one whose
// tests go elsewhere.
func TestEveryDialSiteIsAllowed(t *testing.T) {
	root, ok := moduleRoot()
	if !ok {
		t.Fatal("no module root")
	}
	seen := map[string]bool{}
	var bad []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch name := d.Name(); {
			case p != root && (strings.HasPrefix(name, ".") || name == "node_modules" || name == "vendor" || name == "third_party" || name == "testdata"):
				return filepath.SkipDir
			}
			return nil
		}
		name := d.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		src, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		for _, site := range DialSites(filepath.ToSlash(rel), src) {
			seen[site.String()] = true
			if _, ok := dialAllowed[site.String()]; !ok {
				bad = append(bad, site.String())
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(bad)
	if len(bad) > 0 {
		t.Fatalf("transports and dialers built by hand, not in dialAllowed:\n\t%s", strings.Join(bad, "\n\t"))
	}
	var stale []string
	for key := range dialAllowed {
		if !seen[key] {
			stale = append(stale, key)
		}
	}
	sort.Strings(stale)
	if len(stale) > 0 {
		t.Fatalf("dialAllowed names sites that no longer exist:\n\t%s", strings.Join(stale, "\n\t"))
	}
}
