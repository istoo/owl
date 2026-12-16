package gui

// The Context tab's advice: for each agent, the settings that would have
// cost this user the fewest tokens over the period, worked out by
// replaying their own calls (internal/tune) against what the agent's
// config has now, and putting one in, or back, on their say.

import (
	"cmp"
	"encoding/json"
	"hash/fnv"
	"math"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/istoo/owl/internal/agent"
	"github.com/istoo/owl/internal/codexcat"
	"github.com/istoo/owl/internal/provider"
	"github.com/istoo/owl/internal/sessions"
	"github.com/istoo/owl/internal/settings"
	"github.com/istoo/owl/internal/tune"
)

type tuneAdvice struct {
	Knob    string            `json:"knob"`
	Model   string            `json:"model,omitempty"`
	Setting agent.TuneSetting `json:"setting"`
	Compact *tune.Compaction  `json:"compact,omitempty"`
	TTL     *tune.TTL         `json:"ttl,omitempty"`
	// Own is the model whose own Compact at (its provider's, or one set
	// on it) is where Codex runs now, over Long conversations: putting a
	// window in Long conversations doesn't move it (hoobnn on Discord: a
	// card said "In use" for 170K beside "Now 430K")
	Own *tuneOwn `json:"own,omitempty"`
	// Apart are the models of the range with a Compact at of their own
	// beside others Long conversations moves: a Use moves those others,
	// and these keep compacting where they did (hoobnn on Discord, 11-01)
	Apart []tuneOwn `json:"apart,omitempty"`
	// Async is Codex's background compaction at the advice, its foreground
	// limit kept as the backstop; nil where it can't help
	Async *tuneAsync `json:"async,omitempty"`
	// Few: a setting tune put in, or Claude Code's cache as it is here,
	// kept on the card with nothing to advise (too few calls in the
	// range), so its Undo, or its way back to 5 minutes, is still there
	Few bool `json:"few,omitempty"`
}

// tuneAsync is the advice as Codex's background compaction takes it: a
// share of the model's window (Percent), about Value tokens of Window.
// Held are the Codexes here too old for the share, or of no known version.
type tuneAsync struct {
	Percent int                 `json:"percent"`
	Value   int                 `json:"value"`
	Window  int                 `json:"window"`
	Setting agent.TuneSetting   `json:"setting"`
	Held    []agent.CodexReader `json:"held,omitempty"`
}

// codexAsyncAt is the advice r as a share of the window Codex's
// background compaction starts at: the fewest tokens (a compaction in the
// background keeps no one waiting, so the wait the advice weighs doesn't
// count), rounded down, so it starts no later than that. ok is false
// where it would start no sooner than the foreground does, at the lesser
// of the limit now and 90% of the window (codex-rs ModelInfo
// auto_compact_token_limit), and where the window isn't known.
func codexAsyncAt(r *tune.Compaction) (percent, value int, ok bool) {
	if r == nil || r.Window <= 0 {
		return 0, 0, false
	}
	v := r.Best
	if r.Cheapest > 0 && r.Facts.Took > 0 {
		v = r.Cheapest
	}
	percent = max(1, min(100, v*100/r.Window))
	value = r.Window * percent / 100
	fg := r.Window * 9 / 10
	if r.Current > 0 {
		fg = min(fg, r.Current)
	}
	return percent, value, value < fg
}

type tuneOwn struct {
	Model string `json:"model"`
	Value int    `json:"value"`
}

type tuneAgent struct {
	Agent  string       `json:"agent"`
	Calls  int          `json:"calls"`
	Advice []tuneAdvice `json:"advice"`
}

type tuneState struct {
	Days   int         `json:"days"`
	Agents []tuneAgent `json:"agents"`
	// Gateway: in gateway mode the agents are on other computers, and
	// their session files and settings aren't here to replay or change
	// (linkaww on Discord: a Docker owl's Claude Code card said 0
	// calls beside the requests it routed); the page leaves the card out
	Gateway bool `json:"gateway,omitempty"`
}

// tuneOf works the advice out of the calls the agents' files hold.
func tuneOf(cs []sessions.Call, days int, home string) tuneState {
	by := map[string][]tune.Call{}
	for _, c := range cs {
		if c.Agent == "claude" || c.Agent == "codex" {
			by[c.Agent] = append(by[c.Agent], tune.FromCalls([]sessions.Call{c})...)
		}
	}
	return adviseOf(by, days, home)
}

