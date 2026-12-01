package provider

import (
	"bytes"
	"encoding/json"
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

// Valid JSON can still be unreadable as saved accounts. On a cold start,
// with no last good generation either, the accounts are unknown: adding one
// is refused, the file is left byte for byte as it was, and nothing is
// copied aside because nothing is written. Once the file reads again, an
// account added is written with the one it holds.
func TestUnreadLoginsColdStartAddRefusedThenResumes(t *testing.T) {
	t.Cleanup(AntigravityBuiltinForTest()) // the retired built-in route
	fixed := `[{"agent":"antigravity","user":"old@example.com","auth":{"refresh_token":"old-refresh-token"}}]`
	for _, tc := range []struct {
		name string
		text string
	}{
		{"boolean as string", `[{"agent":"antigravity","user":"old@example.com","on":"true","auth":{"refresh_token":"old-refresh-token"}}]`},
		{"invalid time", `[{"agent":"antigravity","user":"old@example.com","seen":"yesterday","auth":{"refresh_token":"old-refresh-token"}}]`},
		{"object instead of list", `{"agent":"antigravity","user":"old@example.com","auth":{"refresh_token":"old-refresh-token"}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			googleSandbox(t, &fakeGoogle{})
			if !json.Valid([]byte(tc.text)) {
				t.Fatal("fixture must be syntactically valid JSON")
			}
			p := loginsPath()
			if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(tc.text), 0o600); err != nil {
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
			if b, rerr := os.ReadFile(p); rerr != nil || string(b) != tc.text {
				t.Fatalf("logins.json became %q (%v), want %q", b, rerr, tc.text)
			}
			if kept, _ := filepath.Glob(p + ".bad-*"); len(kept) != 0 {
				t.Fatalf("a refused write kept a copy: %v", kept)
			}

			// fixed: the account it held, as saved accounts are written
			if err := os.WriteFile(p, []byte(fixed), 0o600); err != nil {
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
			if strings.Join(users, ",") != "new@example.com,old@example.com" {
				t.Fatalf("accounts after the fix: %v", users)
			}
		})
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
	broken := []byte(`[{"agent":"grok","user":"saved@example.com","auth":{"refreshToken":"saved"}}`)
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
