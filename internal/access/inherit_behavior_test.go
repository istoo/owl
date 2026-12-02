package access

import (
	"errors"
	"slices"
	"testing"
	"time"
)

// issuedUnder stores parent and child with child issued under parent and
// returns the Identity Check builds for the child. The store is written
// directly so a field can be set that Update and IssueKey don't let a
// person set on an issued key (Browser, Quotas, Redact, a limit, a
// concurrency); identityOf is the code under test either way.
func issuedUnder(t *testing.T, parent, child Key) Identity {
	t.Helper()
	parent.ID, child.ID = "parent", "child"
	parent.Secret, child.Secret = Prefix+"parent", Prefix+"child"
	child.Issuer = parent.ID
	if err := save([]Key{parent, child}); err != nil {
		t.Fatal(err)
	}
	who, err := Check(child.Secret)
	if err != nil {
		t.Fatalf("the issued key was refused: %v", err)
	}
	return who
}

// refusedUnder stores the pair and returns Check's error for the child: it
// is how a narrowing that leaves the child nothing is told.
func refusedUnder(t *testing.T, parent, child Key) error {
	t.Helper()
	parent.ID, child.ID = "parent", "child"
	parent.Secret, child.Secret = Prefix+"parent", Prefix+"child"
	child.Issuer = parent.ID
	if err := save([]Key{parent, child}); err != nil {
		t.Fatal(err)
	}
	_, err := Check(child.Secret)
	return err
}

