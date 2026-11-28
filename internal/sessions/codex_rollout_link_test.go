package sessions

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// headProviderEdit is the page's edit of a rollout's session_meta as
// editRollout takes it: the provider on the line rewritten and padded to
// the line's length, as a rollout's places by byte need.
func headProviderEdit(to string) func() func(line []byte, paged bool) ([]byte, bool) {
	return func() func(line []byte, paged bool) ([]byte, bool) {
		return func(line []byte, paged bool) ([]byte, bool) {
			if !isMetaLine(line) {
				return line, false
			}
			out := bytes.Replace(line, []byte(`"model_provider":"openai"`), []byte(`"model_provider":"`+to+`"`), 1)
			if bytes.Equal(out, line) {
				return line, false
			}
			return fitLine(line, out, paged)
		}
	}
}

// A rollout editRollout writes behind a link is written through it: the
// file the link names takes the change, and the link stays.
func TestEditRolloutWritesThroughALink(t *testing.T) {
	whole, _, _ := rolloutFixture(t)
	b := bytes.Replace(whole, []byte(`"model_provider":"owl"`), []byte(`"model_provider":"openai"`), 1)
	home, linkDir := t.TempDir(), t.TempDir()
	target := filepath.Join(home, "sessions", "2026", "09", "20", fixtureRolloutName())
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, target, b, 0o644, rolloutMod)
	link := filepath.Join(linkDir, fixtureRolloutName())
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(home, "thread-writer-locks"), 0o755); err != nil {
		t.Fatal(err)
	}

	changed, err := editRollout(context.Background(), home, link, headProviderEdit("owl"))
	if err != nil || !changed {
		t.Fatalf("changed %v, err %v", changed, err)
	}
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&fs.ModeSymlink == 0 {
		t.Fatalf("%s is no longer a link: %v %v", link, fi, err)
	}
	if got := readFile(t, target); !bytes.Contains(got, []byte(`"model_provider":"owl"`)) {
		t.Fatalf("the file it names wasn't changed:\n%s", got)
	}
	if fi, _ := os.Stat(target); !fi.ModTime().Equal(rolloutMod) {
		t.Errorf("its time became %v, want %v", fi.ModTime(), rolloutMod)
	}
}

// rewriteCodexProvider writes a rollout behind a link through it too.
func TestRewriteCodexProviderWritesThroughALink(t *testing.T) {
	whole, _, _ := rolloutFixture(t)
	b := bytes.Replace(whole, []byte(`"model_provider":"owl"`), []byte(`"model_provider":"openai"`), 1)
	dir, linkDir := t.TempDir(), t.TempDir()
	target := filepath.Join(dir, fixtureRolloutName())
	mustWrite(t, target, b, 0o600, rolloutMod)
	link := filepath.Join(linkDir, fixtureRolloutName())
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink: %v", err)
	}

	changed, kept, err := rewriteCodexProvider(link, "owl")
	if err != nil || !changed || kept {
		t.Fatalf("changed %v, kept %v, err %v", changed, kept, err)
	}
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&fs.ModeSymlink == 0 {
		t.Fatalf("%s is no longer a link: %v %v", link, fi, err)
	}
	if got := readFile(t, target); !bytes.Contains(got, []byte(`"model_provider":"owl"`)) {
		t.Fatalf("the file it names wasn't changed:\n%s", got)
	}
	fi, _ := os.Stat(target)
	if fi.Mode().Perm() != 0o600 {
		t.Errorf("its mode became %v, want 0600", fi.Mode().Perm())
	}
	if !fi.ModTime().Equal(rolloutMod) {
		t.Errorf("its time became %v, want %v", fi.ModTime(), rolloutMod)
	}
}
