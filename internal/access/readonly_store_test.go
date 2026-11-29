package access

import (
	"errors"
	"os"
	"testing"
)

// A key store the user made read-only is theirs to unlock: a change is
// refused with the permission error, and the file keeps its keys.
// steady.WriteFile renames over a file, which its mode doesn't stop, so
// save asks first (backup's restore of keys relies on this too).
func TestReadOnlyStoreRefusesAChange(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if _, err := Update("add-key", Change{Name: "Kept"}); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(Path())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(Path(), 0o400); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(Path(), 0o600) })
	if f, err := os.OpenFile(Path(), os.O_WRONLY, 0); err == nil {
		f.Close()
		t.Skip("the file stays writable here (root)")
	}
	if _, err := Update("add-key", Change{Name: "New"}); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("a change to a read-only store: %v, want a permission error", err)
	}
	after, err := os.ReadFile(Path())
	if err != nil || string(after) != string(before) {
		t.Fatalf("the read-only store was written over: %v", err)
	}
}
