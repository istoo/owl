package search

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/istoo/owl/internal/catalog"
	"github.com/istoo/owl/internal/gwtool"
	"github.com/istoo/owl/internal/media"
	"github.com/istoo/owl/internal/provider"
	"github.com/istoo/owl/internal/settings"
)

// searchesItself says whether the provider searches the web by itself when
// asked on this API.
func SearchesItself(p provider.Provider, proto provider.Protocol) bool {
	// a relay said to search (#359), and a plugin whose config hook says
	// its upstream does (#2027), on an API it has an address for: one with
	// only a Chat address would be sent no search tool at all. Another
	// sign-in's Searches is never read.
	saidTo := p.Searches && (proto == provider.Anthropic || proto == provider.Responses) && p.Base(proto) != ""
	if p.Account != nil {
		// Grok by its id: moved to its plugin, its account is the plugin's;
		// its plugin beside the built-in (grok-plugin) by the plugin's id.
		// Copilot's /responses runs web_search itself for every model it
		// serves there: gpt-5.3-codex, gpt-5.4-mini, gpt-6-luna, grok-4.7
		// and mai-code-1.1-flash each answered a request offering it with
		// web_search_call items and cited pages (2026-10-17, a real
		// account). Translated for owl's search instead, Codex's every
		// turn on Copilot lost the relay (echo_ts on Discord).
		return (p.Account.Agent == "codex" || p.Account.Agent == "copilot" || p.ID == "grok" || p.PluginProvider() == "grok") && proto == provider.Responses ||
			p.IsPlugin() && saidTo
	}
	if saidTo {
		return true
	}
	return slices.Contains(SearchHosts[proto], provider.HostOf(p.Base(proto)))
}

// geminiKeySearches is a provider asked with a key at Google AI Studio's
// Gemini API, the Google Gemini preset's beside its OpenAI-compatible one
// (provider.AIStudioGemini; cocoasoda on Discord): Gemini runs googleSearch
// there for a request that declares no function, as on Code Assist. One
// that does — Codex's every turn, Claude Code's — is given owl's search,
// which the provider answers itself (searchesOwn), so the searches spend
// the user's own Gemini API credit. No other vendor's API is read as one.
func GeminiKeySearches(p provider.Provider) bool {
	return p.Account == nil && !p.IsPlugin() && !p.IsVertex() && SearchesItself(p, provider.Gemini)
}

// searchModel is a model Code Assist runs googleSearch for: Gemini's, not
// Claude's or GPT-OSS's on Antigravity, nor an image model.
func SearchModel(model string) bool {
	l := strings.ToLower(model)
	return strings.Contains(l, "gemini") && !catalog.DrawsID(l)
}

// searchModels are the models a provider runs web_search for only for some
// of its models, by API: Command Code's Provider API passes the tool on to
// the model's vendor, and 12 of its 87 models search (M3chD09's run of all
// of them, #1590); the rest take the tool and don't search, or have it
// stripped, so they keep owl's searcher. Its Claude models search on
// Messages only, the others on Responses only.
var searchModels = map[string]map[provider.Protocol][]string{
	"commandcode": {
		provider.Anthropic: {"claude-sonnet-5-5", "claude-haiku-5-5"},
		provider.Responses: {"gpt-6-luna", "gpt-5.6-sol", "gpt-5.6-luna",
			"meta/muse-spark-1.2", "meta/muse-spark-1.2-contributor", "meta/muse-spark-1.3", "meta/muse-spark-1.3-contributor",
			"xai/grok-4.5", "xai/grok-4.6", "xai/grok-4.7"},
	},
}

// searchModelsHosts are searchModels' providers by host, for one added by
// hand rather than from the preset.
var searchModelsHosts = map[string]string{"api.commandcode.ai": "commandcode"}

// modelSearches is whether a provider of searchModels searches by itself
// for model on proto. Command Code refuses every built-in tool under its
// zero-data-retention header (x-cmd-zdr: cmd_zdr_unsupported_tool), so a
// provider sent that header searches for none.
func ModelSearches(p provider.Provider, proto provider.Protocol, model string) bool {
	if p.Account != nil || p.Base(proto) == "" {
		return false
	}
	id := p.Preset
	if _, ok := searchModels[id]; !ok {
		id = searchModelsHosts[provider.HostOf(p.Base(proto))]
	}
	for k, v := range p.Headers {
		if strings.EqualFold(k, "x-cmd-zdr") && strings.TrimSpace(v) != "" && v != "0" {
			return false
		}
	}
	return slices.Contains(searchModels[id][proto], model)
}

