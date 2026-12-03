package claudedesk

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/istoo/owl/internal/provider"
	"github.com/istoo/owl/internal/settings"
)

// Models is /v1/models as Claude Desktop is shown it: every model
// picked for it (provider.CatalogFor, the Agents page's model list) by an id
// it keeps (claudeLooking), named as the agents' lists name models
// (Names: the Provider in model names setting, so its menu reads
// like Codex's, #1746). Desktop shows the name, not the id, and its
// description after it, so none is given but a 1M entry's (desktop1M) and
// the provider of a row Desktop names after its catalog (SaidBy); it
// folds rows of one name into one entry, so no two of one name read the
// same (Names). A model of 1M or more is listed by its "[1m]" id
// under settings.DesktopLongest, described as Desktop's own 1M entry is
// (desktop1M). A build that has no mythos word (KnowsMythos) is
// shown a reasoning-level model by its plain alias instead of the picker
// one, which such a build would drop whole (#2426).
//
// base gives the row each model starts from — the gateway's own model
// object, so this package holds Desktop's names, ids, windows and tiers
// alone. A nil base starts each row empty.
func Models(entries []provider.Entry, knowsMythos bool, base func(provider.Entry) map[string]any) []map[string]any {
	return models(entries, knowsMythos, base)
}

func models(entries []provider.Entry, knowsMythos bool, base func(provider.Entry) map[string]any) []map[string]any {
	names := Names("claude-desktop", entries)
	// the tier each model stands in for: the user's pick only (a model
	// picked for two is tagged with the first, desktopTierTurn sends the
	// other). A Claude model is never tagged with its own tier unasked:
	// Desktop's Claude Code then sent every haiku call (its small, fast
	// model) to whichever provider served a claude-haiku, Leee's while the
	// chat was on AgentRouter's gpt-6.1-sol (cybercaius on Discord).
	// Untagged, Claude Code asks for its own id of the tier, which
	// desktopTurn keeps on the chat's provider (servedBeside).
	tierOf := tierOf(Tiers())
	longest := settings.Shared().DesktopLongest
	labels := provider.LabelsFor("claude-desktop", entries)
	data := make([]map[string]any, 0, len(entries))
	for i, e := range entries {
		m := map[string]any{}
		if base != nil {
			m = base(e)
		}
		m["display_name"] = names[i]
		id := claudeLooking(e)
		if !knowsMythos && strings.HasPrefix(id, desktopEffortAlias) {
			id = AliasFor(e.ID)
		}
		m["id"] = id
		var said []string
		if listed1M(e, longest) {
			m["id"] = m["id"].(string) + "[1m]"
			said = append(said, windowSaid(e))
		}
		if by := saidBy(e, labels[i]); by != "" {
			said = append(said, by)
		}
		if len(said) > 0 {
			m["description"] = strings.Join(said, " · ")
		}
		if t := tierOf[e.ID]; t != "" {
			m["anthropic_family_tier"], m["is_family_default"] = t, true
		}
		data = append(data, m)
	}
	return data
}

// desktop1M is the max_input_tokens from which Claude Desktop adds a 1M
// entry beside a gateway model whose id has no "[1m]" (the discovery in its
// app.asar, 2.7032: supports_1m when given, else max_input_tokens >= 1e6;
// one whose id has "[1m]" gets none). Under settings.DesktopLongest such a
// model is listed by that 1M id alone (#1272), which owl serves as the
// plain one (aliased, provider.Resolve take "[1m]" off), so a session
// saved on the plain id still runs.
//
// Desktop says which entry is the 1M one only on the entry it adds: its
// description is "1M context window" (WLt in JLt, 2.7032). A row of
// owl's whose id has "[1m]" gets nothing of that (PIt gives supports1m
// to a bare id alone, and OIt folds a "[1m]" row only into a bare one
// beside it), so it was shown as the plain model, by name alone, and the
// switch read as doing the reverse of what it says (杰多夫 on Discord).
// The row is described as Desktop describes its own 1M entry
// (desktop1MSaid); its id, which Desktop hands Claude Code, has the "[1m]"
// that gives a session the 1M window.
const desktop1M = 1_000_000

// listed1M says e is listed to Claude Desktop by its "[1m]" id,
// longest being settings.DesktopLongest: a model of 1M or more under
// it, and one past 200K and under 1M that isn't Claude's always
// (midWindow).
func listed1M(e provider.Entry, longest bool) bool {
	return longest && e.Context >= desktop1M || midWindow(e)
}

// desktop200K is the window Claude Desktop 5.11492 starts its Code tab's
// Claude Code with (CLAUDE_CODE_MAX_CONTEXT_TOKENS=200000 in its
// --settings file, Fcn in its app.asar), which comes before the one owl
// writes to ~/.claude/settings.json.
const desktop200K = 200_000

