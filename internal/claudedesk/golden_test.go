package claudedesk

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"github.com/istoo/owl/internal/provider"
	"github.com/istoo/owl/internal/settings"
	"github.com/istoo/owl/internal/testenv"
)

func TestMain(m *testing.M) {
	os.Exit(testenv.Run(m))
}

// A fresh HOME of its own, as the gateway's tests have: no agent signed in.
func freshHome(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", t.TempDir())
}

type goldenEntry struct {
	ID        string
	Model     string
	Group     string
	Provider  string
	Name      string
	DesktopID string
	Number    string
	Context   int
	Efforts   []string
	Listed1M  bool
	Accepts   bool
}

type goldenCase struct {
	BehavesAs       map[string]string
	BehavesOK       bool
	Discovers       bool
	DiscoversOK     bool
	Entries         []goldenEntry
	ModelsMythos    []map[string]any
	ModelsOldBuild  []map[string]any
	TierRows        []map[string]any
	InferenceModels []map[string]any
	InferenceOK     bool
	TierAliases     map[string][]string
	Tiers           map[string]string
	TierNames       []string
}

type golden struct {
	LongestFalse goldenCase
	LongestTrue  goldenCase
}

// TestGolden holds the values the gateway's Claude Desktop code gave for a
// fixed set of providers, models and tier picks, recorded on that code with
// a probe: 1M, 200K and a window between them, two models named alike, a
// model with and without reasoning levels, a routing group, a model picked
// for two tiers, and a Claude Desktop build with and without the mythos
// word. The group and the display names are the ones provider.CatalogFor
// makes of them. A refactor that changes any id, name, description, tier or
// window changes what Claude Desktop's menu shows.
func TestGolden(t *testing.T) {
	freshHome(t)
	b, err := os.ReadFile("testdata/golden.json")
	if err != nil {
		t.Fatal(err)
	}
	var want golden
	if err := json.Unmarshal(b, &want); err != nil {
		t.Fatal(err)
	}
	// the recorded rows start from the gateway's model object; this package
	// gives the fields below alone
	for _, c := range []*goldenCase{&want.LongestFalse, &want.LongestTrue} {
		c.ModelsMythos = project(c.ModelsMythos)
		c.ModelsOldBuild = project(c.ModelsOldBuild)
		c.TierRows = project(c.TierRows)
	}
	save := func(p provider.Provider) {
		t.Helper()
		if err := provider.Save(p); err != nil {
			t.Fatal(err)
		}
	}
	save(provider.Provider{ID: "alpha", Name: "Alpha", Key: "k", Chat: "http://127.0.0.1:1/v1",
		Models: []string{"m-plain", "m-200k", "m-300k", "m-1m", "claude-opus-5-5", "deepseek-v4"}})
	save(provider.Provider{ID: "beta", Name: "Beta", Key: "k", Chat: "http://127.0.0.1:1/v1",
		Models: []string{"twin", "claude-opus-5-5"}})
	save(provider.Provider{ID: "gamma", Name: "Gamma", Key: "k", Chat: "http://127.0.0.1:1/v1",
		Models: []string{"glm-5.3"}})
	for ref, name := range map[string]string{
		"alpha/m-plain": "Twin", "beta/twin": "Twin", "gamma/glm-5.3": "GLM",
	} {
		if err := provider.SetModelName(ref, name); err != nil {
			t.Fatal(err)
		}
	}
	for _, ref := range []string{"alpha/claude-opus-5-5", "alpha/deepseek-v4"} {
		if err := provider.SetModelEfforts(ref, []string{"low", "high"}); err != nil {
			t.Fatal(err)
		}
	}
	p, err := provider.Find("alpha")
	if err != nil {
		t.Fatal(err)
	}
	for model, n := range map[string]int{"m-200k": 200_000, "m-300k": 300_000, "m-1m": 1_000_000} {
		if err := provider.SetContext(*p, model, n); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct{ tier, id string }{{"sonnet", "alpha/m-plain"}, {"haiku", "alpha/m-plain"}, {"opus", "alpha/claude-opus-5-5"}} {
		if err := SetTier(c.tier, c.id); err != nil {
			t.Fatal(err)
		}
	}
	got := func() goldenCase {
		shown, _ := provider.CatalogFor("claude-desktop")
		var es []goldenEntry
		for _, e := range shown {
			pid, pname := "", ""
			if e.Provider != nil {
				pid, pname = e.Provider.ID, e.Provider.Name
			}
			es = append(es, goldenEntry{ID: e.ID, Model: e.Model, Group: e.Group, Provider: pid, Name: pname,
				DesktopID: ID(e), Number: Number(e), Context: e.Context, Efforts: e.Efforts,
				Listed1M: Listed1M(e), Accepts: Accepts(ID(e))})
		}
		mythos := project(Models(shown, true, nil))
		old := project(Models(shown, false, nil))
		inf, infOK := InferenceModels()
		aliases := TierAliases()
		behaves, behavesOK := BehavesAs()
		discovers, discoversOK := Discovers()
		return goldenCase{Entries: es, ModelsMythos: mythos, ModelsOldBuild: old,
			TierRows:        project(TierRows(shown, Models(shown, true, nil))),
			InferenceModels: inf, InferenceOK: infOK,
			TierAliases: aliases, BehavesAs: behaves, BehavesOK: behavesOK,
			Discovers: discovers, DiscoversOK: discoversOK,
			Tiers: Tiers(), TierNames: TierNames}
	}
	s := settings.Load()
	s.DesktopLongest = false
	if err := settings.Save(s); err != nil {
		t.Fatal(err)
	}
	if g := got(); !reflect.DeepEqual(g, want.LongestFalse) {
		t.Errorf("longest false:\ngot  %s\nwant %s", mustJSON(g), mustJSON(want.LongestFalse))
	}
	s.DesktopLongest = true
	if err := settings.Save(s); err != nil {
		t.Fatal(err)
	}
	if g := got(); !reflect.DeepEqual(g, want.LongestTrue) {
		t.Errorf("longest true:\ngot  %s\nwant %s", mustJSON(g), mustJSON(want.LongestTrue))
	}
}

// project keeps the fields this package gives a /v1/models row; the rest is
// the gateway's own model object, which stays there.
func project(rows []map[string]any) []map[string]any {
	keys := []string{"id", "display_name", "description", "anthropic_family_tier", "is_family_default", "supports_1m"}
	out := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		m := map[string]any{}
		for _, k := range keys {
			if v, ok := r[k]; ok {
				m[k] = v
			}
		}
		out = append(out, m)
	}
	return out
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