// modelSearchesAny is whether model of p searches by itself on one of
// p's APIs (modelSearches), where the gateway sends a search for it.
func ModelSearchesAny(p provider.Provider, model string) bool {
	return slices.ContainsFunc(p.Speaks(), func(proto provider.Protocol) bool { return ModelSearches(p, proto, model) })
}

// pluginSearches is whether p's plugin says model searches the web by
// itself when asked in plain words (m.searches, as catalog.Model's
// WebSearch "native"): the gateway asks it with no search tool, and takes
// what it says with the links in it (searchWith).
func PluginSearches(p provider.Provider, model string) bool {
	if !p.IsPlugin() {
		return false
	}
	i := slices.IndexFunc(p.Available(), func(m catalog.Model) bool { return m.ID == model })
	return i >= 0 && p.Available()[i].WebSearch == SearchNative
}

// searchesAlone is whether model of p searches by itself where the rest
// of p's models don't: one of searchModels, or a plugin's it marks.
func SearchesAlone(p provider.Provider, model string) bool {
	return ModelSearchesAny(p, model) || PluginSearches(p, model)
}

// partSearcher is a provider of searchModels that searches by itself for
// those of its models alone, on no API for every model, or a plugin's
// that marks some of its models as ones that search (pluginSearches): one
// owl may search with, with those models only (searchableModel).
// Command Code's searched for themselves but were left out of the
// searcher picker and owl's own pick (01huadalang on Discord), and so
// was every plugin's, Trae's search model among them (01huadalang, 10-20).
func PartSearcher(p provider.Provider) bool {
	if p.IsPlugin() {
		return slices.ContainsFunc(p.Available(), func(m catalog.Model) bool { return m.WebSearch == SearchNative })
	}
	if p.Account != nil || slices.ContainsFunc([]provider.Protocol{provider.Anthropic, provider.Responses, provider.Chat}, func(proto provider.Protocol) bool { return SearchesItself(p, proto) }) {
		return false
	}
	if _, ok := searchModels[p.Preset]; ok {
		return true
	}
	return slices.ContainsFunc(p.Speaks(), func(proto provider.Protocol) bool { return searchModelsHosts[provider.HostOf(p.Base(proto))] != "" })
}

// searchHosts are the APIs that search by themselves: OpenAI's, xAI's,
// DeepSeek's, Zhipu's, Z.ai's and Volcengine Ark's web_search tool
// (Zhipu's and Ark's on their Responses APIs only, DeepSeek's on its
// Responses and Anthropic APIs: their Chat APIs have no such tool; Ark's
// in the shape forArkSearch gives it), Anthropic's web_search_20250305 (DeepSeek's Anthropic
// API runs it too, answering web_search_tool_result blocks, #669),
// OpenRouter's web plugin, Gemini's googleSearch.
var SearchHosts = map[provider.Protocol][]string{
	provider.Responses: {"api.openai.com", "api.x.ai", "api.deepseek.com", "open.bigmodel.cn", "api.z.ai", ArkHost},
	provider.Anthropic: {"api.anthropic.com", "api.deepseek.com"},
	provider.Chat:      {"openrouter.ai"},
	provider.Gemini:    {"generativelanguage.googleapis.com"},
}

// searcher is the model owl searches with: the one Settings names, while
// it can (chosenSearcher), else the first of the providers that search by
// themselves, with a small model of theirs, as searching needs no more.
// An explicit "off" leaves only the search APIs.
func SearcherPick() (provider.Provider, string, bool) {
	if settings.Shared().Searcher == "off" {
		return provider.Provider{}, "", false
	}
	if p, m, why := ChosenSearcher(); why == "" && p != nil {
		return *p, m, true
	}
	return AutoSearcherPick()
}

