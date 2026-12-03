// Package mcpwire is owl's MCP contract: the hub the Library runs and the
// gateway hands calls through, the paths, headers and _meta keys of the
// MCP servers owl serves, and the hooks a package calls up through
// (hooks.go). It holds no gateway or library code: both import it.
package mcpwire

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
)

// HubMCPPath is where the hub is served, the agent's id after it.
const HubMCPPath = "/mcp/owl/hub/"

// HubProjectSep joins an agent's id and a project's key in the hub's
// address (claude~1a2b3c4d5e6f): the agent run in that project folder is
// given the project's set, the Library's ticks for the agent with the
// project's servers added and those it turned off left out.
const HubProjectSep = "~"

// HubAgentOf is the agent's id of a hub address's agent, without a
// project's key.
func HubAgentOf(agent string) string {
	id, _, _ := strings.Cut(agent, HubProjectSep)
	return id
}

// HubMCPAll is the hub for any other app (Cursor, VS Code, a script): one
// address with every server in the Library, ticked for an agent or not.
// It is the agent "" to Hub.
const HubMCPAll = "/mcp/owl/hub"

// HubTool is one tool a Library server lists, as the hub gives it.
type HubTool struct {
	Server string // the Library server's name
	Tool   string // the tool's name on that server
	// Spec is the tool as the server listed it: its description,
	// inputSchema and the rest go to the agent as they are, its name
	// replaced
	Spec map[string]json.RawMessage
	// Roots: the server writes into the agent's project (owl-image),
	// so a call is made with the agent's folders (HubCaller)
	Roots bool
}

// HubCaller is who a call of a Roots tool is for: the folders the agent
// said are its, as file URIs (none for an agent on another machine, whose
// folders aren't here), and its User-Agent's product, the name the
// server's own requests go under.
//
// Session is which of the hub's callers the call is from (hubSession), for
// a server that keeps something per caller: Owl Browser's tab, which
// two agents behind one router would otherwise share, the router running
// one `owl mcp browser` for all of them.
type HubCaller struct {
	Roots   []string
	Client  string
	Session string
}

// The _meta keys a call of owl's image server carries its caller in:
// the roots, a list of file URIs (an empty one when the agent has none
// here), and the client; and the one its result says the model it drew
// with in (provider/model), for the hub's row of the call.
const (
	HubRootsMeta  = "owl/roots"
	HubClientMeta = "owl/client"
	HubModelMeta  = "owl/model"
	// HubSessionMeta is the _meta key a call carries its caller's session
	// in (HubCaller.Session), to Owl Browser and to another owl's
	// router, which passes it on as its own caller's
	HubSessionMeta = "owl/session"
)

type hubCallerKey struct{}

// WithHubCaller is ctx carrying caller c.
func WithHubCaller(ctx context.Context, c HubCaller) context.Context {
	return context.WithValue(ctx, hubCallerKey{}, c)
}

// HubCallerOf is the caller a hub call's ctx carries.
func HubCallerOf(ctx context.Context) HubCaller {
	c, _ := ctx.Value(hubCallerKey{}).(HubCaller)
	return c
}

// Hub is the servers behind the hub: the library's.
type Hub interface {
	// On is whether the Library's switch is on: off, the hub lists no
	// tool and runs none
	On() bool
	// Tools are the tools of the servers ticked for agent (every server
	// in the Library for agent "", HubMCPAll's), but those turned off; a
	// server that couldn't be reached by ctx's end is left out
	Tools(ctx context.Context, agent string) []HubTool
	// Servers are the servers behind agent's tools, by name, each with
	// what it is for where owl knows it; it starts none of them
	Servers(agent string) []HubServer
	// Call runs one tool of server for agent, and is its result as the
	// server gave it; an error is why it couldn't be run
	Call(ctx context.Context, agent, server, tool string, args json.RawMessage) (json.RawMessage, error)
	// Stop ends every server the hub started
	Stop()
	// Prune ends each server the hub started that the Library no longer
	// gives: the switch turned off, the server removed or edited, here or
	// by another owl (the window, the CLI)
	Prune()
}

// HubServer is a server behind the hub as an agent is told of it: About
// is what it is for, "" when owl doesn't know.
type HubServer struct {
	Name, About string
	// Title is the name the server gives itself (initialize's
	// serverInfo.title), "" when it gives none: another owl's router
	// says "Owl MCP hub · <its name>"
	Title string
	// Tools are its tools as it last listed them, each with what its
	// description says first; Known is whether owl has listed them for
	// the server as it is now
	Tools []HubToolNote
	Known bool
	// Bridge: the server is another owl's router, which the library
	// gave a server of its own for being a Remote owl
	// (library/bridge_mcp.go). A request from another owl's router
	// (RouterHeader) isn't given it, so two owls that have each other
	// never ask each other round.
	Bridge bool
	// HereOnly: the server acts as the user of this computer beyond what
	// its tools' arguments say: Owl Browser (every site the user's
	// browser is signed in to), owl's image server (it draws with this
	// owl's own token, past a gateway key's models, accounts and
	// spend), and another owl's router (which passes a call on to its
	// own). It is given only to a caller on this computer (HubVisitor),
	// Owl Browser also to a keyed one elsewhere (Keyed).
	HereOnly bool
	// Program: the server is a program run on this computer, with the
	// user's rights (a command, or a tools plugin), not an HTTP server
	// elsewhere. A gateway key held to some models, accounts or a spend
	// limit isn't given it from another computer.
	Program bool
	// Keyed: the server is Owl Browser, whose browsers are each this
	// computer's or a gateway key's (browser.go): given to this computer
	// and to another computer's caller with a key, and calls go to that
	// key's browsers only.
	Keyed bool
}

