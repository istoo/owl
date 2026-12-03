package gateway

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/istoo/owl/internal/access"
	"github.com/istoo/owl/internal/provider"
	"github.com/istoo/owl/internal/wslrun"
)

// The route reach matrix records, for every route the gateway registers,
// what each kind of caller gets: the status code, and whether the request
// reached the route's handler at all (that is, passed every guard in front
// of it). It is the equivalence proof for moving a route's access level
// into its registration: a change that widens, narrows or rewords a
// refusal, on any route or for any caller, moves a line of the golden.
//
// Recorded on the tree before routeAccess gained its reach, and compared
// after every move. Set REACH_GOLDEN=update to rewrite it deliberately.

// reachGoldenFile is where the recorded matrix lives.
var reachGoldenFile = filepath.Join("testdata", "route_reach_matrix.golden")

// reachCaller is one caller the matrix sends as: where the request comes
// from, how it names the gateway, what key it carries and what a browser
// puts on it.
type reachCaller struct {
	name      string
	remote    string // RemoteAddr
	local     string // the address the request reached, for WSL's check
	host      string // Host
	bearer    string // Authorization: Bearer, "" for none
	origin    string // Origin, "" for none
	fetchSite string // Sec-Fetch-Site, the browser's mark
	ua        string // User-Agent
}

// reachCallers are the caller kinds the matrix covers. It includes what
// the audit named: loopback with and without a key, another machine with
// each kind of key, a WSL distro under NAT, the browser origins corsGuard
// judges (this one, another site, null, a localhost subdomain) and a page
// that reached loopback under a foreign name (DNS rebinding).
func reachCallers(t *testing.T, full, readOnly string) []reachCaller {
	t.Helper()
	wslKey := wslrun.WSLKey()
	if wslKey == "" {
		t.Fatal("no WSL key under the test home")
	}
	fakeWSLNet(t, "172.17.32.1/20")
	return []reachCaller{
		// this computer, an agent's own call
		{name: "local-no-key", remote: "127.0.0.1:5000", host: "127.0.0.1:3425"},
		{name: "local-key", remote: "127.0.0.1:5000", host: "127.0.0.1:3425", bearer: full},
		// another machine, shared, with each kind of key
		{name: "lan-no-key", remote: "192.168.1.9:5000", host: "192.168.1.5:3425"},
		{name: "lan-key", remote: "192.168.1.9:5000", host: "192.168.1.5:3425", bearer: full},
		{name: "lan-read-only-key", remote: "192.168.1.9:5000", host: "192.168.1.5:3425", bearer: readOnly},
		{name: "lan-wrong-key", remote: "192.168.1.9:5000", host: "192.168.1.5:3425", bearer: "sk-owl-wrong-key"},
		// a WSL distro under NAT, reaching Windows' address there
		{name: "wsl-net", remote: "172.17.38.240:51000", local: "172.17.32.1:3425", host: "172.17.32.1:3425", bearer: wslKey},
		// a browser on this computer: its own page, another site's, a
		// sandboxed frame's, a localhost subdomain, and a site whose DNS
		// answered loopback
		{name: "browser-same-origin", remote: "127.0.0.1:5000", host: "127.0.0.1:3425", origin: "http://127.0.0.1:3425", fetchSite: "same-origin", ua: "Mozilla/5.0"},
		{name: "browser-foreign-origin", remote: "127.0.0.1:5000", host: "127.0.0.1:3425", origin: "https://evil.example", fetchSite: "cross-site", ua: "Mozilla/5.0"},
		{name: "browser-null-origin", remote: "127.0.0.1:5000", host: "127.0.0.1:3425", origin: "null", fetchSite: "cross-site", ua: "Mozilla/5.0"},
		{name: "browser-evil-localhost", remote: "127.0.0.1:5000", host: "127.0.0.1:3425", origin: "http://evil.localhost:3425", fetchSite: "cross-site", ua: "Mozilla/5.0"},
		{name: "rebind-foreign-host", remote: "127.0.0.1:5000", host: "evil.example:3425", ua: "Mozilla/5.0"},
	}
}