// searchRank is where a provider comes among those that can search for a
// model that can't, -1 when it can't. A relay said to search is left out:
// it would spend the relay's quota on other models' searches, and one that
// serves only Claude Code refuses owl's own request, which has no
// metadata.user_id (#359).
func SearchRank(p provider.Provider) int {
	p.Searches = false
	switch {
	case p.Account != nil && p.Account.Agent == "claude":
		return 0
	case p.Account != nil && p.Account.Agent == "codex":
		return 1
	case p.Account != nil && p.Account.Agent == "copilot":
		// it searches for its own models only: another's searches would
		// spend its premium requests, which no one asked for
		return -1
	case SearchesItself(p, provider.Anthropic):
		return 2
	case SearchesItself(p, provider.Responses):
		return 3
	case SearchesItself(p, provider.Chat):
		return 4
	case PartSearcher(p) && slices.ContainsFunc(p.Available(), func(m catalog.Model) bool { return SearchesAlone(p, m.ID) }):
		return 4
	case media.GoogleAccount(p), GeminiKeySearches(p):
		// Gemini on a Google sign-in (#757) or an AI Studio key
		// (cocoasoda on Discord), by googleSearch
		return 5
	case RemoteSearchesAny(p):
		// another owl, with the models it searches natively for
		return 5
	}
	return -1
}

// manualRelayRank is after every provider owl picks or falls back to by
// itself: a relay said to search is offered only to be named (#359).
const manualRelayRank = 6

// namedSearcherRank is searchRank as Settings may name it: a Kimi Code
// plan, by its search service, and a relay said to search on Anthropic's or
// Responses' API come last, and only by hand.
func NamedSearcherRank(p provider.Provider) (int, bool) {
	if r := SearchRank(p); r >= 0 {
		return r, false
	}
	if provider.KimiCodeSearch(p) != "" {
		return manualRelayRank, true
	}
	if p.Searches && (SearchesItself(p, provider.Anthropic) || SearchesItself(p, provider.Responses)) {
		return manualRelayRank, true
	}
	return -1, false
}

// autoSearcher is the searcher owl picks by itself: the first by
// searchRank that is on, with its small model. One with allowance left
// goes before one whose every account or key is out of it (smallReady),
// which is picked only when every searcher is, so that owl still
// offers its search (canSearch) (#1801).
func AutoSearcherPick() (provider.Provider, string, bool) {
	p, m, _, ok := AutoSearcherReady()
	return p, m, ok
}

// autoSearcherReady is autoSearcher, and whether its pick has allowance
// left.
func AutoSearcherReady() (provider.Provider, string, bool, bool) {
	var best provider.Provider
	var model string
	top, bestReady := -1, false
	for _, p := range provider.All() {
		r := SearchRank(p)
		if r < 0 || !p.On() || (bestReady && r >= top) {
			continue
		}
		m, ready := SearcherReady(p)
		if m == "" || top >= 0 && (bestReady && !ready || ready == bestReady && r >= top) {
			continue
		}
		if CodexSearches(p) {
			// by the backend's search, which spends no model's tokens
			m = CodexSearchModel
		}
		best, model, top, bestReady = p, m, r, ready
	}
	return best, model, bestReady, top >= 0
}

// Why the searcher Settings names isn't used, and owl picks one itself.
const (
	SearcherGone   = "gone"    // no such provider any more
	SearcherOff    = "off"     // turned off, or signed out
	SearcherCant   = "cant"    // it can't search the web by itself
	SearcherNoneOf = "nomodel" // it lists no model to search with
)

// chosenSearcher is the provider and model Settings' Searcher names
// ("<provider>" for its small model, or "<provider>/<model>"), and why it
// can't be used, "" when it can. A model it no longer lists gives way to
// its small model, as when none is named. Nil when none is named or
// provider search is explicitly off.
func ChosenSearcher() (*provider.Provider, string, string) {
	return NamedSearcher(settings.Shared().Searcher)
}

// namedSearcher is chosenSearcher of v, a searcher as Settings writes it.
func NamedSearcher(v string) (*provider.Provider, string, string) {
	v = strings.TrimSpace(v)
	if v == "" || v == "off" {
		return nil, "", ""
	}
	id, model, _ := strings.Cut(v, "/")
	i := slices.IndexFunc(provider.All(), func(p provider.Provider) bool { return p.ID == id })
	if i < 0 {
		return nil, "", SearcherGone
	}
	p := provider.All()[i]
	r, _ := NamedSearcherRank(p)
	switch {
	case !p.On():
		return &p, "", SearcherOff
	case r < 0:
		return &p, "", SearcherCant
	case provider.KimiCodeSearch(p) != "":
		// it searches with no model
		return &p, "", ""
	case model == CodexSearchModel && CodexSearches(p):
		// by the ChatGPT backend's search
		return &p, CodexSearchModel, ""
	}
	if model != "" && slices.ContainsFunc(SearcherModels(p), func(m catalog.Model) bool { return m.ID == model }) && SearchableModel(p, model) {
		return &p, model, ""
	}
	if m := SearcherModel(p); m != "" {
		return &p, m, ""
	}
	if ms := p.Exposed(); len(ms) > 0 {
		return &p, ms[0].ID, ""
	}
	return &p, "", SearcherNoneOf
}