// adviseOf is tuneOf from each agent's calls made tune's already.
func adviseOf(by map[string][]tune.Call, days int, home string) tuneState {
	out := tuneState{Days: days, Agents: []tuneAgent{}}
	weigh := pricedWeights(settings.Load())
	for _, name := range []string{"claude", "codex"} {
		if ta, ok := adviseAgent(name, by[name], home, weigh); ok {
			out.Agents = append(out.Agents, ta)
		}
	}
	return out
}

func adviseAgent(name string, calls []tune.Call, home string, weigh tune.Weigh) (tuneAgent, bool) {
		kept := agent.TuneKept(home, name)
		if name == "claude" {
			// the cache this computer's Claude Code keeps, with or without
			// calls read here, its way back to 5 minutes with it
			here := agent.TuneCacheHere(home)
			for _, k := range kept {
				if !slices.ContainsFunc(here, func(o agent.TuneKnob) bool { return o.Knob == k.Knob && o.Model == k.Model }) {
					here = append(here, k)
				}
			}
			kept = here
		}
		if len(calls) == 0 && len(kept) == 0 {
			return tuneAgent{}, false
		}
		ta := tuneAgent{Agent: name, Calls: len(calls), Advice: []tuneAdvice{}}
		switch name {
		case "claude":
			models := map[string][]tune.Call{}
			var main, side []tune.Call
			for _, c := range calls {
				models[c.Model] = append(models[c.Model], c)
				if c.Sub {
					side = append(side, c)
				} else {
					main = append(main, c)
				}
			}
			for m, mc := range models {
				s, err := agent.TuneRead(home, name, agent.TuneCompact, m)
				if err != nil {
					continue
				}
				// a model asked for with [1m], or seen past 200K, has the
				// whole 1M; another the 200K Claude Code's own models start with
				window := 200000
				for _, c := range mc {
					if c.Long || c.Prompt > window {
						window = 1000000
						break
					}
				}
				cur, _ := strconv.Atoi(s.Value)
				o := tune.CompactOpts{Min: 100000, Max: 1000000, Step: 10000, Reserve: 33000, Window: window, Current: cur, Weigh: weigh}
				if r := tune.Compact(mc, o); r != nil {
					ta.Advice = append(ta.Advice, tuneAdvice{Knob: agent.TuneCompact, Model: m, Setting: s, Compact: r})
				}
			}
			sort.SliceStable(ta.Advice, func(i, j int) bool {
				return ta.Advice[i].Compact.Facts.Calls > ta.Advice[j].Compact.Facts.Calls
			})
			for _, k := range []struct {
				knob  string
				calls []tune.Call
			}{{agent.TuneCache, main}, {agent.TuneSubCache, side}} {
				s, err := agent.TuneRead(home, name, k.knob, "")
				if err != nil {
					continue
				}
				if r := tune.CacheTTL(k.calls, s.Value, weigh); r != nil {
					ta.Advice = append(ta.Advice, tuneAdvice{Knob: k.knob, Setting: s, TTL: r})
				}
			}
		case "codex":
			s, err := agent.TuneRead(home, name, agent.TuneCompact, "")
			if err != nil {
				return tuneAgent{}, false
			}
			st := settings.Load().ForAgent("codex")
			window, told, own, apart := codexWindow(calls, st, provider.Catalog(), provider.GroupFinder())
			// Long conversations' value is the setting; where Codex runs
			// now is that as owl tells it for these models (their
			// windows, a provider's own Compact at)
			cur, _ := strconv.Atoi(s.Value)
			if cur == 0 || s.Source == agent.TuneLong {
				cur = told
			}
			// a value the user chose is never past the last one offered
			o := tune.CompactOpts{Min: 50000, Max: max(1000000, window, cur, st.CompactAt), Step: 10000, Window: window, Current: cur, Weigh: weigh}
			if r := tune.Compact(calls, o); r != nil {
				ad := tuneAdvice{Knob: agent.TuneCompact, Setting: s, Compact: r}
				if own != "" && s.Source == agent.TuneLong && r.Current == told {
					ad.Own = &tuneOwn{Model: own, Value: told}
				}
				if s.Source == agent.TuneLong {
					ad.Apart = apart
				}
				if pct, v, ok := codexAsyncAt(r); ok {
					as, _ := agent.TuneRead(home, name, agent.TuneAsync, "")
					ad.Async = &tuneAsync{Percent: pct, Value: v, Window: r.Window, Setting: as, Held: agent.CodexAsyncHeldHere(home)}
				}
				ta.Advice = append(ta.Advice, ad)
			}
		}
		// what tune put in stays on the card, Undo with it, when the range
		// has too few calls to advise on it (linkaww on Discord), and so
		// does Claude Code's cache as it is here
		for _, k := range kept {
			if !slices.ContainsFunc(ta.Advice, func(a tuneAdvice) bool { return a.Knob == k.Knob && a.Model == k.Model }) {
				ta.Advice = append(ta.Advice, tuneAdvice{Knob: k.Knob, Model: k.Model, Setting: k.Setting, Few: true})
			}
		}
		return ta, true
}

