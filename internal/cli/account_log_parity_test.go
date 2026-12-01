package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/istoo/owl/internal/provider"
)

// `owl accounts alias` still names an account whole: masking is for
// app.log, and the command tells the user their own email as it is
// (#P47).
func TestAccountsAliasShowsTheWholeAccount(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude"))
	t.Setenv("COPILOT_HOME", filepath.Join(home, ".copilot"))
	logins := filepath.Join(filepath.Dir(provider.Path()), "logins.json")
	if err := os.MkdirAll(filepath.Dir(logins), 0o700); err != nil {
		t.Fatal(err)
	}
	const email = "mona@b.ghe.com"
	if err := os.WriteFile(logins, []byte(`[
  {"agent": "copilot", "user": "`+email+`", "seen": "2026-10-05T10:00:00Z", "on": true, "auth": {"host": "b.ghe.com", "oauth_token": "gho_b"}}
]`), 0o600); err != nil {
		t.Fatal(err)
	}
	provider.ForgetAccounts()
	t.Cleanup(provider.ForgetAccounts)
	out, err := said(t, func() error { return accountsCmd([]string{"accounts", "alias", "copilot", email, "Work"}) })
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, email) {
		t.Fatalf("the CLI named the account %q, want it whole", out)
	}
}