// searcherModels are the models a searcher may be named with: those its
// list gives, then those typed in by hand that it doesn't list. A relay
// with no model list (its models typed in by hand) has none listed, and
// was left out of the picker while the row named it a relay to pick
// (axelburks on Discord).
func SearcherModels(p provider.Provider) []catalog.Model {
	avail := p.Available()
	out := avail
	for _, m := range p.ExposedOf(avail) {
		if !slices.ContainsFunc(avail, func(a catalog.Model) bool { return a.ID == m.ID }) {
			if len(out) == len(avail) {
				out = slices.Clone(avail)
			}
			out = append(out, m)
		}
	}
	return out
}

// Spent reports whether every account or key routing would try for p's
// model is out of its allowance as last known: held at its usage cap,
// resting after the vendor said it is out of quota or credit, or with a
// window that counts the model used up (the gateway's spentModel, which
// reads the routing state this package must not). Set by the gateway
// package's init; nil reads as not spent, so a process that links no
// gateway picks its first candidate as the old path did.
var Spent func(p provider.Provider, model string, from provider.Protocol, now time.Time) bool

// smallReadyOf is smallReady of cs, ranked as rankSmall ranks them: the
// first with allowance left, each asked in turn, else the first.
// spentModel weighs every account and key of the provider, and was asked
// of each of its models before one was picked: a quarter of
// AutoVision's allocations.
func SmallReadyOf(p provider.Provider, cs []SmallCand, from provider.Protocol) (SmallCand, bool) {
	if len(cs) == 0 {
		return SmallCand{}, false
	}
	now := time.Now()
	for _, c := range cs {
		if spent := Spent != nil && Spent(p, c.ID, from, now); !spent {
			// every account of p signed out, none is asked: a Claude
			// sign-in Anthropic refused stayed Image recognition's first
			// pick, and each image failed on it (@freefcw on X)
			return c, !p.SignInNeeded()
		}
	}
	return cs[0], false
}

// smallCand is a model smallModel may pick, and what it costs: input and
// output a million tokens, 1e9 when it has no price.
type SmallCand struct {
	ID   string
	Cost float64
}

// smallCands is the provider's models smallModel picks among, of those
// keep holds, in the order it picks them (rankSmall). What the user said
// of a model named in full (ImageOverride) is their word that the ID is
// the vendor's own, not one of the shapes guessed at below: their model
// stays in the pool though its ID carries a namespace colon (a relay's
// cn:deepseek-v4.1-flash, #4359) or one of the words, and keep has said
// whether it sees. Only their "it sees" lifts the guess: a "takes no
// images" says nothing of whether the ID is a vendor's model, and keeps
// the guess as it was. An ID that starts a group, a found group or, on a
// subscription, what owl wrote into its agent, is owl's own shape
// whatever the user said of it, and stays out.
func SmallCands(p provider.Provider, keep func(catalog.Model) bool) []SmallCand {
	var ms []catalog.Model
	s := settings.Shared()
	for _, m := range p.Exposed() {
		if keep != nil && !keep(m) {
			continue
		}
		// a subscription's list can have what owl wrote into its agent
		if strings.HasPrefix(m.ID, provider.GroupPrefix) || strings.HasPrefix(m.ID, provider.AutoPrefix) || (p.Account != nil && strings.Contains(m.ID, "/")) {
			continue
		}
		if sees, said := provider.ImageOverrideIn(s, p.ID, m.ID); !said || !sees {
			l := strings.ToLower(m.ID)
			if strings.ContainsAny(l, ":~") || slices.ContainsFunc([]string{"nano", "lite", "image", "audio", "tts", "embed", "free"}, func(w string) bool { return strings.Contains(l, w) }) {
				continue
			}
		}
		if m.ID == provider.CodexAutoReview {
			// Codex's reviewer, priced free for the reviews it runs, not
			// a model to ask anything else of
			continue
		}
		if m.Price == nil {
			// a subscription's list carries no prices: Codex's starts
			// with its flagship, gpt-6.1-sol, which every search and
			// every image was asked of while gpt-6-luna sat below it
			// (lucy_85908 on Discord). Its list price, as the Usage
			// page counts it, says which is the cheap one
			if pr, ok := p.ListPrice(m.ID); ok {
				m.Price = &pr
			}
		}
		ms = append(ms, m)
	}
	return RankSmall(ms)
}

