package claudedesk

import (
	"fmt"
	"hash/fnv"
	"strconv"
	"strings"

	"github.com/istoo/owl/internal/lazyre"
	"github.com/istoo/owl/internal/provider"
)

// Claude Desktop, pointed at a third-party gateway, keeps a model only when
// its id reads as Anthropic's: it says claude, sonnet, opus, haiku, fable,
// mythos or anthropic, and nowhere names another vendor's model. Its check
// (qo in its app.asar, 2.7032) is
//
//	Vxe.test(id) ? false : Ko.test(id) || ["claude",…,"anthropic"].some(w => id.includes(w))
//
// on the lowercased id, with Vxe the list below. It runs on /v1/models rows,
// on Models entries typed in by hand ("model routing must reference an
// Anthropic model") and on the model a session is started with, so
// anthropic/deepseek/deepseek-flash is turned away for its "deepseek".
var (
	desktopDenied = lazyre.New(`ark-code|astron|command-r|deepseek|doubao|gemini|gemma|glm|gpt|grok|hermes|hy3|kimi|lfm|\bling\b|llama|longcat|mimo|minimax|mistral|mixtral|moonshot|nemotron|openai|phi-|qianfan|qwen|tc-code|\bunic\b|yi-|stepfun|step-3|seed-|bytedance|hunyuan|granite|amazon\.nova|nova-|devstral|ministral|ernie|codex|arcee|trinity|abab|phi\d|\bk2\.|\bm2\.|jamba|arctic|solar|mercury|zamba|kat-coder|\bds-|dpsk`)
	desktopTier   = lazyre.New(`^(sonnet|opus|haiku|fable|mythos)(-[\d.]+)?$`)
	desktopWords  = []string{"claude", "sonnet", "opus", "haiku", "fable", "mythos", "anthropic"}
)

// Accepts is Claude Desktop's check of a gateway model id.
func Accepts(id string) bool {
	l := strings.ToLower(id)
	if desktopTier.MatchString(l) {
		return true
	}
	if desktopDenied.MatchString(l) {
		return false
	}
	for _, w := range desktopWords {
		if strings.Contains(l, w) {
			return true
		}
	}
	return false
}

// KnowsMythos says a Claude Desktop build keeps the mythos word its
// 2.7032 filter knows (desktopWords). Older builds have no such word: the
// Store's 1.6608.2 keeps a gateway model only when its id reads as a
// sonnet|opus|haiku tier or has claude, sonnet, opus, haiku or anthropic in
// it (its app.asar has neither mythos nor fable), so every reasoning-level
// model listed by mythos-owl-<n> vanished from its menu
// (sublatesublate-design). The version a User-Agent names ("Mozilla/5.0 …
// Claude/2.7032.0 Chrome/…") is the only word owl gets of the build: one
// that says a version below 2 falls back to the plain alias every build
// keeps (no effort picker there, and those builds have no mythos effort
// table either). Anything else keeps the picker alias: 2 and up, and a
// request that names no build at all, as the Code tab's Claude Code
// ("claude-cli/… (external, claude-desktop)", known by its key) whose
// ids are mythos-owl-<n> already.
var desktopUAVersion = lazyre.New(` Claude/(\d+)`)

// KnowsMythos says a Claude Desktop build named by ua keeps the mythos
// word (KnowsMythos).
func KnowsMythos(ua string) bool {
	m := desktopUAVersion.FindStringSubmatch(ua)
	if m == nil {
		return true
	}
	n, err := strconv.Atoi(m[1])
	return err != nil || n >= 2
}

// desktopAlias is the prefix of the id a model is listed by to Claude
// Desktop when its own id names no Claude model: anthropic/owl-<number>,
// the number a hash of owl's id, so it stays the model's while the
// catalog changes around it. Desktop's list of other vendors' names grows
// from release to release, so no part of such a model's id is shown to it;
// its display_name and description carry the model's name and owl id.
const desktopAlias = "anthropic/owl-"