// pricedWeights weighs a model's calls at what owl bills them where the
// agent asked for a model owl wrote into its config (provider/model, as
// Claude Code is given it, dashed): the price of the provider it resolves
// to, as the usage pages count it, so a Claude model on Copilot has its
// hour at the 5-minute write Copilot bills and one on Anthropic at 2× input
// (#3435). By its name alone a provider/model id was weighed as no Claude
// model, its hour costing what a 5-minute write does. A model the agent
// named itself never went through owl and is weighed at its maker's list
// (tune.WeightsFor), as is one owl has no cache price for.
func pricedWeights(st settings.Settings) tune.Weigh {
	memo := map[string]tune.Weights{}
	return func(model string) tune.Weights {
		if w, ok := memo[model]; ok {
			return w
		}
		w := tune.WeightsFor(model)
		if strings.Contains(model, "/") {
			if p, m, ok := provider.Resolve(provider.ClaudeRead(model)); ok {
				if pr, ok := provider.EffectivePriceIn(st, p.ID, m); ok && pr.Input > 0 && pr.Output > 0 && pr.CacheRead > 0 && pr.CacheWrite > 0 {
					w = tune.Weights{Read: pr.CacheRead / pr.Input, Write: pr.CacheWrite / pr.Input,
						Write1h: pr.OneHour() / pr.Input, Out: pr.Output / pr.Input}
				}
			}
		}
		memo[model] = w
		return w
	}
}

// codexWindow is the window Codex runs the calls' models to, and where
// owl has it compact them when its config.toml says nothing (told: the
// largest of the models Long conversations moves, 0 when owl tells it
// none). A model outside the catalog, or one whose window owl doesn't
// know, leaves told to the others: it once made told 0 for the whole
// range, so "Now" was guessed from the prompts instead, and the same
// setting read 380K over 7 days and 430K today (hoobnn on Discord).
//
// A model with a Compact at of its own (provider.CompactSetIn, on it or
// its provider) compacts there whatever Long conversations says, so it
// isn't in told while another model is: over 7 days such a model's 430K
// was "Now", a Use moved every other model to the advice, and the card
// still read 430K (hoobnn, 11-01). Those models are apart, each with
// where it compacts. Only when every model of the range has one is told
// the largest of theirs, and own the model it comes from: no Use moves
// it. A window the user typed is not one of these: it gives way to a size
// tune puts in Long conversations (CompactFor's rule).
//
// A model of owl's catalog has the window it is listed with, one the
// user typed or the vendor's, and is told the threshold the user set on
// it, else Settings › Long conversations (provider.CompactFor, as
// codexcat writes it). One whose window owl doesn't know caps nothing
// (window 0): the largest prompt it had been sent was taken for its
// window, and a 1M model set to compact at 750K was offered no more than
// 412K (zhemu on Discord). Codex's own models, outside owl's catalog,
// run to the window Codex's catalog gives them (codexcat.OwnWindow, 272K
// when it has none) or the largest prompt seen.
func codexWindow(calls []tune.Call, st settings.Settings, entries []provider.Entry, find func(string) (provider.Group, []provider.Member, bool)) (window, told int, own string, apart []tuneOwn) {
	byID := make(map[string]provider.Entry, len(entries))
	for _, e := range entries {
		byID[strings.ToLower(e.ID)] = e
	}
	peak := map[string]int{}
	for _, c := range calls {
		peak[c.Model] = max(peak[c.Model], c.Prompt)
	}
	unknown, moved, held := false, false, 0
	for m, p := range peak {
		e, ok := byID[strings.TrimPrefix(m, "owl/")]
		switch {
		case !ok:
			// Codex's own model: the window its catalog gives it (GPT-6.1
			// Terra's 500K), else 272K
			window = max(window, cmp.Or(codexcat.OwnWindow(m), 272000), p)
		case e.Context <= 0:
			unknown = true
		default:
			window = max(window, e.Context, p)
			if n := provider.CompactSetIn(st, e.ID, find); n > 0 {
				at := min(e.Context, n)
				apart = append(apart, tuneOwn{Model: e.ID, Value: at})
				held = max(held, at)
				continue
			}
			at := codexcat.Working(st, e.ID, e.Context)
			if n := provider.CompactFor(st, e, find); n > 0 {
				at = min(e.Context, n)
			}
			told, moved = max(told, at), true
		}
	}
	// the same models, in the same order, in every read
	slices.SortFunc(apart, func(a, b tuneOwn) int {
		if a.Value != b.Value {
			return b.Value - a.Value
		}
		return strings.Compare(a.Model, b.Model)
	})
	if !moved && len(apart) > 0 {
		told, own, apart = held, apart[0].Model, nil
	}
	if unknown {
		window = 0
	}
	return window, told, own, apart
}

func tuneRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/tune", func(rw http.ResponseWriter, r *http.Request) {
		days, _ := strconv.Atoi(r.URL.Query().Get("days"))
		if days <= 0 || days > 30 {
			days = 7
		}
		if ownSessionsOff() {
			writeJSON(rw, tuneState{Days: days, Agents: []tuneAgent{}, Gateway: true})
			return
		}
		out := tuneFor(days)
		// v0.2.27's page reads every row's compact or ttl (a.compact ||
		// a.ttl, then .cost): a row kept only for its Undo has neither and
		// crashes it. The page has no Undo for one, so it goes; the kept
		// state is left as it is for the next ask.
		out.Agents = slices.Clone(out.Agents)
		for i, a := range out.Agents {
			out.Agents[i].Advice = slices.DeleteFunc(slices.Clone(a.Advice), func(x tuneAdvice) bool {
				return x.Compact == nil && x.TTL == nil
			})
		}
		writeJSON(rw, out)
	})
	// what Tuned for you changes is this computer's agents' settings,
	// which in gateway mode serve none of the requests it was shown for
	gatewayRefused := func(rw http.ResponseWriter) bool {
		if !ownSessionsOff() {
			return false
		}
		http.Error(rw, "gateway mode: the agents are on other computers; tune them there", http.StatusConflict)
		return true
	}
	type change struct {
		Agent, Knob, Model, Value string
	}
	mux.HandleFunc("POST /api/tune/apply", func(rw http.ResponseWriter, r *http.Request) {
		if gatewayRefused(rw) {
			return
		}
		var in change
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		if err := agent.TuneApply("", in.Agent, in.Knob, in.Model, in.Value); err != nil {
			fail(rw, err)
			return
		}
		tuneForget()
		s, _ := agent.TuneRead("", in.Agent, in.Knob, in.Model)
		writeJSON(rw, s)
	})
	// Claude Code's prompt cache picked in its settings: "5m", "1h", or ""
	// for Claude Code's own default (agent.ClaudeCacheSet)
	mux.HandleFunc("POST /api/settings/claude-cache", func(rw http.ResponseWriter, r *http.Request) {
		var in struct{ Knob, Value string }
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		if err := agent.ClaudeCacheSet("", in.Knob, in.Value); err != nil {
			fail(rw, err)
			return
		}
		tuneForget()
		writeJSON(rw, settingsState())
	})
	// Claude Code's commit trailer (Co-Authored-By) on or off
	// (agent.ClaudeAttributionSet; 9_bishi on X)
	mux.HandleFunc("POST /api/settings/claude-attribution", func(rw http.ResponseWriter, r *http.Request) {
		var in struct{ On bool }
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		if err := agent.ClaudeAttributionSet("", in.On); err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, settingsState())
	})
	// what Codex's config.toml sets before owl, taken over on the
	// user's click (agent.TuneTakeOver): Undo puts it back
	mux.HandleFunc("POST /api/tune/takeover", func(rw http.ResponseWriter, r *http.Request) {
		if gatewayRefused(rw) {
			return
		}
		var in change
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		if err := agent.TuneTakeOver("", in.Agent); err != nil {
			fail(rw, err)
			return
		}
		tuneForget()
		s, _ := agent.TuneRead("", in.Agent, agent.TuneCompact, "")
		writeJSON(rw, s)
	})
	mux.HandleFunc("POST /api/tune/undo", func(rw http.ResponseWriter, r *http.Request) {
		if gatewayRefused(rw) {
			return
		}
		var in change
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		if err := agent.TuneUndo("", in.Agent, in.Knob, in.Model); err != nil {
			fail(rw, err)
			return
		}
		tuneForget()
		s, _ := agent.TuneRead("", in.Agent, in.Knob, in.Model)
		writeJSON(rw, s)
	})
}

