package pii

import (
	"os"
	"path/filepath"
	"testing"
)

// found-<model>.bin is what a model found before a restart, kept so a
// history isn't read again. It was read once: a first look that failed
// was recorded as read, so the file was never looked at again, though a
// later read would have worked.

func TestLoadCacheUnreadableFileReadAgain(t *testing.T) {
	was := cacheLookRetry.Load()
	cacheLookRetry.Store(0)
	t.Cleanup(func() { cacheLookRetry.Store(was) })
	dir := t.TempDir()
	b := &backend{cache: newLRU(10), disk: new(diskState), path: func() string { return filepath.Join(dir, "found.bin") }}
	p := b.path()
	// a directory where the file belongs: a read that fails, as a file
	// being renamed over on Windows does
	if err := os.Mkdir(p, 0o700); err != nil {
		t.Fatal(err)
	}
	b.loadCache()
	if n := b.cache.ll.Len(); n != 0 {
		t.Fatalf("a path that couldn't be read loaded %d entries", n)
	}
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, encodeCache(sampleLRU(1)), 0o600); err != nil {
		t.Fatal(err)
	}
	b.loadCache()
	if n := b.cache.ll.Len(); n != 1 {
		t.Fatalf("found-*.bin was never read again: a read that failed stood as its path (loaded %d entries)", n)
	}
}
