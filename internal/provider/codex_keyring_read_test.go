package provider

// P60: in Codex's keyring mode the sign-in is the keychain item, and
// auth.json beside it is not the one Codex goes by. Code that read
// auth.json directly missed a keyring sign-in, and read a stale file
// when the item couldn't be read. These go through readCodexLogin.

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCodexKeyringWithoutAuthFileIsTheSignIn(t *testing.T) {
	home := signIn(t)
	codexInKeychain(t, home, "keyring")
	dir := filepath.Join(home, ".codex")
	if _, err := os.Stat(filepath.Join(dir, "auth.json")); !os.IsNotExist(err) {
		t.Fatalf("auth.json is still there: %v", err)
	}
	if got := CodexSignedInAccount(); got != "acct-1" {
		t.Fatalf("CodexSignedInAccount = %q, want acct-1", got)
	}
	found := false
	for _, id := range currentSessionIdentities(dir) {
		if id.Agent == "codex" && id.AccountID == "acct-1" {
			found = true
		}
	}
	if !found {
		t.Fatalf("the keyring sign-in is not among the identities: %+v", currentSessionIdentities(dir))
	}
	auths := codexProjectAuths()
	if len(auths) == 0 || !bytes.Contains(auths[0], []byte("acct-1")) {
		t.Fatalf("the keyring sign-in is not among the project auths: %q", auths)
	}
}

// TestCodexKeyringUnreadLeavesStaleAuthFileAlone: with the item refused,
// auth.json beside it is not Codex's sign-in, so its account is not
// reported as the one in use.
func TestCodexKeyringUnreadLeavesStaleAuthFileAlone(t *testing.T) {
	home := signIn(t)
	k, _ := codexInKeychain(t, home, "keyring")
	k.findErr = errKeychainDenied
	resetCodexKeychain()
	writeFile(t, filepath.Join(home, ".codex", "auth.json"), map[string]any{
		"auth_mode": "chatgpt",
		"tokens": map[string]any{
			"id_token": fakeJWT(map[string]any{
				"email":                       "stale@example.com",
				"https://api.openai.com/auth": map[string]any{"chatgpt_plan_type": "plus", "chatgpt_account_id": "stale-1"},
			}),
			"access_token":  fakeJWT(map[string]any{"exp": float64(time.Now().Add(time.Hour).Unix())}),
			"refresh_token": "r", "account_id": "stale-1",
		},
	})
	if got := CodexSignedInAccount(); got != "" {
		t.Fatalf("a refused keyring read named auth.json's account: %q", got)
	}
	for _, id := range currentSessionIdentities(filepath.Join(home, ".codex")) {
		if id.AccountID == "stale-1" {
			t.Fatalf("a refused keyring read used the stale auth.json: %+v", id)
		}
	}
	for _, b := range codexProjectAuths() {
		if bytes.Contains(b, []byte("stale-1")) {
			t.Fatalf("a refused keyring read shared projects with the stale auth.json: %s", b)
		}
	}
}
