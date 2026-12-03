package gateway

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/istoo/owl/internal/appdir"
	"github.com/istoo/owl/internal/claudedesk"
	"github.com/istoo/owl/internal/desktopdir"
	"github.com/istoo/owl/internal/provider"
	"github.com/istoo/owl/internal/settings"
	"github.com/istoo/owl/internal/steady"
)

// desktopTierTurn is the model picked for the tier of a Claude model
// Desktop's Claude Code asked for by Claude Code's own id, which owl
// doesn't serve: a subagent on a tier no model is tagged for, or on one a
// model picked for two tiers isn't tagged with. "" when there is none.
func desktopTierTurn(asked string) string {
	if !unserved(asked) || strings.Contains(asked, "/") {
		return ""
	}
	t := claudedesk.Tier(asked)
	if t == "" {
		return ""
	}
	return claudedesk.Tiers()[t]
}

// isClaudeDesktop is a request from Claude Desktop's own gateway client: its
// Electron session's User-Agent ("Mozilla/5.0 … Claude/2.7032.0 Chrome/…"),
// which says nothing of it before the first slash.
func isClaudeDesktop(r *http.Request) bool {
	ua := r.Header.Get("User-Agent")
	return strings.HasPrefix(ua, "Mozilla/") && strings.Contains(ua, " Claude/")
}

// Claude Desktop sends some requests on a model of its own choosing rather
// than the one its session is on. A session's title (and branch name) is
// asked for by one tool-less request whose model is its "small_fast" pick
// from the gateway's list — the first id with haiku in it, else sonnet,
// else opus (_$n in its app.asar, 2.7032), the session's model only when
// none has one — so {"model":"claude-sonnet-5-thinking","max_tokens":200,
// "system":"You write short session titles. …"} went to a Claude model the
// user never picked. Claude Code in its Code tab asks for its own
// claude-haiku-… by name for small tasks too.
//
// A session's turns carry tools; the model the latest one is for is the one
// the user picked. A small tool-less request (a title's max_tokens is 200,
// a turn's tens of thousands) for a model whose id reads as Claude's, and
// any request for a model owl doesn't serve, goes to that model instead,
// so a chat the user started on a Claude model of their own stays on it,
// unless that model is one the user picked for a tier (claudedesk.TierAsked):
// then it goes as asked, for the pick is what the tier was picked to run
// (#3264). It is kept on disk, so a title asked for before the first turn
// after a restart goes there too; before any turn at all it goes to
// desktopDefault.
var desktopPicked struct {
	sync.Mutex
	model string
	from  string    // the file it was read from
	at    time.Time // when that turn was sent (the file's time once read)
	// a read that failed is unknown, not an empty pick: it is tried again
	// after mirrorRetry, not on every request meanwhile
	failedFrom string
	failedAt   time.Time
}

func desktopPickedPath() string { return filepath.Join(settings.Dir(), "claude-desktop.model") }

// loadPicked reads desktopPicked from its file when it was read from
// another (a new settings.Dir) or not yet. The caller holds its lock.
func loadPicked() {
	path := desktopPickedPath()
	if desktopPicked.from == path {
		return
	}
	if desktopPicked.failedFrom == path && time.Since(desktopPicked.failedAt) < time.Duration(mirrorRetry.Load()) {
		return
	}
	// a new settings dir: what the old one's file held isn't this one's
	desktopPicked.model, desktopPicked.at = "", time.Time{}
	// steady: another owl replaces this file through a rename
	b, err := steady.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		// no pick yet, not a read that failed
		desktopPicked.model, desktopPicked.from, desktopPicked.at = "", path, time.Time{}
		return
	}
	if err != nil {
		desktopPicked.failedFrom, desktopPicked.failedAt = path, time.Now()
		return // what was read before stands
	}
	desktopPicked.model, desktopPicked.from, desktopPicked.at = strings.TrimSpace(string(b)), path, time.Time{}
	desktopPicked.failedFrom, desktopPicked.failedAt = "", time.Time{}
	if fi, err := os.Stat(path); err == nil {
		desktopPicked.at = fi.ModTime()
	}
}

