package gateway

import (
	"fmt"
	"net/http"

	"github.com/istoo/owl/internal/access"
	"github.com/istoo/owl/internal/provider"
)

// A read-only gateway key (access.Key.ReadOnly) reads this owl's stats
// and uses nothing (Steven on Discord: an ESP32 desk display polling
// /v1/owl/quotas and /v1/owl/usage every 15s, its key kept in the
// device's flash, which had to be a key that could spend every account).
// It is answered the routes registered readOnlyRoute alone, by the
// pattern the request is routed to, so a route added later is refused it
// unless it says otherwise where it is registered: every model route,
// count_tokens, a WebSocket's upgrade, every MCP server, a plugin's
// backend and every write are refused, whatever method or path spelling
// reaches them.
//
// What it reads is what a key held to nothing reads: the usage summary,
// every account's quotas (it is no one else's to spend, so heldKey
// leaves it alone unless it is held to a budget, models or accounts as
// well) and the routing as it happens, redacted (route_events.go,
// joe21_eee's display, #3387). None of these routes tells a gateway
// key's secret.

// ReadOnlyCode is the error code a read-only key is refused a route with.
const ReadOnlyCode = provider.KeyReadOnlyCode

// reachKind is where a route may be reached from, declared at its
// registration (routeAccess.reach, in routeReach). It is where the access
// checks that used to live in lanGuard's path predicates and in handlers
// read it.
//
// The meanings, and what each caller sees:
//
//   - reachAny: this computer, and another machine carrying an enabled
//     gateway key while owl is shared or listens on the network. A route
//     with no further rule of its own (a model API, a list, a probe that
//     names its own key).
//   - reachRemoteNoKey: another machine may reach it without a gateway
//     key, because the route carries something else the handler judges: a
//     join password, an image's token, an OIDC token, a proof, a page
//     whose bytes are everyone's (the key page, owl's CA, the chat page,
//     the join page). The handler refuses what opens nothing.
//   - reachLocal: this computer only (loopback, this computer's own
//     address, or a WSL distro with the WSL key, which lanGuard makes
//     loopback). Another machine is refused in the handler even with a
//     gateway key: a profile of this process, the management API's local
//     actions, an MCP server that runs commands here, the browser's state.
//   - reachSharing: this computer, and another machine carrying a gateway
//     key while owl is shared. The handler names what it tells only to a
//     caller it is shared with (quotas, usage, routes, the Library, the
//     MCP servers it lends). Another machine without a key never reaches
//     it, so it is not reachRemoteNoKey.
//
// The zero value, reachUnset, is refused at registration: a route added
// without a word can't be reached by anything, silently.
type reachKind uint8

const (
	reachUnset reachKind = iota
	reachAny
	reachRemoteNoKey
	reachLocal
	reachSharing
)

func (k reachKind) String() string {
	switch k {
	case reachAny:
		return "any"
	case reachRemoteNoKey:
		return "remote-no-key"
	case reachLocal:
		return "local"
	case reachSharing:
		return "sharing"
	}
	return "unset"
}

// routeAccess is what a route says about itself where it is registered:
// whether a read-only gateway key may reach it, how a key's
// MaxConcurrency holds it, and where it may be reached from. A
// registration names one of the four access values below, and the
// pattern says its reach in routeReach; a slot or reach left unset
// panics, so a route added without a word can't slip past a key's cap or
// be reached from nowhere. A read-only route holds no slot, as it spends
// nothing, and the zero value refuses a read-only key: forgetting to say
// so fails closed.
type routeAccess struct {
	readOnly bool
	slot     keySlotKind
	reach    reachKind
}

