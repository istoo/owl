package gateway

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"maps"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/istoo/owl/internal/access"
	"github.com/istoo/owl/internal/gwaddr"
	"github.com/istoo/owl/internal/mcpwire"
	"github.com/istoo/owl/internal/sessions"
	"github.com/istoo/owl/internal/settings"
)

// The MCP hub (#2679): with the Library's switch on, owl is the one MCP
// server an agent is given, at HubMCPPath<agent>, and it hands each call
// on to the Library server behind it, as Composio does. Its tools are
// those of the Library servers ticked for that agent, each named
// <server>__<tool>; the servers themselves (a command started once for
// every agent, a URL reached with owl's sign-in) are the library's to
// run (library/mcp_hub.go), which sets MCPHub. It is guarded as
// owl's other MCP servers are (serveMCP), and each call is held to the
// calling gateway key's limit (reserveFor). Tools only, for now: no
// resources or prompts.

// hubVisitor is who r is from (HubVisitor).
func hubVisitor(r *http.Request) mcpwire.HubVisitor {
	away := !local(r) || hubFromPage(r)
	v := mcpwire.HubVisitor{Away: away, Held: away && nativeHeld(access.Caller(r.Context()))}
	if !local(r) && !hubFromPage(r) {
		v.Key = access.Caller(r.Context()).KeyID
	}
	return v
}

// hubServersOf are the servers behind agent's tools, as the request of
// ctx is given them.
func hubServersOf(ctx context.Context, agent string) []mcpwire.HubServer {
	// a copy: the hub's own list isn't cut
	ss := slices.Clone(mcpwire.MCPHub.Servers(agent))
	if mcpwire.FromRouter(ctx) {
		ss = slices.DeleteFunc(ss, func(s mcpwire.HubServer) bool { return s.Bridge })
	}
	v, who := mcpwire.HubVisitorOf(ctx), access.Caller(ctx)
	ss = slices.DeleteFunc(ss, func(s mcpwire.HubServer) bool {
		ok, _ := who.MCPServer(s.Name)
		return !v.Gives(s) || !ok
	})
	// a key held to some tools of a server is told of those only
	for i, sv := range ss {
		if _, every := who.MCPServer(sv.Name); !every {
			ss[i].Tools = slices.DeleteFunc(slices.Clone(sv.Tools), func(n mcpwire.HubToolNote) bool { return !who.MCPAllows(sv.Name, n.Name) })
		}
	}
	return ss
}

// hubServes is whether the hub gives another owl's router a server.
func hubServes() bool {
	return mcpwire.MCPHub != nil && mcpwire.MCPHub.On() && slices.ContainsFunc(mcpwire.MCPHub.Servers(""), func(s mcpwire.HubServer) bool { return !s.Bridge })
}

// The hub's budgets: tools/list waits for the servers this long (a server
// still starting is left out, and listed once it has), and a call this
// long, under the 60s an MCP client waits for an answer, for the agent to
// be told which server didn't answer rather than its own timeout.
var (
	hubListWait = 40 * time.Second
	hubCallWait = 50 * time.Second
)

const hubBody = 4 << 20

const errHubOff = "owl's MCP hub is off, so it runs no server's tools: turn it on in owl's Library → MCP"

func (s *Server) hubMCP(w http.ResponseWriter, r *http.Request) {
	agent := r.PathValue("agent")
	if r.Header.Get(mcpwire.RouterHeader) != "" {
		r = r.WithContext(mcpwire.WithRouter(r.Context()))
	}
	r = r.WithContext(mcpwire.WithHubVisitor(r.Context(), hubVisitor(r)))
	serveMCP(w, r, "owl's MCP hub", "owl", hubBody, func(r *http.Request, m mcpMessage) (any, map[string]any) {
		return s.hubMCPCall(r, agent, m)
	})
}

// hubTool is one tool as the hub names it.
type hubTool struct {
	mcpwire.HubTool
	name string
}

