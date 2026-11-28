package gateway

import (
	"log"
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

// routeAccess is what a route says about itself where it is registered:
// whether a read-only gateway key may reach it, and how a key's
// MaxConcurrency holds it. A registration names one of the four below;
// a slot left unset panics, so a route added without a word can't slip
// past a key's cap. A read-only route holds no slot, as it spends
// nothing, and the zero value refuses a read-only key: forgetting to say
// so fails closed.
type routeAccess struct {
	readOnly bool
	slot     keySlotKind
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

func (m *routeMux) HandleFunc(pattern string, h func(http.ResponseWriter, *http.Request), access routeAccess) {
	if access.slot == keySlotUnset {
		panic("gateway: route " + pattern + " says nothing about a key's MaxConcurrency; register it noKeySlot, eagerKeySlot or lazyKeySlot")
	}
	if m.access == nil {
		m.access = map[string]routeAccess{}
	}
	m.patterns = append(m.patterns, pattern)
	m.access[pattern] = access
	m.ServeMux.HandleFunc(pattern, h)
}

// accessOf is how the route a request is for says it is reached; the zero
// value (a read-only key refused, no slot) when the mux has no pattern
// for it.
func (m *routeMux) accessOf(r *http.Request) routeAccess {
	_, pattern := m.Handler(r)
	return m.access[pattern]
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
				log.Printf("refused %s %s: gateway key %q is Owl Browser's", r.Method, r.URL.Path, who.KeyName)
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
				log.Printf("refused %s %s: gateway key %q is read-only", r.Method, r.URL.Path, who.KeyName)
				writeJSON(w, http.StatusForbidden, map[string]any{"error": map[string]any{
					"message": "this gateway key is read-only: it may read owl's quotas and usage (GET /v1/owl/quotas, /v1/owl/quotas/history, /v1/owl/usage, /v1/owl/usage/requests, /v1/owl/limit, /v1/owl/route-events) and use no model, MCP server or write. Use a key with full access for that (Gateway → Gateway keys, or owl gateway-key access <id> full)",
					"type":    "permission_error", "code": ReadOnlyCode}})
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