// routeReach is each route's declared reach, by the pattern routes()
// registers. A pattern here that routes() doesn't register is a stale
// entry (TestRouteReachDeclared); a pattern routes() registers that isn't
// here panics at registration.
var routeReach = map[string]reachKind{
	"GET /{$}":                                      reachAny,
	"GET /v1":                                       reachAny,
	"GET /v1/{$}":                                   reachAny,
	"GET /v1/models":                                reachAny,
	"GET /models":                                   reachAny,
	"GET /v1/models/{id...}":                        reachAny,
	"GET /muse-code/models":                         reachAny,
	"GET /api/hello":                                reachAny,
	"GET /api/version":                              reachAny,
	"GET /api/tags":                                 reachAny,
	"POST /api/show":                                reachAny,
	"POST /api/chat":                                reachAny,
	"POST /api/generate":                            reachAny,
	"GET /v1/owl/quotas":                            reachSharing,
	"GET /v1/owl/usage":                             reachSharing,
	"GET /v1/owl/usage/requests":                    reachSharing,
	"POST /v1/owl/usage/requests":                   reachSharing,
	"GET /v1/owl/quotas/history":                    reachSharing,
	"GET /v1/owl/quotas/cards":                      reachSharing,
	"GET /v1/owl/library":                           reachSharing,
	"GET /v1/owl/agent-models":                      reachSharing,
	"POST /v1/owl/quotas/refresh":                   reachSharing,
	"POST /v1/owl/quotas/codex-reset":               reachSharing,
	"GET /v1/owl/route":                             reachSharing,
	"GET /v1/owl/statusline":                        reachSharing,
	"POST /v1/owl/statusline":                       reachSharing,
	"GET /v1/owl/trace":                             reachLocal,
	"GET /v1/owl/route-events/snapshot":             reachSharing,
	"GET /v1/owl/route-events":                      reachSharing,
	"GET /v1/owl/concurrency":                       reachSharing,
	"GET /v1/owl/limit":                             reachAny,
	"/v1/owl/admin/":                                reachAny,
	"GET /v1/owl/mcp":                               reachAny,
	"POST /v1/owl/keys":                             reachAny,
	"GET /v1/owl/keys":                              reachAny,
	"DELETE /v1/owl/keys/{id}":                      reachAny,
	"POST /v1/owl/keys/oidc":                        reachRemoteNoKey,
	"POST /v1/owl/prove":                            reachRemoteNoKey,
	"GET /me":                                       reachRemoteNoKey,
	"GET /deepseek-chat":                            reachRemoteNoKey,
	"GET /deepseek-chat/{path...}":                  reachRemoteNoKey,
	"GET /deepseek-chat/models":                     reachAny,
	"POST /deepseek-chat/anthropic/v1/messages":     reachAny,
	"POST /deepseek-chat/anthropic/v1/files":        reachAny,
	"DELETE /deepseek-chat/anthropic/v1/files/{id}": reachAny,
	"POST /deepseek-chat/v1/tools/asr":              reachAny,
	"POST /deepseek-chat/v1/tools/tts":              reachAny,
	"GET /owl-ca.crt":                               reachRemoteNoKey,
	"GET /v1/owl/me":                                reachAny,
	"GET /join":                                     reachRemoteNoKey,
	"GET /v1/owl/join":                              reachRemoteNoKey,
	"POST /v1/owl/join":                             reachRemoteNoKey,
	"GET /v1/owl/claude-runs":                       reachLocal,
	"GET /v1/owl/heap":                              reachLocal,
	"GET /v1/owl/cpu":                               reachLocal,
	"GET /v1/owl/goroutines":                        reachLocal,
	"POST /v1/owl/restart":                          reachLocal,
	"POST /v1/owl/update":                           reachSharing,
	"GET /v1/owl/omarchy":                           reachLocal,
	"OPTIONS /v1/owl/omarchy":                       reachLocal,
	"POST /v1/chat/completions":                     reachAny,
	"POST /chat/completions":                        reachAny,
	"POST /v1/responses":                            reachAny,
	"POST /responses":                               reachAny,
	"GET /v1/responses":                             reachAny,
	"GET /responses":                                reachAny,
	"POST /v1/messages":                             reachAny,
	"POST /messages":                                reachAny,
	"POST /v1/systemone":                            reachAny,
	"POST /v1/alpha/search":                         reachAny,
	"POST /alpha/search":                            reachAny,
	"POST /v1/messages/count_tokens":                reachAny,
	"POST /v1/images/generations":                   reachAny,
	"POST /images/generations":                      reachAny,
	"POST /v1/images/edits":                         reachAny,
	"POST /images/edits":                            reachAny,
	"POST /v1/embeddings":                           reachAny,
	"POST /embeddings":                              reachAny,
	"POST /v1/rerank":                               reachAny,
	"POST /rerank":                                  reachAny,
	"POST /v1/decisions":                            reachAny,
	"POST /decisions":                               reachAny,
	"POST /v1/audio/transcriptions":                 reachAny,
	"POST /audio/transcriptions":                    reachAny,
	"GET /v1/realtime":                              reachAny,
	"GET /realtime":                                 reachAny,
	"POST /v1/audio/translations":                   reachAny,
	"POST /audio/translations":                      reachAny,
	"POST /v1/audio/speech":                         reachAny,
	"POST /audio/speech":                            reachAny,
	"POST /v1/videos":                               reachAny,
	"POST /videos":                                  reachAny,
	"GET /v1/videos/{id}":                           reachAny,
	"GET /videos/{id}":                              reachAny,
	"GET /v1/videos/{id}/content":                   reachAny,
	"GET /videos/{id}/content":                      reachAny,
	"GET /v1/owl/native/{provider}/{path...}":       reachAny,
	"POST /v1/owl/native/{provider}/{path...}":      reachAny,
	"PUT /v1/owl/native/{provider}/{path...}":       reachAny,
	"PATCH /v1/owl/native/{provider}/{path...}":     reachAny,
	"DELETE /v1/owl/native/{provider}/{path...}":    reachAny,
	"POST /_owl/claude-mcp/{token}":                 reachRemoteNoKey,
	"/mcp/{name}":                                   reachSharing,
	"/mcp/run/{name}":                               reachLocal,
	"/mcp/owl/web-search":                           reachSharing,
	"/mcp/owl/vision":                               reachSharing,
	"/mcp/owl/memory":                               reachLocal,
	"/mcp/owl/sessions":                             reachLocal,
	"/mcp/owl/image":                                reachSharing,
	"/mcp/owl/browser":                              reachSharing,
	"GET /v1/owl/browser/extension":                 reachAny,
	"GET /v1/owl/browser":                           reachLocal,
	"/mcp/owl/image/files/{name}":                   reachRemoteNoKey,
	"/mcp/owl/tools":                                reachSharing,
	"/mcp/owl/tools/{plugin}":                       reachSharing,
	"/mcp/owl/hub/{agent}":                          reachSharing,
	"/mcp/owl/hub":                                  reachSharing,
	"/backend-api/codex/":                           reachAny,
	"GET /v1/codex/models":                          reachAny,
	"GET /v1beta/models":                            reachAny,
	"POST /v1beta/models/{call...}":                 reachAny,
	"/":                                             reachAny,
}

