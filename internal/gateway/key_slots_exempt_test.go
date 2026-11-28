package gateway

import (
	"net/http"
	"testing"
)

// A count_tokens is let past a key's slot only on the routes that count
// tokens: a path under a subtree route that merely ends that way (native's
// /v1/owl/native/<provider>/<path>, the Codex backend's) reaches its vendor
// and takes the slot like any other request to it.
func TestSlotExemptIsKeyedByTheRoute(t *testing.T) {
	mux := New().routes()
	for _, c := range []struct {
		method, path string
		exempt       bool
	}{
		{"GET", "/v1/models", true},
		{"OPTIONS", "/v1/owl/omarchy", true},
		{"POST", "/v1/messages/count_tokens", true},
		{"POST", "/v1beta/models/plan/m1:countTokens", true},
		{"POST", "/v1beta/models/plan/m1:generateContent", false},
		{"POST", "/v1/owl/native/plan/x:countTokens", false},
		{"POST", "/backend-api/codex/x/count_tokens", false},
	} {
		r, err := http.NewRequest(c.method, "http://owl.test"+c.path, nil)
		if err != nil {
			t.Fatal(err)
		}
		if got := slotExempt(mux, r); got != c.exempt {
			t.Errorf("slotExempt(%s %s) = %v, want %v", c.method, c.path, got, c.exempt)
		}
	}
}