// smallKept is the providers' smallCands, kept by provider.StampNow:
// AutoVision and the searcher's pick built every provider's list again
// each time they were asked, for every agent's list of models.
var smallKept = provider.NewCache[smallKey, []SmallCand](false)

// smallKey is what smallCands are of: a provider (an account's, by who is
// signed in) and which keep.
type smallKey struct {
	kind, id, agent, user, plan, home string
}

// keptSmallCands is smallCands, kept (smallKept); kind names keep, which
// must hold of a model by the model and the provider alone.
func KeptSmallCands(p provider.Provider, kind string, keep func(catalog.Model) bool) []SmallCand {
	k := smallKey{kind: kind, id: p.ID}
	if a := p.Account; a != nil {
		k.agent, k.user, k.plan, k.home = a.Agent, a.User, a.Plan, a.Home
	}
	return smallKept.Get(k, func() []SmallCand { return SmallCands(p, keep) })
}

// smallWords name a vendor's small tier: GPT-6's is Luna, the list has
// no mini (#604).
var smallWords = []string{"haiku", "mini", "flash", "luna"}

// rankSmall is ms in the order smallModel picks them, each one's pick of
// those after it: on a router, a model of the big vendors first; then a
// small one; then the cheaper; then the one listed first.
func RankSmall(ms []catalog.Model) []SmallCand {
	type ranked struct {
		SmallCand
		router, large bool // of a vendor not big; not small
	}
	rs := make([]ranked, len(ms))
	for i, m := range ms {
		v, _, ok := strings.Cut(m.ID, "/")
		// "gemini" has a "mini" in it, which made every Gemini small and
		// the first of them, a Pro, the one picked (#757)
		l := strings.ReplaceAll(strings.ToLower(m.ID), "gemini", "")
		cost := 1e9
		if m.Price != nil {
			cost = m.Price.Input + m.Price.Output
		}
		rs[i] = ranked{SmallCand{m.ID, cost},
			ok && !slices.Contains([]string{"anthropic", "openai", "google", "x-ai"}, v),
			!slices.ContainsFunc(smallWords, func(w string) bool { return strings.Contains(l, w) })}
	}
	slices.SortStableFunc(rs, func(a, b ranked) int {
		if c := falseFirst(a.router, b.router); c != 0 {
			return c
		}
		if c := falseFirst(a.large, b.large); c != 0 {
			return c
		}
		return cmp.Compare(a.Cost, b.Cost)
	})
	out := make([]SmallCand, len(rs))
	for i, r := range rs {
		out[i] = r.SmallCand
	}
	return out
}

// falseFirst orders false before true.
func falseFirst(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return 1
	}
	return -1
}

// searcherModel is the model p searches with when none is named: its
// small model, of those it can search with.
func SearcherModel(p provider.Provider) string {
	m, _ := SearcherReady(p)
	return m
}

// searcherReady is searcherModel, and whether it has allowance left
// (smallReady).
func SearcherReady(p provider.Provider) (string, bool) {
	// what searchableModel says of a model is the model's and the
	// provider's list's, which keptSmallCands is kept by
	var keep func(catalog.Model) bool
	if media.GoogleAccount(p) || GeminiKeySearches(p) || p.IsRemoteOwl() || PartSearcher(p) {
		keep = func(m catalog.Model) bool { return SearchableModel(p, m.ID) }
	}
	c, ready := SmallReadyOf(p, KeptSmallCands(p, "search", keep), provider.Anthropic)
	return c.ID, ready
}

// searchServed is whether plugins/search serves owl's web search here
// (the gateway's tool point, gwtool): off, owl neither offers its
// web_search nor answers one, and a vendor that searches by itself still
// does.
func SearchServed() bool { return gwtool.Served(gwtool.WebSearch) }
