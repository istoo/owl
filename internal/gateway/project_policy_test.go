package gateway

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/istoo/owl/internal/access"
	"github.com/istoo/owl/internal/provider"
	"github.com/istoo/owl/internal/settings"
)

func TestGatewayAppliesProjectPolicyForLocalRequestsOnly(t *testing.T) {
	dir := t.TempDir()
	if err := settings.Save(settings.Settings{
		SessionCostCap: 10.0,
		ProjectPolicies: []settings.ProjectPolicy{
			{Dir: dir, Model: "group/work-safe", SessionCostCap: 1.5, Redact: "on"},
		},
	}); err != nil {
		t.Fatal(err)
	}

	body := []byte(`{"model":"claude-opus-4-6","messages":[{"role":"user","content":"hi"}]}`)
	req := httptest.NewRequest(http.MethodPost, "/v1/messages", bytes.NewReader(body))
	req.RemoteAddr = "127.0.0.1:54321"
	req.Header.Set(ProjectHeader, dir)

	r2, b2, capUSD := applyProjectPolicy(req, provider.Anthropic, body)
	if got := modelOf(b2); got != "group/work-safe" {
		t.Fatalf("rewritten model = %q, want group/work-safe", got)
	}
	if capUSD != 1.5 {
		t.Fatalf("capUSD = %v, want 1.5", capUSD)
	}
	if !redactionWantedFor(r2.Context()) {
		t.Fatal("expected project policy to force redaction on")
	}

	// Remote requests must never read local project policies.
	remoteReq := httptest.NewRequest(http.MethodPost, "/v1/messages", bytes.NewReader(body))
	remoteReq.RemoteAddr = "192.168.1.50:54321"
	remoteReq.Header.Set(ProjectHeader, dir)
	_, bRemote, capRemote := applyProjectPolicy(remoteReq, provider.Anthropic, body)
	if got := modelOf(bRemote); got != "claude-opus-4-6" {
		t.Fatalf("remote model rewritten to %q, want untouched", got)
	}
	if capRemote != 10.0 {
		t.Fatalf("remote capUSD = %v, want global 10.0", capRemote)
	}
}

func TestProjectPolicyOffCannotBypassKeyForcedRedaction(t *testing.T) {
	dir := t.TempDir()
	if err := settings.Save(settings.Settings{
		ProjectPolicies: []settings.ProjectPolicy{
			{Dir: dir, Redact: "off"},
		},
	}); err != nil {
		t.Fatal(err)
	}

	body := []byte(`{"model":"claude-opus-4-6","messages":[{"role":"user","content":"secret"}]}`)
	req := httptest.NewRequest(http.MethodPost, "/v1/messages", bytes.NewReader(body))
	req.RemoteAddr = "127.0.0.1:54321"
	req.Header.Set(ProjectHeader, dir)
	req = req.WithContext(access.WithIdentity(req.Context(), access.Identity{
		KeyID:  "k-redact",
		Redact: access.RedactOn,
	}))

	r2, _, _ := applyProjectPolicy(req, provider.Anthropic, body)
	if !redactionWantedFor(r2.Context()) {
		t.Fatal("project policy redact=off bypassed gateway key RedactOn")
	}
}
