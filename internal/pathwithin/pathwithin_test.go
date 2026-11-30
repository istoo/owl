package pathwithin

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestWithinAtFolderBoundaries(t *testing.T) {
	cases := []struct {
		p, dir string
		want   bool
	}{
		{"/a/b", "/a/b", true},        // itself
		{"/a/b/c", "/a/b", true},      // inside
		{"/a/b/c/d", "/a/b", true},    // deeper
		{"/a/bc", "/a/b", false},      // a longer name, not a child
		{"/a/b", "/a/bc", false},      // the other way
		{"/a/b/..foo", "/a/b", true},  // "..foo" is a name, not the parent
		{"/a/b/../c", "/a/b", false},  // Clean leaves it
		{"/a/b/../b/c", "/a/b", true}, // ...and this one comes back
		{"/a/b/", "/a/b", true},       // trailing separator
		{"/a/./b/c", "/a/b", true},    // a "." in the middle
		{"/a", "/", true},             // a root holds everything
		{"/", "/", true},              // and itself
		{"/a/b", "/", true},           // even a deep path
		{"", "/a", false},             // no path
		{"/a", "", false},             // no folder
		{"", "", false},               // neither
		{"b/c", "b", true},            // both relative
		{"b", "b/c", false},           // relative, the other way
		{".codex", ".", true},         // in the working folder
		{".", ".", true},              // the working folder itself
		{"..", ".", false},            // its parent is not in it
		{"../x", ".", false},          // nor a path through it
		{"..foo", ".", true},          // a name starting ".." is in it
		{"/a/b", "a", false},          // one whole, one not
		{"a", "/a/b", false},          // ...and the other way
	}
	for _, c := range cases {
		if got := Within(c.p, c.dir); got != c.want {
			t.Errorf("Within(%q, %q) = %v, want %v", c.p, c.dir, got, c.want)
		}
	}
}

func TestWithinCaseFollowsTheFileSystem(t *testing.T) {
	was := foldCase
	t.Cleanup(func() { foldCase = was })
	for _, c := range []struct {
		fold bool
		p    string
		want bool
	}{
		{true, "/Users/Me/Work/x", true},
		{false, "/Users/Me/Work/x", false},
		{true, "/Users/me/work", true}, // itself, spelled another way
		{false, "/Users/me/work", false},
	} {
		foldCase = c.fold
		if got := Within(c.p, "/users/me/work"); got != c.want {
			t.Errorf("foldCase=%v: Within(%q, /users/me/work) = %v, want %v", c.fold, c.p, got, c.want)
		}
	}
}

func TestWithinWindowsVolumes(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows paths")
	}
	for _, c := range []struct {
		p, dir string
		want   bool
	}{
		{`C:\Users\me\work`, `c:\users\ME`, true}, // case aside
		{`C:\Users\me`, `C:\Users`, true},
		{`C:\Users\meevil`, `C:\Users\me`, false}, // a boundary, not a prefix
		{`D:\Users\me`, `C:\Users`, false},        // another volume
	} {
		if got := Within(c.p, c.dir); got != c.want {
			t.Errorf("Within(%q, %q) = %v, want %v", c.p, c.dir, got, c.want)
		}
	}
}

func TestWithinRealPathAfterLinks(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "lib")
	if err := os.MkdirAll(filepath.Join(dir, "inner"), 0o755); err != nil {
		t.Fatal(err)
	}
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !Within(filepath.Join(real, "inner"), real) {
		t.Fatalf("%s/inner is in its real path %s", dir, real)
	}
}
