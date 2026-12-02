package provider

// A Claude sign-in Anthropic refused. Claude Code refreshes the sign-ins it
// runs on itself; when Anthropic refuses a refresh (invalid_grant), Claude
// Code empties the tokens where it keeps them (Claude Code 2.1.x), and each
// run on that sign-in fails with "OAuth session expired and could not be
// refreshed" until the account is signed in again. Waiting doesn't mend it,
// so owl doesn't rest the account and try it again: it keeps the refusal
// on the saved login, for the credential it was made on (Refused), and
// passes over the login while it still has that credential. A credential
// changed since — Claude Code refreshed it after all, or the account was
// signed in again — is not the one refused.

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"sync"
)

// claudeAuthLapse is why a saved Claude account whose credential Anthropic
// refused can't be used.
const claudeAuthLapse = "Claude Code could not authenticate this account; sign in again in owl"

// ClaudeSignInRequired says message is Claude Code's, or owl's, word that
// a Claude sign-in is gone and has to be made again: not a failure of the
// moment, as a network error or another Claude Code holding the refresh is
// ("Failed to refresh OAuth token: another Claude Code process is
// refreshing it").
func ClaudeSignInRequired(message string) bool {
	for _, text := range []string{
		"OAuth session expired and could not be refreshed", // Claude Code: its refresh refused
		"OAuth token revoked",                              // Claude Code: Anthropic revoked it
		"OAuth access token has been revoked",              // Anthropic's own 401
		claudeAuthLapse, claudeLogoutLapse, claudeGoneLapse,
	} {
		if strings.Contains(message, text) {
			return true
		}
	}
	return false
}

// version tells a credential from the one it is refreshed to: a refresh
// replaces both tokens.
func (c claudeCredentials) version() string {
	sum := sha256.Sum256([]byte(c.OAuth.AccessToken + "\x00" + c.OAuth.RefreshToken))
	return hex.EncodeToString(sum[:])
}

// cleared says c is a sign-in Claude Code emptied, as it does one whose
// refresh Anthropic refused: it reads an empty refresh token as no sign-in.
func (c claudeCredentials) cleared() bool {
	o, _ := c.raw["claudeAiOauth"].(map[string]any)
	rt, ok := o["refreshToken"].(string)
	return ok && rt == "" && c.OAuth.AccessToken == ""
}

func claudeLoginVersion(l savedLogin) string {
	if f := claudeAuthOf(l.Auth); f.ok {
		return f.version
	}
	if tok := claudeSetupToken(l.Auth); tok != "" {
		return claudeTokenVersion(tok)
	}
	return ""
}

// claudeAuthFacts is what claudeSignedOut and claudeLoginVersion read of a
// saved sign-in: whether it parses as one (parseClaudeCredentials), and
// its version.
type claudeAuthFacts struct {
	ok      bool
	version string
}

// claudeAuthKept keeps claudeAuthFacts by the sign-in's bytes. Both are
// read for every saved Claude account on each Providers poll, and parsing
// each sign-in whole for them was 15 MB of what forty polls allocated with
// real accounts. The bytes change only when the account is signed in or
// refreshed; at most claudeAuthKeep are kept.
var claudeAuthKept struct {
	sync.Mutex
	m map[string]claudeAuthFacts
}

const claudeAuthKeep = 64

func claudeAuthOf(auth []byte) claudeAuthFacts {
	claudeAuthKept.Lock()
	f, hit := claudeAuthKept.m[string(auth)]
	claudeAuthKept.Unlock()
	if hit {
		return f
	}
	if c, ok := parseClaudeCredentials(auth); ok {
		f = claudeAuthFacts{ok: true, version: c.version()}
	}
	claudeAuthKept.Lock()
	if claudeAuthKept.m == nil || len(claudeAuthKept.m) >= claudeAuthKeep {
		claudeAuthKept.m = map[string]claudeAuthFacts{}
	}
	claudeAuthKept.m[string(auth)] = f
	claudeAuthKept.Unlock()
	return f
}

// ClaudeLoginVersion is the credential the saved Claude account user has
// now, which a run started on it goes by (NoteClaudeSignInFailure), and
// whether logins.json was read: false is unknown, never "no saved login",
// so a refusal a run reports isn't let go as though the account had no
// credential. A readable file with no account of that name is known, with
// "" as before.
func ClaudeLoginVersion(user string) (version string, known bool) {
	loginsMu.Lock()
	defer loginsMu.Unlock()
	ls, known := sharedLoginsKnown()
	for _, l := range ls {
		if l.Agent == "claude" && strings.EqualFold(l.User, user) {
			return claudeLoginVersion(l), true
		}
	}
	return "", known
}