// hubSep is between a server's name and its tool's in the hub's names.
const hubSep = "__"

// hubNamed names ts <server>__<tool>, in the characters MCP clients take
// and 64 of them at most, a name two would share told apart by a number.
func hubNamed(ts []mcpwire.HubTool) []hubTool {
	out := make([]hubTool, 0, len(ts))
	seen := map[string]bool{}
	for _, t := range ts {
		base := unsafeToolChars.ReplaceAllString(t.Server, "-") + hubSep + unsafeToolChars.ReplaceAllString(t.Tool, "-")
		name := cutName(base, 64)
		for i := 2; seen[name]; i++ {
			suf := "_" + strconv.Itoa(i)
			name = cutName(base, 64-len(suf)) + suf
		}
		seen[name] = true
		out = append(out, hubTool{HubTool: t, name: name})
	}
	return out
}

func hubTools(ctx context.Context, agent string) []hubTool {
	if mcpwire.MCPHub == nil || !mcpwire.MCPHub.On() {
		return nil
	}
	// a server the caller isn't given (HubVisitor) is neither listed nor,
	// as calls are found in this list (hubToolNamed), run
	v, kept := mcpwire.HubVisitorOf(ctx), map[string]bool{}
	for _, s := range mcpwire.MCPHub.Servers(agent) {
		if !v.Gives(s) {
			kept[s.Name] = true
		}
	}
	ctx, cancel := context.WithTimeout(ctx, hubListWait)
	defer cancel()
	// nor is one the calling gateway key may not use (access.Key.MCP)
	who := access.Caller(ctx)
	ts := slices.DeleteFunc(slices.Clone(mcpwire.MCPHub.Tools(ctx, agent)), func(t mcpwire.HubTool) bool { return kept[t.Server] || !who.MCPAllows(t.Server, t.Tool) })
	return hubNamed(ts)
}

// hubSayMax is how long the instructions are at most, in characters: half
// the 4096 Claude Code keeps of a server's instructions, so a model given
// several routers reads a few lines of each. The lines that describe each
// server take what the rest leaves.
const hubSayMax = 2000

// hubAbout is the instructions: HubLine, then here (what the router says
// of where it is, when it has a name), then a line for each server with
// what it is for and its tools (hubDetails), then tail, within hubSayMax.
// With no server it is tail, then here.
func hubAbout(ss []mcpwire.HubServer, here, tail string) string {
	if len(ss) == 0 {
		if here != "" {
			return tail + " " + here
		}
		return tail
	}
	out := mcpwire.HubLine(ss) + "\n"
	if here != "" {
		out += here + "\n"
	}
	return out + hubDetails(ss, hubSayMax-mcpwire.RuneLen(out)-mcpwire.RuneLen(tail)) + tail
}

// hubDetails is a line for each server that owl knows anything of,
// within max characters in all: its name, its own title, what it is for,
// and its tools, each with the first clause of its description. A line
// too long for its share says its tools by name only, then as many of
// them as fit; the room a short line leaves goes to the others.
func hubDetails(ss []mcpwire.HubServer, max int) string {
	order := make([]int, 0, len(ss))
	full := make([]string, len(ss))
	for i, s := range ss {
		if full[i] = hubServerLine(s, 1<<20); full[i] != "" {
			order = append(order, i)
		}
	}
	slices.SortStableFunc(order, func(a, b int) int { return mcpwire.RuneLen(full[a]) - mcpwire.RuneLen(full[b]) })
	lines := make([]string, len(ss))
	left := max
	for j, i := range order {
		share := left/(len(order)-j) - len("\n")
		if l := hubServerLine(ss[i], share); l != "" {
			lines[i] = l
			left -= mcpwire.RuneLen(l) + len("\n")
		}
	}
	var out strings.Builder
	for _, l := range lines {
		if l != "" {
			out.WriteString(l + "\n")
		}
	}
	return out.String()
}

