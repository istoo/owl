package testenv

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// TestKillByNameHitsNamesCommandsOnly holds the scan: pkill, killall and
// taskkill /IM are hits in the fields a cleanup runs from, a comment line
// and a binary file are not.
func TestKillByNameHitsNamesCommandsOnly(t *testing.T) {
	root := t.TempDir()
	write := func(name, body string) {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("scripts/a.sh", "#!/bin/sh\npkill owl\n")
	write("scripts/b.sh", "#!/bin/sh\n# pkill owl is never the way\n")
	write("Makefile", "clean:\n\tkillall owl\n")
	write("build/notes.txt", "taskkill /IM owl.exe /F\n")
	write("internal/gui/tests/a.cjs", "// killall owl\nconst pkill = 1\n")
	write(".github/workflows/a.yml", "run: echo ok\n")
	write("scripts/bin.dat", "pkill\x00owl\n")
	got, err := killByNameHits(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"Makefile:2: killall owl",
		"build/notes.txt:1: taskkill /IM owl.exe /F",
		"internal/gui/tests/a.cjs:2: const pkill = 1",
		"scripts/a.sh:2: pkill owl",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// TestFilterKillByNameNamesBothSides holds the allowlist's two jobs.
func TestFilterKillByNameNamesBothSides(t *testing.T) {
	was := killByNameAllowed
	t.Cleanup(func() { killByNameAllowed = was })
	killByNameAllowed = map[string]string{
		"scripts/kept.sh:9": "kills the fixture it started",
		"scripts/gone.sh:3": "already fixed",
	}
	unexpected, stale := filterKillByName([]string{
		"scripts/kept.sh:9: pkill fixture",
		"scripts/new.sh:1: killall owl",
	})
	if want := []string{"scripts/new.sh:1: killall owl"}; !reflect.DeepEqual(unexpected, want) {
		t.Errorf("unexpected = %q, want %q", unexpected, want)
	}
	if len(stale) != 1 || !strings.Contains(stale[0], "scripts/gone.sh:3") {
		t.Errorf("stale = %q, want the scripts/gone.sh entry", stale)
	}
}

// TestNoKillingByProcessName fails when a script, build file, the Makefile,
// a GUI test or a workflow kills a process by name: another session's run
// or a user's program can share the name. A run ends its own tree by pid.
func TestNoKillingByProcessName(t *testing.T) {
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root, module, ok := findModule(dir)
	if !ok || module != owlModule {
		t.Fatalf("not inside %s", owlModule)
	}
	hits, err := killByNameHits(root)
	if err != nil {
		t.Fatal(err)
	}
	unexpected, stale := filterKillByName(hits)
	var problems []string
	if len(unexpected) > 0 {
		problems = append(problems, "a cleanup kills by process name, which can reach another run's or the user's process; end the tree it started by pid:\n\t"+strings.Join(unexpected, "\n\t"))
	}
	if len(stale) > 0 {
		problems = append(problems, "a killByNameAllowed entry no longer matches; drop it:\n\t"+strings.Join(stale, "\n\t"))
	}
	if len(problems) > 0 {
		t.Fatalf("%s", strings.Join(problems, "\n"))
	}
}
