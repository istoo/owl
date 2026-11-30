//go:build !windows

package appdir

import (
	"os"
	"path/filepath"
	"testing"
)

// A ~/.config the user can't write (sudo made it root's) is named as what
// blocks owl; a writable one, or one not there yet under a writable
// home, isn't; and a folder outside the home folder is never named.
func TestBlockedNamesTheFolderInTheWay(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root writes any folder")
	}
	UseExecutable("")
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_CACHE_HOME", "")
	if b := Blocked(); b != "" {
		t.Fatalf("Blocked = %q with nothing made yet, want empty", b)
	}
	cfg := filepath.Join(home, ".config")
	os.Mkdir(cfg, 0o555)
	t.Cleanup(func() { os.Chmod(cfg, 0o755) })
	if b := Blocked(); b != cfg {
		t.Fatalf("Blocked = %q, want %s", b, cfg)
	}
	if !Mine(cfg) {
		t.Fatal("Mine = false for the user's own folder")
	}
	if Own(cfg) || !Own(filepath.Join(cfg, "owl")) || !Own(filepath.Join(cfg, "owl", "x")) {
		t.Fatal("Own: only owl's own folder and what is in it")
	}
	os.Chmod(cfg, 0o755)
	if b := Blocked(); b != "" {
		t.Fatalf("Blocked = %q once writable, want empty", b)
	}
	outside := t.TempDir()
	os.Chmod(outside, 0o555)
	t.Cleanup(func() { os.Chmod(outside, 0o755) })
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(outside, "cfg"))
	if b := Blocked(); b != "" {
		t.Fatalf("Blocked = %q outside the home folder, want empty: not the user's to take back", b)
	}
}

// Only a folder inside the home folder is named, not the home folder
// itself: one the user can't write is no ~/.config sudo made, and not
// theirs to take back from here. The containment check counts a folder as
// inside itself, so this is said apart from it (pathwithin, batch 43).
func TestBlockedNeverNamesTheHomeFolder(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root writes any folder")
	}
	UseExecutable("")
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_CACHE_HOME", "")
	os.Chmod(home, 0o555)
	t.Cleanup(func() { os.Chmod(home, 0o755) })
	if b := Blocked(); b != "" {
		t.Fatalf("Blocked = %q for an unwritable home folder, want empty: only a folder inside it is named", b)
	}
}