// reachChain builds the server's own middleware chain around a probe that
// records reaching the router, then serves mux. It is Handler's chain as
// lanGuard serves it on the gateway's port (Front); the probe stands in
// for mux only to say whether every guard let the request through.
func reachChain(s *Server, mux *routeMux, reached *bool) http.Handler {
	probe := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*reached = true
		mux.ServeHTTP(w, r)
	})
	handler := socketEntry(s.dumpFirst(retryCapped(s.counted(headerLogged(holdCatalog(corsGuard(callerGuard(readOnlyGuard(mux,
		withCaller(keptBodyRequests(keyLimited(s.keySlots(mux, probe)))))))))))))
	// Front: the goroutine dump and a socket's turns ahead of the route
	// guard too, which reads mux's declarations
	return socketEntry(s.dumpFirst(lanGuardWith(mux, handler)))
}

// routeReachMatrix runs every registered route as every caller kind and
// returns one line per (route, request, caller), sorted, ready to compare
// with the golden.
func routeReachMatrix(t *testing.T) []string {
	t.Helper()
	fresh(t)
	t.Setenv("OWL_ADDR", "")
	// the CPU profile route records for seconds; a test asks for no time
	wasSecond := cpuSecond
	cpuSecond = time.Millisecond
	t.Cleanup(func() { cpuSecond = wasSecond })
	// a request that reaches a relaying route goes on upstream, and what
	// answers there is the handler's business, not the route's reach: each
	// upstream here is a server that drops every connection it takes (not
	// a freed port, which another listener may be handed), so every machine
	// and every order of tests reads the same failed call (#56: on CI the
	// Codex backend answered 404 where the golden had 502)
	closed := droppingUpstream(t)
	wasCodex, wasAPI := provider.CodexBase, codexAPIBase
	provider.CodexBase, codexAPIBase = closed+"/backend-api/codex", closed+"/v1"
	t.Cleanup(func() { provider.CodexBase, codexAPIBase = wasCodex, wasAPI })

	keys, secrets := newCaller(t, "Full", "Desk display")
	if _, err := access.Update("access-key", access.Change{Key: keys[1].ID, ReadOnly: true}); err != nil {
		t.Fatal(err)
	}
	full, readOnly := secrets[0], secrets[1]
	callers := reachCallers(t, full, readOnly)

	s := New()
	mux := s.routes()
	if len(mux.patterns) < 60 {
		t.Fatalf("found %d routes", len(mux.patterns))
	}
	var reached bool
	h := reachChain(s, mux, &reached)

	lines := make([]string, 0, len(mux.patterns)*12)
	for _, pattern := range mux.patterns {
		for _, req := range requestsFor(pattern) {
			method, path := req[0], req[1]
			for _, c := range callers {
				reached = false
				// a wrong key records a failed authentication; the bucket
				// is per process, so each row starts it full, or the 51st
				// wrong key would answer 429 and hide the route's own
				// decision
				resetAuthThrottle()
				var body *strings.Reader
				if method == http.MethodPost || method == http.MethodPut || method == http.MethodDelete {
					body = strings.NewReader(chatReq)
				} else {
					body = strings.NewReader("")
				}
				target := "http://" + c.host + path
				r := httptest.NewRequest(method, target, body)
				r.RemoteAddr = c.remote
				if c.local != "" {
					host, port, err := net.SplitHostPort(c.local)
					if err != nil {
						t.Fatal(err)
					}
					p, err := strconv.Atoi(port)
					if err != nil {
						t.Fatal(err)
					}
					r = r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey,
						&net.TCPAddr{IP: net.ParseIP(host), Port: p}))
				}
				if c.bearer != "" {
					r.Header.Set("Authorization", "Bearer "+c.bearer)
				}
				if c.origin != "" {
					r.Header.Set("Origin", c.origin)
					r.Header.Set("Sec-Fetch-Mode", "cors")
					r.Header.Set("Sec-Fetch-Site", c.fetchSite)
				}
				if c.ua != "" {
					r.Header.Set("User-Agent", c.ua)
				}
				r.Header.Set("Content-Type", "application/json")
				w := httptest.NewRecorder()
				h.ServeHTTP(w, r)
				lines = append(lines, fmt.Sprintf("%s\t%s %s\t%s\t%d\t%t", pattern, method, path, c.name, w.Code, reached))
			}
		}
	}
	return lines
}