// hubServerLine is s's line in at most room characters: "- name (title):
// what it is for. Tools: a (what a does), b.", "" when owl knows
// nothing of it or not even its name fits.
func hubServerLine(s mcpwire.HubServer, room int) string {
	head := "- " + s.Name
	if t := mcpwire.OneLine(s.Title); t != "" && !strings.EqualFold(t, s.Name) {
		head += " (" + t + ")"
	}
	about := strings.TrimSuffix(mcpwire.OneLine(s.About), ".")
	if about == "" && len(s.Tools) == 0 {
		return ""
	}
	if mcpwire.RuneLen(head)+len(": .") > room {
		return ""
	}
	say := func(about string, tools []string, more int) string {
		var parts []string
		if about != "" {
			parts = append(parts, about)
		}
		switch {
		case len(tools) == 0 && more > 0:
			parts = append(parts, strconv.Itoa(more)+" tools")
		case more > 0:
			parts = append(parts, "Tools: "+strings.Join(tools, ", ")+", and "+strconv.Itoa(more)+" more")
		case len(tools) > 0:
			parts = append(parts, "Tools: "+strings.Join(tools, ", "))
		}
		return head + ": " + strings.Join(parts, ". ") + "."
	}
	names := make([]string, len(s.Tools))
	described := make([]string, len(s.Tools))
	for i, t := range s.Tools {
		names[i] = t.Name
		described[i] = t.Name
		if a := hubToolClause(t.About); a != "" {
			described[i] += " (" + a + ")"
		}
	}
	for _, tools := range [][]string{described, names} {
		if l := say(about, tools, 0); mcpwire.RuneLen(l) <= room {
			return l
		}
	}
	// too long: what it is for in half the room at most, then as many
	// names as fit, the rest counted
	if about != "" {
		if n := room/2 - mcpwire.RuneLen(head) - len(": ."); n < 12 {
			about = ""
		} else {
			about = strings.TrimSuffix(mcpwire.HubCut(about, n), "…")
		}
	}
	for kept := len(names); kept >= 0; kept-- {
		if l := say(about, names[:kept], len(names)-kept); mcpwire.RuneLen(l) <= room {
			return l
		}
	}
	if about != "" {
		return mcpwire.HubCut(say(about, nil, 0), room)
	}
	return ""
}

// hubToolClause is what a tool's description says first, in a few words:
// a router's own "[name] " before it left out, since the line names the
// server already.
func hubToolClause(d string) string {
	d = mcpwire.OneLine(d)
	if strings.HasPrefix(d, "[") {
		if i := strings.Index(d, "] "); i > 0 {
			d = d[i+2:]
		}
	}
	return mcpwire.HubCut(mcpwire.HubClause(d), 80)
}

// hubDescribeWait is how long initialize waits for the tools of servers
// owl hasn't listed yet (one just added, edited or signed in to), to
// name them in its instructions: the agent's tools/list, which comes next,
// waits for the same servers anyway. One not listed by then is named
// without its tools, and with them to the next agent that connects.
var hubDescribeWait = 5 * time.Second

// hubServersFor are the servers behind agent's tools, as the instructions
// describe them, their tools listed first when owl hasn't yet.
func hubServersFor(ctx context.Context, agent string) []mcpwire.HubServer {
	ss := hubServersOf(ctx, agent)
	if !mcpwire.MCPHub.On() || !slices.ContainsFunc(ss, func(s mcpwire.HubServer) bool { return !s.Known }) {
		return ss
	}
	wait, cancel := context.WithTimeout(ctx, hubDescribeWait)
	defer cancel()
	mcpwire.MCPHub.Tools(wait, agent)
	return hubServersOf(ctx, agent)
}

