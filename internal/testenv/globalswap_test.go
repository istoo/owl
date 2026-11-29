package testenv

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGlobalSwaps(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "x_test.go")
	src := `package x

import (
	"net/http"
	"time"
)

func init() { time.Local = time.UTC }

func TestMain(m *testing.M) { http.DefaultClient.Transport = nil }

func TestX(t *testing.T) {
	time.Local = time.UTC
	http.DefaultClient.Transport = nil
	time.Local = time.UTC
}

func helper() {
	http.DefaultClient.Transport = nil
}
`
	if err := os.WriteFile(f, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	got := GlobalSwaps(dir, f)
	want := []string{"time.Local", "http.DefaultClient.Transport", "time.Local", "http.DefaultClient.Transport"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i, w := range want {
		if got[i].File != "x_test.go" || got[i].Var != w {
			t.Errorf("got %v at %d, want x_test.go %s", got[i], i, w)
		}
	}
}

func TestGlobalSwapAllowed(t *testing.T) {
	if _, ok := GlobalSwapAllowed(GlobalSwap{File: "internal/netproxy/netproxy.go", Var: "http.DefaultClient.Transport"}); !ok {
		t.Error("the production install is not listed")
	}
	if _, ok := GlobalSwapAllowed(GlobalSwap{File: "internal/provider/x_test.go", Var: "time.Local"}); ok {
		t.Error("an unlisted site is allowed")
	}
	if len(ListedGlobalSwaps()) == 0 {
		t.Error("no listed site")
	}
}

func TestLocalZoneSets(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "x.go")
	src := `package x

import (
	"time"

	lz "github.com/istoo/owl/internal/localzone"
)

func f() { lz.SetLocal(time.UTC) }

func g() { time.Local = time.UTC }
`
	if err := os.WriteFile(f, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	got := LocalZoneSets(dir, f)
	if len(got) != 1 || got[0].File != "x.go" || got[0].Line != 9 {
		t.Fatalf("got %v, want x.go:9 SetLocal (an aliased import, and not time.Local's assignment)", got)
	}
}
