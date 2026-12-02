package provider

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/istoo/owl/internal/filememo"
)

// A read or backup that fails must stop a new sign-in from replacing the
// original credentials, even when no accounts have been read before.
func TestUnreadLoginsWriteErrorsKeepCredentials(t *testing.T) {
	for _, fault := range []string{"read", "backup"} {
		t.Run(fault, func(t *testing.T) {
			azureHome(t)
			p := loginsPath()
			original := `[{"agent":"gemini","user":"old@example.com","auth":{"refresh_token":"old-refresh-token"}}]`
			if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(original), 0o600); err != nil {
				t.Fatal(err)
			}
			lastLoginsMu.Lock()
			lastLogins = nil // a cold start: no cached credentials to recover
			lastLoginsMu.Unlock()
			blocked := p
			if fault == "read" {
				if err := os.Chmod(p, 0); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = os.Chmod(p, 0o600) })
				if _, err := os.ReadFile(p); err == nil {
					t.Skip("the filesystem does not enforce the unreadable mode")
				} else if !errors.Is(err, os.ErrPermission) {
					t.Fatal(err)
				}
			} else {
				// the folder takes no new file, so the last good
				// generation can't be kept
				blocked = ""
				dir := filepath.Dir(p)
				if err := os.Chmod(dir, 0o500); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
				if f, err := os.Create(filepath.Join(dir, "probe")); err == nil {
					f.Close()
					t.Skip("the filesystem does not enforce the read-only folder")
				}
			}
			err := addGoogleLogin("gemini", "new@example.com", "", googleAuth{RefreshToken: "new-refresh-token", Project: "p"})
			if chmodErr := os.Chmod(p, 0o600); chmodErr != nil {
				t.Fatal(chmodErr)
			}
			b, readErr := os.ReadFile(p)
			if readErr != nil {
				t.Fatal(readErr)
			}
			if string(b) != original {
				t.Fatalf("original credentials overwritten after %s failed: sign-in error = %v", fault, err)
			}
			if err == nil || blocked != "" && !strings.Contains(err.Error(), blocked) {
				t.Fatalf("sign-in error = %v, want an error naming %s", err, blocked)
			}
		})
	}
}

// loginsCutShort is logins.json as a crash cut it short: real-shaped
// accounts, the last one's auth unfinished.
const loginsCutShort = `[
  {
    "id": "3f2a1c0d9e8b7a65",
    "agent": "claude",
    "user": "ops@example.com",
    "plan": "max",
    "seen": "2026-11-30T08:14:03Z",
    "on": true,
    "auth": {
      "claudeAiOauth": {
        "accessToken": "sk-ant-oat01-5Qx0a",
        "refreshToken": "sk-ant-ort01-7Ky2b",
        "expiresAt": 1796000000000,
        "scopes": ["user:inference"]
      }
    }
  },
  {
    "id": "8c4b2d1e0f9a8b76",
    "agent": "codex",
    "user": "work@example.com",
    "plan": "plus",
    "seen": "2026-11-30T08:14:04Z",
    "auth": {
      "auth_mode": "chatgpt",
      "tokens": {
        "access_token": "eyJhbGciOiJSUzI1NiIs",
        "refresh_token": "rt_9mK2pQ",
        "id_token": "eyJhbGciOiJSUzI1NiIs"
      },
      "last_refresh": "2026-11-30T08:14:00Z"
    }
  },
  {
    "id": "d5e6f708192a3b4c",
    "agent": "grok",
    "user": "grk@example.com",
    "seen": "2026-11-30T08:14:05Z",
    "home": "/home/ops/.grok",
    "auth": {
      "accessToken": "grok-at-4Vb",
      "refreshToken": "grok-rt-`

