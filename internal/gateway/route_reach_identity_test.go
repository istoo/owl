package gateway

// The route reach matrix sends twelve caller kinds over every route. The
// identities it leaves out are the ones this file pins, before the path
// predicates are narrowed to the declaration: a link's own token (the image
// server's file) and the chat page's files, `owl web`'s page port, a proxy or
// tunnel on loopback, this computer calling its own address, and mTLS's
// exemption for that address (A5). Each case says whether the request
// reached the route's handler as well as what it was answered, because a
// guard that refuses earlier and a handler that refuses later can answer the
// same status.

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/istoo/owl/internal/settings"
)

// reachIdentity is a server and its guard chain, with a probe that says
// whether a request reached the router.
type reachIdentity struct {
	t       *testing.T
	s       *Server
	h       http.Handler
	reached *bool
}

func newReachIdentity(t *testing.T) *reachIdentity {
	t.Helper()
	fresh(t)
	t.Setenv("OWL_ADDR", "")
	t.Setenv("OWL_TRUST_PROXY", "")
	var reached bool
	s := New()
	return &reachIdentity{t: t, s: s, h: reachChain(s, s.routes(), &reached), reached: &reached}
}

// call sends one request and answers its status and whether it reached a
// handler. host and from name where it came from and to what name; mutate
// sets anything else.
func (r *reachIdentity) call(method, path, from, host string, mutate func(*http.Request)) (int, bool) {
	r.t.Helper()
	*r.reached = false
	req := httptest.NewRequest(method, "http://"+host+path, nil)
	req.RemoteAddr = from
	if mutate != nil {
		mutate(req)
	}
	rec := httptest.NewRecorder()
	r.h.ServeHTTP(rec, req)
	return rec.Code, *r.reached
}

// want is the status and reaching a handler that a case expects.
type reachWant struct {
	status  int
	reached bool
}

func (r *reachIdentity) check(what string, got int, reached bool, want reachWant) {
	r.t.Helper()
	if got != want.status || reached != want.reached {
		r.t.Errorf("%s: got %d reached=%v, want %d reached=%v", what, got, reached, want.status, want.reached)
	}
}

// An image server link opens its file from another machine with its own
// token and no gateway key. A missing, wrong or expired token is refused as
// a request without a key, and a key sent anyway is judged as a key.
func TestReachImageTokenIdentity(t *testing.T) {
	r := newReachIdentity(t)
	keys, secrets := newCaller(t, "Laptop", "Phone")
	const from, host = "192.168.1.9:5000", "192.168.1.5:3425"

	s := r.s
	st := &s.imageStore
	st.mu.Lock()
	st.secret = []byte("0123456789abcdef0123456789abcdef")
	st.files = map[string]*imageFile{}
	st.files["a.png"] = &imageFile{mime: "image/png", mem: pngBytes, size: len(pngBytes), key: keys[0].ID, made: time.Now()}
	secret := append([]byte(nil), st.secret...)
	st.mu.Unlock()
	t.Cleanup(func() {
		st.mu.Lock()
		st.files = nil
		st.mu.Unlock()
	})
	token := imageFileToken(secret, "a.png", keys[0].ID, time.Now().Add(time.Hour).Unix())
	path := ImageMCPFiles + "a.png"
	withToken := func(req *http.Request) { req.URL.RawQuery = imageTokenParam + "=" + token }

	code, reached := r.call("GET", path, from, host, withToken)
	r.check("the token and no key", code, reached, reachWant{200, true})
	code, reached = r.call("HEAD", path, from, host, withToken)
	r.check("the token, a HEAD", code, reached, reachWant{200, true})

	code, reached = r.call("GET", path, from, host, nil)
	r.check("no token, no key", code, reached, reachWant{401, false})
	code, reached = r.call("GET", path, from, host, func(req *http.Request) {
		withToken(req)
		req.Header.Set("Authorization", "Bearer "+secrets[1])
	})
	r.check("the token and another key", code, reached, reachWant{200, true})
	code, reached = r.call("GET", path, from, host, func(req *http.Request) {
		withToken(req)
		req.Header.Set("Authorization", "Bearer sk-owl-not-a-key-at-all")
	})
	r.check("a wrong key with the token", code, reached, reachWant{401, false})

	expired := imageFileToken(secret, "a.png", keys[0].ID, time.Now().Add(-time.Second).Unix())
	code, reached = r.call("GET", path, from, host, func(req *http.Request) {
		req.URL.RawQuery = imageTokenParam + "=" + expired
	})
	r.check("an expired token", code, reached, reachWant{401, true})
}

// The chat page's files open to another machine without a key: its index,
// its script, and its own root (which redirects to its index). A path the
// release doesn't have is refused as a request without a key.
func TestReachChatPageFileIdentity(t *testing.T) {
	r := newReachIdentity(t)
	newCaller(t, "Laptop")
	const from, host = "192.168.1.9:5000", "192.168.1.5:3425"

	for _, c := range []struct {
		path string
		want reachWant
	}{
		{ChatPagePath + "/", reachWant{200, true}},
		{ChatPagePath + "/" + chatDemoMain, reachWant{200, true}},
		{ChatPagePath, reachWant{302, true}},
		{ChatPagePath + "/no-such-file.js", reachWant{401, false}},
		{ChatPagePath + "/../back", reachWant{401, false}},
	} {
		code, reached := r.call("GET", c.path, from, host, nil)
		r.check(c.path, code, reached, c.want)
	}
}

