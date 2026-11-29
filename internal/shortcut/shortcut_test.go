package shortcut

import (
	"os"
	"path/filepath"
	"testing"
)

// TestRememberReplacesTheFileWhole checks that the state is replaced as a
// whole: a reader opening it while remember runs sees the old text or the
// new one, never the empty file an in-place write leaves between the
// truncate and the write.
func TestRememberReplacesTheFileWhole(t *testing.T) {
	dir := t.TempDir()
	state := filepath.Join(dir, "shortcut")
	if err := os.WriteFile(state, []byte("/old/owl\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(state)
	if err != nil {
		t.Fatal(err)
	}
	if err := remember(state, "/new/owl"); err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(state)
	if err != nil {
		t.Fatal(err)
	}
	if os.SameFile(before, after) {
		t.Error("remember wrote the file in place; a reader can see it half-written")
	}
	b, err := os.ReadFile(state)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != "/new/owl\n" {
		t.Errorf("state = %q, want %q", b, "/new/owl\n")
	}
	if perm := after.Mode().Perm(); perm != 0o644 {
		t.Errorf("mode = %o, want 644", perm)
	}
	temps, err := filepath.Glob(filepath.Join(dir, ".shortcut.*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(temps) != 0 {
		t.Errorf("temp files left behind: %v", temps)
	}
}

func TestTarget(t *testing.T) {
	for in, want := range map[string]string{
		`C:\Tools\owl-windows-amd64.exe`:          `C:\Tools\owl-windows-amd64.exe`,
		`C:\Tools\owl.exe.old`:                    `C:\Tools\owl.exe`,
		`C:\Tools\owl.exe.old-3`:                  `C:\Tools\owl.exe`,
		`C:\Tools\owl.exe.new`:                    `C:\Tools\owl.exe`,
		`C:\Tools\OWL.EXE.OLD`:                    `C:\Tools\OWL.EXE`,
		`C:\old\owl.exe`:                          `C:\old\owl.exe`,
		`C:\Tools\owl.exe.older`:                  `C:\Tools\owl.exe.older`,
		`/usr/local/bin/owl`:                      `/usr/local/bin/owl`,
		`C:\Users\me\Downloads\owl (1).exe.old-2`: `C:\Users\me\Downloads\owl (1).exe`,
	} {
		if got := Target(in); got != want {
			t.Errorf("Target(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestStale(t *testing.T) {
	exe := "/tools/owl.exe"
	for _, c := range []struct {
		target, dir string
		stale       bool
	}{
		{"", "", true},                         // no shortcut yet
		{"/tools/owl.exe", "/tools", false},    // already this one
		{"/TOOLS/Owl.EXE", "/Tools/", false},   // the same, in another case
		{"/downloads/owl.exe", "/tools", true}, // the exe was moved
		{"/tools/owl.exe", "/downloads", true}, // starts in another folder
		{"/tools/owl.exe", "", true},           // in no folder
	} {
		if got := Stale(c.target, c.dir, exe); got != c.stale {
			t.Errorf("Stale(%q, %q) = %v, want %v", c.target, c.dir, got, c.stale)
		}
	}
}

// Installed apps runs the exe it names, quoted, with the arguments the
// CLI opens the window on (the path has spaces under a user's name).
func TestUninstallCommand(t *testing.T) {
	got := UninstallCommand(`C:\Users\Ann Lee\AppData\Local\Programs\owl\owl.exe`)
	want := `"C:\Users\Ann Lee\AppData\Local\Programs\owl\owl.exe" uninstall --window`
	if got != want {
		t.Fatalf("UninstallCommand = %s, want %s", got, want)
	}
}
