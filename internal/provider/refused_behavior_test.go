package provider

// The three marks a savedLogin's Refused field can hold, and the rules
// that read each, as they are before and after they move behind one
// entry (refused.go, batch 62). The table records what the existing
// judgment functions answer for each mark, so the move can be checked
// against it.

import (
	"encoding/json"
	"slices"
	"testing"
)

// refusedTestClaudeAuth is a Claude sign-in owl can parse, and its
// credential version.
func refusedTestClaudeAuth(t *testing.T) (json.RawMessage, string) {
	t.Helper()
	b, err := json.Marshal(map[string]any{"claudeAiOauth": map[string]any{
		"accessToken": "access", "refreshToken": "refresh",
	}})
	if err != nil {
		t.Fatal(err)
	}
	c, ok := parseClaudeCredentials(b)
	if !ok {
		t.Fatal("the test's Claude sign-in doesn't parse")
	}
	return b, c.version()
}

func TestRefusedMarksReadAsTheirOwnKind(t *testing.T) {
	claudeAuth, claudeVersion := refusedTestClaudeAuth(t)
	codexAuth := json.RawMessage(`{"tokens":{"access_token":"a","refresh_token":"r"}}`)

	cases := []struct {
		name string
		l    savedLogin
		// claudeOut is what claudeSignedOut says of a Claude account; it
		// is checked only for one.
		claudeOut string
		// copilotToken and copilotOut are what copilotLapsedOn says of the
		// token named.
		copilotToken string
		copilotOut   bool
		// revokedOut is what revokedLapse says of the record.
		revokedOut string
		// mergeKeeps says upsertLogin carries the mark onto a new record
		// of the same account signed in with the same credential.
		mergeKeeps bool
	}{
		{
			name:         "Claude refused its credential",
			l:            savedLogin{Agent: "claude", User: "a@example.com", Auth: claudeAuth, Lapsed: claudeAuthLapse, Refused: claudeVersion},
			claudeOut:    claudeAuthLapse,
			copilotToken: "gho_x",
			copilotOut:   false,
			revokedOut:   "",
			mergeKeeps:   true,
		},
		{
			name:         "Copilot refused the token",
			l:            savedLogin{Agent: "copilot", User: "hubot", Lapsed: copilotLapsedText, Refused: copilotTokenMark("gho_x")},
			copilotToken: "gho_x",
			copilotOut:   true,
			revokedOut:   "",
			mergeKeeps:   false,
		},
		{
			name:       "revoked sign-in",
			l:          savedLogin{Agent: "codex", User: "c@example.com", Auth: codexAuth, Lapsed: revokedText("c@example.com"), Refused: revokedPrefix + "mark"},
			revokedOut: revokedText("c@example.com"),
			mergeKeeps: true,
		},
		{
			name:       "no mark",
			l:          savedLogin{Agent: "claude", User: "n@example.com", Auth: claudeAuth},
			claudeOut:  "",
			revokedOut: "",
		},
		{
			name:       "lapsed with no mark (a logged-out Claude account)",
			l:          savedLogin{Agent: "claude", User: "o@example.com", Auth: claudeAuth, Lapsed: claudeLogoutLapse},
			claudeOut:  claudeLogoutLapse,
			revokedOut: "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.l.Agent == "claude" {
				if got := claudeSignedOut(tc.l); got != tc.claudeOut {
					t.Errorf("claudeSignedOut = %q, want %q", got, tc.claudeOut)
				}
			}
			if got := copilotLapsedOn(tc.l, tc.copilotToken); got != tc.copilotOut {
				t.Errorf("copilotLapsedOn(%q) = %v, want %v", tc.copilotToken, got, tc.copilotOut)
			}
			if got := revokedLapse(tc.l); got != tc.revokedOut {
				t.Errorf("revokedLapse = %q, want %q", got, tc.revokedOut)
			}

			// The merge: a new record of the same account, signed in with
			// the same credential, starts with no lapse of its own.
			fresh := tc.l
			fresh.Lapsed, fresh.Refused = "", ""
			got := upsertLogin([]savedLogin{tc.l}, fresh)[0]
			kept := tc.l.Refused != "" || tc.l.Lapsed != ""
			kept = kept && got.Lapsed == tc.l.Lapsed && got.Refused == tc.l.Refused
			if kept != tc.mergeKeeps {
				t.Errorf("upsertLogin kept the mark: %v, want %v (got lapsed %q refused %q)", kept, tc.mergeKeeps, got.Lapsed, got.Refused)
			}
		})
	}
}

