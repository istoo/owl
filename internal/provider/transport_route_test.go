package provider

import (
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/istoo/owl/internal/probelog"
)

// testRoute is http.DefaultClient's transport for this package's tests.
// It is installed once, in TestMain, before any test or goroutine starts,
// the way netproxy.Install does in a running owl. A test points it at a
// fake with routeTo, atomically: a test that replaced http.DefaultClient's
// transport while a plugin host's background refresh asked catalog for
// models raced that read (provider -race, 2026-11-29).
var testRoute = &routeTransport{}

type routeTransport struct {
	next atomic.Pointer[route]
}

type route struct{ rt http.RoundTripper }

// RoundTrip sends req through what routeTo selected, else the plain
// default transport, wrapped so probelog writes down owl's own requests
// (probeRows reads what it wrote).
func (t *routeTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	base := http.RoundTripper(http.DefaultTransport)
	if r := t.next.Load(); r != nil {
		base = r.rt
	}
	return probelog.Transport(base).RoundTrip(req)
}

// routeTo makes owl's own requests meet rt for this test, and returns a
// function that puts the previous route back (the test's cleanup calls it
// too, so a test that restores mid-way may call it and not).
func routeTo(t *testing.T, rt http.RoundTripper) func() {
	t.Helper()
	old := testRoute.next.Load()
	testRoute.next.Store(&route{rt: rt})
	restore := func() { testRoute.next.Store(old) }
	t.Cleanup(restore)
	return restore
}
