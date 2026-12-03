package catalog

import (
	"slices"
	"strconv"
	"strings"

	"github.com/istoo/owl/internal/lazyre"
)

// AnthropicModel is one of Anthropic's own models, which think only when asked,
// so a request for one is left as the agent sent it.
var AnthropicModel = lazyre.New(`(?i)(?:^|[/.:-])claude-`)

// ThinksOnlyWhenAsked is a model that takes thinking turned off on the
// Messages API whatever its levels: one of Anthropic's own (AnthropicModel,
// or a relay's opus-5.5). Another vendor's model there takes it off only
// when none is among its levels; without it, it always thinks, and GLM-5.3
// turns thinking disabled away (#699).
func ThinksOnlyWhenAsked(model string) bool {
	return AnthropicModel.MatchString(model) || claudeVersion.MatchString(strings.ToLower(model))
}

// claudeVersion finds the family's version in a Claude model id however a
// relay spells it: claude-opus-4-6, claude-opus-5, anthropic.claude-sonnet-4.6-v1,
// a relay's opus-5.5, claude-fable-5-1, or the old order, claude-3-7-sonnet.
var claudeVersion = lazyre.New(`(?:^|[^a-z0-9])(?:claude-)?(?:opus|sonnet|haiku|fable|mythos)-(\d{1,2})(?:[-.](\d{1,2}))?(?:[^0-9]|$)|claude-(\d+)(?:[-.](\d))?-(?:opus|sonnet|haiku)`)

// AdaptiveOnly is a Claude model from 4.6 on, which thinks adaptively:
// claude-opus-5-5 refuses thinking.type=enabled with a budget ("requires
// adaptive thinking"), as do Fable and Mythos 5 and 5.1, whose adaptive
// thinking is always on, so how hard it thinks goes in output_config.effort.
func AdaptiveOnly(model string) bool {
	major, minor, ok := ClaudeVersionOf(model)
	return ok && (major > 4 || major == 4 && minor >= 6)
}

// NoXhigh is a Claude that thinks only adaptively but has no xhigh effort,
// Opus and Sonnet 4.6, so it is asked max in its place. Every later one
// takes xhigh (platform.claude.com/docs/en/build-with-claude/effort), and
// max there spends without limit.
func NoXhigh(model string) bool {
	major, minor, ok := ClaudeVersionOf(model)
	return ok && major == 4 && minor == 6
}

// ClaudeVersionOf is a Claude model's version as claudeVersion reads it;
// ok is false for a model it doesn't read as a Claude.
func ClaudeVersionOf(model string) (major, minor int, ok bool) {
	m := claudeVersion.FindStringSubmatch(strings.ToLower(model))
	if m == nil {
		return 0, 0, false
	}
	v := m[1:3]
	if m[3] != "" {
		v = m[3:5]
	}
	major, _ = strconv.Atoi(v[0])
	minor, _ = strconv.Atoi(v[1])
	return major, minor, true
}

// AdaptiveThinking is AdaptiveOnly for agents told how to ask a model: a
// Claude that takes thinking.type=adaptive and an effort, never a budget.
func AdaptiveThinking(model string) bool { return AdaptiveOnly(model) }

// glmOutputEffort is effortInOutputConfig's Z.ai half.
var glmOutputEffort = lazyre.New(`(?i)glm-5\.[23](?:$|[-.:/\[])`)

// AdaptiveWithEffort is, for agents told how to ask a model, one of
// effortInOutputConfig's that takes thinking adaptive with its level in
// output_config.effort: Z.ai's GLM-5.2 and GLM-5.3 (tried live on GLM-5.3,
// 10-24: max thought about three times high's). An agent whose budget
// can't say max (pi-ai clamps it to high's) asks them so. MiniMax's
// M3.1-Flash isn't, until it is tried (#3496).
func AdaptiveWithEffort(model string) bool { return glmOutputEffort.MatchString(model) }

