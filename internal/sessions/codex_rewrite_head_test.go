package sessions

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// rolloutFixture is a Codex rollout as Codex writes one (testdata's, from
// codex-cli 0.99), its session_meta on the provider owl names, and that
// first line with the provider a move to a longer id writes: the bytes
// before and after.
func rolloutFixture(t *testing.T) (whole, was, now []byte) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "codex", "sessions", "2026", "09", "20",
		"rollout-2026-09-20T15-48-28-"+mgCX+".jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	const openai, owl = `"model_provider":"openai"`, `"model_provider":"owl"`
	if !bytes.Contains(b, []byte(openai)) {
		t.Fatal("the fixture's session_meta names no model_provider")
	}
	whole = bytes.Replace(b, []byte(openai), []byte(owl), 1)
	i := bytes.IndexByte(whole, '\n')
	if i < 0 {
		t.Fatal("the fixture's first line has no newline")
	}
	was = whole[:i]
	now = bytes.Replace(was, []byte(owl), []byte(openai), 1)
	if bytes.Equal(now, was) {
		t.Fatal("the fixture's first line names no model_provider to move")
	}
	return whole, was, now
}

func fixtureRolloutName() string {
	return "rollout-2026-09-20T15-48-28-" + mgCX + ".jsonl"
}

func mustWrite(t *testing.T, path string, b []byte, perm fs.FileMode, mod time.Time) {
	t.Helper()
	if err := os.WriteFile(path, b, perm); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, mod, mod); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

var rolloutMod = time.Date(2026, 3, 1, 9, 30, 0, 0, time.UTC)

// rewriteHead replaces the rollout at path with its first line rewritten,
// keeping the file's mode and time (a move of a thread on a shorter id to
// a longer one, RelabelCodexThreads). It leaves no temp file behind.
func TestRewriteHeadKeepsModeAndTime(t *testing.T) {
	whole, was, now := rolloutFixture(t)
	dir := t.TempDir()
	path := filepath.Join(dir, fixtureRolloutName())
	mustWrite(t, path, whole, 0o600, rolloutMod)

	if err := rewriteHead(path, was, now, rolloutMod); err != nil {
		t.Fatal(err)
	}
	want := append(append([]byte{}, now...), whole[len(was):]...)
	if got := readFile(t, path); !bytes.Equal(got, want) {
		t.Fatalf("the file became\n%s", got)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Errorf("its mode became %v, want 0600", fi.Mode().Perm())
	}
	if !fi.ModTime().Equal(rolloutMod) {
		t.Errorf("its time became %v, want %v", fi.ModTime(), rolloutMod)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, ".*")); len(left) > 0 {
		t.Errorf("left behind: %v", left)
	}
}

// A rollout the user keeps in a dotfiles repo and links to is the file at
// the end of the link: that file is written, and the link stays a link.
func TestRewriteHeadWritesThroughASymlink(t *testing.T) {
	whole, was, now := rolloutFixture(t)
	dir, linkDir := t.TempDir(), t.TempDir()
	target := filepath.Join(dir, fixtureRolloutName())
	mustWrite(t, target, whole, 0o644, rolloutMod)
	link := filepath.Join(linkDir, fixtureRolloutName())
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink: %v", err)
	}

	if err := rewriteHead(link, was, now, rolloutMod); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&fs.ModeSymlink == 0 {
		t.Fatalf("%s is no longer a link: %v %v", link, fi, err)
	}
	want := append(append([]byte{}, now...), whole[len(was):]...)
	if got := readFile(t, link); !bytes.Equal(got, want) {
		t.Fatalf("the file it names became\n%s", got)
	}
	if fi, _ := os.Stat(target); !fi.ModTime().Equal(rolloutMod) {
		t.Errorf("its time became %v, want %v", fi.ModTime(), rolloutMod)
	}
}

// A rollout with other hard links (a backup tool's cp -al, rsnapshot) is
// written in place, so every name has the new text: one renamed over
// would leave the others with the old.
func TestRewriteHeadKeepsHardLinksTogether(t *testing.T) {
	whole, was, now := rolloutFixture(t)
	dir := t.TempDir()
	path := filepath.Join(dir, fixtureRolloutName())
	mustWrite(t, path, whole, 0o644, rolloutMod)
	other := filepath.Join(t.TempDir(), fixtureRolloutName())
	if err := os.Link(path, other); err != nil {
		t.Skipf("hard link: %v", err)
	}

	if err := rewriteHead(path, was, now, rolloutMod); err != nil {
		t.Fatal(err)
	}
	want := append(append([]byte{}, now...), whole[len(was):]...)
	for _, p := range []string{path, other} {
		if got := readFile(t, p); !bytes.Equal(got, want) {
			t.Errorf("%s kept\n%s", p, got)
		}
	}
}

// A rewrite that changes nothing is not written at all: a new file in its
// place would wake every watcher of it for nothing.
func TestRewriteHeadLeavesTheSameBytesAlone(t *testing.T) {
	whole, was, _ := rolloutFixture(t)
	dir := t.TempDir()
	path := filepath.Join(dir, fixtureRolloutName())
	mustWrite(t, path, whole, 0o644, rolloutMod)
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}

	if err := rewriteHead(path, was, was, rolloutMod); err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(before, after) {
		t.Error("the file was replaced with the same bytes")
	}
	if !after.ModTime().Equal(rolloutMod) {
		t.Errorf("its time became %v, want %v", after.ModTime(), rolloutMod)
	}
}
