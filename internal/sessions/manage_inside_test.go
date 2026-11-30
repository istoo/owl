package sessions

import "testing"

// sessionPaths promises none of the paths it returns is inside another
// (it says "none inside another"). The check must see through a ".." in
// a path, must know a root holds everything, and must not care whether a
// folder was written with a trailing separator.
func TestSessionPathInsideIsAtFolderBoundaries(t *testing.T) {
	for _, c := range []struct {
		name string
		p    string
		dirs []string
		want bool
	}{
		{"inside", "/work/a/b/c", []string{"/work/a/b"}, true},
		{"itself, already listed", "/work/a/b", []string{"/work/a/b"}, false},
		{"a longer name", "/work/a/bc", []string{"/work/a/b"}, false},
		{"escaping with ..", "/work/a/b/../c", []string{"/work/a/b"}, false},
		{"back inside with ..", "/work/a/b/../b/c", []string{"/work/a/b"}, true},
		{"the root holds it", "/work/a/b", []string{"/"}, true},
		{"a trailing separator in the folder", "/work/a/b/c", []string{"/work/a/b/"}, true},
		{"dot in the folder", "/work/a/b/c", []string{"/work/a/./b"}, true},
		{"none", "/work/a/b", nil, false},
	} {
		if got := inside(c.p, c.dirs); got != c.want {
			t.Errorf("%s: inside(%q, %v) = %v, want %v", c.name, c.p, c.dirs, got, c.want)
		}
	}
}