func (s *Server) hubMCPCall(r *http.Request, agent string, m mcpMessage) (any, map[string]any) {
	switch m.Method {
	case "initialize":
		say := "The tools of the MCP servers in owl's Library that are switched on for this agent, each named <server>__<tool>. Add servers, or switch them on for an agent, in owl's Library → MCP."
		if agent == "" {
			say = "The tools of every MCP server in owl's Library, each named <server>__<tool>. Add servers in owl's Library → MCP."
		}
		title, here := "Owl MCP hub", ""
		if w := hubWhere(r); w != "" {
			here = "This router: " + w + ". Each of its tools' descriptions starts with [" + w + "]; when another MCP server gives the same tools, choose between them by this."
			title += " · " + w
		}
		var ss []mcpwire.HubServer
		if mcpwire.MCPHub != nil {
			ss = hubServersFor(r.Context(), agent)
		}
		if hubOnDemand(agent, hubToolCount(ss)) {
			say += hubOnDemandSay
		}
		say = hubAbout(ss, here, say)
		if mcpwire.MCPHub == nil || !mcpwire.MCPHub.On() {
			say = errHubOff
		}
		return map[string]any{
			"protocolVersion": mcpVersion(m),
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "owl", "title": title, "version": gwaddr.Version},
			"instructions":    say,
		}, nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		ts := hubTools(r.Context(), agent)
		where := hubWhere(r)
		if hubOnDemand(agent, len(ts)) {
			// hubTools ran, so each server's tools are as just listed
			return map[string]any{"tools": hubOnDemandSpecs(where, hubServersOf(r.Context(), agent))}, nil
		}
		list := make([]any, 0, len(ts))
		for _, t := range ts {
			list = append(list, hubSpecOf(t, where))
		}
		return map[string]any{"tools": list}, nil
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
			Meta      hubCallMeta     `json:"_meta"`
		}
		if err := json.Unmarshal(m.Params, &p); err != nil {
			return nil, map[string]any{"code": -32602, "message": "invalid params: " + err.Error()}
		}
		if mcpwire.MCPHub == nil || !mcpwire.MCPHub.On() {
			return toolResult(errHubOff, true), nil
		}
		ts := hubTools(r.Context(), agent)
		// the two tools an agent given its tools on demand calls them by
		// (hub_ondemand.go), taken whatever it was given: what it lists
		// can change between its list and its call
		switch p.Name {
		case hubFindTool:
			return hubFind(ts, p.Arguments, hubWhere(r)), nil
		case hubCallTool:
			return s.hubCallByName(r, agent, ts, p.Arguments, p.Meta), nil
		}
		if t, ok := hubToolNamed(r.Context(), ts, agent, p.Name); ok {
			return s.hubCall(r, agent, t, p.Arguments, p.Meta), nil
		}
		if agent == "" {
			return nil, map[string]any{"code": -32602, "message": "unknown tool " + p.Name + ": no MCP server in owl's Library gives it"}
		}
		return nil, map[string]any{"code": -32602, "message": "unknown tool " + p.Name + ": no MCP server switched on for " + mcpwire.HubAgentOf(agent) + " in owl's Library gives it"}
	}
	return nil, map[string]any{"code": -32601, "message": "method not found: " + m.Method}
}

// hubToolNamed is the tool name calls: one ts lists, or else a tool of a
// server switched on for agent that its name starts with, <server>__<tool>,
// which the server itself is asked for. An agent lists the tools once, and
// a server's list can change after: owl updated, Owl Browser's
// browser_tabs became the browser tool's tabs action, and it still takes
// the old name (7e201ce20). A server whose list failed just now is asked
// the same way, and either says why it can't run the tool.
func hubToolNamed(ctx context.Context, ts []hubTool, agent, name string) (hubTool, bool) {
	for _, t := range ts {
		if t.name == name {
			return t, true
		}
	}
	var found []hubTool
	for _, sv := range hubServersOf(ctx, agent) {
		tool, ok := strings.CutPrefix(name, unsafeToolChars.ReplaceAllString(sv.Name, "-")+hubSep)
		if !ok || tool == "" {
			continue
		}
		if !access.Caller(ctx).MCPAllows(sv.Name, tool) {
			continue
		}
		t := hubTool{HubTool: mcpwire.HubTool{Server: sv.Name, Tool: tool}, name: name}
		for _, l := range ts {
			if l.Server == sv.Name {
				t.Roots = l.Roots
				break
			}
		}
		found = append(found, t)
	}
	// two servers of one name in the hub's characters: which is meant isn't known
	if len(found) != 1 {
		return hubTool{}, false
	}
	return found[0], true
}

