package claudedesk

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/istoo/owl/internal/lastgood"
	"github.com/istoo/owl/internal/provider"
	"github.com/istoo/owl/internal/settings"
	"github.com/istoo/owl/internal/steady"
)

// Claude Desktop's Code tab runs Claude Code with ANTHROPIC_DEFAULT_<TIER>_MODEL
// set to "" for every tier, unless the gateway's /v1/models tags a model
// with anthropic_family_tier (shortnameIdentityOverrides in its app.asar,
// 2.7032: the first so tagged, or the one also is_family_default). Untagged,
// a subagent on "sonnet" or "haiku" asked for Claude Code's own
// claude-sonnet-… and that, unserved, went to the chat's model: every
// subagent ran on it, whatever its tier (WilianWeng on Discord). The user
// picks a model per tier in owl; a tier with none picked runs on the
// chat's model, or, when the chat is on a Claude model, on its provider's
// model of that tier (servedBeside).
var TierNames = []string{"opus", "sonnet", "haiku", "fable"}

// TiersPath is the file the tier picks are kept in.
func TiersPath() string { return filepath.Join(settings.Dir(), "claude-desktop.tiers.json") }

// Tiers is the catalog id picked for each of Claude Desktop's tiers.
func Tiers() map[string]string {
	out := map[string]string{}
	b, err := os.ReadFile(TiersPath())
	if err == nil {
		json.Unmarshal(b, &out)
	}
	return out
}