// tuneKept is what tune has read of the Claude Code and Codex files: each
// file's calls made tune's, by the size and time it had. The Context tab
// asks for the advice at every refresh, 5s by default, and each ask read
// every session file of the range whole into sessions.Call (300k calls
// were ~500 MB at once, a second of CPU each time): a small server went
// down with the tab open (Yayoi_no_yume on X). Now a file is read again
// only when it changed, one at a time, and what is kept of a call is
// tuneCall's 32 bytes and its message's hash, some 40.
//
// Refreshes filter out pre-window calls on the compact tuneCall.at timestamp
// before materialising tune.Call, and advise one agent at a time so each
// agent's expanded slice can be reclaimed before the next begins.
var tuneKept = struct {
	sync.Mutex
	files map[string]tuneFile
}{files: map[string]tuneFile{}}

// tuneZeroAt is tuneCall.at for a call whose Time is the zero time: unix
// nanoseconds can't hold it, and a real call's time never comes near.
const tuneZeroAt = math.MinInt64

// tuneCall is a tune.Call kept compactly. What every call of a file shares,
// its Stream and whether it is a subagent's, is kept once in tuneFile; its
// Model is an index into that file's few names. The numbers are int32: a
// call's prompt and the cache it wrote are at most the model's whole window
// (Claude's [1m] 1,000,000 tokens, Codex's 272,000), its output what one
// reply carries, and a compaction hours, while int32 holds 2.1 billion. A
// file has a handful of models, far under uint16's 65,536. A call outside
// these ranges is kept whole in tuneFile.wide instead of being truncated.
// A compaction's ms is held only for the calls that had one, in comp.
type tuneCall struct {
	// at is the instant in unix nanoseconds (tuneZeroAt for the zero Time);
	// it comes back in UTC, which every reader's Before, Sub and Compare
	// take as the same instant
	at     int64
	prompt int32
	out    int32
	wrote  int32
	wrote1 int32
	msg    uint32 // index in tuneFile.msgs of the call's own message
	model  uint16 // index in tuneFile.models
	long   bool
}

type tuneFile struct {
	size   int64
	mod    time.Time
	agent  string
	calls  []tuneCall
	models []string
	// stream and sub are what the compact calls share; a call that said
	// otherwise is in wide
	stream string
	sub    bool
	// msgs: each of its calls' message, hashed, the failed ones too
	msgs []uint64
	// comp is the ms a compaction kept the agent waiting, for the calls
	// that had one; keyed like wide
	comp map[uint32]int32
	// wide keeps the calls the compact form can't hold: a number past
	// int32, a time unix nanoseconds can't hold, or a stream or sub that
	// differs from the file's. Its key is the call's index in calls.
	wide map[uint32]tune.Call
}

// compactTuneCall is c as a tuneCall, and its compaction's ms; broke when a
// value doesn't fit, and then the caller keeps c whole.
func compactTuneCall(c tune.Call) (k tuneCall, comp int32, broke bool) {
	if c.Time.IsZero() {
		k.at = tuneZeroAt
	} else if ns := c.Time.UnixNano(); time.Unix(0, ns).UTC().Equal(c.Time) {
		k.at = ns
	} else {
		return k, 0, true
	}
	if int64(c.Prompt) != int64(int32(c.Prompt)) || int64(c.Out) != int64(int32(c.Out)) ||
		int64(c.Wrote) != int64(int32(c.Wrote)) || int64(c.Wrote1) != int64(int32(c.Wrote1)) ||
		c.Compact != int64(int32(c.Compact)) {
		return k, 0, true
	}
	k.prompt, k.out, k.wrote, k.wrote1 = int32(c.Prompt), int32(c.Out), int32(c.Wrote), int32(c.Wrote1)
	k.long = c.Long
	return k, int32(c.Compact), false
}