// Claude Desktop offers a thinking-effort picker only for a model it knows:
// in a gateway's mode it reads no effort from /v1/models (IIt keeps id,
// display_name, description, supports_1m and anthropic_family_tier), and
// its signed model catalog can't be a gateway's, so its levels come from
// tIt in its app.asar (index.chunk-D3OyLXgG.js, 2.7032):
//
//	let t=IC(e), n=HFt[t] ?? (UFt.test(t) ? VFt : void 0)
//
// HFt its table of Claude models (claude-sonnet-4-6, claude-opus-4-8, …),
// UFt /^(?:claude-)?(?:fable|mythos)(?:-|$)/ with VFt low, medium, high,
// xhigh and max (high recommended, thinking always on), and IC the id
// lowercased with a Bedrock-style "<profile>.anthropic." prefix and a date
// taken off. No provider/model id is either, so no model owl served had
// the picker (ARNO). A model with reasoning levels is listed by one of
// these instead:
//
//   - a Claude model (claude-opus-4-8 at any provider):
//     owl-<number>.anthropic.claude-opus-4-8, which IC reads as
//     claude-opus-4-8 and Claude Code as Claude Opus 4.8, as before;
//   - any other: mythos-owl-<number>, which UFt matches. Nothing in it
//     says haiku, sonnet or opus, so Desktop's small_fast pick is as it
//     was, and Claude Code (which knows claude-mythos-… only) takes it for
//     a model it doesn't know and sends its effort as output_config.effort.
//
// The effort chosen reaches the gateway as thinking plus
// output_config.effort and is fitted to the model's own levels there.
const (
	desktopEffortAlias = "mythos-owl-"
	desktopClaudeInfix = ".anthropic."
)

// ScienceID is Claude Science's agent id.
const ScienceID = "claude-science"

// ScienceAlias is the prefix of the id a model is listed by to Claude
// Science, claude-owl-<number>, as Claude Desktop's alias is numbered.
const ScienceAlias = "claude-owl-"

// desktopClaude is a model id that is Anthropic's own Claude model, as tIt
// knows it: claude-<tier>-<version>, a date taken off.
var (
	desktopClaude = lazyre.New(`^claude-(?:opus|sonnet|haiku|fable|mythos)-\d+(?:-\d+)?$`)
	desktopDated  = lazyre.New(`-\d{8}$`)
)

// claudeFamily is a full id of one of the model families Claude Code has a
// tier for, as Claude Code or a wrapper of it names one: claude-sonnet-4-6,
// claude-fable-5-1, claude-haiku-4-5-20251001, claude-3-5-sonnet-20241022,
// whatever the version, matched by family so a release owl has never
// heard of is one too. A provider's "a/claude-…" is not one.
var claudeFamily = lazyre.New(`^claude-(?:[0-9][0-9.-]*-)?(?:opus|sonnet|haiku|fable)(?:[-.@:]|$)`)

// AliasNumber is the number owl's alias ids carry for id: ten digits, a
// hash of the model's catalog id.
func AliasNumber(id string) string {
	h := fnv.New64a()
	h.Write([]byte(id))
	return fmt.Sprintf("%010d", h.Sum64()%1e10)
}

// AliasFor is the anthropic/owl-<number> id a model that names no Claude
// model is listed by (desktopAlias).
func AliasFor(id string) string { return desktopAlias + AliasNumber(id) }

// ClaudeModel is the Claude model an entry is, lowercased and without a
// date or a vendor's "anthropic/" in front, or "" when it is none. A version
// a provider writes with a dot (Copilot's claude-opus-5.5) is given with a
// dash, as Claude Desktop and Claude Code know the model (provider.ClaudeDashed).
func ClaudeModel(e provider.Entry) string {
	m := strings.ToLower(e.Model)
	if i := strings.LastIndex(m, "/"); i >= 0 {
		m = m[i+1:]
	}
	m = desktopDated.ReplaceAllString(provider.ClaudeDashed(m), "")
	if desktopClaude.MatchString(m) {
		return m
	}
	return ""
}

// claudeLooking is a model's id as Claude Desktop is shown it: one that
// gets its effort picker when the model has reasoning levels, else as it is
// when it already reads as a Claude model's, else its alias (unprefixed
// serves each again).
//
// A routing group is never listed as the Claude model its first member
// is: Desktop names an id it finds in its own model catalog by the
// catalog's name, so two groups led by claude-opus-5-5 read "Opus 5.5"
// there like the model itself, and the group's id would change each time
// its members are reordered. Its mythos-owl-<n> keeps the picker and
// the group's own name.
func claudeLooking(e provider.Entry) string {
	if len(e.Efforts) > 0 {
		if m := ClaudeModel(e); m != "" && e.Group == "" {
			return "owl-" + AliasNumber(e.ID) + desktopClaudeInfix + m
		}
		return desktopEffortAlias + AliasNumber(e.ID)
	}
	if Accepts(e.ID) && !strings.HasPrefix(e.ID, desktopAlias) {
		// its Code tab hands it to Claude Code, which reads a dotted
		// Claude version (claude-opus-4.6) as Claude Opus 4
		return provider.ClaudeSpelled(e.ID)
	}
	return AliasFor(e.ID)
}

// ID is the id Claude Desktop is shown e by, and its Code tab hands
// Claude Code (claudeLooking).
func ID(e provider.Entry) string { return claudeLooking(e) }

