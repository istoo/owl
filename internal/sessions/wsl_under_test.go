package sessions

import "testing"

// under decides which distro a session's file belongs to; it must be at a
// folder boundary, must see through "..", must not panic on a folder it
// was given as empty, and keeps WSL's case-insensitive paths on every
// host (a Windows listing read by an owl on another system).
func TestWSLUnderAtFolderBoundaries(t *testing.T) {
	for _, c := range []struct {
		name     string
		path, in string
		want     bool
	}{
		{"inside", `C:\Users\me\work\x`, `C:\Users\me`, true},
		{"itself", `C:\Users\me`, `C:\Users\me`, true},
		{"a longer name", `C:\Users\meevil`, `C:\Users\me`, false},
		{"escaping with ..", `C:\Users\me\..\evil`, `C:\Users\me`, false},
		{"case aside", `C:\Users\ME\work`, `c:\users\me`, true},
		{"a trailing separator", `C:\Users\me\work`, `C:\Users\me\`, true},
		{"unix paths too", "/home/me/work/x", "/home/me", true},
		{"unix, a longer name", "/home/meevil", "/home/me", false},
		{"no folder", "/home/me/x", "", false},
	} {
		if got := under(c.path, c.in); got != c.want {
			t.Errorf("%s: under(%q, %q) = %v, want %v", c.name, c.path, c.in, got, c.want)
		}
	}
}