// Every registered route declares one of the four reaches, and routeReach
// names no route that routes() doesn't register.
func TestRouteReachDeclared(t *testing.T) {
	fresh(t)
	mux := New().routes()
	seen := make(map[string]bool, len(mux.patterns))
	for _, p := range mux.patterns {
		seen[p] = true
		switch mux.access[p].reach {
		case reachAny, reachRemoteNoKey, reachLocal, reachSharing:
		default:
			t.Errorf("route %q declares reach %v", p, mux.access[p].reach)
		}
	}
	for p := range routeReach {
		if !seen[p] {
			t.Errorf("routeReach names %q, which routes() doesn't register", p)
		}
	}
}

// A route that says nothing about its reach doesn't register, so a new
// one can't be reached from nowhere by saying nothing.
func TestRouteRegistrationNeedsAReach(t *testing.T) {
	mux := &routeMux{ServeMux: http.NewServeMux()}
	defer func() {
		if recover() == nil {
			t.Fatal("a route registered with no reach did not panic")
		}
	}()
	mux.HandleFunc("GET /tmp", func(http.ResponseWriter, *http.Request) {}, noKeySlot)
}

// TestRouteReachMatrix: every route, every caller kind, the same answer
// as the golden recorded before the reach move. A refusal that widens,
// narrows or moves where it happens (status or reaching the handler)
// fails here by line.
func TestRouteReachMatrix(t *testing.T) {
	got := routeReachMatrix(t)
	want, err := os.ReadFile(reachGoldenFile)
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	sc := bufio.NewScanner(strings.NewReader(string(want)))
	for sc.Scan() {
		if line := sc.Text(); line != "" && !strings.HasPrefix(line, "#") {
			lines = append(lines, line)
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	if len(got) != len(lines) {
		t.Fatalf("the matrix has %d rows, the golden %d", len(got), len(lines))
	}
	for i := range got {
		if got[i] != lines[i] {
			t.Errorf("row %d:\n got  %s\n want %s", i, got[i], lines[i])
		}
	}
}

// droppingUpstream is the URL of a server that closes each connection
// without an answer, gone when the test ends.
func droppingUpstream(t *testing.T) string {
	t.Helper()
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c, _, err := w.(http.Hijacker).Hijack(); err == nil {
			c.Close()
		}
	}))
	t.Cleanup(up.Close)
	return up.URL
}

// TestRouteReachMatrixGolden regenerates the golden when asked:
// REACH_GOLDEN=update go test ./internal/gateway -run TestRouteReachMatrixGolden
func TestRouteReachMatrixGolden(t *testing.T) {
	if os.Getenv("REACH_GOLDEN") != "update" {
		t.Skip("set REACH_GOLDEN=update to rewrite the golden")
	}
	lines := routeReachMatrix(t)
	if err := os.MkdirAll(filepath.Dir(reachGoldenFile), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(reachGoldenFile)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	fmt.Fprintln(f, "# route reach matrix: pattern, request, caller, status, reached handler.")
	fmt.Fprintln(f, "# Recorded before routeAccess gained its reach; keep it unchanged while moving access into it.")
	for _, l := range lines {
		fmt.Fprintln(f, l)
	}
}