// call is calls[i] made tune's again.
func (f *tuneFile) call(i int) tune.Call {
	if c, ok := f.wide[uint32(i)]; ok {
		return c
	}
	k := f.calls[i]
	c := tune.Call{
		Stream: f.stream, Sub: f.sub, Long: k.long,
		Prompt: int(k.prompt), Out: int(k.out), Wrote: int(k.wrote), Wrote1: int(k.wrote1),
		Compact: int64(f.comp[uint32(i)]),
	}
	if k.at != tuneZeroAt {
		c.Time = time.Unix(0, k.at).UTC()
	}
	if int(k.model) < len(f.models) {
		c.Model = f.models[k.model]
	}
	return c
}

// tuneFileOf makes a file's kept calls of what its source read. A call the
// compact form can't hold, the first that names another stream, goes in
// wide, so what call gives back is what FromCall made of it.
func tuneFileOf(agent string, cs []sessions.Call) tuneFile {
	f := tuneFile{agent: agent}
	f.msgs = make([]uint64, len(cs))
	calls := make([]tuneCall, 0, len(cs))
	models := map[string]uint16{}
	haveStream := false
	for i, c := range cs {
		f.msgs[i] = msgHash(c.Msg)
		tc, ok := tune.FromCall(c)
		if !ok {
			continue
		}
		if !haveStream {
			f.stream, f.sub, haveStream = tc.Stream, tc.Sub, true
		}
		k, comp, broke := compactTuneCall(tc)
		if tc.Stream != f.stream || tc.Sub != f.sub {
			broke = true
		}
		var idx uint16
		if !broke {
			var seen bool
			if idx, seen = models[tc.Model]; !seen {
				if len(f.models) > math.MaxUint16 {
					broke = true
				} else {
					idx = uint16(len(f.models))
					models[tc.Model] = idx
					// the file's own names outlive the read: don't hold a
					// line's buffer through one
					f.models = append(f.models, strings.Clone(tc.Model))
				}
			}
		}
		k.msg = uint32(i)
		if broke {
			if f.wide == nil {
				f.wide = map[uint32]tune.Call{}
			}
			f.wide[uint32(len(calls))] = tc
		} else {
			k.model = idx
			if comp != 0 {
				if f.comp == nil {
					f.comp = map[uint32]int32{}
				}
				f.comp[uint32(len(calls))] = comp
			}
		}
		calls = append(calls, k)
	}
	if cap(calls) != len(calls) {
		// calls that failed or carried no prompt leave the reservation
		// high; keep the exact length the ways ask over
		exact := make([]tuneCall, len(calls))
		copy(exact, calls)
		calls = exact
	}
	f.calls = calls
	return f
}

// tuneAnswer is the advice last given. Working it out goes over every
// call of the range, a week's 300k of them half a second of CPU and a few
// hundred MB at once, too much for each refresh of the Usage page (5s): it
// stands for ctxAgain, and a setting tune changes lets it go at once.
var tuneAnswer struct {
	sync.Mutex
	days int
	at   time.Time
	out  tuneState
}

// tuneFor is the advice over the last days.
func tuneFor(days int) tuneState {
	tuneAnswer.Lock()
	defer tuneAnswer.Unlock()
	if tuneAnswer.days == days && time.Since(tuneAnswer.at) < ctxAgain {
		return tuneAnswer.out
	}
	since := time.Now().AddDate(0, 0, -days)
	out := tuneState{Days: days, Agents: []tuneAgent{}}
	weigh := pricedWeights(settings.Load())
	tuneCallsSinceEach(since, func(name string, calls []tune.Call) {
		if ta, ok := adviseAgent(name, calls, "", weigh); ok {
			out.Agents = append(out.Agents, ta)
		}
	})
	tuneAnswer.days, tuneAnswer.at, tuneAnswer.out = days, time.Now(), out
	return out
}

func tuneForget() {
	tuneAnswer.Lock()
	tuneAnswer.at = time.Time{}
	tuneAnswer.Unlock()
}

// tuneRead, in tests, is told each file tune reads.
var tuneRead func(path string)