// A field of the issuer that identityOf folds into the child, or reads
// through Identity.Issuer, holds the child to it: with a constraint on
// the issuer and none on the child, the child's ability is the issuer's.
// Each field has its own case; the break check in the commit body takes
// that field's fold away and watches it go red.
func TestIssuerFieldsHoldAnIssuedKey(t *testing.T) {
	clockAt(t, time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC))

	t.Run("models-inherited", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		who := issuedUnder(t, Key{Models: []string{"openai/*"}}, Key{})
		if !slices.Equal(who.Models, []string{"openai/*"}) {
			t.Fatalf("the child's models are %v, want the issuer's openai/*", who.Models)
		}
		if !who.Allows("openai/gpt-5") || who.Allows("anthropic/claude-opus-4") {
			t.Fatalf("a child with no list of its own: openai/gpt-5 %v, anthropic/claude-opus-4 %v",
				who.Allows("openai/gpt-5"), who.Allows("anthropic/claude-opus-4"))
		}
	})
	t.Run("models-child-cannot-widen", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		// narrowed after the issue, as Update writes a key's list again
		who := issuedUnder(t, Key{Models: []string{"openai/gpt-5"}}, Key{Models: []string{"openai/*"}})
		if !who.Allows("openai/gpt-5") || who.Allows("openai/o3") {
			t.Fatalf("a widened child: gpt-5 %v, o3 %v", who.Allows("openai/gpt-5"), who.Allows("openai/o3"))
		}
	})
	t.Run("models-glob-keeps-the-narrower", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		who := issuedUnder(t, Key{Models: []string{"openai/*"}}, Key{Models: []string{"openai/gpt-*"}})
		if !who.Allows("openai/gpt-5") || who.Allows("openai/o3") {
			t.Fatalf("a child glob under the issuer's glob: gpt-5 %v, o3 %v",
				who.Allows("openai/gpt-5"), who.Allows("openai/o3"))
		}
	})
	t.Run("models-pattern", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		const held = "re:^openai/[^-]*$"
		who := issuedUnder(t, Key{Models: []string{held}}, Key{})
		if !who.Allows("openai/sonnet") || who.Allows("openai/gpt-4o") || who.Allows("anthropic/claude-opus-4") {
			t.Fatalf("a child under %s: sonnet %v, gpt-4o %v, anthropic %v", held,
				who.Allows("openai/sonnet"), who.Allows("openai/gpt-4o"), who.Allows("anthropic/claude-opus-4"))
		}
		// a glob is never taken as covered by a pattern that would let it
		// through by its own text (the containment rule in issue.go)
		err := refusedUnder(t, Key{Models: []string{held}}, Key{Models: []string{"openai/*"}})
		var refused *Refused
		if !errors.As(err, &refused) {
			t.Fatalf("a child glob openai/* under %s was not refused: %v", held, err)
		}
	})
	t.Run("models-group", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		who := issuedUnder(t, Key{Models: []string{"group/team"}}, Key{})
		if !who.Allows("group/team") || who.Allows("group/other") {
			t.Fatalf("a child under group/team: team %v, other %v",
				who.Allows("group/team"), who.Allows("group/other"))
		}
		err := refusedUnder(t, Key{Models: []string{"group/team"}}, Key{Models: []string{"group/other"}})
		var refused *Refused
		if !errors.As(err, &refused) {
			t.Fatalf("a child naming another group was not refused: %v", err)
		}
	})
	t.Run("accounts-inherited", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		who := issuedUnder(t, Key{Accounts: []string{"relay/k1"}}, Key{})
		if !who.AllowsAccount("relay", "k1") || who.AllowsAccount("relay", "k2") || !who.AllowsAccount("codex", "any") {
			t.Fatalf("a child with no accounts of its own: %v", who.Accounts)
		}
	})
	t.Run("accounts-kept-out", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		who := issuedUnder(t, Key{Accounts: []string{"relay/!k2"}}, Key{})
		if !who.AllowsAccount("relay", "k1") || who.AllowsAccount("relay", "k2") || !who.AllowsAccount("relay", "k3") {
			t.Fatalf("a child under an account kept out: %v", who.Accounts)
		}
	})
	t.Run("accounts-group", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		if err := saveGroups([]AccountGroup{{ID: "g1", Name: "Work", Accounts: []string{"relay/k1"}}}); err != nil {
			t.Fatal(err)
		}
		who := issuedUnder(t, Key{Accounts: []string{"@g1"}}, Key{})
		if !who.AllowsAccount("relay", "k1") || who.AllowsAccount("relay", "k2") {
			t.Fatalf("a child under group g1: %v", who.Accounts)
		}
	})
	t.Run("accounts-child-is-narrowed", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		// the child names one the issuer has and one it doesn't: only the
		// shared one is left
		who := issuedUnder(t, Key{Accounts: []string{"relay/k1"}}, Key{Accounts: []string{"relay/k1", "relay/k2"}})
		if !who.AllowsAccount("relay", "k1") || who.AllowsAccount("relay", "k2") {
			t.Fatalf("a widened child: %v", who.Accounts)
		}
		// a child naming only an account the issuer doesn't have keeps
		// neither it nor the issuer's
		who = issuedUnder(t, Key{Accounts: []string{"relay/k1"}}, Key{Accounts: []string{"relay/k2"}})
		if who.AllowsAccount("relay", "k1") || who.AllowsAccount("relay", "k2") {
			t.Fatalf("a child naming only another account: %v", who.Accounts)
		}
	})
	t.Run("read-only", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		if who := issuedUnder(t, Key{ReadOnly: true}, Key{}); !who.ReadOnly {
			t.Fatal("a read-only issuer's issued key may write")
		}
	})
	t.Run("browser", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		if who := issuedUnder(t, Key{Browser: true}, Key{}); !who.Browser {
			t.Fatal("the Owl Browser key's issued key may do more than connect the extension")
		}
	})
	t.Run("quotas", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		if who := issuedUnder(t, Key{Quotas: false}, Key{Quotas: true}); who.Quotas {
			t.Fatal("a child was told quotas its issuer hides")
		}
	})
	t.Run("redact", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		if who := issuedUnder(t, Key{Redact: RedactOn}, Key{Redact: RedactOff}); who.Redact != RedactOn {
			t.Fatalf("the issuer's masking was dropped: %q", who.Redact)
		}
	})
	t.Run("expires", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		now := Now()
		parent := Key{Expires: now.Add(30 * time.Minute)}
		child := Key{Expires: now.Add(2 * time.Hour)}
		who := issuedUnder(t, parent, child)
		if !who.Expires.Equal(parent.Expires) {
			t.Fatalf("the child expires at %s, not its issuer's %s", who.Expires, parent.Expires)
		}
		// and one with no expiry of its own takes the issuer's
		if who := issuedUnder(t, parent, Key{}); !who.Expires.Equal(parent.Expires) {
			t.Fatalf("a child with no expiry: %s, want %s", who.Expires, parent.Expires)
		}
	})
	t.Run("mcp", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		who := issuedUnder(t, Key{MCP: []string{"github/search_code"}}, Key{})
		if !who.MCPHeld() || !who.MCPAllows("github", "search_code") ||
			who.MCPAllows("github", "create_issue") || who.MCPAllows("fs", "read") {
			t.Fatalf("a child with no MCP list of its own: %v", who.MCP)
		}
	})
	t.Run("limit", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		parent := Key{Limit: &Limit{Period: "day", Tokens: 100}}
		who := issuedUnder(t, parent, Key{})
		if !who.Limited() {
			t.Fatal("a child with no limit of its own is not held to its issuer's")
		}
		if len(who.Limits()) != 0 || who.Issuer == nil || len(who.Issuer.Limits()) != 1 {
			t.Fatalf("limits: child %d, issuer %v", len(who.Limits()), who.Issuer)
		}
	})
	t.Run("max-concurrency", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		who := issuedUnder(t, Key{MaxConcurrency: 3}, Key{})
		if who.MaxConcurrency != 0 || who.Issuer == nil || who.Issuer.MaxConcurrency != 3 {
			t.Fatalf("a child with no cap of its own: own %d, issuer %+v", who.MaxConcurrency, who.Issuer)
		}
	})
}
