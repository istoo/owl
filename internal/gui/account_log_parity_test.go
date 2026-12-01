package gui

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/istoo/owl/internal/provider"
)

// What the Providers page reads still names an account whole: masking is
// for app.log, and /api/providers hands the user their own email as it
// is (#P47). The builder here is the one the route marshals.
func TestProviderListShowsTheWholeAccount(t *testing.T) {
	sandboxHome(t)
	const email = "alice+work@Example.com"
	p := provider.Provider{ID: "claude", Name: "Claude", Account: &provider.Account{Agent: "claude", User: email}}
	out := providerInfoWith(p, provider.Listing{}, nil, nil)
	if out.Account == nil || out.Account.User != email {
		t.Fatalf("providers list shows account %+v, want %q", out.Account, email)
	}
	b, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), email) {
		t.Fatalf("/api/providers' provider carries no whole account: %.400s", b)
	}
}
