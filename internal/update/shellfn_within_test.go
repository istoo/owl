package update

import (
	"os"
	"path/filepath"
	"testing"
)

// A profile is in the home when it is below it, at a folder boundary. A
// folder whose name starts with ".." is an ordinary name, not the parent:
// ~/..profiles/zshrc is in the home.
func TestFnInHomeReadsDotDotNamesAsNames(t *testing.T) {
	home := t.TempDir()
	was := fnHome
	fnHome = func() string { return home }
	t.Cleanup(func() { fnHome = was })

	inside := filepath.Join(home, "..profiles", "zshrc")
	if err := os.MkdirAll(filepath.Dir(inside), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(inside, []byte("#\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !fnInHome(inside) {
		t.Errorf("%s is in the home, at a folder boundary", inside)
	}
	if fnInHome(home) {
		t.Error("the home folder itself is not a file in it")
	}
	if fnInHome(filepath.Join(home, "..", "outside")) {
		t.Error("a path that leaves the home is not in it")
	}
}
