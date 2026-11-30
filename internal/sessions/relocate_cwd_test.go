package sessions

import (
	"path/filepath"
	"runtime"
	"testing"
)

// relocationCwd moves a session's working folder with its project. A
// project at a root ("/" or a drive's) holds every folder below it; a
// folder beside it is not moved; a ".." inside the working folder is
// resolved, not carried into the new path.
func TestRelocationCwdAtFolderBoundaries(t *testing.T) {
	root := "/"
	if runtime.GOOS == "windows" {
		root = `C:\`
	}
	from := filepath.Join(root, "work")
	to := filepath.Join(root, "new")
	sep := string(filepath.Separator)
	unclean := filepath.Join(from, "a") + sep + ".." + sep + "b"
	for _, c := range []struct {
		name, cwd, from, want string
		moved                 bool
	}{
		{"the project itself", from, from, to, true},
		{"below the project", filepath.Join(from, "a"), from, filepath.Join(to, "a"), true},
		{"beside the project", filepath.Join(root, "work2", "a"), from, filepath.Join(root, "work2", "a"), false},
		{"below a root project", filepath.Join(root, "work", "a"), root, filepath.Join(to, "work", "a"), true},
		{"a .. inside it, resolved", unclean, from, filepath.Join(to, "b"), true},
	} {
		got, moved := relocationCwd(c.cwd, c.from, to)
		if got != c.want || moved != c.moved {
			t.Errorf("%s: relocationCwd(%q, %q, %q) = %q, %v, want %q, %v", c.name, c.cwd, c.from, to, got, moved, c.want, c.moved)
		}
	}
}
