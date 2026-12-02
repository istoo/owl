package gateway

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/istoo/owl/internal/access"
)

// withAddress makes r come from remote to at, as a connection reports.
func withAddress(r *http.Request, remote, at string) *http.Request {
	aip, aport, err := net.SplitHostPort(at)
	if err != nil {
		panic(err)
	}
	r.RemoteAddr = remote
	p := 0
	for _, c := range aport {
		p = p*10 + int(c-'0')
	}
	return r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey,
		&net.TCPAddr{IP: net.ParseIP(aip), Port: p}))
}

// The "own address" answer: this computer calling one of its own addresses
// is "own" (from this computer for mTLS and profiles) but never local, and
// a proxy or the page port takes even that away.
func TestOwnAddress(t *testing.T) {
	t.Setenv("OWL_TRUST_PROXY", "")
	r := httptest.NewRequest("GET", "http://192.168.1.5:3425/v1/models", nil)
	same := withAddress(r, "192.168.1.5:5000", "192.168.1.5:3425")
	if !ownAddress(same) {
		t.Error("this address's own call: not own")
	}
	if local(same) {
		t.Error("this address's own call: local")
	}
	if !FromThisComputer(same) {
		t.Error("this address's own call: not this computer's")
	}
	other := withAddress(r, "192.168.1.9:5000", "192.168.1.5:3425")
	if ownAddress(other) {
		t.Error("another machine's call: own")
	}
	if FromThisComputer(other) {
		t.Error("another machine's call: this computer's")
	}
	proxied := withAddress(r, "192.168.1.5:5000", "192.168.1.5:3425")
	proxied.Header.Set("X-Forwarded-For", "203.0.113.5")
	if ownAddress(proxied) {
		t.Error("through a proxy: own")
	}
	page := FromPagePort(withAddress(r, "192.168.1.5:5000", "192.168.1.5:3425"))
	if ownAddress(page) {
		t.Error("through the page port: own")
	}
}

// Local is loopback from this OS user, unproxied, off the page port.
func TestLocalAndOwnAreDistinct(t *testing.T) {
	t.Setenv("OWL_TRUST_PROXY", "")
	r := httptest.NewRequest("GET", "http://127.0.0.1:3425/v1/models", nil)
	loop := withAddress(r, "127.0.0.1:5000", "127.0.0.1:3425")
	if !local(loop) || !FromThisComputer(loop) {
		t.Error("loopback: not local")
	}
	otherUser := loop.WithContext(context.WithValue(loop.Context(), peerUserKey{}, false))
	if local(otherUser) {
		t.Error("another OS user on loopback: local")
	}
}

// A browser's marks, as each handler asks for them: fromBrowser counts
// Sec-Fetch-Mode and a Mozilla agent; the hub's rule doesn't count the
// mode alone; the management API doesn't count an agent alone; a handler
// asking for a page's Origin counts only that.
func TestBrowserMarks(t *testing.T) {
	mk := func(k, v string) *http.Request {
		r := httptest.NewRequest("POST", "/x", nil)
		if k != "" {
			r.Header.Set(k, v)
		}
		return r
	}
	cases := []struct {
		name      string
		r         *http.Request
		browser   bool
		hubPage   bool
		adminPage bool
		origin    bool
	}{
		{"agent", mk("", ""), false, false, false, false},
		{"origin", mk("Origin", "https://evil.example"), true, true, true, true},
		{"sec-fetch-site", mk("Sec-Fetch-Site", "cross-site"), true, true, true, false},
		{"sec-fetch-mode", mk("Sec-Fetch-Mode", "cors"), true, false, true, false},
		{"mozilla", mk("User-Agent", "Mozilla/5.0"), true, true, false, false},
	}
	for _, c := range cases {
		if got := fromBrowser(c.r); got != c.browser {
			t.Errorf("%s: fromBrowser %v", c.name, got)
		}
		if got := hubFromPage(c.r); got != c.hubPage {
			t.Errorf("%s: hubFromPage %v", c.name, got)
		}
		if got := adminFromPage(c.r); got != c.adminPage {
			t.Errorf("%s: adminFromPage %v", c.name, got)
		}
		if got := pageOrigin(c.r); got != c.origin {
			t.Errorf("%s: pageOrigin %v", c.name, got)
		}
	}
}

// A Host names this computer in ownHost's wider sense, and in
// loopbackHost's stricter one; a *.localhost subdomain is never this
// computer (#2256).
func TestHostNames(t *testing.T) {
	t.Setenv("OWL_ADDR", "")
	for _, h := range []string{"localhost", "localhost:3425", "127.0.0.1", "127.0.0.1:3425", "[::1]:3425", "192.168.1.5"} {
		if !ownHost(h) {
			t.Errorf("ownHost(%q) false", h)
		}
	}
	for _, h := range []string{"evil.example", "evil.example:3425", "evil.localhost:3425"} {
		if ownHost(h) {
			t.Errorf("ownHost(%q) true", h)
		}
	}
	for _, h := range []string{"localhost", "[::1]:3425", "127.0.0.1:3425"} {
		if !loopbackHost(h) {
			t.Errorf("loopbackHost(%q) false", h)
		}
	}
	for _, h := range []string{"192.168.1.5:3425", "evil.example:3425"} {
		if loopbackHost(h) {
			t.Errorf("loopbackHost(%q) true", h)
		}
	}
}

// One answer to "is an enabled key here": the caller lanGuard recorded,
// else a valid key in the request's own headers.
func TestEnabledCaller(t *testing.T) {
	fresh(t)
	secret, err := access.Update("add-key", access.Change{Name: "Laptop"})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := enabledCaller(httptest.NewRequest("GET", "/v1/models", nil)); ok {
		t.Error("no key: an enabled caller")
	}
	r := httptest.NewRequest("GET", "/v1/models", nil)
	r.Header.Set("x-api-key", secret)
	who, ok := enabledCaller(r)
	if !ok || who.KeyID == "" {
		t.Error("a valid key in x-api-key: not an enabled caller")
	}
	bad := httptest.NewRequest("GET", "/v1/models", nil)
	bad.Header.Set("Authorization", "Bearer sk-owl-wrong-key")
	if _, ok := enabledCaller(bad); ok {
		t.Error("a wrong key: an enabled caller")
	}
	ctx := access.WithIdentity(httptest.NewRequest("GET", "/v1/models", nil).Context(), access.Identity{KeyID: "recorded"})
	if who, ok := enabledCaller(httptest.NewRequest("GET", "/v1/models", nil).WithContext(ctx)); !ok || who.KeyID != "recorded" {
		t.Error("the caller lanGuard recorded: not an enabled caller")
	}
}
