package testenv

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCrossPackageWiring(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "x.go")
	src := `package x

import (
	"time"

	"github.com/istoo/owl/internal/gateway"
)

var a = func() { gateway.A = 1 }

func init() { gateway.B = 2 }

func f() {
	gateway.C = 3
	time.Local = nil
}

func (t T) m() { gateway.D = 4 }
`
	if err := os.WriteFile(f, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	got := CrossPackageWiring(dir, f)
	want := []string{"gateway.A", "gateway.C", "gateway.D"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i, w := range want {
		if got[i].File != "x.go" || got[i].Var != w {
			t.Errorf("got %v at %d, want x.go %s", got[i], i, w)
		}
	}
}

func TestWiringAllowed(t *testing.T) {
	if _, ok := WiringAllowed(WiringSite{File: "internal/cli/main.go", Var: "gateway.Version"}); !ok {
		t.Error("the build-flag version is not listed")
	}
	if _, ok := WiringAllowed(WiringSite{File: "internal/cli/main.go", Var: "gateway.NewHook"}); ok {
		t.Error("an unlisted site is allowed")
	}
	if len(ListedWiring()) == 0 {
		t.Error("no listed site")
	}
}
