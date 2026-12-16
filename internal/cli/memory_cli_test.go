package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/istoo/owl/internal/memory"
)

func captureStdout(t *testing.T, fn func() error) (string, error) {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	runErr := fn()
	w.Close()
	os.Stdout = old
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	r.Close()
	return buf.String(), runErr
}

func TestMemoryCLIAddListSearchGetForgetStatsPrune(t *testing.T) {
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("USERPROFILE", h)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(h, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(h, ".cache"))

	// Help prints memory usage without touching disk.
	out, err := captureStdout(t, func() error { return run([]string{"memory", "--help"}) })
	if err != nil || !strings.Contains(out, "owl memory") || !strings.Contains(out, "prune") {
		t.Fatalf("help: err=%v out=%q", err, out)
	}

	// Add two memories (one pinned rule with tags and why, one preference).
	out, err = captureStdout(t, func() error {
		return run([]string{"memory", "add", "Always", "use", "table-driven", "tests", "--kind", "rule", "--tag", "go,testing", "--why", "easier to extend", "--pin", "--json"})
	})
	if err != nil {
		t.Fatalf("add 1: %v", err)
	}
	var addRes struct {
		Memory memory.Memory `json:"memory"`
		Added  bool          `json:"added"`
	}
	if err := json.Unmarshal([]byte(out), &addRes); err != nil {
		t.Fatalf("add 1 json: %v (%s)", err, out)
	}
	if !addRes.Added || addRes.Memory.ID == "" || addRes.Memory.Kind != memory.Rule || !addRes.Memory.Pinned || addRes.Memory.Why != "easier to extend" {
		t.Fatalf("unexpected add result: %+v", addRes)
	}

	if _, err := captureStdout(t, func() error {
		return run([]string{"memory", "add", "Prefer concise Chinese explanations", "--kind", "preference"})
	}); err != nil {
		t.Fatalf("add 2: %v", err)
	}

	// List filtered by kind.
	out, err = captureStdout(t, func() error {
		return run([]string{"memory", "list", "--kind", "rule", "--json"})
	})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	var listed []memory.Memory
	if err := json.Unmarshal([]byte(out), &listed); err != nil || len(listed) != 1 || listed[0].ID != addRes.Memory.ID {
		t.Fatalf("list json: err=%v listed=%+v", err, listed)
	}

	// Search by words.
	out, err = captureStdout(t, func() error {
		return run([]string{"memory", "search", "table-driven", "--json"})
	})
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	var hits []memory.Hit
	if err := json.Unmarshal([]byte(out), &hits); err != nil || len(hits) == 0 || hits[0].ID != addRes.Memory.ID {
		t.Fatalf("search json: err=%v hits=%+v", err, hits)
	}

	// Get one memory.
	out, err = captureStdout(t, func() error {
		return run([]string{"memory", "get", addRes.Memory.ID})
	})
	if err != nil || !strings.Contains(out, "easier to extend") || !strings.Contains(out, "go, testing") {
		t.Fatalf("get: err=%v out=%q", err, out)
	}

	// Stats reports total and kind counts.
	out, err = captureStdout(t, func() error {
		return run([]string{"memory", "stats", "--json"})
	})
	if err != nil {
		t.Fatalf("stats: %v", err)
	}
	var st struct {
		Total  int            `json:"total"`
		Pinned int            `json:"pinned"`
		Kind   map[string]int `json:"kind"`
	}
	if err := json.Unmarshal([]byte(out), &st); err != nil || st.Total != 2 || st.Pinned != 1 || st.Kind["rule"] != 1 {
		t.Fatalf("stats: err=%v st=%+v", err, st)
	}

	// Forget archives the memory; list --status active no longer shows it.
	if _, err := captureStdout(t, func() error {
		return run([]string{"memory", "forget", addRes.Memory.ID})
	}); err != nil {
		t.Fatalf("forget: %v", err)
	}
	out, err = captureStdout(t, func() error {
		return run([]string{"memory", "list", "--json"})
	})
	if err != nil {
		t.Fatalf("list after forget: %v", err)
	}
	if err := json.Unmarshal([]byte(out), &listed); err != nil || len(listed) != 1 {
		t.Fatalf("expected 1 active memory after forget, got %+v", listed)
	}

	// Hard forget deletes it for good.
	if _, err := captureStdout(t, func() error {
		return run([]string{"memory", "forget", "--hard", addRes.Memory.ID})
	}); err != nil {
		t.Fatalf("hard forget: %v", err)
	}
	if _, err := memory.Get(addRes.Memory.ID); err != memory.ErrNotFound {
		t.Fatalf("expected ErrNotFound after hard forget, got %v", err)
	}

	// Prune runs cleanly.
	out, err = captureStdout(t, func() error {
		return run([]string{"memory", "prune", "--json"})
	})
	if err != nil || !strings.Contains(out, "\"archived\"") {
		t.Fatalf("prune: err=%v out=%q", err, out)
	}
}
