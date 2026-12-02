package gateway

// This file is where the gateway decides who is calling and where a route
// may be reached from. The rules below are the ones the access checks used
// to spell out in several places; each caller kind has one function here,
// and the rest of the gateway calls it.
//
// The semantic table, as each input is judged today. "local" is the
// this-computer answer below (loopback, this OS user, not proxied, not
// through owl web's page port); "own" is this computer calling one of its
// own addresses through the kernel; "WSL" is a distro under NAT that sends
// the WSL key, which lanGuard turns into a loopback request.
//
//	peer address / marks                      judged as
//	loopback, same OS user, no proxy header   local
//	loopback with X-Forwarded-For, Cf-*,
//	  True-Client-IP, Tailscale-User-Login    another machine (proxied), unless
//	                                          OWL_TRUST_PROXY=1, which keeps it local
//	loopback through owl web's page port      another machine (viaPagePort),
//	                                          whatever OWL_TRUST_PROXY says
//	another OS user on loopback               another machine (sameOSUser)
//	LAN IP                                    another machine
//	WSL network with the WSL key              local (lanGuard makes it loopback)
//	WSL network without the WSL key           another machine
//	this computer's own non-loopback address  own: "this computer" for mTLS and
//	                                          profiles, but not local. ownAddress
//	                                          reads the addresses only, not the
//	                                          OS user, so another OS user on
//	                                          this machine that reaches its LAN
//	                                          address is exempt from mTLS too
//	                                          (A5, kept as it is)
//	a proxy or tunnel on loopback             another machine (proxied)
//
//	Host header                               names this computer when
//	localhost, [::1], 127.0.0.0/8, a loopback name,
//	  any IP literal, a container runtime's host name,
//	  OWL_PUBLIC_URL's host, OWL_ADDR's host,
//	  or the system's host name                    (ownHost)
//	localhost, [::1], 127.0.0.0/8                  (loopbackHost, stricter:
//	                                               a profile, a page's state)
//	a *.localhost subdomain                        NOT this computer: WebKit asks
//	                                               the DNS for it (#2256)
//
//	Origin / browser marks                    judged as
//	no Origin, no Sec-Fetch-*, no Mozilla UA  an agent (not fromBrowser)
//	Origin http(s) same host:port as Host      this page's own origin (not foreign)
//	Origin an http(s) page elsewhere           a foreign page (corsGuard refuses
//	                                           without an enabled key)
//	Origin "null"                             a sandboxed frame or local file;
//	                                           refused without an enabled key
//	Origin http(s)://*.localhost              may not be this computer; refused
//	                                           without an enabled key, except
//	                                           tauri.localhost and
//	                                           wails.localhost on Windows
//	no Origin, Sec-Fetch-* or Mozilla UA      a browser (fromBrowser); on
//	                                           loopback under a foreign Host it
//	                                           is DNS rebinding, refused unless
//	                                           the Host is this computer's or a
//	                                           key is sent
//	Origin only, in a handler that asks for it
//	  as a page's mark                         a page (pageOrigin): a form or
//	                                           a rebound name can send it
//
//	key sent                                  judged as
//	Access.Key from access.Authenticate       an enabled key (keyedCaller)
//	sk-owl-… (managedKey)                     a named key's form, valid or not;
//	                                          it is read and checked again
//	none, from loopback                        this computer; no key needed
//	none, from another machine                401, unless the route declares
//	                                          reachRemoteNoKey and its judge
//	                                          (remoteNoKeyJudge) holds: the
//	                                          token or password it carries,
//	                                          with the path spelled as routed

import (
	"context"
	"net"
	"net/http"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/istoo/owl/internal/access"
)

// reachKind is where a route may be reached from, declared at its
// registration (routeAccess.reach, in routeReach).
//
//   - reachAny: this computer, and another machine carrying an enabled
//     gateway key while owl is shared or listens on the network.
//   - reachRemoteNoKey: another machine may reach it without a gateway
//     key, because the route carries something else the handler judges.
//   - reachLocal: this computer only, never another machine even with a
//     key.
//   - reachSharing: this computer, and another machine carrying a gateway
//     key while owl is shared.
//
// The zero value, reachUnset, is refused at registration.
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

// routeReachKey carries the reach of the route a request is being served
// by, put there where routeMux registers the handler.
type routeReachKey struct{}

func withRouteReach(r *http.Request, k reachKind) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), routeReachKey{}, k))
}

// reachOf is the reach of the route this request is being served by,
// reachUnset when a handler is called outside the router (some tests do).
func reachOf(r *http.Request) reachKind {
	k, _ := r.Context().Value(routeReachKey{}).(reachKind)
	return k
}

