package library

import (
	"os"
	"path/filepath"
	"testing"
)

// npxBin takes a package's bin from its package.json. A bin below a folder
// whose name starts with ".." is still in the package: "..foo.js" is a file
// name, not the parent folder.
func TestNpxBinReadsDotDotNamesAsNames(t *testing.T) {
	dir := t.TempDir()
	pkg := filepath.Join(dir, "node_modules", "pkg")
	if err := os.MkdirAll(pkg, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkg, "package.json"), []byte(`{"name":"pkg","bin":"..foo.js"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(pkg, "..foo.js")
	if err := os.WriteFile(bin, []byte("#!/usr/bin/env node\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := npxBin(dir, "pkg"); got != bin {
		t.Errorf("npxBin(%q, pkg) = %q, want %q", dir, got, bin)
	}
}