// hubCall runs t for the caller r is: its session, and for a tool that
// reads them, its workspaces and client (HubCaller).
func (s *Server) hubCall(r *http.Request, agent string, t hubTool, args json.RawMessage, meta hubCallMeta) any {
	c := mcpwire.HubCaller{Session: hubSession(r, agent, meta)}
	if v := hubVisitor(r); v.Away && v.Key != "" {
		// its browser is its key's, whatever session it names (browser.go)
		c.Session = keyedSession(v.Key, c.Session)
	}
	if t.Roots {
		c.Roots, c.Client = hubRoots(r, meta), hubClient(r)
	}
	r = r.WithContext(mcpwire.WithHubCaller(r.Context(), c))
	return s.hubMCPRun(r, agent, t, args)
}

// hubMCPRun runs one tool on its server, held to the calling gateway key's
// limit. A server that is down or doesn't answer in time is an error
// result naming it, never a wait past the client's.
func (s *Server) hubMCPRun(r *http.Request, agent string, t hubTool, args json.RawMessage) any {
	// the request log names the Library's server, and the agent the hub is mounted for
	use := mcpUseOf(r.Context())
	use.on(t.Server)
	use.as(mcpwire.HubAgentOf(agent))
	use.named(t.name)
	// every hub call comes here: a tool the gateway key may not use is
	// refused whichever way it was found
	if who := access.Caller(r.Context()); !who.MCPAllows(t.Server, t.Tool) {
		return toolResult(keyMCPToolRefused(who, t.Server, t.Tool), true)
	}
	release, err := reserveFor(access.Caller(r.Context()), int64(len(args)), "", limitClock())
	if err != nil {
		return toolResult(err.Error(), true)
	}
	defer release()
	if len(args) == 0 || string(args) == "null" {
		args = json.RawMessage(`{}`)
	}
	ctx, cancel := context.WithTimeout(r.Context(), hubCallWait)
	defer cancel()
	res, err := mcpwire.MCPHub.Call(ctx, agent, t.Server, t.Tool, args)
	if err != nil {
		why := err.Error()
		if ctx.Err() != nil && r.Context().Err() == nil {
			why = "it didn't answer in " + hubCallWait.String()
		}
		return toolResult("The MCP server "+t.Server+" couldn't run "+t.Tool+": "+why, true)
	}
	if t.Roots {
		// owl's image server draws through the gateway on its own
		// connection, so its result names the model for this call's row
		var m struct {
			Meta struct {
				Model string `json:"owl/model"`
			} `json:"_meta"`
		}
		json.Unmarshal(res, &m)
		use.usedRef(m.Meta.Model)
	}
	return res
}

// hubCallMeta is what of a tool call's _meta the hub reads: the thread
// Codex names its calls by, and the workspaces its turn metadata names
// (the git repositories it works in, keyed by their folder).
type hubCallMeta struct {
	ThreadID string `json:"threadId"`
	// Session is the caller's session as another owl's router passed
	// it on (HubSessionMeta)
	Session string `json:"owl/session"`
	Turn    struct {
		Workspaces map[string]json.RawMessage `json:"workspaces"`
	} `json:"x-codex-turn-metadata"`
}

