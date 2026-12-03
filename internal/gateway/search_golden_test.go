package gateway

// The web-search selection recorded on the gateway before governance batch
// 82 moved it to internal/search, so the move can be checked line for line:
// which providers and models search by themselves, which one owl picks and
// with which model, the small-model order, and what Image recognition picks.
// The fixture is built here, on the tree before the move.

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"testing"

	"github.com/istoo/owl/internal/catalog"
	"github.com/istoo/owl/internal/provider"
	wsearch "github.com/istoo/owl/internal/search"
	"github.com/istoo/owl/internal/settings"
)

var updateSearchGolden = flag.Bool("update-search-golden", false, "rewrite testdata/search_golden.json")

const searchGoldenPath = "testdata/search_golden.json"

func TestSearchSelectionGolden(t *testing.T) {
	rec := searchGolden(t)
	got, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	if *updateSearchGolden {
		if err := os.WriteFile(searchGoldenPath, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(searchGoldenPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Fatalf("the selection changed:\n%s", searchGoldenDifference(string(want), string(got)))
	}
}

func searchGoldenDifference(want, got string) string {
	wl, gl := searchGoldenLines(want), searchGoldenLines(got)
	for i := 0; i < len(wl) && i < len(gl); i++ {
		if wl[i] != gl[i] {
			return fmt.Sprintf("line %d:\n want: %s\n  got: %s", i+1, wl[i], gl[i])
		}
	}
	return fmt.Sprintf("want %d lines, got %d", len(wl), len(gl))
}

func searchGoldenLines(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	if start < len(s) {
		out = append(out, s[start:])
	}
	return out
}

func searchGolden(t *testing.T) []string {
	t.Helper()
	fresh(t)
	catalog.Reset()
	t.Cleanup(catalog.Reset)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	models := func(id string, price *catalog.Price, images bool) catalog.Model {
		return catalog.Model{ID: id, Images: images, Price: price}
	}
	price := func(in, out float64) *catalog.Price { return &catalog.Price{Input: in, Output: out} }
	live := []struct {
		id   string
		base string
		ms   []catalog.Model
	}{
		{"ant", "https://api.anthropic.com", []catalog.Model{
			models("claude-opus-4-5", price(15, 75), false),
			models("claude-haiku-4-5", price(1, 5), false),
			models("claude-sonnet-5-5", price(3, 15), false),
		}},
		{"oai", "https://api.openai.com/v1", []catalog.Model{
			models("gpt-6.1-sol", price(5, 20), false),
			models("gpt-6-luna", price(1, 4), false),
			models("gpt-5.6-sol", price(3, 12), false),
			models("gpt-image-2", price(5, 30), true),
		}},
		{"gem", "https://generativelanguage.googleapis.com/v1beta", []catalog.Model{
			models("gemini-3-pro", price(4, 16), false),
			models("gemini-2.5-flash", price(0.3, 1.2), false),
			models("gemini-2.5-flash-image", price(1, 2), true),
		}},
		{"xai", "https://api.x.ai/v1", []catalog.Model{
			models("grok-4.7", price(2, 8), false),
			models("grok-4.5-fast", price(0.5, 2), false),
		}},
		{"or", "https://openrouter.ai/api/v1", []catalog.Model{
			models("anthropic/claude-haiku-5.5", price(1, 5), false),
			models("meta/muse-spark-1.2", price(2, 8), false),
			models("nano-flash", nil, false),
		}},
		{"ds", "https://api.deepseek.com/v1", []catalog.Model{
			models("deepseek-v4.1-flash", price(0.2, 0.8), false),
			models("deepseek-chat", price(1, 2), false),
		}},
		{"cc", "https://api.commandcode.ai/v1", []catalog.Model{
			models("claude-sonnet-5-5", price(3, 15), false),
			models("claude-haiku-5-5", price(1, 5), false),
			models("gpt-6-luna", price(1, 4), false),
			models("xai/grok-4.7", price(2, 8), false),
			models("meta/muse-spark-1.2", price(2, 8), false),
		}},
		{"relay", "https://relay.example/v1", []catalog.Model{
			models("claude-haiku-4-5", price(1, 5), false),
		}},
		{"plain", "https://plain.example/v1", []catalog.Model{
			models("m1", price(1, 1), false),
			models("m2", price(2, 2), false),
		}},
		{"remote", "https://remote.example/v1", []catalog.Model{
			{ID: "glm-5.3", WebSearch: wsearch.SearchNative},
			{ID: "m1", WebSearch: wsearch.SearchOwl},
		}},
		{"eyes", "https://eyes.example/v1", []catalog.Model{
			models("eye", price(1, 1), true),
			models("eye-dear", price(5, 5), true),
			models("eye-image", price(0.1, 0.1), true),
		}},
	}
	provs := []provider.Provider{
		{ID: "ant", Name: "Anthropic", Key: "k", Anthropic: "https://api.anthropic.com", Models: []string{"claude-opus-4-5", "claude-haiku-4-5", "claude-sonnet-5-5"}},
		{ID: "oai", Name: "OpenAI", Key: "k", Responses: "https://api.openai.com/v1", Models: []string{"gpt-6.1-sol", "gpt-6-luna", "gpt-5.6-sol", "gpt-image-2"}},
		{ID: "gem", Name: "Gemini", Key: "k", Gemini: "https://generativelanguage.googleapis.com/v1beta", Models: []string{"gemini-3-pro", "gemini-2.5-flash", "gemini-2.5-flash-image"}},
		{ID: "xai", Name: "xAI", Key: "k", Responses: "https://api.x.ai/v1", Models: []string{"grok-4.7", "grok-4.5-fast"}},
		{ID: "or", Name: "OpenRouter", Key: "k", Chat: "https://openrouter.ai/api/v1", Models: []string{"anthropic/claude-haiku-5.5", "meta/muse-spark-1.2", "nano-flash"}},
		{ID: "ds", Name: "DeepSeek", Key: "k", Responses: "https://api.deepseek.com/v1", Anthropic: "https://api.deepseek.com/anthropic", Models: []string{"deepseek-v4.1-flash", "deepseek-chat"}},
		{ID: "cc", Name: "Command Code", Key: "k", Preset: "commandcode", Responses: "https://api.commandcode.ai/v1", Anthropic: "https://api.commandcode.ai", Models: []string{"claude-sonnet-5-5", "claude-haiku-5-5", "gpt-6-luna", "xai/grok-4.7", "meta/muse-spark-1.2"}},
		{ID: "relay", Name: "Relay", Key: "k", Searches: true, Anthropic: "https://relay.example/v1", Models: []string{"claude-haiku-4-5"}},
		{ID: "plain", Name: "Plain", Key: "k", Chat: "https://plain.example/v1", Models: []string{"m1", "m2"}},
		{ID: "remote", Name: "Remote owl", Key: "k", Preset: provider.RemoteOwlPreset, Chat: "https://remote.example/v1"},
		{ID: "eyes", Name: "Eyes", Key: "k", Chat: "https://eyes.example/v1", Models: []string{"eye", "eye-dear", "eye-image"}},
	}
	for _, l := range live {
		for _, p := range provs {
			if p.ID != l.id {
				continue
			}
			if p.Account == nil {
				must(catalog.SaveLive(l.id, l.base, l.ms))
			}
		}
	}
	for i := range provs {
		must(provider.Save(provs[i]))
	}
	// a plugin whose account says its upstream searches: no model list,
	// which the predicates that take a provider alone still read.
	pluginP := provider.PluginForTest("plugged", "plugged")
	pluginP.Name, pluginP.Searches = "Plugged", true
	pluginP.Anthropic, pluginP.Responses = "https://plugged.example/v1", "https://plugged.example/v1"
	// signed-in providers are read on their own, not saved: their ids and
	// keys are the subscriptions' own. Grok's built-in id says it searches
	// by itself.
	provs = append(provs, pluginP,
		provider.Provider{ID: "chatgpt", Name: "ChatGPT", Account: &provider.Account{Agent: "codex", User: "u"}, Responses: "https://chatgpt.com/backend-api/codex"},
		provider.Provider{ID: "claudeacct", Name: "Claude", Account: &provider.Account{Agent: "claude", User: "u"}, Anthropic: "https://api.anthropic.com"},
		provider.Provider{ID: "grokacct", Name: "Grok", Account: &provider.Account{Agent: "grok", User: "u"}, Responses: "https://cli-chat-proxy.grok.com/v1"},
		provider.Provider{ID: "grok", Name: "Grok", Account: &provider.Account{Agent: "grok", User: "u"}, Responses: "https://cli-chat-proxy.grok.com/v1"})

	protos := []provider.Protocol{provider.Chat, provider.Responses, provider.Anthropic, provider.Gemini, provider.CodeAssist}
	var out []string
	add := func(format string, args ...any) { out = append(out, fmt.Sprintf(format, args...)) }
	for _, p := range provs {
		add("provider %s hosts=%v", p.ID, p.Speaks())
		for _, proto := range protos {
			add("  %s/%s searchesItself=%v", p.ID, proto, wsearch.SearchesItself(p, proto))
			for _, m := range p.Available() {
				add("  %s/%s/%s modelSearches=%v", p.ID, proto, m.ID, wsearch.ModelSearches(p, proto, m.ID))
			}
		}
		add("  %s searchRank=%d", p.ID, wsearch.SearchRank(p))
		rank, manual := wsearch.NamedSearcherRank(p)
		add("  %s namedSearcherRank=%d manual=%v", p.ID, rank, manual)
		add("  %s partSearcher=%v geminiKeySearches=%v codexSearches=%v remoteSearchesAny=%v", p.ID, wsearch.PartSearcher(p), wsearch.GeminiKeySearches(p), wsearch.CodexSearches(p), wsearch.RemoteSearchesAny(p))
		for _, m := range p.Available() {
			add("  %s/%s pluginSearches=%v searchesAlone=%v modelSearchesAny=%v searchableModel=%v remoteSearch=%q", p.ID, m.ID, wsearch.PluginSearches(p, m.ID), wsearch.SearchesAlone(p, m.ID), wsearch.ModelSearchesAny(p, m.ID), wsearch.SearchableModel(p, m.ID), wsearch.RemoteSearch(p, m.ID))
		}
		for _, m := range []string{"glm-5.3", "m1", "gemini-3-pro", "no-such-model"} {
			add("  %s/%s searchModel=%v searchableModel=%v remoteSearch=%q", p.ID, m, wsearch.SearchModel(m), wsearch.SearchableModel(p, m), wsearch.RemoteSearch(p, m))
		}
		var cs []string
		for _, c := range wsearch.SmallCands(p, nil) {
			cs = append(cs, fmt.Sprintf("%s=%.2f", c.ID, c.Cost))
		}
		add("  %s smallCands=%v", p.ID, cs)
		var ranked []string
		for _, c := range wsearch.RankSmall(p.Exposed()) {
			ranked = append(ranked, fmt.Sprintf("%s=%.2f", c.ID, c.Cost))
		}
		add("  %s rankSmall=%v", p.ID, ranked)
		var kept []string
		for _, c := range wsearch.KeptSmallCands(p, "golden", nil) {
			kept = append(kept, c.ID)
		}
		add("  %s keptSmallCands=%v", p.ID, kept)
		sm, smReady := wsearch.SearcherModel(p), false
		if _, ready := wsearch.SearcherReady(p); ready {
			smReady = true
		}
		add("  %s searcherModel=%q searcherReady=%v", p.ID, sm, smReady)
		for _, proto := range []provider.Protocol{provider.Chat, provider.Anthropic} {
			c, ready := wsearch.SmallReadyOf(p, wsearch.SmallCands(p, nil), proto)
			add("  %s smallReadyOf(%s)=%q ready=%v", p.ID, proto, c.ID, ready)
		}
	}

	choose := func(v string) {
		t.Helper()
		st := settings.Load()
		st.Searcher = v
		must(settings.Save(st))
	}
	for _, v := range []string{"", "off", "ant", "ant/claude-opus-4-5", "ant/no-such", "plain", "nobody/x", "relay", "relay/claude-haiku-4-5", "remote/glm-5.3", "codex", "codex/@search"} {
		choose(v)
		p, m, ok := wsearch.SearcherPick()
		add("settings %q searcher=%q/%q ok=%v", v, p.ID, m, ok)
		ap, am, aok := wsearch.AutoSearcherPick()
		add("settings %q autoSearcher=%q/%q ok=%v", v, ap.ID, am, aok)
		ap, am, aok, ready := wsearch.AutoSearcherReady()
		add("settings %q autoSearcherReady=%q/%q ok=%v ready=%v", v, ap.ID, am, aok, ready)
		cp, cm, why := wsearch.ChosenSearcher()
		add("settings %q chosenSearcher=%q/%q why=%q", v, cpID(cp), cm, why)
		add("settings %q canSearch=%v CanSearch=%v NamedSearchModel=%q Searcher=%q AutoSearcher=%q SearcherUnused=%q", v, wsearch.CanSearch(), wsearch.CanSearch(), wsearch.NamedSearchModel(), Searcher(), AutoSearcher(), SearcherUnused())
		var searchers []string
		for _, c := range Searchers() {
			searchers = append(searchers, fmt.Sprintf("%s/%s small=%s manual=%v own=%v search=%v", c.Provider.ID, searchGoldenModelIDs(c.Models), c.Small, c.ManualOnly, c.Own, c.Search))
		}
		add("settings %q Searchers=%v", v, searchers)
		var relays []string
		for _, r := range RelaysSaidToSearch() {
			relays = append(relays, r.ID)
		}
		add("settings %q RelaysSaidToSearch=%v", v, relays)
	}
	choose("")

	var seers []string
	for _, r := range seersRanked(nil) {
		seers = append(seers, fmt.Sprintf("%s ready=%v", r.model, r.ready))
	}
	add("vision seersRanked=%v", seers)

	// a searcher out of its allowance is passed over: the hook into the
	// gateway's routing state, which batch 82 injected.
	ant, err := provider.Find("ant")
	must(err)
	oauth, err := provider.Find("oai")
	must(err)
	restAs(t, failQuota, "ant")
	add("rested ant")
	add("  rested searcher=%q ready=%v", wsearch.SearcherModel(*ant), func() bool { _, r := wsearch.SearcherReady(*ant); return r }())
	c, ready := wsearch.SmallReadyOf(*ant, wsearch.SmallCands(*ant, nil), provider.Anthropic)
	add("  rested ant smallReadyOf=%q ready=%v", c.ID, ready)
	p, m, ok := wsearch.SearcherPick()
	add("  rested searcherPicked=%q/%q ok=%v", p.ID, m, ok)
	oc, oready := wsearch.SmallReadyOf(*oauth, wsearch.SmallCands(*oauth, nil), provider.Anthropic)
	add("  rested oai smallReadyOf=%q ready=%v", oc.ID, oready)
	restAs(t, failQuota, "oai")
	oauthModel := "gpt-6-luna"
	restAs(t, failQuota, "oai/"+oauthModel)
	c, ready = wsearch.SmallReadyOf(*oauth, wsearch.SmallCands(*oauth, nil), provider.Anthropic)
	add("  rested both oai smallReadyOf=%q ready=%v", c.ID, ready)
	noRests()
	c, ready = wsearch.SmallReadyOf(*ant, wsearch.SmallCands(*ant, nil), provider.Anthropic)
	add("  unrested ant smallReadyOf=%q ready=%v", c.ID, ready)

	return out
}

func cpID(p *provider.Provider) string {
	if p == nil {
		return ""
	}
	return p.ID
}

func searchGoldenModelIDs(ms []catalog.Model) string {
	var out []string
	for _, m := range ms {
		out = append(out, m.ID)
	}
	return fmt.Sprint(out)
}