// midWindow says e's window is past Desktop's 200K and under 1M,
// so by its plain id it ran at 200K whatever the user set (872K on a GPT,
// RQuantum198888 on X), and Desktop offers no 1M entry for it. Claude
// Code 2.1.326 takes a "[1m]" id for 1M over that 200K (peo in aV), so it
// is listed by that id and compacts within its own window, the
// modelSettings.<id>.autoCompactWindow owl writes for it (claudePlan),
// described by its real size (windowSaid). A Claude model has its
// own window in Claude Code and keeps its id.
func midWindow(e provider.Entry) bool {
	return e.Context > desktop200K && e.Context < desktop1M && ClaudeModel(e) == ""
}

// windowSaid is the description of a row listed by its "[1m]" id:
// Desktop's own for its 1M entry (desktop1MSaid), or the model's real
// window, "872K context window", for one under 1M.
func windowSaid(e provider.Entry) string {
	if e.Context >= desktop1M {
		return desktop1MSaid
	}
	return strconv.Itoa((e.Context+500)/1000) + "K context window"
}

// Listed1M says Claude Desktop is shown e by its "[1m]" id, which
// its Code tab hands Claude Code, so a session on it has the 1M window.
func Listed1M(e provider.Entry) bool {
	return listed1M(e, settings.Shared().DesktopLongest)
}

// desktop1MSaid is the description Claude Desktop gives the 1M entry it
// adds (WLt in its app.asar, 2.7032).
const desktop1MSaid = "1M context window"

// saidBy is the provider Claude Desktop's menu says under e, where
// the name it shows can't: "" but for a row Desktop names after its own
// model catalog (Number), whose label, by the Provider in model
// names setting, has its provider after it.
//
// Desktop 4.4212 labels a picker row by its catalog's name before the
// gateway's display_name (ngn in its app.asar: labelOverride, then the
// catalog's name, then display_name; only an admin's inferenceModels list
// has labelOverride), so every provider's claude-opus-5-5 read "Opus 5.5"
// and the menu told them apart only by the tail of the id, "(…7922287072
// .anthropic.claude-opus-5-5)" (4 v5 on Discord: 老林夕, 新林夕, 百德 and
// chatflowsai's alike). The row's description is the gateway's before the
// catalog's, which has none for these models, and Desktop shows it under
// the name, so the provider goes there. The id stays as it was, for a
// session or a pick saved on it.
func saidBy(e provider.Entry, label string) string {
	if Number(e) == "" || e.Provider.Name == "" || !strings.HasSuffix(label, " · "+e.Provider.Name) {
		return ""
	}
	return e.Provider.Name
}

// Names are the names Claude Desktop (or Claude Science, agent) is
// shown entries by, in order:
// as the agents' lists name them (provider.Labels, the Provider in model
// names setting: on, every name with its provider's after it; own, a name
// the user gave just as they wrote it; off, names plain — but two of one
// name keep their provider's, so they stay apart), and where that still
// leaves two alike (one provider's models named alike) the model's own id
// after it, short as the name already says the provider, or the whole
// catalog id where that is still not enough (two providers of one name),
// for Desktop's menu shows the name alone.
func Names(agent string, entries []provider.Entry) []string {
	out := provider.LabelsFor(agent, entries)
	count := func(names []string) map[string]int {
		same := map[string]int{}
		for _, s := range names {
			same[strings.ToLower(s)]++
		}
		return same
	}
	same := count(out)
	short := slices.Clone(out)
	for i, e := range entries {
		if same[strings.ToLower(out[i])] > 1 {
			model := e.ID
			if e.Provider != nil {
				model = strings.TrimPrefix(e.ID, e.Provider.ID+"/")
			}
			short[i] = out[i] + " (" + model + ")"
		}
	}
	still := count(short)
	for i, e := range entries {
		if short[i] != out[i] && still[strings.ToLower(short[i])] > 1 {
			short[i] = out[i] + " (" + e.ID + ")"
		}
	}
	return short
}

// A model the user picks for one of Claude Desktop's tiers is, for the
// Code tab's Claude Code, a model it doesn't know: it runs it with its
// generic prompt, not the one it has for the Claude model of that tier
// (moer2831 on Discord: 通用提示词和对应模型提示词差距挺大的). Desktop
// 4.29 and later take behavesAs, the Claude model whose prompt profile,
// capability and effort defaults apply, only from the inferenceModels list
// of a profile (models.list in its app.asar, 4.4212: z3t hands Claude Code
// modelPicker.options with each entry's behavesAs; the gateway's
// behaves_as feeds Desktop's own effort profile only). A list there
// replaces the gateway's /v1/models in Desktop's menu, and while none of
// its names is a bare tier word Desktop doesn't read /v1/models at all
// (adminListObviatesDiscovery), so the list owl writes is the whole of
// what /v1/models gives Desktop, in its order, by its ids, each with what
// Desktop would have read off the row: its display_name as labelOverride,
// supports1m for a window of 1M and up (and prefer1m for a model listed by
// its 1M id alone), the tier of a pick. Older builds take the entries' names and
// drop the rest (2.7032's entry is a zod object, which strips unknown
// keys).

