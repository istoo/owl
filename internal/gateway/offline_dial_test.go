package gateway

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/istoo/owl/internal/netproxy"
)

// The gateway's own client is built from a fresh http.Transport behind
// netproxy.Dispatch, not from http.DefaultTransport, so testenv.Offline
// could not reach it (#57: #56's /backend-api/codex/x row went to
// chatgpt.com on CI). Every dispatched transport asks the dial guard
// before its connection is made: a direct request to an address that
// isn't this computer is refused by testenv.Offline's own words, before
// any dial, and never answers.
func TestUpstreamTransportAsksTheOfflineGuardBeforeDialling(t *testing.T) {
	s := New()
	// if the guard is not asked, the request would try to connect for
	// this long rather than fail at once
	s.client.Timeout = 5 * time.Second
	ctx := netproxy.With(context.Background(), "direct")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://192.0.2.1/backend-api/codex/x", nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.client.Do(req)
	if err == nil {
		t.Fatal("192.0.2.1 answered: the gateway's transport left this computer")
	}
	if !strings.Contains(err.Error(), "tests stay off the network") {
		t.Fatalf("error %q is not testenv.Offline's refusal: the dial was not guarded", err)
	}
}
