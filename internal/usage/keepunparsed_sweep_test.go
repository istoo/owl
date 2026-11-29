package usage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/istoo/owl/internal/sessions"
)

// Each of these writes a cache whole that its reader takes as nothing
// kept when it can't parse. The unparsable file is copied aside first
// (P41).

func sweepBad(t *testing.T, p string) []byte {
	t.Helper()
	bad := []byte("{not json")
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, bad, 0o600); err != nil {
		t.Fatal(err)
	}
	return bad
}

func sweepKept(t *testing.T, p string, bad []byte, v any) {
	t.Helper()
	names, err := filepath.Glob(p + ".bad-*")
	if err != nil || len(names) != 1 {
		t.Fatalf(".bad copies of %s = %v, %v", filepath.Base(p), names, err)
	}
	if kept, err := os.ReadFile(names[0]); err != nil || !slices.Equal(kept, bad) {
		t.Fatalf("kept aside %q, %v; want %q", kept, err, bad)
	}
	after, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(after, v); err != nil {
		t.Fatalf("%s after the write: %q, %v", filepath.Base(p), after, err)
	}
}

func TestEffortDiskWriteKeepsUnparsedFile(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	p := effortDiskPath()
	bad := sweepBad(t, p)
	sums := map[string][]sessions.ModelEffort{"m": {{Model: "m", Effort: "high"}}}
	if err := effortDiskWrite("k", time.Time{}, time.Time{}, sums); err != nil {
		t.Fatal(err)
	}
	var all []effortDiskEntry
	sweepKept(t, p, bad, &all)
	if len(all) != 1 || all[0].Key != "k" || all[0].Sums["m"][0].Effort != "high" {
		t.Fatalf("written: %+v", all)
	}
}

func TestPageDiskWriteKeepsUnparsedFile(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	p := pageDiskPath()
	bad := sweepBad(t, p)
	if err := pageDiskWrite("k", time.Time{}, time.Time{}, &chunkPart{}); err != nil {
		t.Fatal(err)
	}
	var all []pageDiskEntry
	sweepKept(t, p, bad, &all)
	if len(all) != 1 || all[0].Key != "k" {
		t.Fatalf("written: %+v", all)
	}
}

func TestWriteAsksKeepsUnparsedFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "catalog-asks-v1.json")
	bad := sweepBad(t, p)
	b, err := json.Marshal(catalogAsks{Base: "b", Checked: "c", Asks: map[string]string{"q": "a"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := writeAsks(p, b); err != nil {
		t.Fatal(err)
	}
	var st catalogAsks
	sweepKept(t, p, bad, &st)
	if st.Base != "b" || st.Asks["q"] != "a" {
		t.Fatalf("written: %+v", st)
	}
}

func TestWriteOutsideMarksKeepsUnparsedFile(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	p := outsidePath()
	bad := sweepBad(t, p)
	at := time.Now()
	if err := writeOutsideMarks(map[string]time.Time{"p\x00a": at}); err != nil {
		t.Fatal(err)
	}
	var m map[string]time.Time
	sweepKept(t, p, bad, &m)
	if _, ok := m["p\x00a"]; !ok {
		t.Fatalf("written: %+v", m)
	}
}

func TestCarrySaveKeepsUnparsedFile(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	carry.Lock()
	carry.path, carry.m, carry.dirty, carry.wroteAt = "", nil, false, time.Time{}
	carry.Unlock()
	t.Cleanup(func() {
		carry.Lock()
		carry.path, carry.m, carry.dirty, carry.wroteAt = "", nil, false, time.Time{}
		carry.Unlock()
	})
	p := carryPath()
	bad := sweepBad(t, p)
	carry.Lock()
	carry.path = p
	carry.m = map[string]carried{"k": {At: time.Now()}}
	carry.dirty = true
	carry.wroteAt = time.Time{}
	carry.Unlock()
	carrySave(time.Now())
	var m map[string]carried
	sweepKept(t, p, bad, &m)
	if _, ok := m["k"]; !ok {
		t.Fatalf("written: %+v", m)
	}
}