// reachRefusesLocal: the route admits this computer alone and r isn't it.
// A handler served without the router keeps its own check (reachUnset
// falls back to !local), so the declaration and the second line agree.
func reachRefusesLocal(r *http.Request) bool {
	switch reachOf(r) {
	case reachLocal, reachUnset:
		return !local(r)
	}
	return false
}

// reachRefusesSharing: the route admits this computer or a caller it is
// shared with, and r is neither. As reachRefusesLocal, reachUnset keeps
// the handler's own check.
func reachRefusesSharing(r *http.Request) bool {
	switch reachOf(r) {
	case reachSharing, reachUnset:
		return !local(r) && !sharedWith(r)
	}
	return false
}

// remoteNoKeyJudge is, for every route that declares reachRemoteNoKey,
// what its entry asks besides the declaration: nil where the pattern is
// the whole condition (the key page, owl's CA, the join page and its
// route, and the chat page's own root). The rest are what the declaration
// can't carry: a link's token (and whether a key came instead), an OIDC
// token, a owl's proof, the release file a chat-page path names, and the
// callback route, whose remote entry is ownCallback and is already
// answered before this is read. No entry names a path.
//
// A declared remote-no-key route with no entry here is a declaration
// nobody reads; TestRemoteNoKeyJudges fails on one.
var remoteNoKeyJudge = map[string]func(*http.Request) bool{
	"POST /v1/owl/keys/oidc":        oidcExchange,
	"POST /v1/owl/prove":            proveAsked,
	"GET /me":                       nil,
	"GET /deepseek-chat":            nil,
	"GET /deepseek-chat/{path...}":  chatPageOpen,
	"GET /owl-ca.crt":               nil,
	"GET /join":                     nil,
	"GET /v1/owl/join":              nil,
	"POST /v1/owl/join":             nil,
	"POST /_owl/claude-mcp/{token}": callbackAnswered,
	"/mcp/owl/image/files/{name}":   imageTokenAsked,
}

// callbackAnswered is the callback route's judge here: ownCallback has
// already let in the helper that carries a live run's token, and every
// other request is judged as one without a key. The declaration alone
// doesn't open it.
func callbackAnswered(*http.Request) bool { return false }

// routeOf is the pattern r is routed to and what that route declares; the
// zero access when the mux has no pattern for it.
func (m *routeMux) routeOf(r *http.Request) (string, routeAccess) {
	_, pattern := m.Handler(r)
	return pattern, m.access[pattern]
}

// remoteNoKeyOK: r may enter as another machine's without a gateway key,
// because the route it is routed to declares reachRemoteNoKey and, where
// its handler asks more, that condition holds. The declaration is the
// path and method; this adds only what it can't: the path must be spelled
// the way ServeMux routed it (not escaped, no "//" or "." to clean away,
// as ServeMux redirects those), and the route's own judge must hold.
func (m *routeMux) remoteNoKeyOK(r *http.Request) bool {
	pattern, a := m.routeOf(r)
	if a.reach != reachRemoteNoKey {
		return false
	}
	if r.URL.RawPath != "" || path.Clean(r.URL.Path) != strings.TrimSuffix(r.URL.Path, "/") {
		return false
	}
	judge, ok := remoteNoKeyJudge[pattern]
	if !ok {
		return false
	}
	return judge == nil || judge(r)
}

// pageOrigin: a browser sent an Origin, which a page's script can't take
// off (a form or a rebound name can send it). The handlers that only ask
// this much use it so the mark is spelled in one place.
func pageOrigin(r *http.Request) bool { return r.Header.Get("Origin") != "" }

// fromBrowser: the request carries what a browser puts on every request
// and a page's script can't take off.
func fromBrowser(r *http.Request) bool {
	return hubFromPage(r) || r.Header.Get("Sec-Fetch-Mode") != ""
}

// hubFromPage: a hub request is a web page's. Sec-Fetch-Mode alone is not
// a page's mark: Node's fetch, which Alma's MCP client uses, sends it
// with no Origin, and a page sends it only with an Origin too. Everything
// else fromBrowser reads stays.
func hubFromPage(r *http.Request) bool {
	return pageOrigin(r) || r.Header.Get("Sec-Fetch-Site") != "" || strings.HasPrefix(r.UserAgent(), "Mozilla/")
}

// adminFromPage: the management API refuses a page by the headers a page
// puts on a request, and doesn't count a Mozilla/ agent alone (a script
// may send one).
func adminFromPage(r *http.Request) bool {
	return pageOrigin(r) || r.Header.Get("Sec-Fetch-Site") != "" || r.Header.Get("Sec-Fetch-Mode") != ""
}