// refuseClaudeLogin keeps on l that Anthropic refused its credential
// version, and says whether that changed l.
func refuseClaudeLogin(l *savedLogin, version string) bool {
	was, has := claudeRefusedOf(*l)
	if version == "" || (has && was == version && l.Lapsed == claudeAuthLapse) {
		return false
	}
	l.Lapsed = claudeAuthLapse
	setClaudeRefused(l, version)
	return true
}

// claudeRefusals keeps refusals a run reported while logins.json couldn't
// be read: there was no saved account to keep them on. Each is kept by
// user and written on the account once the file reads, on the credential
// it has then — which one the run used can't be told. A file that reads
// again would otherwise take the account for taken and run it a second
// time to learn the same refusal.
type claudeRefusalSet struct {
	sync.Mutex
	byUser map[string]bool
}

var claudeRefusals claudeRefusalSet

// remember keeps user's refusal for the file's next read.
func (c *claudeRefusalSet) remember(user string) {
	c.Lock()
	defer c.Unlock()
	if c.byUser == nil {
		c.byUser = map[string]bool{}
	}
	c.byUser[user] = true
}

// apply writes the refusals kept onto the accounts ls holds, now that
// logins.json reads, and says whether ls changed. loginsMu is held. A
// refusal whose account has no credential yet is kept for a later read:
// a mark with no version would hold for every sign-in, not one.
func (c *claudeRefusalSet) apply(ls []savedLogin) bool {
	c.Lock()
	defer c.Unlock()
	changed := false
	for user := range c.byUser {
		applied := false
		for i := range ls {
			if ls[i].Agent != "claude" || !strings.EqualFold(ls[i].User, user) {
				continue
			}
			v := claudeLoginVersion(ls[i])
			if v == "" {
				continue
			}
			ls[i].Lapsed = claudeAuthLapse
			setClaudeRefused(&ls[i], v)
			applied, changed = true, true
		}
		if applied {
			delete(c.byUser, user)
		}
	}
	return changed
}

// NoteClaudeSignInFailure keeps a run's refusal on the saved Claude account
// user, when the run started on the credential the account still has
// (version): one started on an older credential says nothing of this one.
// The run's own error stays in the request's trace. A logins.json that
// can't be read keeps the refusal until it does (NoteClaudeSignInFailureUnknown).
func NoteClaudeSignInFailure(user, version, message string) {
	if !ClaudeSignInRequired(message) {
		return
	}
	loginsMu.Lock()
	defer loginsMu.Unlock()
	ls, known := readLoginsKnown()
	if !known {
		// no account to keep it on now: kept for the next read that works
		claudeRefusals.remember(user)
		return
	}
	changed := claudeRefusals.apply(ls)
	for i := range ls {
		if ls[i].Agent == "claude" && strings.EqualFold(ls[i].User, user) && claudeLoginVersion(ls[i]) == version {
			if refuseClaudeLogin(&ls[i], version) {
				changed = true
			}
			break
		}
	}
	if changed {
		_ = writeLogins(ls)
	}
}

// NoteClaudeSignInFailureUnknown keeps a run's refusal whose credential
// couldn't be read when the run started: the run goes by
// ClaudeLoginVersion's known false. The refusal is remembered and written
// once logins.json reads, on the credential the account has then (which
// one the run used can't be told); unknown is never let go as "not
// refused".
func NoteClaudeSignInFailureUnknown(user, message string) {
	if !ClaudeSignInRequired(message) {
		return
	}
	claudeRefusals.remember(user)
	loginsMu.Lock()
	defer loginsMu.Unlock()
	ls, known := readLoginsKnown()
	if !known {
		return
	}
	if claudeRefusals.apply(ls) {
		_ = writeLogins(ls)
	}
}

// claudeOwnMarks is the refusal marks logins.json keeps for Claude's own
// sign-in. A read that fails is unknown, never "no mark" (P55).
var claudeOwnMarks loginsMarks

// claudeOwnRefused is why the account Claude Code itself is signed in to,
// user, can't be used: Anthropic refused the credential Claude Code holds
// for it now; "" when it didn't. A logins.json that can't be read says
// nothing of that, so the sign-in isn't used as though nothing had been
// refused (loginsUnknownText).
func claudeOwnRefused(user string) string {
	c, _, ok := claudeCredential()
	if !ok {
		return ""
	}
	v := c.version()
	ls, known := claudeOwnMarks.accounts()
	if !known {
		return loginsUnknownText(user)
	}
	for _, l := range ls {
		if l.Agent == "claude" && strings.EqualFold(l.User, user) && l.Lapsed != "" {
			if rv, ok := claudeRefusedOf(l); ok && rv == v {
				return l.Lapsed
			}
		}
	}
	return ""
}
