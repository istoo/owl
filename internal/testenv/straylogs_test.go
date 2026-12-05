package testenv

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// strayLogs lists the run logs left in the tree: a *.log file, or a
// .tmp* folder, anywhere but under testdata, node_modules, dist, .git and
// .claude. An agent that can't write to /tmp writes its go test output
// here, and one `git add -A` ships it (3 of 18 runs of the 12-05 agent
// ablation left .gw.log, .gw-race.log or .tmp-logs/ in the repo).
func strayLogs(root string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if d.IsDir() {
			switch name {
			case ".git", ".claude", "node_modules", "testdata", "dist":
				return filepath.SkipDir
			}
			if p != root && strings.HasPrefix(name, ".tmp") {
				rel, _ := filepath.Rel(root, p)
				out = append(out, filepath.ToSlash(rel)+"/")
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(name, ".log") {
			rel, _ := filepath.Rel(root, p)
			out = append(out, filepath.ToSlash(rel))
		}
		return nil
	})
	slices.Sort(out)
	return out, err
}

func TestStrayLogsFindsEach(t *testing.T) {
	root := t.TempDir()
	for _, f := range []string{
		".gw.log", "internal/gateway/race.log", ".tmp-logs/a.txt",
		"internal/x/testdata/fixture.log", "node_modules/p/npm.log", "internal/x/ok.go",
	} {
		p := filepath.Join(root, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := strayLogs(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{".gw.log", ".tmp-logs/", "internal/gateway/race.log"}
	if !slices.Equal(got, want) {
		t.Fatalf("strayLogs = %q, want %q", got, want)
	}
}

// TestNoStrayLogsHere fails while a run's log sits in this tree: move it
// to $TMPDIR, or delete it, before committing.
func TestNoStrayLogsHere(t *testing.T) {
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root, module, ok := findModule(dir)
	if !ok || module != owlModule {
		t.Fatalf("not inside %s", owlModule)
	}
	got, err := strayLogs(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) > 0 {
		t.Fatalf("run logs left in the tree (write them under $TMPDIR, not the repo):\n\t%s", strings.Join(got, "\n\t"))
	}
}