// hubSession is which caller of the hub r is: the session another
// owl's router names, which is its own caller's (that router reaches
// this one on one connection for all of them), else the session this
// client was given at initialize (serveMCP), else none, and the server
// then keeps one thing for every caller, as before clients were told
// apart. A caller can name any session, but each is only a tab of the
// user's browser, which a caller can pick by its id anyway.
func hubSession(r *http.Request, agent string, meta hubCallMeta) string {
	if v := boundedSession(meta.Session); v != "" {
		return v
	}
	if v := boundedSession(r.Header.Get("Mcp-Session-Id")); v != "" {
		return "hub-" + agent + "-" + v
	}
	return ""
}

// newMCPSession is a session id for a client of one of owl's MCP
// servers.
func newMCPSession() string { return "owl-" + rand.Text() }

// hubWhere is what the router says of itself to the agent of r, for an
// agent given the same tools by two routers (one in China, one in Los
// Angeles) to tell them apart: the user's own words (settings'
// RouterNote, set under the router's switch), else this computer's name
// to an agent on another computer. An agent on this computer with no
// words set is told nothing: there it is the router at hand, and the
// computer's name stays off its prompts.
func hubWhere(r *http.Request) string {
	if n := settings.CleanRouterNote(settings.Shared().RouterNote); n != "" {
		return n
	}
	if !local(r) {
		return hostName()
	}
	return ""
}

// hubRootsWait is how long the agent is given to say its roots.
var hubRootsWait = 3 * time.Second

// hubRoots are the folders of the agent calling, as file URIs: what it
// answers roots/list with, asked on the call's own stream (Claude Code
// answers), else the workspaces of Codex's turn the call names, else the
// folder of the Codex thread it names (Codex declares no roots, and
// answers none). An agent on another machine has none here.
func hubRoots(r *http.Request, meta hubCallMeta) []string {
	if !local(r) {
		return nil
	}
	var roots []string
	if m, err := askClient(r.Context(), "roots/list", nil, hubRootsWait); err == nil && len(m.Result) > 0 {
		var res struct {
			Roots []struct {
				URI string `json:"uri"`
			} `json:"roots"`
		}
		json.Unmarshal(m.Result, &res)
		for _, root := range res.Roots {
			if strings.HasPrefix(root.URI, "file:") {
				roots = append(roots, root.URI)
			}
		}
	}
	if len(roots) == 0 {
		// what the call says itself first; a thread's rollout is read
		// only when it says no workspace (a folder that isn't a repository)
		for _, dir := range slices.Sorted(maps.Keys(meta.Turn.Workspaces)) {
			if filepath.IsAbs(dir) {
				roots = append(roots, fileURI(dir))
			}
		}
	}
	if len(roots) == 0 && meta.ThreadID != "" {
		if dir := sessions.CodexThreadCwd(meta.ThreadID); dir != "" {
			roots = append(roots, fileURI(dir))
		}
	}
	return roots
}

// fileURI is the file:// URI of folder dir: file:///C:/p for C:\p.
func fileURI(dir string) string {
	p := filepath.ToSlash(dir)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return (&url.URL{Scheme: "file", Path: p}).String()
}

// hubClient is the product a request's User-Agent starts with
// (claude-code/2.1.314, codex-mcp-client/0.165.0).
func hubClient(r *http.Request) string {
	c, _, _ := strings.Cut(strings.TrimSpace(r.Header.Get("User-Agent")), " ")
	return c
}

// hubPruneEvery is how often the gateway ends the servers the hub no
// longer gives. An agent given the servers' own entries again never asks
// the hub, so it is looked for, not waited for.
var hubPruneEvery = 5 * time.Second

// keepHubPruned prunes the hub's servers while ctx lasts.
func keepHubPruned(ctx context.Context) {
	tick := time.NewTicker(hubPruneEvery)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			if mcpwire.MCPHub != nil {
				mcpwire.MCPHub.Prune()
			}
		}
	}
}

// StopHub ends the servers the hub started: owl is stopping.
func StopHub() {
	if mcpwire.MCPHub != nil {
		mcpwire.MCPHub.Stop()
	}
}