// HubVisitor is who a hub request is from, for what it is given of the
// servers behind it (HubServer's HereOnly and Program): Away, another
// computer, a tunnel or a web page; Held, by a gateway key held to some
// models, accounts or a spend limit. A caller on this computer is given
// every server. Key is the gateway key an Away visitor came with, whose
// browsers it is given (HubServer's Keyed).
type HubVisitor struct {
	Away, Held bool
	Key        string
}

// Gives is whether v is given s.
func (v HubVisitor) Gives(s HubServer) bool {
	if !v.Away {
		return true
	}
	if s.Keyed {
		return v.Key != ""
	}
	return !s.HereOnly && !(v.Held && s.Program)
}

type hubVisitorKey struct{}

// WithHubVisitor is ctx a hub request of v.
func WithHubVisitor(ctx context.Context, v HubVisitor) context.Context {
	return context.WithValue(ctx, hubVisitorKey{}, v)
}

// HubVisitorOf is who ctx's hub request is from; a ctx with none (the
// gateway's own calls) is this computer's.
func HubVisitorOf(ctx context.Context) HubVisitor {
	v, _ := ctx.Value(hubVisitorKey{}).(HubVisitor)
	return v
}

// RouterHeader marks a request of owl's own router to another owl's
// (FromRouter).
const RouterHeader = "X-Magpie-Router"

type fromRouterKey struct{}

// WithRouter is ctx a request of another owl's router.
func WithRouter(ctx context.Context) context.Context {
	return context.WithValue(ctx, fromRouterKey{}, true)
}

// FromRouter is whether ctx is a request of another owl's router: the
// servers behind this one that are a Remote owl's router (HubServer's
// Bridge) aren't listed or run for it.
func FromRouter(ctx context.Context) bool {
	on, _ := ctx.Value(fromRouterKey{}).(bool)
	return on
}

// HubToolNote is one tool of a server behind the hub, as the instructions
// name it: its name on that server, and the first clause of its
// description.
type HubToolNote struct{ Name, About string }

// hubLineMax is how much of the instructions' first line an agent is sure
// to show its model: Pi shows a server as that line, cut at 250 characters
// (extensions/mcp, MAX_SERVER_DESCRIPTION_CHARS), and an agent that lists
// the router's tools only once they are searched for knows of the servers
// behind it from this line alone (a Pi asked about a GitHub repository
// cloned it instead of asking DeepWiki, 11-01).
const hubLineMax = 250

// HubLineMax is hubLineMax, for a test that bounds what an agent shows of
// the router's first line.
const HubLineMax = hubLineMax

// oneLine, hubClause, hubCut and runeLen came here with HubLine, whose
// body is unchanged; the gateway's instruction lines (hubDetails,
// hubServerLine) keep their own copies in hub_mcp.go, so a change to one
// set is made to the other.

// oneLine is s with every run of spaces and line breaks one space.
func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// HubLine is one line naming the servers behind the hub, each with what
// it is for cut to fit hubLineMax: "" when there is none.
func HubLine(ss []HubServer) string {
	if len(ss) == 0 {
		return ""
	}
	const head = "Tools of "
	const room = hubLineMax - len(".")
	short := make([]string, len(ss))
	for i, s := range ss {
		// another owl's router says "Tools of a (…), b.": the line
		// says "Tools of" once
		short[i] = hubClause(strings.TrimPrefix(oneLine(s.About), head))
	}
	line := func(abouts []string, kept int) string {
		parts := make([]string, 0, kept+1)
		for i, s := range ss[:kept] {
			if abouts[i] != "" {
				parts = append(parts, s.Name+" ("+abouts[i]+")")
			} else {
				parts = append(parts, s.Name)
			}
		}
		if n := len(ss) - kept; n > 0 {
			parts = append(parts, "and "+strconv.Itoa(n)+" more")
		}
		return head + strings.Join(parts, ", ")
	}
	// the names first: as many as fit, the rest counted
	none := make([]string, len(ss))
	kept := len(ss)
	for kept > 0 && runeLen(line(none, kept)) > room {
		kept--
	}
	// what's left goes to the abouts, the short ones whole, the rest an
	// equal share, cut at a word; a share too small to say anything is none
	abouts := make([]string, len(ss))
	left := room - runeLen(line(none, kept))
	order := make([]int, 0, kept)
	for i := range kept {
		if short[i] != "" {
			order = append(order, i)
		}
	}
	slices.SortStableFunc(order, func(a, b int) int { return runeLen(short[a]) - runeLen(short[b]) })
	for j, i := range order {
		share := left/(len(order)-j) - len(" ()")
		if share < 12 {
			continue
		}
		abouts[i] = hubCut(short[i], share)
		left -= runeLen(abouts[i]) + len(" ()")
	}
	return line(abouts, kept) + "."
}

// hubClause is the first part of a description: up to its first comma,
// colon, semicolon or full stop outside brackets, on one line, so another
// owl's "Tools of a (what a is for, …), b." isn't cut inside a's.
func hubClause(s string) string {
	s = oneLine(s)
	depth := 0
	for i, c := range s {
		switch {
		case c == '(' || c == '[':
			depth++
		case (c == ')' || c == ']') && depth > 0:
			depth--
		case depth == 0 && i > 0 && (c == ',' || c == ':' || c == ';' || c == '.' && strings.HasPrefix(s[i:], ". ")):
			return strings.TrimSuffix(s[:i], ".")
		}
	}
	return strings.TrimSuffix(s, ".")
}

// hubCut is s in at most n characters, cut at a word with an ellipsis.
func hubCut(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	c := string(r[:n-1])
	if i := strings.LastIndex(c, " "); i > 0 {
		c = c[:i]
	}
	return strings.TrimRight(c, " ,") + "…"
}

func runeLen(s string) int { return len([]rune(s)) }