// A request `owl web`'s page port handed over is judged as another
// machine's whatever its peer: no gateway key unless the route carries its
// own. The page's own routes (/me) still open without one while owl is
// shared.
func TestReachPagePortIdentity(t *testing.T) {
	r := newReachIdentity(t)
	_, secrets := newCaller(t, "Laptop") // shares the gateway
	const from, host = "127.0.0.1:5000", "127.0.0.1:3425"
	page := func(req *http.Request) { *req = *FromPagePort(req) }

	code, reached := r.call("GET", "/me", from, host, page)
	r.check("the key page through the page port, shared", code, reached, reachWant{200, true})
	code, reached = r.call("GET", "/v1/models", from, host, page)
	r.check("models through the page port, no key", code, reached, reachWant{401, false})
	code, reached = r.call("GET", "/v1/models", from, host, func(req *http.Request) {
		page(req)
		req.Header.Set("Authorization", "Bearer "+secrets[0])
	})
	r.check("models through the page port, with the key", code, reached, reachWant{200, true})

	s := settings.Load()
	s.LAN = false
	if err := settings.Save(s); err != nil {
		t.Fatal(err)
	}
	code, reached = r.call("GET", "/me", from, host, page)
	r.check("the key page through the page port, not shared", code, reached, reachWant{403, false})
}

// A proxy or tunnel on loopback sends another machine's request: refused
// while owl isn't shared, and answered with a gateway key when it is.
// OWL_TRUST_PROXY=1 says the proxy signs its clients in itself.
func TestReachProxyIdentity(t *testing.T) {
	r := newReachIdentity(t)
	_, secrets := newCaller(t, "Laptop") // shares the gateway
	const from, host = "127.0.0.1:5000", "127.0.0.1:3425"
	tunnel := func(req *http.Request) { req.Header.Set("X-Forwarded-For", "203.0.113.9") }

	code, reached := r.call("GET", "/v1/models", from, host, func(req *http.Request) {
		tunnel(req)
		req.Header.Set("Authorization", "Bearer "+secrets[0])
	})
	r.check("models through the tunnel, with the key", code, reached, reachWant{200, true})
	code, reached = r.call("GET", "/v1/models", from, host, tunnel)
	r.check("models through the tunnel, no key", code, reached, reachWant{401, false})

	s := settings.Load()
	s.LAN = false
	if err := settings.Save(s); err != nil {
		t.Fatal(err)
	}
	code, reached = r.call("GET", "/v1/models", from, host, func(req *http.Request) {
		tunnel(req)
		req.Header.Set("Authorization", "Bearer "+secrets[0])
	})
	r.check("through the tunnel, not shared", code, reached, reachWant{403, false})

	t.Setenv("OWL_TRUST_PROXY", "1")
	code, reached = r.call("GET", "/v1/models", from, host, tunnel)
	r.check("through a trusted proxy, no key", code, reached, reachWant{200, true})
}

// This computer calling one of its own addresses is "own", not local: mTLS
// exempts it (A5, kept as it is), and a key still gates it as another
// machine's while the address is on the network.
func TestReachOwnAddressIdentity(t *testing.T) {
	r := newReachIdentity(t)
	t.Setenv("OWL_ADDR", "192.168.1.5:3425")
	_, secrets := newCaller(t, "Laptop")
	const own, host = "192.168.1.5:5000", "192.168.1.5:3425"

	code, reached := r.call("GET", "/v1/models", own, host, func(req *http.Request) {
		*req = *withAddress(req, own, "192.168.1.5:3425")
		req.Header.Set("Authorization", "Bearer "+secrets[0])
	})
	r.check("models on its own address, with the key", code, reached, reachWant{200, true})
	code, reached = r.call("GET", "/v1/models", own, host, func(req *http.Request) {
		*req = *withAddress(req, own, "192.168.1.5:3425")
	})
	r.check("models on its own address, no key", code, reached, reachWant{401, false})
	code, reached = r.call("GET", "/v1/owl/trace", own, host, func(req *http.Request) {
		*req = *withAddress(req, own, "192.168.1.5:3425")
		req.Header.Set("Authorization", "Bearer "+secrets[0])
	})
	r.check("the trace on its own address, with the key", code, reached, reachWant{403, true})

	// mTLS asks other computers for a certificate and not this one calling
	// its own address (A5).
	shared := settings.Load()
	shared.MTLS = true
	if err := settings.Save(shared); err != nil {
		t.Fatal(err)
	}
	ownReq := httptest.NewRequest("GET", "http://"+host+"/v1/models", nil)
	ownReq = withAddress(ownReq, own, "192.168.1.5:3425")
	if why := NeedsClientCert(ownReq); why != "" {
		t.Errorf("this address's own call: needs a certificate (%s)", why)
	}
	other := withAddress(httptest.NewRequest("GET", "http://"+host+"/v1/models", nil), "192.168.1.9:5000", "192.168.1.5:3425")
	if Why := NeedsClientCert(other); Why == "" {
		t.Error("another machine over plain HTTP: needs no certificate")
	}
}

// An escaped or unclean spelling of a path is not a remote-no-key entry:
// it is refused as a request without a key, as it was before the
// predicates were narrowed. A clean path is the declaration's.
func TestReachUncleanPathIdentity(t *testing.T) {
	r := newReachIdentity(t)
	newCaller(t, "Laptop") // shares the gateway
	const from, host = "192.168.1.9:5000", "192.168.1.5:3425"
	for _, c := range []struct {
		path string
		want reachWant
	}{
		{"/%6de", reachWant{401, false}},              // this computer's key page, escaped
		{"//me", reachWant{401, false}},               // the same, unclean
		{"/me/.", reachWant{401, false}},              // the same
		{ChatPagePath + "//x", reachWant{401, false}}, // between the page's segments
		{ChatPagePath + "/./x", reachWant{401, false}},
	} {
		code, reached := r.call("GET", c.path, from, host, nil)
		r.check(c.path, code, reached, c.want)
	}
}