// loginsFixed is those accounts whole: the file a user restores.
const loginsFixed = `[
  {"id":"3f2a1c0d9e8b7a65","agent":"claude","user":"ops@example.com","plan":"max","seen":"2026-11-30T08:14:03Z","on":true,"auth":{"claudeAiOauth":{"accessToken":"sk-ant-oat01-5Qx0a","refreshToken":"sk-ant-ort01-7Ky2b","expiresAt":1796000000000}}},
  {"id":"8c4b2d1e0f9a8b76","agent":"codex","user":"work@example.com","plan":"plus","seen":"2026-11-30T08:14:04Z","auth":{"auth_mode":"chatgpt","tokens":{"access_token":"eyJhbGciOiJSUzI1NiIs","refresh_token":"rt_9mK2pQ","id_token":"eyJhbGciOiJSUzI1NiIs"},"last_refresh":"2026-11-30T08:14:00Z"}},
  {"id":"d5e6f708192a3b4c","agent":"grok","user":"grk@example.com","seen":"2026-11-30T08:14:05Z","home":"/home/ops/.grok","auth":{"accessToken":"grok-at-4Vb","refreshToken":"grok-rt-8Wc"}}
]`

// A file cut short holds accounts, so on a cold start with no last good
// generation the accounts are unknown: adding one is refused, the file is
// left byte for byte as it was, and nothing is copied aside because
// nothing is written. Once the file reads again, an account added is
// written with the ones it holds.
func TestUnreadLoginsColdStartAddRefusedThenResumes(t *testing.T) {
	t.Cleanup(AntigravityBuiltinForTest()) // the retired built-in route
	googleSandbox(t, &fakeGoogle{})
	p := loginsPath()
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(loginsCutShort), 0o600); err != nil {
		t.Fatal(err)
	}
	lastLoginsMu.Lock()
	lastLogins, loginsKnown = nil, false // owl just started: no previously read accounts
	lastLoginsMu.Unlock()
	err := addGoogleLogin("antigravity", "new@example.com", "", googleAuth{RefreshToken: "new-refresh-token", Project: "p"})
	if !errors.Is(err, ErrLoginsUnknown) {
		t.Fatalf("a write over a logins.json that doesn't read was not refused: %v", err)
	}
	if !strings.Contains(err.Error(), p) || !strings.Contains(err.Error(), "nothing was written") {
		t.Fatalf("the refusal doesn't say what happened and where: %v", err)
	}
	if b, rerr := os.ReadFile(p); rerr != nil || string(b) != loginsCutShort {
		t.Fatalf("logins.json became %q (%v), want %q", b, rerr, loginsCutShort)
	}
	if kept, _ := filepath.Glob(p + ".bad-*"); len(kept) != 0 {
		t.Fatalf("a refused write kept a copy: %v", kept)
	}

	// fixed on disk: the accounts it held, whole
	if err := os.WriteFile(p, []byte(loginsFixed), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := addGoogleLogin("antigravity", "new@example.com", "", googleAuth{RefreshToken: "new-refresh-token", Project: "p"}); err != nil {
		t.Fatalf("adding an account after the file was fixed: %v", err)
	}
	var users []string
	for _, l := range readLogins() {
		users = append(users, l.User)
	}
	slices.Sort(users)
	if strings.Join(users, ",") != "grk@example.com,new@example.com,ops@example.com,work@example.com" {
		t.Fatalf("accounts after the fix: %v", users)
	}
}

func TestReadableLoginsNotKeptAside(t *testing.T) {
	t.Cleanup(AntigravityBuiltinForTest()) // the retired built-in route
	googleSandbox(t, &fakeGoogle{})
	for _, u := range []string{"a@x.com", "b@x.com"} {
		if err := addGoogleLogin("antigravity", u, "", googleAuth{RefreshToken: "1//" + u, Project: "p"}); err != nil {
			t.Fatal(err)
		}
	}
	kept, err := filepath.Glob(loginsPath() + ".bad-*")
	if err != nil {
		t.Fatal(err)
	}
	if len(kept) != 0 {
		t.Fatalf("readable saved accounts unnecessarily backed up: %v", kept)
	}
	if ls := readLogins(); len(ls) != 2 {
		t.Fatalf("readable accounts lost when adding an account: %v", ls)
	}
}