// SetTier picks the model (a catalog id) Claude Desktop runs a tier
// on; "" takes the pick away.
func SetTier(tier, id string) error {
	// Tiers reads a file that doesn't parse as no pick: what it held,
	// every other tier's pick, is kept aside before it is written over or
	// taken away
	if err := lastgood.KeepUnparsed(TiersPath(), lastgood.Into[map[string]string]); err != nil {
		return err
	}
	tiers := Tiers()
	if id == "" {
		delete(tiers, tier)
	} else {
		tiers[tier] = id
	}
	if len(tiers) == 0 {
		if err := os.Remove(TiersPath()); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	b, _ := json.MarshalIndent(tiers, "", "  ")
	if err := os.MkdirAll(settings.Dir(), 0o700); err != nil {
		return err
	}
	return steady.WriteFile(TiersPath(), append(b, '\n'), 0o600)
}

// CatalogID is the catalog id of a model as Claude Desktop names it:
// one of its aliases or the catalog id itself.
func CatalogID(id string) string {
	if c, ok := Aliased(id); ok {
		return c
	}
	return id
}

// tierOf is the tier each picked model is tagged with: a model
// picked for two, the first (Models); sharedTiers has the
// rest.
func tierOf(picked map[string]string) map[string]string {
	tierOf := map[string]string{}
	for _, t := range TierNames {
		if id := picked[t]; id != "" && tierOf[id] == "" {
			tierOf[id] = t
		}
	}
	return tierOf
}

// sharedTiers are, by a picked model's catalog id, the tiers it is
// picked for after the first (tierOf). Desktop keys inferenceModels
// by name and reads one tier off an entry (FPn in its app.asar, 4.23118:
// the entry of a tier's anthropicFamilyTier names its
// ANTHROPIC_DEFAULT_<TIER>_MODEL), so a model picked for sonnet and haiku
// left haiku with no model at all: Claude Code in the Code tab got an
// empty ANTHROPIC_DEFAULT_HAIKU_MODEL and ran its small tasks, WebFetch's
// page summaries among them, on the session's model (copilot's
// claude-opus-5.5, 94–244 s each, where the haiku pick answers in seconds).
// Each such tier gets an entry of its own (tierAlias).
func sharedTiers(picked map[string]string) map[string][]string {
	tierOf := tierOf(picked)
	more := map[string][]string{}
	for _, t := range TierNames {
		if id := picked[t]; id != "" && tierOf[id] != t {
			more[id] = append(more[id], t)
		}
	}
	return more
}

// tierKey is what the number of e's id for tier t is made of
// (tierAlias), which Aliased reads back.
func tierKey(id, t string) string { return id + "\x00" + t }

// tierAlias is the id Claude Desktop is shown e by for a tier it is
// picked for after the first (sharedTiers): its own id's form
// (claudeLooking) under a number of its own, so Desktop keeps the two
// entries apart and Claude Code knows a Claude model by either, which
// Aliased reads back to e and the gateway serves as the pick. A model
// listed by its own id has no number to change, and is listed for the
// tier as anthropic/owl-<number>, which runs as e (runsAs).
func tierAlias(e provider.Entry, t string) string {
	n := AliasNumber(tierKey(e.ID, t))
	id := claudeLooking(e)
	if rest, ok := strings.CutPrefix(id, "owl-"); ok {
		if i := strings.Index(rest, desktopClaudeInfix); i > 0 {
			return "owl-" + n + rest[i:]
		}
	}
	if strings.HasPrefix(id, desktopEffortAlias) {
		return desktopEffortAlias + n
	}
	return desktopAlias + n
}

// tiersKnown is Tiers, ok false when the file is there and
// can't be read or parsed: no picks is something else than unknown picks.
func tiersKnown() (map[string]string, bool) {
	out := map[string]string{}
	b, err := os.ReadFile(TiersPath())
	switch {
	case errors.Is(err, os.ErrNotExist):
		return out, true
	case err != nil:
		return nil, false
	}
	if json.Unmarshal(b, &out) != nil {
		return nil, false
	}
	return out, true
}

// desktopBehavesAs is the newest Claude model of each tier as Claude Code
// 2.1.321 knows them (its latest_per_family; Fable 5.2 has a prompt bundle
// of its own there). The Desktop catalog that build carries (v4371,
// 2026-11-09) still ends the fable tier at Fable 5.1, and a Claude Code
// older than 2.1.321 doesn't know Fable 5.2, so on one the fable tier runs
// with the generic prompt until it updates.
var desktopBehavesAs = map[string]string{
	"opus":   "claude-opus-5-5",
	"sonnet": "claude-sonnet-5-5",
	"haiku":  "claude-haiku-5-5",
	"fable":  "claude-fable-5-2",
}

// BehavesAs is the Claude model each picked tier's model runs as in
// Desktop's Code tab, by the id Desktop hands Claude Code (ID); one
// Claude Code knows as a Claude model by that id has its own already
// (runsAs). A tier's own id for a model picked for two
// (tierAlias) has none: Desktop hands Claude Code behavesAs from
// inferenceModels alone, and that id is listed in /v1/models only
// (TierRows). ok is false when the picks can't be read.
func BehavesAs() (as map[string]string, ok bool) {
	picked, ok := tiersKnown()
	if !ok {
		return nil, false
	}
	tierOf := tierOf(picked)
	shown, _ := provider.CatalogFor("claude-desktop")
	as = map[string]string{}
	for _, e := range shown {
		if t := tierOf[e.ID]; t != "" {
			if b := runsAs(e, ID(e), t); b != "" {
				as[ID(e)] = b
			}
		}
	}
	return as, true
}

// TierAliases are, by a picked model's catalog id, the ids Claude
// Desktop is shown it by for the tiers it is picked for after the first
// (tierAlias): nil when no model is picked for two, or the picks
// can't be read.
func TierAliases() map[string][]string {
	picked, ok := tiersKnown()
	if !ok {
		return nil
	}
	more := sharedTiers(picked)
	if len(more) == 0 {
		return nil
	}
	out := map[string][]string{}
	shown, _ := provider.CatalogFor("claude-desktop")
	for _, e := range shown {
		for _, t := range more[e.ID] {
			out[e.ID] = append(out[e.ID], tierAlias(e, t))
		}
	}
	return out
}

// Discovers says owl's Desktop profile has Desktop read
// /v1/models beside its inferenceModels (modelDiscoveryEnabled): while a
// model is picked for two tiers, whose later tiers only /v1/models gives
// (TierRows). Desktop's Code tab pins a tier from a discovered row
// tagged with it (shortnameIdentityOverrides in its app.asar, 2.7032 and
// 4.23118) and one from inferenceModels over that, while its menu is the
// list alone (gXn, 4.23118: the discovered rows only name the list's
// entries), so the later tier gets its model and no row of its own in the
// menu. ok is false when the picks can't be read.
func Discovers() (on, ok bool) {
	if _, ok := tiersKnown(); !ok {
		return false, false
	}
	return len(TierAliases()) > 0, true
}

// runsAs is the behavesAs of e, picked for tier t, listed by id:
// none when Claude Code knows a Claude model by that id on its own, else
// the Claude model e is, else t's newest. A routing group led by a Claude
// model is shown by its mythos-owl-<n> (claudeLooking), which Claude
// Code doesn't know, so it is given the group's model, as a model listed
// by anthropic/owl-<n> is.
func runsAs(e provider.Entry, id, t string) string {
	m := ClaudeModel(e)
	if m == "" {
		return desktopBehavesAs[t]
	}
	if strings.HasPrefix(id, desktopEffortAlias) || strings.HasPrefix(id, desktopAlias) {
		return m
	}
	return ""
}
