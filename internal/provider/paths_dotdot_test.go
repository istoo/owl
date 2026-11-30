package provider

import (
	"os"
	"path/filepath"
	"testing"
)

// A home owl made for a Kiro account is removed when it is below the
// accounts folder. A folder whose name starts ".." is an ordinary name:
// "<accounts>/..foo" is one of them, not the parent.
func TestRemoveKiroHomeReadsDotDotNamesAsNames(t *testing.T) {
	home := filepath.Join(kiroAccountsDir(), "..foo")
	if err := os.MkdirAll(home, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(home) })
	removeKiroHome(home)
	if _, err := os.Stat(home); !os.IsNotExist(err) {
		t.Errorf("%s was not removed: %v", home, err)
	}
	// the accounts folder itself is not a home
	accounts := kiroAccountsDir()
	if err := os.MkdirAll(accounts, 0o700); err != nil {
		t.Fatal(err)
	}
	removeKiroHome(accounts)
	if _, err := os.Stat(accounts); err != nil {
		t.Errorf("the accounts folder itself was removed: %v", err)
	}
}

// The same for a saved Claude account's folder: one level below the
// accounts root, a ".."-named folder included.
func TestClaudeTrustFolderReadsDotDotNamesAsNames(t *testing.T) {
	dir := filepath.Join(claudeDirsRoot(), "..foo")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	if err := ClaudeTrustFolder(dir); err != nil {
		t.Errorf("ClaudeTrustFolder(%q) = %v, want nil", dir, err)
	}
	if err := ClaudeTrustFolder(filepath.Join(claudeDirsRoot(), "..", "outside")); err == nil {
		t.Error("a folder outside the accounts root was accepted")
	}
}