func msgHash(s string) uint64 {
	if s == "" {
		return 0
	}
	h := fnv.New64a()
	h.Write([]byte(s))
	return h.Sum64() | 1
}

// tuneCallsSince is each agent's calls since, as sessions.Calls has them:
// a message a resumed Claude Code session copied is the earlier file's.
func tuneCallsSince(since time.Time) map[string][]tune.Call {
	by := map[string][]tune.Call{}
	tuneCallsSinceEach(since, func(name string, cs []tune.Call) {
		if len(cs) > 0 {
			by[name] = cs
		}
	})
	return by
}

// tuneCallsSinceEach refreshes the compact file cache once and yields each
// agent's window calls one agent at a time so callers can release one
// agent's expanded tune.Call slice before expanding the next.
func tuneCallsSinceEach(since time.Time, yield func(agent string, cs []tune.Call)) {
	var srcs []sessions.CallSource
	for _, s := range sessions.CallSources() {
		if (s.Agent == "claude" || s.Agent == "codex") && !s.Modified.Before(since) {
			srcs = append(srcs, s)
		}
	}
	// earlier files own messages copied into a resumed Claude session
	sort.Slice(srcs, func(i, j int) bool {
		if !srcs[i].Modified.Equal(srcs[j].Modified) {
			return srcs[i].Modified.Before(srcs[j].Modified)
		}
		return srcs[i].Path < srcs[j].Path
	})
	tuneKept.Lock()
	on := make(map[string]bool, len(srcs))
	for _, s := range srcs {
		on[s.Path] = true
		if f, ok := tuneKept.files[s.Path]; ok && f.size == s.Size && f.mod.Equal(s.Modified) && f.agent == s.Agent {
			continue
		}
		if tuneRead != nil {
			tuneRead(s.Path)
		}
		f := tuneFileOf(s.Agent, sessions.ReadCallSource(s))
		f.size, f.mod = s.Size, s.Modified
		tuneKept.files[s.Path] = f
	}
	for p := range tuneKept.files {
		if !on[p] {
			delete(tuneKept.files, p)
		}
	}
	sinceNS := since.UnixNano()
	canFastSince := time.Unix(0, sinceNS).UTC().Equal(since.UTC())
	// Snapshot per-agent file handles while holding tuneKept.Lock, then expand
	// and advise each agent sequentially outside the lock.
	bySrc := map[string][]tuneFile{"claude": nil, "codex": nil}
	for _, s := range srcs {
		f := tuneKept.files[s.Path]
		bySrc[f.agent] = append(bySrc[f.agent], f)
	}
	tuneKept.Unlock()

	for _, name := range []string{"claude", "codex"} {
		files := bySrc[name]
		var cs []tune.Call
		seen := map[uint64]bool{}
		for _, f := range files {
			for i := range f.calls {
				if m := f.msgs[f.calls[i].msg]; m != 0 && seen[m] {
					continue
				}
				// Fast-path timestamp check on the compact 32-byte entry before
				// materialising a 112-byte tune.Call.
				if canFastSince {
					if _, wide := f.wide[uint32(i)]; !wide {
						if at := f.calls[i].at; at != tuneZeroAt && at < sinceNS {
							continue
						}
					}
				}
				c := f.call(i)
				if c.Time.Before(since) {
					continue
				}
				cs = append(cs, c)
			}
			for _, m := range f.msgs {
				if m != 0 {
					seen[m] = true
				}
			}
		}
		slices.SortStableFunc(cs, func(a, b tune.Call) int { return b.Time.Compare(a.Time) })
		yield(name, cs)
	}
}

// claudeCacheJSON is one of Claude Code's prompt-cache lifetimes: its
// knob (agent.TuneCache, agent.TuneSubCache), the value it runs at ("" for
// Claude Code's own default), and the variable that sets it, when one does.
type claudeCacheJSON struct {
	Knob   string `json:"knob"`
	Value  string `json:"value,omitempty"`
	Locked string `json:"locked,omitempty"`
}

func claudeCacheState() []claudeCacheJSON {
	var out []claudeCacheJSON
	for _, knob := range []string{agent.TuneCache, agent.TuneSubCache} {
		s, err := agent.TuneRead("", "claude", knob, "")
		if err != nil {
			continue
		}
		out = append(out, claudeCacheJSON{Knob: knob, Value: s.Value, Locked: s.Locked})
	}
	return out
}
