package provider

import (
	"context"
	"strings"
	"testing"
)

// Moving Antigravity accounts onto agy-cli is disabled because proxying
// Antigravity subscriptions violates Google Antigravity's Terms of Service.
func TestAgyMoveDisabled(t *testing.T) {
	signIn(t)
	writePluginAuth(t, map[string]any{
		"antigravity": map[string]any{"type": "oauth", "refresh": "1//a|proj-a", "access": "ya29.a", "expires": 1, "accountId": "a@x.com"},
	})
	if got := AgyMoveUsers(); len(got) != 0 {
		t.Fatalf("AgyMoveUsers() = %v, want empty", got)
	}
	if _, err := MoveToAgy(context.Background()); err == nil || !strings.Contains(err.Error(), "Terms of Service") {
		t.Fatalf("MoveToAgy() = %v, want ToS refusal", err)
	}
}