// desktopTurn is the model a Claude Desktop request for asked is served by.
// byClaudeCode is a request Claude Code sent (its claude-cli/ User-Agent)
// rather than Desktop's own client. bySubagent is a subagent's request
// (x-claude-code-agent-id): its turns carry tools too, but its model is
// the one its tier or definition asked for, not the user's pick, so it is
// never kept as the session's model. Before, a subagent on the opus tier's
// model took the session's place until the lead's next turn, and the
// titles asked for meanwhile went to it.
//
// Claude Code names the model of each of its own background requests on
// purpose: its auto mode's safety classifier asks for its sonnet with no
// tools and a max_tokens of 64 or 256, its notification classifier with
// 1024 (#1539, tete1030). So a tool-less request from it goes to the
// session's model only when it is Desktop's title, which Desktop asks
// Claude Code for when its own request fails (`claude -p --model <its
// pick> --system-prompt "You write short session titles…" --tools ""`,
// sent with max_tokens 64000); one for a model owl doesn't serve still
// goes there whoever sent it.
func desktopTurn(asked string, body []byte, byClaudeCode, bySubagent bool) string {
	m, _ := desktopMove(asked, body, byClaudeCode, bySubagent)
	return m
}

// The reasons desktopMove gives for serving a Desktop request on another
// model than it named, kept on its route (Route.Moved) so the Routing
// page says why (Neo on Discord: a row asking for chatflowsai's opus,
// answered by AgentRouter's GPT, read as owl swapping the model).
const (
	movedTier       = "desktop-tier"        // Claude Code's own id of a tier: the model picked for it
	movedCheck      = "desktop-check"       // Desktop's check that the gateway answers: its menu's model
	movedCheckFirst = "desktop-check-first" // …or, with none chosen, the first model it lists
	movedTitle      = "desktop-title"       // a short call without tools Desktop names a model for: the chat's
	movedTitleFirst = "desktop-title-first" // …or, before any turn, the first model it lists
	movedGone       = "desktop-gone"        // a model owl doesn't serve: the chat's
	movedGoneFirst  = "desktop-gone-first"  // …or, before any turn, the first model it lists
	movedBeside     = "desktop-beside"      // Claude Code's own id of a Claude model: that tier on the chat's provider
	movedAside      = "desktop-aside"       // Claude Code's own call: the chat's model
)

// desktopMove is desktopTurn and why the model it gives isn't asked, ""
// when it is.
func desktopMove(asked string, body []byte, byClaudeCode, bySubagent bool) (string, string) {
	to, why := desktopMoveTo(asked, body, byClaudeCode, bySubagent)
	if to == asked {
		return to, ""
	}
	return to, why
}

func desktopMoveTo(asked string, body []byte, byClaudeCode, bySubagent bool) (string, string) {
	if asked == "" {
		return asked, ""
	}
	if m := desktopTierTurn(asked); m != "" {
		return m, movedTier
	}
	if desktopProbe(body) {
		// Desktop's check that the gateway answers, as it starts and from
		// Test connection: on the model the user chose in Desktop's own
		// menu (desktopChosen), else its default model; never the model
		// of whichever session last ran (desktopPicked) on its own,
		// which may be days old and on another provider
		if m := desktopChosen(); m != "" {
			return m, movedCheck
		}
		if m := desktopDefault(asked); m != "" {
			return m, movedCheckFirst
		}
		return asked, ""
	}
	tools := hasTools(body)
	desktopPicked.Lock()
	defer desktopPicked.Unlock()
	loadPicked()
	picked := desktopPicked.model
	if asked == picked {
		if tools && !bySubagent {
			// the session goes on on it: newer than a menu changed meanwhile
			desktopPicked.at = time.Now()
		}
		return asked, ""
	}
	aside := small(body)
	if byClaudeCode {
		aside = desktopTitle(body)
	}
	title := !tools && aside && claudedesk.Accepts(asked) && !claudedesk.TierAsked(asked)
	gone := unserved(asked)
	// Claude Code's own id of a Claude model (claude-haiku-5-5), asked for
	// a background call or a subagent, that some provider serves under
	// that model while the chat is on another: it stays with the chat's
	// provider, as an unserved one does. The user picked one model in
	// Desktop and expects one provider billed, not a Leee haiku beside an
	// AgentRouter chat (cybercaius on Discord). A tier the user picked a
	// model for is tagged in /v1/models, so Claude Code asks for that
	// model by its own id, which is a catalog id and stays as asked.
	elsewhere := !gone && !title && picked != "" && (!tools || bySubagent) && claudeOwnID(asked)
	if elsewhere {
		// a tier the user picked takes Claude Code's own id of it, though
		// a provider lists a model by that name (desktopTierTurn takes
		// one no provider serves)
		if m := claudedesk.Tiers()[claudedesk.Tier(asked)]; m != "" {
			return m, movedTier
		}
	}
	if (gone || elsewhere) && !title {
		if m := servedBeside(asked, picked, byClaudeCode); m != "" {
			return m, movedBeside
		}
	}
	if elsewhere {
		return picked, movedAside
	}
	if gone || title {
		why, first := movedTitle, movedTitleFirst
		if gone {
			why, first = movedGone, movedGoneFirst
		}
		if picked != "" {
			return picked, why
		}
		if m := desktopDefault(asked); m != "" {
			return m, first
		}
		return asked, ""
	}
	if tools && !bySubagent {
		desktopPicked.model, desktopPicked.at = asked, time.Now()
		desktopPicked.failedFrom, desktopPicked.failedAt = "", time.Time{}
		if os.MkdirAll(settings.Dir(), 0o700) == nil {
			steady.WriteFile(desktopPickedPath(), []byte(asked+"\n"), 0o600)
		}
	}
	return asked, ""
}