var (
	// readOnlyRoute is answered a read-only key too: owl's stats, the key
	// page, the join page, the chat page's files and a proof.
	readOnlyRoute = routeAccess{readOnly: true, slot: keySlotNone}
	// noKeySlot is a route a key's MaxConcurrency doesn't hold: a GET, a
	// tool call, count_tokens, owl's own writes and pages.
	noKeySlot = routeAccess{slot: keySlotNone}
	// eagerKeySlot waits for its key's slot before its handler begins.
	eagerKeySlot = routeAccess{slot: keySlotEager}
	// lazyKeySlot waits for it in serve's try, so a stream is kept alive
	// while it waits.
	lazyKeySlot = routeAccess{slot: keySlotLazy}
)

// routeMux is a ServeMux that keeps the patterns and access it was given.
type routeMux struct {
	*http.ServeMux
	patterns []string
	access   map[string]routeAccess
}

func (m *routeMux) HandleFunc(pattern string, h func(http.ResponseWriter, *http.Request), ra routeAccess) {
	if ra.slot == keySlotUnset {
		panic("gateway: route " + pattern + " says nothing about a key's MaxConcurrency; register it noKeySlot, eagerKeySlot or lazyKeySlot")
	}
	reach, ok := routeReach[pattern]
	if !ok || reach == reachUnset {
		panic("gateway: route " + pattern + " doesn't say its reach; add it to routeReach as reachAny, reachRemoteNoKey, reachLocal or reachSharing")
	}
	ra.reach = reach
	if m.access == nil {
		m.access = map[string]routeAccess{}
	}
	m.patterns = append(m.patterns, pattern)
	m.access[pattern] = ra
	m.ServeMux.HandleFunc(pattern, h)
}

// accessOf is how the route a request is for says it is reached; the zero
// value (a read-only key refused, no slot) when the mux has no pattern
// for it.
func (m *routeMux) accessOf(r *http.Request) routeAccess {
	_, pattern := m.Handler(r)
	return m.access[pattern]
}

// reachOf is where the route r is for may be reached from, the zero
// value when the mux has no pattern for it.
func (m *routeMux) reachOf(r *http.Request) reachKind {
	return m.accessOf(r).reach
}

// BrowserKeyCode is the error code the Owl Browser extension's key
// (access.Key.Browser) is refused a route with.
const BrowserKeyCode = "gateway_key_browser_only"

// browserKeyRoute is the one route the extension's key is answered: the
// extension's WebSocket. Its key is written into a zip that lands in
// Downloads (gui's browserKey), so whoever reads the zip has it; it must
// spend nothing, read nothing and reach no MCP server, the browser's own
// included (TestBrowserKeyEveryRoute).
const browserKeyRoute = "GET " + BrowserExtensionPath

// readOnlyGuard refuses a read-only key every route of mux but those
// registered readOnlyRoute, and the Owl Browser extension's key every route but
// browserKeyRoute, before anything is read, reserved or sent. Both are
// judged here, after the key is known (callerGuard, lanGuard's
// identifyCaller) and by the pattern the request is routed to, so no
// route is left out, one added later included.
func readOnlyGuard(mux *routeMux, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		who := access.Caller(r.Context())
		if who.Browser {
			if _, pattern := mux.Handler(r); pattern != browserKeyRoute {
				logRefused(r, refusalSource(r), fmt.Sprintf("gateway key %q is Owl Browser's", who.KeyName))
				writeJSON(w, http.StatusForbidden, map[string]any{"error": map[string]any{
					"message": "this gateway key is the Owl Browser extension's: it connects the extension and nothing else, no model, MCP server, stats or write. Use another gateway key for those (Gateway → Gateway keys)",
					"type":    "permission_error", "code": BrowserKeyCode}})
				return
			}
			next.ServeHTTP(w, r)
			return
		}
		if who.ReadOnly {
			// a path that isn't clean is routed to a redirect under the
			// pattern of where it goes, and judged again when it gets there
			if !mux.accessOf(r).readOnly {
				logRefused(r, refusalSource(r), fmt.Sprintf("gateway key %q is read-only", who.KeyName))
				writeJSON(w, http.StatusForbidden, map[string]any{"error": map[string]any{
					"message": "this gateway key is read-only: it may read this owl's stats and pages, and use no model, MCP server or write. Use a key with full access for that (Gateway → Gateway keys, or owl gateway-key access <id> full)",
					"type":    "permission_error", "code": ReadOnlyCode}})
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
