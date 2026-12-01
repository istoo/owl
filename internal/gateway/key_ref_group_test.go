package gateway

import (
	"encoding/base64"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/istoo/owl/internal/access"
	"github.com/istoo/owl/internal/provider"
)

// A routing group a Codex side call's session followed, or a web search
// named, was judged as provider.Resolve read it — its first member's
// model — not as the group the request named. A key that named only the
// group was refused (a false refusal, the side call or search stayed
// where it was), and one that named only the first member used a group
// it wasn't given. keyRefuses judges the group.

func TestServedSessionFollowsAKeyHeldGroup(t *testing.T) {
	fresh(t)
	if err := provider.Save(provider.Provider{ID: "fake", Name: "Fake", Key: "k", Models: []string{"m2"},
		Responses: "http://127.0.0.1:9/v1"}); err != nil {
		t.Fatal(err)
	}
	if err := provider.SaveGroup(provider.Group{ID: "workers", Name: "Workers", Members: []string{"fake/m2"}, Routing: provider.Ordered}); err != nil {
		t.Fatal(err)
	}
	keys, _ := newCaller(t, "Held")
	call := func(models ...string) string {
		if _, err := access.Update("models-key", access.Change{Key: keys[0].ID, Models: models}); err != nil {
			t.Fatal(err)
		}
		who := access.Identity{KeyID: keys[0].ID, KeyName: "Held", Models: models}
		r := httptest.NewRequest("POST", "/x", nil)
		r = r.WithContext(access.WithIdentity(r.Context(), who))
		return New().servedSession(r, "group/workers")
	}
	// a key that names the group follows the session onto it
	t.Run("group named", func(t *testing.T) {
		if got := call("group/workers"); got != "group/workers" {
			t.Fatalf("a key held to %q was not followed onto it: got %q", "group/workers", got)
		}
	})
	// one that names only its first member doesn't use the group
	t.Run("first member only", func(t *testing.T) {
		if got := call("fake/m2"); got != "" {
			t.Fatalf("a key held to %q used group/workers, which it wasn't given: got %q", "fake/m2", got)
		}
	})
}

func TestChatGPTSearchersJudgesTheGroupNamed(t *testing.T) {
	fresh(t)
	signInCodex(t)
	if err := provider.SaveGroup(provider.Group{ID: "workers", Name: "Workers", Members: []string{"codex/gpt-5.5"}, Routing: provider.Ordered}); err != nil {
		t.Fatal(err)
	}
	keys, _ := newCaller(t, "Held")
	call := func(models ...string) []provider.Provider {
		if _, err := access.Update("models-key", access.Change{Key: keys[0].ID, Models: models}); err != nil {
			t.Fatal(err)
		}
		who := access.Identity{KeyID: keys[0].ID, KeyName: "Held", Models: models}
		r := httptest.NewRequest("POST", "/x", nil)
		r = r.WithContext(access.WithIdentity(r.Context(), who))
		ons, _ := chatGPTSearchers(r, "group/workers")
		return ons
	}
	// a key that names the group searches on it
	t.Run("group named", func(t *testing.T) {
		if ons := call("group/workers"); len(ons) == 0 {
			t.Fatalf("a key held to %q was not served the group's web search", "group/workers")
		}
	})
	// one that names only its first member doesn't use the group
	t.Run("first member only", func(t *testing.T) {
		if ons := call("codex/gpt-5.5"); len(ons) != 0 {
			t.Fatalf("a key held to %q searched on group/workers, which it wasn't given", "codex/gpt-5.5")
		}
	})
}

// signInCodex gives the test a signed-in Codex account whose cache lists
// gpt-5.5, as provider's own account tests do; nothing is sent anywhere.
func signInCodex(t *testing.T) {
	t.Helper()
	home := os.Getenv("HOME")
	jwt := func(claims map[string]any) string {
		b, _ := json.Marshal(claims)
		return "h." + base64.RawURLEncoding.EncodeToString(b) + ".sig"
	}
	writeTestFile(t, filepath.Join(home, ".codex", "auth.json"), map[string]any{
		"auth_mode": "chatgpt",
		"tokens": map[string]any{
			"id_token": jwt(map[string]any{"email": "me@example.com", "https://api.openai.com/auth": map[string]any{
				"chatgpt_plan_type": "pro", "chatgpt_account_id": "acct-1"}}),
			"access_token":  jwt(map[string]any{"exp": float64(time.Now().Add(time.Hour).Unix())}),
			"refresh_token": "r", "account_id": "acct-1",
		},
	})
	writeTestFile(t, filepath.Join(home, ".codex", "models_cache.json"), map[string]any{
		"models": []any{map[string]any{"slug": "gpt-5.5", "display_name": "GPT-5.5", "visibility": "list", "priority": 1}},
	})
	if p, model, ok := provider.Resolve("codex/gpt-5.5"); !ok || p.Account == nil || p.Account.Agent != "codex" {
		t.Fatalf("the fake Codex sign-in didn't resolve: %+v %q %v", p, model, ok)
	}
}

func writeTestFile(t *testing.T, path string, v any) {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
}