// AsksAdaptively is a model an agent on pi-ai (dsh's and Pi's) asks on
// Anthropic's Messages API with compat.forceAdaptiveThinking: thinking
// adaptive, its level in output_config.effort. Without the switch pi-ai
// sends a budget, and its budget path clamps xhigh and max to high's 16384
// (clampReasoning). It is one of:
//   - a Claude that thinks only adaptively (AdaptiveThinking), which turns
//     a budget away;
//   - Z.ai's GLM-5.2 and GLM-5.3 (AdaptiveWithEffort), whose Max reached
//     them as high (01huadalang on Discord, 10-24);
//   - a Gemini 3 or later (GeminiGeneration), which is asked a level, never
//     a budget: geminiLevelBody turns a budget sent to a relay into this
//     same shape, and agy-cli's plugin reads output_config.effort first. Its
//     xhigh reached agy-cli/gemini-4-hydrogen as high (#6778).
//
// pi-ai still sends thinking disabled for reasoning off with the switch on,
// so a model that can stop thinking still does.
func AsksAdaptively(model string) bool {
	return AdaptiveOnly(model) || AdaptiveWithEffort(model) || GeminiGeneration(strings.ToLower(model)) >= 3
}

// geminiVersion is the major version in a Gemini model's id, as the id
// names it: gemini-4-argon, models/gemini-3.8-flash, gemini-2.5-pro.
var geminiVersion = lazyre.New(`(?:^|/)gemini-(\d+)`)

// GeminiGeneration is the generation of Gemini model names, 0 for an id
// that names none (a non-Gemini model, or an alias such as
// gemini-flash-latest, which may still be a 2.5). From Gemini 3 a model is
// told a thinking level; Gemini 4 turns a budget away with "Thinking
// budget is not supported for this model. Use thinking level instead."
// (#2083), so a new generation isn't sent one either.
func GeminiGeneration(model string) int {
	m := geminiVersion.FindStringSubmatch(model)
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

// EffortOf normalises the reasoning effort names the APIs use. Each level
// is its own constant, never s: s is read from a request's body, which
// decodeJSON shares, and strings.ToLower hands back a string already in
// lower case as it is — a route keeps its tries' efforts, so every route
// kept its request's whole body, 60 of them (7.5 MB each, 450 MB live
// in a live owl).
func EffortOf(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "minimal", "none":
		return "low"
	case "low":
		return "low"
	case "medium":
		return "medium"
	case "high":
		return "high"
	case "xhigh":
		return "xhigh"
	case "max":
		return "max"
	case "ultra": // Codex's max, with its own agents to hand work to
		return "max"
	}
	// a vendor's own word for a level (Trae's light, extra_high), which
	// an agent sends for a model listing it; fitted back to the model's
	// own word on the way out (FitEffort)
	if l, ok := EffortAliases[strings.ToLower(strings.TrimSpace(s))]; ok {
		return l
	}
	return ""
}

// ByStrength is efforts weakest first, in EffortRank's order; a level it
// doesn't know keeps its place among the others of its kind, after them.
func ByStrength(efforts []string) []string {
	rank := func(e string) int {
		if i := slices.Index(EffortRank, e); i >= 0 {
			return i
		}
		return len(EffortRank)
	}
	out := slices.Clone(efforts)
	slices.SortStableFunc(out, func(a, b string) int { return rank(a) - rank(b) })
	return out
}

// FitEffort is the level of the model's own nearest the one asked for — a
// tie goes up — or the one asked for when the model's aren't known. Codex
// asks "medium" of a model it was given no levels for, and an agent's
// setting can outlive the model it was picked for; GLM-5.3 takes low, high
// and max only.
//
// Codex's ultra is no API's level, whatever a list says (ChatGPT's lists
// it for Codex's picker; owl offers it on Copilot's gpt-6.1-sol, #656):
// it is sent as max, or the nearest the model has below it.
func FitEffort(want string, levels []string) string {
	if want == "ultra" {
		want = "max"
		levels = slices.DeleteFunc(slices.Clone(levels), func(l string) bool { return l == "ultra" })
	}
	return NearestEffort(want, levels)
}

// BudgetOf is the Anthropic thinking budget for an effort level.
func BudgetOf(effort string) int {
	switch effort {
	case "low":
		return 4096
	case "medium":
		return 10000
	case "high":
		return 24000
	case "xhigh", "max":
		return 32000
	}
	return 10000
}

// ThinkingBudget is the Anthropic thinking budget the gateway reads an
// effort level as, for an agent's config that has to name one (ZCode's).
func ThinkingBudget(effort string) int { return BudgetOf(EffortOf(effort)) }

// EffortOfBudget goes the other way, for Anthropic clients asking others.
func EffortOfBudget(n int) string {
	switch {
	case n <= 0:
		return ""
	case n <= 4096:
		return "low"
	case n <= 12000:
		return "medium"
	case n <= 24000:
		return "high"
	}
	return "xhigh"
}