// claudeOwnID: asked is a Claude model by Claude's own id
// (claude-haiku-5-5, claude-sonnet-4-6[1m]), which no entry has as its
// catalog id; one may still have it as its model.
func claudeOwnID(asked string) bool {
	bare := strings.TrimSuffix(asked, "[1m]")
	if strings.Contains(bare, "/") || claudedesk.Tier(bare) == "" {
		return false
	}
	for _, e := range provider.Catalog() {
		if e.ID == bare {
			return false
		}
	}
	return true
}

// servedBeside is the catalog id the session's provider serves a Claude
// model by that Claude Code asked for by Claude's own id. The provider
// may list it as that model (claude-sonnet-5), or, where no entry has it
// as its id or model: another owl (a Remote owl provider) lists
// it under its own provider's prefix, office/claude/claude-sonnet-5 with
// the model claude/claude-sonnet-5. Its auto mode's classifier asks for
// its sonnet by name while the session is on office/claude/claude-opus-5-5,
// and went to that opus, writing an hour's cache for each tiny reply
// (#2187, SuInk). Only the provider picked is looked at, so another
// provider's model of the same name doesn't take it; of that provider's,
// the one beside the picked model (the same subscription there) comes
// first. With no such model, the provider's newest Claude model of the
// same tier stands in (claude-haiku-5-5 for Claude Code's
// claude-haiku-4-5-20251001), so its small calls stay small and on the
// chat's provider. "" when the session's provider serves no model of the
// tier.
//
// A call Claude Code makes on its own (byClaudeCode: a classifier, a
// small task, a subagent on a tier) is given one of the provider's Claude
// models only when the session is on one of them too. Only then has the
// user picked that provider's Claude models: a chat on Leee's DeepSeek
// had Claude Code's sonnet calls sent to Leee's claude-sonnet-5-5, which
// Leee's key may not use (403, CyberCaius on Discord). Such a session's
// calls go to its own model ("" here). Desktop's own client sends no such
// call: a tool-less request of its own that isn't a title is the user's
// chat turn.
func servedBeside(asked, picked string, byClaudeCode bool) string {
	bare := strings.TrimSuffix(asked, "[1m]")
	tier := claudedesk.Tier(bare)
	if picked == "" || strings.Contains(bare, "/") || tier == "" {
		return ""
	}
	cat := provider.Catalog()
	var pid, dir string
	chatClaude := false
	picked = strings.TrimSuffix(picked, "[1m]")
	for _, e := range cat {
		if e.ID == picked && e.Group == "" {
			pid, chatClaude = e.Provider.ID, claudedesk.ClaudeModel(e) != ""
			if i := strings.LastIndex(e.Model, "/"); i >= 0 {
				dir = e.Model[:i+1]
			}
			break
		}
	}
	// a session on a model asked for by its bare name (one an entry has
	// as its model, not its id)
	for _, e := range cat {
		if pid != "" {
			break
		}
		if e.Model == picked && e.Group == "" {
			pid, chatClaude = e.Provider.ID, claudedesk.ClaudeModel(e) != ""
			if i := strings.LastIndex(e.Model, "/"); i >= 0 {
				dir = e.Model[:i+1]
			}
			break
		}
	}
	if pid == "" || byClaudeCode && !chatClaude {
		return ""
	}
	found := ""
	var tierID, tierModel string
	tierBeside := false
	for _, e := range cat {
		if e.Group != "" || e.Provider.ID != pid {
			continue
		}
		if e.Model == bare || strings.HasSuffix(e.Model, "/"+bare) {
			if e.Model == bare || dir != "" && e.Model == dir+bare {
				return e.ID + strings.TrimPrefix(asked, bare)
			}
			if found == "" {
				found = e.ID + strings.TrimPrefix(asked, bare)
			}
			continue
		}
		// the tier's stand-in: beside the picked model first, then the
		// newest version
		m := claudedesk.ClaudeModel(e)
		if m == "" || claudedesk.Tier(m) != tier {
			continue
		}
		beside := dir != "" && strings.HasPrefix(e.Model, dir)
		if tierID == "" || beside && !tierBeside || beside == tierBeside && m > tierModel {
			tierID, tierModel, tierBeside = e.ID, m, beside
		}
	}
	if found != "" {
		return found
	}
	if tierID != "" {
		return tierID + strings.TrimPrefix(asked, bare)
	}
	return ""
}