// Number is the number Claude Desktop's menu says beside e, so
// the Providers page can say it too and a row of that menu be matched to
// its provider (#2578): "" for every model Desktop names by our
// display_name, which carries the provider already. Only a Claude model
// with reasoning levels, listed as owl-<number>.anthropic.<model>
// (claudeLooking), is named after Desktop's own catalog ("Opus 5.5"), so
// two providers' rows read alike and the menu tells them apart by that id
// and by the provider in its description (saidBy).
// Every other id is the model's own (no number) or an alias Desktop
// doesn't know (mythos-owl-<n>, anthropic/owl-<n>), named by
// display_name.
func Number(e provider.Entry) string {
	rest, ok := strings.CutPrefix(claudeLooking(e), "owl-")
	if !ok {
		return ""
	}
	n, _, ok := strings.Cut(rest, desktopClaudeInfix)
	if !ok {
		return ""
	}
	return n
}

// FamilyID: asked is a full id of a Claude model family (claudeFamily), as
// Claude Code or a wrapper of it names one.
func FamilyID(asked string) bool {
	m := strings.ToLower(strings.TrimSuffix(asked, "[1m]"))
	return claudeFamily.MatchString(m)
}

// Tier is the tier a model id is a Claude model of (claude-opus-4-8,
// a provider's anthropic/claude-sonnet-5), "" when it is none.
func Tier(id string) string {
	m := strings.ToLower(strings.TrimSuffix(id, "[1m]"))
	if i := strings.LastIndex(m, "/"); i >= 0 {
		m = m[i+1:]
	}
	if !claudeFamily.MatchString(m) {
		return ""
	}
	for _, t := range TierNames {
		if strings.Contains(m, t) {
			return t
		}
	}
	return ""
}

// TierAsked says asked is the model the user picked for one of Desktop's
// tiers. That pick is tagged is_family_default, so it is Desktop's own
// small_fast and the titles it asks for carry the pick's id; the pick is
// the user's choice of what small work runs on (#3264, Anarcadia), not the
// first id with haiku in it Desktop picks when no tier is picked — that
// one, and every other title, still follows the session's model, whose
// first token otherwise misses the title's timeout.
func TierAsked(asked string) bool {
	id := strings.TrimSuffix(asked, "[1m]")
	for _, t := range Tiers() {
		if t != "" && t == id {
			return true
		}
	}
	return false
}

// Aliased is the catalog id an alias Claude Desktop was given stands for:
// anthropic/owl-<number> (as it was listed before too),
// mythos-owl-<number> or owl-<number>.anthropic.<claude model>, with
// or without Claude Code's "[1m]"; or Claude Science's,
// claude-owl-<number>.
func Aliased(id string) (string, bool) {
	number := aliasDigits(id)
	if len(number) != 10 {
		return "", false
	}
	// the catalog Desktop and Science are listed from
	for _, e := range provider.CatalogOf("claude-desktop") {
		if AliasNumber(e.ID) == number {
			return e.ID, true
		}
	}
	// a model listed once more for a tier after the first it is picked
	// for (tierAlias), by whichever tier, so a session saved on it
	// is served after the picks change too
	for _, e := range provider.CatalogOf("claude-desktop") {
		for _, t := range TierNames {
			if AliasNumber(tierKey(e.ID, t)) == number {
				return e.ID, true
			}
		}
	}
	return "", false
}

// AliasAsked says asked is one of owl's own alias ids for Claude
// Desktop or Claude Science (Aliased's forms, with or without Claude
// Code's "[1m]"): anthropic/owl-<number>, mythos-owl-<number>,
// owl-<number>.anthropic.<Claude model> or claude-owl-<number>, the
// number one of owl's own (AliasNumber's ten digits). Whether the
// catalog still lists a model under it is not asked: a session saved on an
// old alias is served all the same, and a reply to it must not name the
// alias either (#4667).
func AliasAsked(id string) bool {
	n := aliasDigits(id)
	return len(n) == 10 && strings.IndexFunc(n, func(r rune) bool { return r < '0' || r > '9' }) < 0
}

// aliasDigits is the number in one of owl's alias ids (Aliased's forms,
// with or without Claude Code's "[1m]"), "" when id has none of the forms.
func aliasDigits(id string) string {
	id = strings.TrimSuffix(id, "[1m]")
	if n, ok := strings.CutPrefix(id, desktopAlias); ok {
		return n
	} else if n, ok := strings.CutPrefix(id, desktopEffortAlias); ok {
		return n
	} else if n, ok := strings.CutPrefix(id, ScienceAlias); ok {
		// Claude Science's (science.go)
		return n
	} else if rest, ok := strings.CutPrefix(id, "owl-"); ok {
		if i := strings.Index(rest, desktopClaudeInfix); i > 0 {
			return rest[:i]
		}
	}
	return ""
}
