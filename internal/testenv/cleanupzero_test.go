package testenv

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCleanupZeros(t *testing.T) {
	dir := t.TempDir()
	prod := `package x

var (
	m  = map[string]int{}
	z  map[string]int
	s  = []int{}
	fn = func() {}
	n  = 5
	t0 = 5
	p  = &struct {
		f map[string]int
		g map[string]int
	}{f: map[string]int{}}
)
`
	if err := os.WriteFile(filepath.Join(dir, "x.go"), []byte(prod), 0o644); err != nil {
		t.Fatal(err)
	}
	src := `package x

import (
	"os"
	"testing"
)

// TestMain's zero is the value a test starts with, so putting zero back is
// right even though the initializer was not zero.
func TestMain(m *testing.M) {
	t0 = 0
	os.Exit(m.Run())
}

func putBack() { m = nil }

func TestX(t *testing.T) {
	m = map[string]int{}
	t0 = 9
	t.Cleanup(func() { t0 = 0 })
	t.Cleanup(func() { m = nil })
	was := map[string]int{}
	t.Cleanup(func() { m = was })
	t.Cleanup(func() { z = nil })
	t.Cleanup(func() { s = nil })
	t.Cleanup(func() { p.f = nil })
	t.Cleanup(func() { p.g = nil })
	t.Cleanup(func() { fn = nil })
	t.Cleanup(func() { n = 0 })
	t.Cleanup(func() { m = map[string]int{} })
	t.Cleanup(putBack)
	defer func() { s = nil }()
}
`
	if err := os.WriteFile(filepath.Join(dir, "x_test.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, s := range CleanupZeros(dir) {
		got = append(got, s.Var)
	}
	want := []string{"m", "m", "s", "p.f", "fn", "n", "s"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestCleanupZeroAllowed(t *testing.T) {
	if _, ok := CleanupZeroAllowed("internal/x", CleanupZero{File: "x_test.go", Var: "m"}); ok {
		t.Error("an unlisted site is allowed")
	}
	// every site the guard found is fixed: a site that needs an entry
	// goes here with why, and the guard fails when the entry's site is gone
	if n := len(ListedCleanupZeros()); n != 0 {
		t.Errorf("%d listed sites; the repo's cleanups put back what they held", n)
	}
}

func TestCleanupZeroProblems(t *testing.T) {
	allowed := map[string]string{
		"pkg/pkg_test.go listed":  "put back around the test; the init makes it nil",
		"pkg/pkg_test.go gone":    "the site this names was removed",
		"elsewhere/x_test.go npx": "another package's entry",
	}
	got := cleanupZeroProblems(
		[]CleanupZero{{File: "pkg_test.go", Var: "listed"}, {File: "pkg_test.go", Var: "fresh"}},
		allowed, "pkg")
	want := "listed but absent: pkg/pkg_test.go gone\npkg/pkg_test.go:0:0 fresh"
	if strings.Join(got, "\n") != want {
		t.Fatalf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), want)
	}
}
