package agent

import (
	"os"
	"reflect"
	"testing"

	"github.com/istoo/owl/internal/catalog"
	"github.com/istoo/owl/internal/provider"
)

// Pi's Values asks piOffered on every Drift of the window's poll: it is
// built once while provider.StampNow stays the same, and again after a
// change, which reaches the answer.
func TestPiOfferedKeptPerStamp(t *testing.T) {
	syncHome(t)
	thinks := func(reasoning string) {
		t.Helper()
		if err := os.WriteFile(catalog.CachePath(), []byte(`{
		  "moonshotai": {"models": {"kimi-k3-max": {"id":"kimi-k3-max","name":"Kimi-K3-Max","reasoning":`+reasoning+`,"limit":{"context":262144}}}}
		}`), 0o644); err != nil {
			t.Fatal(err)
		}
		catalog.Reset()
	}
	thinks("true")
	if err := provider.Save(provider.Provider{ID: "trae-cn", Name: "Trae CN", Key: "k", Chat: "http://127.0.0.1:1/v1",
		Catalog: "moonshotai", Models: []string{"kimi-k3-max"}}); err != nil {
		t.Fatal(err)
	}
	const model = "owl/trae-cn/kimi-k3-max"
	want := []string{"off", "minimal", "low", "medium", "high"}
	first := piOffered("pi", model)
	if !reflect.DeepEqual(first, want) {
		t.Fatalf("Pi offers %v, want %v", first, want)
	}
	// the same kept slice: a rebuild makes a new one, and the first is
	// still held here
	kept := &first[0]
	for range 5 {
		if got := piOffered("pi", model); &got[0] != kept {
			t.Fatal("built again while nothing changed")
		}
	}
	if got := piOffered("pi", "owl/trae-cn/none"); got != nil {
		t.Fatalf("a model owl doesn't have: %v", got)
	}
	thinks("false")
	got := piOffered("pi", model)
	if !reflect.DeepEqual(got, []string{"off"}) {
		t.Fatalf("after the catalog said it doesn't think, Pi offers %v, want off alone", got)
	}
	if &got[0] == kept {
		t.Fatal("not built again after the catalog changed")
	}
}
