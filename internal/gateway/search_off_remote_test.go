package gateway

import (
	"testing"

	"github.com/istoo/owl/internal/provider"
	wsearch "github.com/istoo/owl/internal/search"
	"github.com/istoo/owl/internal/settings"
)

// With provider search Off, this owl's model list no longer tells
// another owl that a Kimi Code plan's models are searched for by it:
// without a search API it adds no search tool to them (#1483).
func TestSearchProviderOffTellsRemoteOwl(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	setHome(t, t.TempDir())
	kimi := newKimiPlan(t)
	p := provider.Provider{ID: "kimi", Name: "Kimi Code", Preset: "kimi-code-cn", Key: "sk-kimi",
		Chat: kimi.URL + "/coding/v1", Models: []string{"kimi-for-coding"}}
	if err := provider.Save(p); err != nil {
		t.Fatal(err)
	}
	e := provider.Entry{Provider: &p, Model: "kimi-for-coding"}
	if got := webSearchOf(e, wsearch.CanSearch()); got != wsearch.SearchOwl {
		t.Fatalf("automatic: %q, want %q", got, wsearch.SearchOwl)
	}
	st := settings.Load()
	st.Searcher = "off"
	if err := settings.Save(st); err != nil {
		t.Fatal(err)
	}
	if got := webSearchOf(e, wsearch.CanSearch()); got != "" {
		t.Errorf("off, no search API: %q, want none", got)
	}
}