// A logins.json that doesn't parse (half written, or written by something
// else) was read as no accounts, and the next account added wrote the
// file anew with that one alone: every saved sign-in gone.
func TestUnreadLoginsNotWrittenOver(t *testing.T) {
	t.Cleanup(AntigravityBuiltinForTest()) // the retired built-in route
	googleSandbox(t, &fakeGoogle{})
	for _, u := range []string{"a@x.com", "b@x.com"} {
		if err := addGoogleLogin("antigravity", u, "", googleAuth{RefreshToken: "1//" + u, Project: "p"}); err != nil {
			t.Fatal(err)
		}
	}
	p := loginsPath()
	good, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	users := func() []string {
		var us []string
		for _, l := range readLogins() {
			us = append(us, l.User)
		}
		slices.Sort(us)
		return us
	}

	// a read that fails: the accounts read before are kept
	os.WriteFile(p, good[:len(good)/2], 0o600)
	if us := users(); strings.Join(us, ",") != "a@x.com,b@x.com" {
		t.Fatalf("a logins.json half there read as %v", us)
	}
	if err := addGoogleLogin("antigravity", "c@x.com", "", googleAuth{RefreshToken: "1//c", Project: "p"}); err != nil {
		t.Fatal(err)
	}
	if us := users(); strings.Join(us, ",") != "a@x.com,b@x.com,c@x.com" {
		t.Fatalf("after an account added: %v", us)
	}

	// nothing read before (owl just started): the file is kept aside
	// before it is written over. The add above kept its own copy, named by
	// the second it was made, so only the copies made from here count.
	before, _ := filepath.Glob(p + ".bad-*")
	for _, f := range before {
		os.Remove(f)
	}
	half := good[:len(good)/2]
	os.WriteFile(p, half, 0o600)
	lastLoginsMu.Lock()
	lastLogins = nil
	lastLoginsMu.Unlock()
	if err := addGoogleLogin("antigravity", "d@x.com", "", googleAuth{RefreshToken: "1//d", Project: "p"}); err != nil {
		t.Fatal(err)
	}
	kept, _ := filepath.Glob(p + ".bad-*")
	if len(kept) != 1 {
		t.Fatalf("logins.json that didn't parse not kept aside: %v", kept)
	}
	if b, _ := os.ReadFile(kept[0]); string(b) != string(half) {
		t.Fatalf("kept %q", b)
	}
}