// desktopDefault is the model a request Desktop sends before any turn has
// named one goes to: a new session's first message is titled before it is
// sent (ARNO), so nothing is picked yet when the title is asked for. It is
// the model the agent is set to stand in for asked if there is one, else
// the model a new Desktop session starts on — the first row of /v1/models
// (resolveDefaultSessionModel in its app.asar takes the first model it
// doesn't restrict), which is owl's first model shown to it. "" when
// that is asked itself or owl shows Desktop no model.
func desktopDefault(asked string) string {
	if provider.StandIn != nil {
		if m := provider.StandIn("claude-desktop", asked); m != "" && m != asked {
			return m
		}
	}
	shown, _ := provider.CatalogFor("claude-desktop")
	if len(shown) == 0 || shown[0].ID == asked {
		return ""
	}
	return shown[0].ID
}

// desktopSelectorRoots are the Claude-3p folders Desktop keeps its model
// menus' choices in (desktopChosen): every set desktopdir finds, and the
// isolated Desktop's folder (#5671) when it is there (the newest choice
// counts). A test sets its own.
var desktopSelectorRoots = func() []string {
	home, _ := os.UserHomeDir()
	var out []string
	if iso := desktopdir.Isolated(desktopdir.OS, home); iso != "" {
		if fi, err := os.Stat(iso); err == nil && fi.IsDir() {
			out = append(out, iso)
		}
	}
	for _, d := range desktopdir.Sets(desktopdir.OS, home, appdir.Getenv) {
		if d.ThreeP != "" {
			out = append(out, d.ThreeP)
		}
	}
	return out
}

// desktopSurfaces are Desktop's model menus (bC in its app.asar 2.7032),
// in the order desktopChosen takes them: its Code tab first, the one
// owl's users run, then Cowork, which can be turned off, then Chat.
var desktopSurfaces = []string{"code", "cowork", "chat"}