// InferenceModels is the inferenceModels list owl gives Claude
// Desktop's profile: nil while no model it lists is picked for a tier and
// no two rows read alike there (namesClash), when Desktop finds
// owl's models on its own (/v1/models). ok is false
// when the picks can't be read: whatever is written stays. A model picked
// for two tiers is tagged here with the first only; the later tiers are
// given it through /v1/models (TierRows), as every entry here is a
// row of Desktop's model menu, which the list replaces (yanghonghang on X:
// "Gemini 4 Hydrogen · haiku" in the menu beside Gemini 4 Hydrogen).
func InferenceModels() (list []map[string]any, ok bool) {
	picked, ok := tiersKnown()
	if !ok {
		return nil, false
	}
	tierOf := tierOf(picked)
	shown, _ := provider.CatalogFor("claude-desktop")
	rows := models(shown, true, nil)
	tagged := false
	for i, m := range rows {
		e := shown[i]
		id, _ := m["id"].(string)
		name, long := strings.CutSuffix(id, "[1m]")
		// Desktop reads /v1/models no more once a profile lists models
		// whose names aren't bare tier words (adminListObviatesDiscovery
		// in its app.asar, 4.4212), unless modelDiscoveryEnabled says to
		// (Discovers), and names an entry by its labelOverride,
		// else its catalog's name, else the discovered row's, else the id
		// itself (pzn, ngn): every mythos-owl-<n> read as that id
		// (chengming0v0 on Discord). Each entry is labelled as /v1/models
		// labels its row, a catalog-named Claude model too, whose
		// provider the skipped description said (saidBy).
		entry := map[string]any{"name": name, "labelOverride": m["display_name"]}
		if long {
			entry["supports1m"], entry["prefer1m"] = true, true
		} else if e.Context >= desktop1M {
			entry["supports1m"] = true
		}
		if t := tierOf[e.ID]; t != "" {
			tagged = true
			entry["anthropicFamilyTier"], entry["isFamilyDefault"] = t, true
			if b := runsAs(e, name, t); b != "" {
				entry["behavesAs"] = b
			}
		}
		list = append(list, entry)
	}
	if !tagged && !namesClash(rows) {
		return nil, true
	}
	return list, true
}

// namesClash says two of rows are ones Claude Desktop names after
// the same model of its own catalog (catalogNamed), so its menu
// reads them alike whatever their display_name says, and Desktop 5.11492
// tells them apart by the part of their ids that differs, "Opus 5.5
// (…5226054409.anthropic.claude-opu…)" (onkashiko on X: agy-cli's and
// another provider's claude-opus-5-5). Only an entry's labelOverride comes
// before the catalog's name, and Desktop leaves such an entry's label as
// it is (xVn in its app.asar, 5.11492: keep), so while two clash the list
// is written for each row's display_name ("Opus 5.5 · agy-cli"), as while
// a tier is picked. The ids stay as they are.
func namesClash(rows []map[string]any) bool {
	seen := map[string]bool{}
	for _, m := range rows {
		id, _ := m["id"].(string)
		c := catalogNamed(id)
		if c == "" {
			continue
		}
		if seen[c] {
			return true
		}
		seen[c] = true
	}
	return false
}

// catalogNamed is the Claude model of Desktop's catalog that it
// names a row of id by, as it reads ids (IC in its app.asar: lowercased,
// "[1m]" and a Bedrock-style "<profile>.anthropic." prefix and a date taken
// off), or "" for an id it names by display_name.
func catalogNamed(id string) string {
	m := strings.ToLower(strings.TrimSuffix(id, "[1m]"))
	if _, rest, ok := strings.Cut(m, desktopClaudeInfix); ok {
		m = rest
	}
	m = desktopDated.ReplaceAllString(m, "")
	if desktopClaude.MatchString(m) {
		return m
	}
	return ""
}

// TierRows are the /v1/models rows, after rows (Models of
// shown), that give Desktop's Code tab a model picked for two tiers for the
// later ones (sharedTiers): the model's row under its tier's id
// (tierAlias), tagged with that tier. Desktop keys its tiers by
// model id and reads one tier off a row, so the model's own row can't
// carry the second; the menu never shows these while inferenceModels is
// written (Discovers).
func TierRows(shown []provider.Entry, rows []map[string]any) []map[string]any {
	picked, ok := tiersKnown()
	if !ok {
		return nil
	}
	more := sharedTiers(picked)
	var out []map[string]any
	for i, e := range shown {
		if i >= len(rows) {
			break
		}
		for _, t := range more[e.ID] {
			r := maps.Clone(rows[i])
			r["id"] = tierAlias(e, t)
			r["display_name"] = fmt.Sprint(rows[i]["display_name"]) + " · " + t
			r["anthropic_family_tier"], r["is_family_default"] = t, true
			if strings.HasSuffix(fmt.Sprint(rows[i]["id"]), "[1m]") {
				r["supports_1m"] = true
			}
			out = append(out, r)
		}
	}
	return out
}