// P63: listing a side agent's accounts on a cold start adds its own
// sign-in and writes. With logins.json there but unreadable and no last
// good generation, that write was made from no accounts and replaced every
// saved one. It is refused now, and the file is left as it was.
func TestUnreadLoginsColdStartSideListLeavesFile(t *testing.T) {
	azureHome(t) // a fresh HOME, and nothing read from it before
	p := loginsPath()
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	broken := []byte(loginsCutShort)
	if err := os.WriteFile(p, broken, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(p + ".bak"); err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	lastLoginsMu.Lock()
	lastLogins, loginsKnown = nil, false // owl just started: nothing read before
	lastLoginsMu.Unlock()

	sideLogins("grok", "own@example.com", func(savedLogin) bool { return true })

	if b, err := os.ReadFile(p); err != nil || !bytes.Equal(b, broken) {
		t.Fatalf("logins.json became %q (%v), want it left as %q", b, err, broken)
	}
	if kept, _ := filepath.Glob(p + ".bad-*"); len(kept) != 0 {
		t.Fatalf("a refused write kept a copy: %v", kept)
	}
}

// A file that breaks after this owl read it is not unknown: the accounts
// read before are in memory, so a change is written from the whole list and
// loses nothing.
func TestUnreadLoginsWriteAfterReadKeepsAccounts(t *testing.T) {
	azureHome(t)
	p := loginsPath()
	if err := writeLogins([]savedLogin{
		{Agent: "grok", User: "a@example.com", On: true},
		{Agent: "grok", User: "b@example.com"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(`[{"agent":"grok","user":"a@exam`), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(p + ".bak")
	filememo.Forget()

	ls := readLogins()
	if len(ls) != 2 {
		t.Fatalf("the accounts read before were not kept: %v", ls)
	}
	ls = append(ls, savedLogin{Agent: "grok", User: "c@example.com"})
	if err := writeLogins(ls); err != nil {
		t.Fatalf("a write after a successful read was refused: %v", err)
	}
	var users []string
	for _, l := range readLogins() {
		users = append(users, l.User)
	}
	slices.Sort(users)
	if strings.Join(users, ",") != "a@example.com,b@example.com,c@example.com" {
		t.Fatalf("accounts: %v", users)
	}
}

// A file that reads, and one that isn't there, are written as before: a
// readable file keeps the accounts it holds, and a missing one is created.
func TestLoginsWriteWhenReadableOrMissing(t *testing.T) {
	for _, name := range []string{"missing", "reads"} {
		t.Run(name, func(t *testing.T) {
			azureHome(t)
			p := loginsPath()
			if name == "reads" {
				if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, []byte(`[{"agent":"grok","user":"kept@example.com"}]`), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			lastLoginsMu.Lock()
			lastLogins, loginsKnown = nil, false // owl just started
			lastLoginsMu.Unlock()

			ls := readLogins()
			if name == "reads" && len(ls) != 1 || name == "missing" && len(ls) != 0 {
				t.Fatalf("read %d accounts, want %s", len(ls), name)
			}
			ls = append(ls, savedLogin{Agent: "grok", User: "new@example.com", On: true})
			if err := writeLogins(ls); err != nil {
				t.Fatalf("a write when the file %s was refused: %v", name, err)
			}
			var users []string
			for _, l := range readLogins() {
				users = append(users, l.User)
			}
			slices.Sort(users)
			want := "new@example.com"
			if name == "reads" {
				want = "kept@example.com,new@example.com"
			}
			if strings.Join(users, ",") != want {
				t.Fatalf("accounts: %v, want %s", users, want)
			}
			// the same accounts again: the file is left byte for byte as it is
			written, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			if err := writeLogins(readLogins()); err != nil {
				t.Fatal(err)
			}
			if again, err := os.ReadFile(p); err != nil || !bytes.Equal(again, written) {
				t.Fatalf("an unchanged write changed the file (%v): %q, was %q", err, again, written)
			}
		})
	}
}

// A file with nothing in it holds no account to lose: empty, only
// whitespace, or every byte zero (#1505, zeroed_1505_test.go) is written
// over as before, the file copied aside by lastgood.Keep first.
func TestBlankLoginsWriteAllowed(t *testing.T) {
	for _, tc := range []struct {
		name string
		body []byte
	}{
		{"empty", nil},
		{"whitespace", []byte(" \t\r\n \n")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			azureHome(t)
			p := loginsPath()
			if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, tc.body, 0o600); err != nil {
				t.Fatal(err)
			}
			lastLoginsMu.Lock()
			lastLogins, loginsKnown = nil, false // owl just started
			lastLoginsMu.Unlock()
			if err := writeLogins([]savedLogin{{Agent: "grok", User: "new@example.com", On: true}}); err != nil {
				t.Fatalf("a blank logins.json was not written over: %v", err)
			}
			if ls := readLogins(); len(ls) != 1 || ls[0].User != "new@example.com" {
				t.Fatalf("accounts: %v", ls)
			}
			kept, _ := filepath.Glob(p + ".bad-*")
			if len(kept) != 1 {
				t.Fatalf("the blank file not kept aside: %v", kept)
			}
			if b, err := os.ReadFile(kept[0]); err != nil || !bytes.Equal(b, tc.body) {
				t.Fatalf("kept %q (%v), want %q", b, err, tc.body)
			}
		})
	}
}

// P64: ClaudeLoginVersion read through readLogins, so a file that neither
// it nor its .bak read came back as "": a run's refusal (a Claude Code
// failure or a gateway turn) was let go as though the account had no
// credential, and the account was run again to learn the same refusal. An
// unknown read is told apart from "no saved login" now, and the refusal is
// kept until logins.json reads, then written on the credential it has.
func TestClaudeLoginVersionUnknownKeepsTheRefusal(t *testing.T) {
	azureHome(t)
	claudeRefusals.Lock()
	claudeRefusals.byUser = nil
	claudeRefusals.Unlock()
	t.Cleanup(func() {
		claudeRefusals.Lock()
		claudeRefusals.byUser = nil
		claudeRefusals.Unlock()
	})
	restore := fileLookRetry.Load()
	fileLookRetry.Store(0)
	t.Cleanup(func() { fileLookRetry.Store(restore) })
	p := loginsPath()
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(loginsCutShort), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(p + ".bak")
	lastLoginsMu.Lock()
	lastLogins, loginsKnown = nil, false // owl just started: nothing read before
	lastLoginsMu.Unlock()
	filememo.Forget()

	// a file cut short reads as unknown, never as an account without a
	// version
	if v, known := ClaudeLoginVersion("ops@example.com"); known || v != "" {
		t.Fatalf("a read that failed was taken as a version: %q, known %v", v, known)
	}
	// the refusal is kept, and nothing is written over the file
	NoteClaudeSignInFailureUnknown("ops@example.com",
		"Failed to authenticate: OAuth session expired and could not be refreshed")
	if b, err := os.ReadFile(p); err != nil || string(b) != loginsCutShort {
		t.Fatalf("logins.json became %q (%v), want it left as %q", b, err, loginsCutShort)
	}

	// fixed on disk: the account it held, whole. A normal read (the next
	// listing) writes the refusal kept, on the credential the account has
	if err := os.WriteFile(p, []byte(loginsFixed), 0o600); err != nil {
		t.Fatal(err)
	}
	filememo.Forget()
	rememberLogins(true)
	var got *savedLogin
	ls := readLogins()
	for i := range ls {
		if ls[i].Agent == "claude" && ls[i].User == "ops@example.com" {
			got = &ls[i]
		}
	}
	if got == nil {
		t.Fatal("the account read again isn't there")
	}
	if got.Lapsed != claudeAuthLapse || got.Refused == "" || got.Refused != claudeLoginVersion(*got) {
		t.Fatalf("the refusal kept while the file was unreadable was let go: %+v", *got)
	}
	if v, known := ClaudeLoginVersion("ops@example.com"); !known || v != got.Refused {
		t.Fatalf("the version read again: %q, known %v, want %q", v, known, got.Refused)
	}
}

// P64, found by the same sweep: an export read logins.json through
// readLogins, so a file that didn't read looked like the only account
// being the live one, and the export quietly left every saved account out.
// Unknown is an error now, and nothing is exported.
func TestExportLoginsUnknownWritesNothing(t *testing.T) {
	azureHome(t)
	p := loginsPath()
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(loginsCutShort), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(p + ".bak")
	lastLoginsMu.Lock()
	lastLogins, loginsKnown = nil, false // owl just started: nothing read before
	lastLoginsMu.Unlock()
	filememo.Forget()
	res, err := ExportLogins("claude", ExportSub2API, nil)
	if !errors.Is(err, ErrLoginsUnknown) {
		t.Fatalf("an export from a logins.json that doesn't read: %v", err)
	}
	if len(res.Files) != 0 || len(res.Accounts) != 0 {
		t.Fatalf("an export was made from an unknown list: %+v", res)
	}
}