// desktopChosen is the model the user chose in one of Claude Desktop's
// model menus that owl still serves, by owl's id for it, "" for
// none. Desktop keeps each menu's choice in its userData (Claude-3p in
// its 3p mode), in
// local-agent-mode-sessions/<account>/<org>/cowork_account_settings.json:
//
//	{"__model_selector_state":{"code":{"model":<id>},"cowork":{…},"chat":{…}}}
//
// (wLt and zLt in its app.asar 2.7032, written as a menu's choice
// changes; the newest such file is read). Desktop's check names a model
// by its name (desktopProbe), so a chat on DeepSeek in the Code tab had
// its check go to the first model listed, another provider's
// (cybercaius on Discord, v0.1.2033). The newer of the two the user did
// last wins: a turn sent after the file was last written goes first
// (desktopPicked, the model that turn was for, while owl serves it),
// else the menus' choices in desktopSurfaces' order. Before, the last
// session's model came first whenever any menu still held it, so a Code
// tab switched off DeepSeek, its Cowork or Chat menu left on it, had the
// check go on to DeepSeek while the chat went to the new model
// (cybercaius on Discord, v0.1.2212). Read only for the check, as
// Desktop starts and from Test connection; a file not read or not parsed
// is no choice (desktopDefault), and a turn alone is not one either,
// since it can be days old.
func desktopChosen() string {
	var path string
	var newest time.Time
	for _, root := range desktopSelectorRoots() {
		found, _ := filepath.Glob(filepath.Join(root, "local-agent-mode-sessions", "*", "*", "cowork_account_settings.json"))
		for _, f := range found {
			if fi, err := os.Stat(f); err == nil && fi.Mode().IsRegular() && (path == "" || fi.ModTime().After(newest)) {
				path, newest = f, fi.ModTime()
			}
		}
	}
	if path == "" {
		return ""
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var v struct {
		State map[string]struct {
			Model string `json:"model"`
		} `json:"__model_selector_state"`
	}
	if json.Unmarshal(b, &v) != nil {
		return ""
	}
	var chosen []string
	for _, s := range desktopSurfaces {
		// Desktop's id for it (claudedesk.ID), as owl serves it
		m := unprefixed(strings.TrimSpace(v.State[s].Model))
		if m != "" && !unserved(m) && !slices.Contains(chosen, m) {
			chosen = append(chosen, m)
		}
	}
	if len(chosen) == 0 {
		return ""
	}
	desktopPicked.Lock()
	loadPicked()
	picked, at := desktopPicked.model, desktopPicked.at
	desktopPicked.Unlock()
	// a turn sent after the menus last changed is the model the user is
	// on now: a session switched to another model, or a menu still on the
	// one it left
	if picked != "" && at.After(newest) {
		if m := unprefixed(picked); !unserved(m) {
			return m
		}
	}
	return chosen[0]
}

// desktopProbe: the request is Claude Desktop's check that a gateway
// answers, which it runs as it starts and from its gateway settings' Test
// connection (lWt in its app.asar, 2.7032):
//
//	{"model":<id>,"max_tokens":1,"messages":[{"role":"user","content":"."}]}
//
// on the shortest id of /v1/models with haiku in it, else sonnet, else
// opus (YT): a model Desktop picks by its name, not one the user chose.
// It is asked of the model chosen in Desktop's menus (desktopChosen),
// else of Desktop's default model (desktopDefault, the
// first listed: "the default model (the first listed model)", as its
// settings say). Sent as a title is, to the model the last session ran
// on, it went to a relay's GPT model the user had left days before and
// was turned away there, shown as the haiku rejected (CyberCaius on
// Discord, v0.1.1838).
func desktopProbe(body []byte) bool {
	var v struct {
		MaxTokens int               `json:"max_tokens"`
		System    json.RawMessage   `json:"system"`
		Tools     json.RawMessage   `json:"tools"`
		Messages  []json.RawMessage `json:"messages"`
	}
	if json.Unmarshal(body, &v) != nil || v.MaxTokens != 1 || len(v.System) > 0 || len(v.Tools) > 0 || len(v.Messages) != 1 {
		return false
	}
	var m struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	}
	return json.Unmarshal(v.Messages[0], &m) == nil && m.Role == "user" && m.Content == "."
}

// desktopProbeTokens is the reply Desktop's check is asked for upstream:
// OpenAI's models refuse fewer than 16 output tokens, and a relay in front
// of one (AnyRouter: "bad response status code 400") passes on no floor
// to ask again at (tokenFloor). Desktop reads only whether it is answered.
const desktopProbeTokens = 16

// KindDesktopCheck is the kind a Claude Desktop check (desktopProbe) is
// recorded with, so the Routing page and the ledger tell it from a turn.
const KindDesktopCheck = "connection_check"

// desktopTitlePrompt is how the system prompt Claude Desktop asks a
// session's title and branch name with starts (dcr in its app.asar), sent
// by its own client or, when that fails, as Claude Code's --system-prompt.
const desktopTitlePrompt = "You write short session titles."

// desktopTitle: the request's system prompt is Desktop's title prompt, as a
// string (Desktop's client) or one of its text blocks (Claude Code's).
func desktopTitle(body []byte) bool {
	if !bodyHas(body, desktopTitlePrompt) {
		return false
	}
	var v struct {
		System json.RawMessage `json:"system"`
	}
	if json.Unmarshal(body, &v) != nil {
		return false
	}
	var text string
	if json.Unmarshal(v.System, &text) == nil {
		return strings.HasPrefix(text, desktopTitlePrompt)
	}
	var blocks []struct {
		Text string `json:"text"`
	}
	if json.Unmarshal(v.System, &blocks) != nil {
		return false
	}
	for _, b := range blocks {
		if strings.HasPrefix(b.Text, desktopTitlePrompt) {
			return true
		}
	}
	return false
}

// small: the request asks for a short answer (max_tokens at most 4096), as
// Desktop's title does, not a session's turn.
func small(body []byte) bool {
	var v struct {
		MaxTokens int `json:"max_tokens"`
	}
	return json.Unmarshal(body, &v) == nil && v.MaxTokens > 0 && v.MaxTokens <= 4096
}

// hasTools: the request offers the model tools (Anthropic's, Chat's and
// Responses' "tools" alike).
func hasTools(body []byte) bool {
	if !bodyHas(body, `"tools"`) {
		return false
	}
	var v struct {
		Tools []json.RawMessage `json:"tools"`
	}
	return json.Unmarshal(body, &v) == nil && len(v.Tools) > 0
}