// TestRefusedEncodingIsUnchanged: each setter writes the bytes the call
// site wrote before the entry, so logins.json is the same to an owl of
// either version.
func TestRefusedEncodingIsUnchanged(t *testing.T) {
	_, claudeVersion := refusedTestClaudeAuth(t)
	mark := copilotTokenMark("gho_x")
	other := copilotTokenMark("gho_y")

	l := savedLogin{Agent: "claude"}
	setClaudeRefused(&l, claudeVersion)
	if l.Refused != claudeVersion {
		t.Errorf("a Claude mark written %q, want %q", l.Refused, claudeVersion)
	}
	if v, ok := claudeRefusedOf(l); !ok || v != claudeVersion {
		t.Errorf("a Claude mark read back %q, %v", v, ok)
	}

	l = savedLogin{Agent: "copilot"}
	setCopilotRefused(&l, []string{mark, "", other})
	if want := mark + "," + other; l.Refused != want {
		t.Errorf("Copilot marks written %q, want %q", l.Refused, want)
	}
	if got := copilotRefusedOf(savedLogin{Agent: "copilot", Refused: l.Refused}); !slices.Equal(got, []string{mark, other}) {
		t.Errorf("Copilot marks read back %q", got)
	}

	l = savedLogin{Agent: "codex"}
	setRevokedRefused(&l, "mark")
	if want := revokedPrefix + "mark"; l.Refused != want {
		t.Errorf("a revoked mark written %q, want %q", l.Refused, want)
	}
	if m, ok := revokedRefusedOf(l); !ok || m != "mark" {
		t.Errorf("a revoked mark read back %q, %v", m, ok)
	}

	clearRefused(&l)
	if l.Refused != "" || refusedAny(l) {
		t.Errorf("cleared, the field is %q", l.Refused)
	}
}

// TestRefusedKindsDoNotCrossRead: the kind comes from the account's agent,
// not from what the string looks like, so a Claude version that began
// "revoked:" or held a comma is not taken for a revoked mark or a list of
// Copilot's, and neither is a revoked mark taken for Copilot's.
func TestRefusedKindsDoNotCrossRead(t *testing.T) {
	claudeAuth, _ := refusedTestClaudeAuth(t)
	cases := []struct {
		name    string
		l       savedLogin
		claude  bool
		copilot bool
		revoked bool
	}{
		{
			name:   "a Claude version spelled as a revoked mark",
			l:      savedLogin{Agent: "claude", Auth: claudeAuth, Lapsed: claudeAuthLapse, Refused: revokedPrefix + "mark"},
			claude: true,
		},
		{
			name:   "a Claude version holding a comma",
			l:      savedLogin{Agent: "claude", Auth: claudeAuth, Lapsed: claudeAuthLapse, Refused: "a,b"},
			claude: true,
		},
		{
			name:    "a Copilot mark spelled as a revoked mark",
			l:       savedLogin{Agent: "copilot", Lapsed: copilotLapsedText, Refused: revokedPrefix + "mark"},
			copilot: true,
		},
		{
			name:    "a revoked mark holding a comma",
			l:       savedLogin{Agent: "codex", Lapsed: revokedText("c@example.com"), Refused: revokedPrefix + "a,b"},
			revoked: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, ok := claudeRefusedOf(tc.l); ok != tc.claude {
				t.Errorf("claudeRefusedOf: %v, want %v", ok, tc.claude)
			}
			if got := copilotRefusedOf(tc.l) != nil; got != tc.copilot {
				t.Errorf("copilotRefusedOf read it: %v, want %v", got, tc.copilot)
			}
			if _, ok := revokedRefusedOf(tc.l); ok != tc.revoked {
				t.Errorf("revokedRefusedOf: %v, want %v", ok, tc.revoked)
			}
			// The judgments on the same record agree with its own kind.
			if tc.l.Agent == "claude" {
				if got := claudeSignedOut(tc.l); got != "" {
					t.Errorf("claudeSignedOut = %q: a version the account doesn't have is no refusal", got)
				}
			}
			if tc.l.Agent != "copilot" && copilotLapsedOn(tc.l, "gho_x") {
				t.Error("copilotLapsedOn read another account's mark")
			}
			if tc.l.Agent != "codex" && revokedLapse(tc.l) != "" {
				t.Error("revokedLapse read another account's mark")
			}
		})
	}
}
