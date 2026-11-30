package library

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// #595: a copy onto the very folder, spelled with another case, emptied
// each file as it copied it. The two spellings are one folder on a disk
// that ignores case, which a Mac's does by default and Windows's always;
// a case-sensitive volume has them as two folders and is left out.
func TestCopyDirOntoItselfOtherCase(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
		t.Skip("only file systems that ignore case")
	}
	from := filepath.Join(t.TempDir(), "Skills")
	if err := os.MkdirAll(from, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(from, "a.txt")
	if err := os.WriteFile(file, []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	to := filepath.Join(filepath.Dir(from), "SKILLS")
	if fi, err := os.Stat(to); err != nil || !fi.IsDir() {
		t.Skip("a case-sensitive volume: the two spellings are two folders")
	}
	if err := copyDir(from, to); err == nil {
		t.Error("copied onto itself through another case")
	}
	if b, err := os.ReadFile(file); err != nil || string(b) != "hello\n" {
		t.Errorf("a.txt is now %q (%v)", b, err)
	}
}
