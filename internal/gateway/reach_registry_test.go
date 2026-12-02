package gateway

import (
	"net/http/httptest"
	"testing"
)

// reachRegistry is the route declarations lanGuard reads, and Front serves
// through lanGuard: it must be one matcher, built from routeReach, and say
// for every request what the routes() mux says. Without this the guard and
// the router could drift into two tables while each test stayed green.
func TestReachRegistryIsTheDeclarations(t *testing.T) {
	fresh(t)
	t.Setenv("OWL_ADDR", "")
	if reachRegistry() != reachRegistry() {
		t.Fatal("lanGuard's registry is built more than once")
	}
	reg, routes := reachRegistry(), New().routes()

	if len(reg.patterns) != len(routes.patterns) {
		t.Fatalf("the registry names %d routes, routes() %d", len(reg.patterns), len(routes.patterns))
	}
	for _, p := range routes.patterns {
		if got, want := reg.access[p].reach, routes.access[p].reach; got != want {
			t.Errorf("%s: the registry says %v, routes() %v", p, got, want)
		}
		if _, ok := routeReach[p]; !ok {
			t.Errorf("%s: registered but not in routeReach", p)
		}
	}
	for p := range routeReach {
		if _, ok := routes.access[p]; !ok {
			t.Errorf("%s: routeReach names it, routes() doesn't register it", p)
		}
	}

	// and the same request matches the same pattern in both
	for _, pattern := range routes.patterns {
		for _, req := range requestsFor(pattern) {
			r := httptest.NewRequest(req[0], "http://127.0.0.1:3425"+req[1], nil)
			_, got := reg.Handler(r)
			_, want := routes.Handler(r)
			if got != want {
				t.Errorf("%s %s: the registry routes to %q, routes() to %q", req[0], req[1], got, want)
			}
		}
	}
}

// Every route that declares reachRemoteNoKey has exactly one entry in
// remoteNoKeyJudge, and only such routes have one: the declaration alone
// opens a route only where the table says it needs nothing more.
func TestRemoteNoKeyJudges(t *testing.T) {
	declared := map[string]bool{}
	for p, reach := range routeReach {
		if reach == reachRemoteNoKey {
			declared[p] = true
		}
	}
	for p := range declared {
		if _, ok := remoteNoKeyJudge[p]; !ok {
			t.Errorf("%s declares reachRemoteNoKey but has no judge", p)
		}
	}
	for p := range remoteNoKeyJudge {
		if !declared[p] {
			t.Errorf("%s has a judge but doesn't declare reachRemoteNoKey", p)
		}
	}
}