// containerHostNames are the names container runtimes give the host.
var containerHostNames = []string{"host.docker.internal", "gateway.docker.internal", "host.containers.internal", "host.orb.internal", "docker.for.mac.localhost"}

// bareHost is host without its port and brackets.
func bareHost(host string) string {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	return strings.Trim(host, "[]")
}

// ownHost: host (a Host header) names this computer — an IP, localhost,
// or one of containerHostNames, OWL_PUBLIC_URL's host, OWL_ADDR's host or
// the system's name. A subdomain of localhost doesn't (#2256): Safari and
// other WebKit views ask the DNS for it, so a page served at one from
// anywhere can have it turned to 127.0.0.1 after it loads.
func ownHost(host string) bool {
	host = strings.TrimSuffix(strings.ToLower(bareHost(host)), ".")
	if host == "" || net.ParseIP(host) != nil || host == "localhost" || slices.Contains(containerHostNames, host) {
		return true
	}
	if strings.EqualFold(host, PublicHost()) {
		return true
	}
	if h, _, err := net.SplitHostPort(Addr()); err == nil && strings.EqualFold(host, h) {
		return true
	}
	if name, err := os.Hostname(); err == nil {
		name = strings.TrimSuffix(strings.ToLower(name), ".local")
		if name != "" && (host == name || host == name+".local") {
			return true
		}
	}
	return false
}

// loopbackHost: a Host header naming this computer, localhost or a
// loopback address, with or without a port. Stricter than ownHost: a
// profile of this process, or the browser's state, is served only to a
// call named this way.
func loopbackHost(host string) bool {
	host = bareHost(host)
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// local is a request from this computer: one that reached the gateway on
// loopback, from a process of this user (sameOSUser), wasn't passed on by
// a proxy or tunnel running here, and didn't come through `owl web`'s
// page port (viaPagePort).
func local(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback() && !proxied(r) && !viaPagePort(r) && sameOSUser(r)
}

// ownAddress: r is this computer calling one of its own addresses (the
// kernel answers it without the network), not through a proxy.
func ownAddress(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	ip := net.ParseIP(host)
	la, _ := r.Context().Value(http.LocalAddrContextKey).(net.Addr)
	tcp, ok := la.(*net.TCPAddr)
	return ip != nil && ok && tcp.IP.Equal(ip) && !proxied(r) && !viaPagePort(r)
}

// FromThisComputer: r came from this computer, over loopback or to one of
// its own addresses, not through a proxy.
func FromThisComputer(r *http.Request) bool { return local(r) || ownAddress(r) }

// forwardHeaders are what a proxy or tunnel adds to a request it passes
// on: cloudflared (Cf-Connecting-IP, and X-Forwarded-For beside it),
// ngrok, Tailscale serve and funnel, frp's and Caddy's and nginx's HTTP
// proxies. An agent calling owl sends none of them.
var forwardHeaders = []string{"Forwarded", "X-Forwarded-For", "X-Real-IP", "Cf-Connecting-IP", "True-Client-IP", "Tailscale-User-Login"}

// proxied: the request came to loopback through a proxy or tunnel on this
// computer (#1022, znjhahaha: a Cloudflare Tunnel to 127.0.0.1:3425), so it
// is someone else's, from wherever the proxy reaches, and is treated as
// from another machine: answered only while owl is shared, with an
// enabled gateway key. OWL_TRUST_PROXY=1 says a proxy here signs its
// clients in itself, and keeps what it forwards local, as before.
func proxied(r *http.Request) bool {
	if trustProxy() {
		return false
	}
	return slices.ContainsFunc(forwardHeaders, func(h string) bool { return r.Header.Get(h) != "" })
}

func trustProxy() bool {
	v, _ := strconv.ParseBool(strings.TrimSpace(os.Getenv("OWL_TRUST_PROXY")))
	return v
}

// enabledCaller is the enabled gateway key the request carries, and
// whether there is one: the caller lanGuard recorded, or one in the
// request's own headers, which is where a handler called without lanGuard
// finds it (the web app's embedded calls, tests). One function answers
// both "is a valid key here" and "which", so the two can't disagree.
func enabledCaller(r *http.Request) (access.Identity, bool) {
	if who := access.Caller(r.Context()); who.KeyID != "" {
		return who, true
	}
	for _, k := range callerKeys(r) {
		if who, err := access.Check(k); err == nil && who.KeyID != "" {
			return who, true
		}
	}
	return access.Identity{}, false
}

// keyedCaller: the request carries an enabled gateway key.
func keyedCaller(r *http.Request) bool {
	_, ok := enabledCaller(r)
	return ok
}
