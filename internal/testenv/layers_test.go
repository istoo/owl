package testenv

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestLayersHold holds the whole tree to docs/architecture/layers.txt: the
// table names every package and no package that is gone, and no package
// imports one at a higher tier. A package's own run is checked by
// layersHere in RunIn; this covers the table itself and the packages whose
// tests don't run through RunIn. A read failure is a failure, not a pass.
func TestLayersHold(t *testing.T) {
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root, module, ok := findModule(dir)
	if !ok || module != owlModule {
		t.Skipf("not in owl's module (%q, %v)", module, ok)
	}
	problems, err := layerTableProblems(root)
	if err != nil {
		t.Fatal(err)
	}
	violations, err := LayerViolations(root)
	if err != nil {
		t.Fatal(err)
	}
	if all := append(problems, violations...); len(all) > 0 {
		t.Fatalf("the package layers don't hold (%s):\n\t%s", layersFile, strings.Join(all, "\n\t"))
	}
}

// TestLayerViolations builds a small module and holds the check to it: an
// import of a higher tier is named, whichever build tag or platform the
// file carries, an import of a lower tier passes, and a test file's
// import is not the package's.
func TestLayerViolations(t *testing.T) {
	root := t.TempDir()
	write := func(name, body string) {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	table := "tier 0 base\na\nb\ntier 1 config\nc\n"
	write("go.mod", "module example.com/x\n\ngo 1.26\n")
	write(layersFile, table)
	write("a/a.go", "package a\n\nimport _ \"example.com/x/b\"\n")
	write("a/z_windows.go", "//go:build windows\n\npackage a\n\nimport _ \"example.com/x/c\"\n")
	write("a/a_test.go", "package a\n\nimport _ \"example.com/x/c\"\n")
	write("b/b.go", "package b\n")
	write("c/c.go", "package c\n\nimport _ \"example.com/x/b\"\n")

	got, err := LayerViolations(root)
	if err != nil {
		t.Fatal(err)
	}
	want := "a (tier 0) imports c (tier 1)"
	if len(got) != 1 || !strings.Contains(got[0], want) {
		t.Fatalf("got %q, want one violation containing %q", got, want)
	}

	problems, err := layerTableProblems(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 0 {
		t.Fatalf("a complete table reported %q", problems)
	}

	write(layersFile, "tier 0 base\na\ntier 1 config\nc\ntier 2 shell\ngone\n")
	problems, err = layerTableProblems(root)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(problems, "\n")
	for _, want := range []string{"b is a package but is not in", "names gone, which is not a package"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("got %q, want %q", problems, want)
		}
	}
	if len(problems) != 2 {
		t.Fatalf("got %d problems, want 2: %q", len(problems), problems)
	}
}

// TestLayersUnreadableIsAnError holds a table that can't be read or parsed
// to an error, never an empty table that passes.
func TestLayersUnreadableIsAnError(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LayerViolations(root); err == nil {
		t.Fatal("a missing table passed")
	}
	p := filepath.Join(root, filepath.FromSlash(layersFile))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("internal/x\ntier 0 base\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LayerViolations(root); err == nil {
		t.Fatal("a package before any tier line passed")
	}
}
