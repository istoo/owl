package provider

// A savedLogin's Refused field holds one of three marks, each written by
// its own part of owl and read by its own rules:
//
//   - Claude's: the version of the credential Anthropic refused
//     (claudeLoginVersion, claude_auth.go), kept with Lapsed as
//     claudeAuthLapse. It is 64 hex characters, or "setup-token:" and 16
//     for an account added by a setup-token.
//   - Copilot's: the copilotTokenMark of each GitHub token refused
//     (copilot_lapsed.go), comma separated, kept with Lapsed as
//     copilotLapsedText.
//   - revoked's: revokedPrefix and the credentialMark of the credential a
//     vendor revoked (signin_revoked.go), for every agent that keeps no
//     mark of its own.
//
// Which mark a record holds is decided by its agent, not by what the
// string looks like: a Claude version that began "revoked:" or held a
// comma is still Claude's, and no other rule may take it. One kind
// reading another's value was possible while each site split, joined and
// prefixed the string itself (P58).
//
// This file is the only place that reads or writes the field; every
// other file asks one of the functions below. refused_guard_test.go makes
// that hold. The encoding is unchanged: logins.json is written exactly as
// before, so an older owl reads it the same and this one reads its files.

import (
	"slices"
	"strings"
)

// refusedKind says which of the three marks a saved login's Refused holds.
type refusedKind uint8

const (
	refusedNone refusedKind = iota
	refusedClaude
	refusedCopilot
	refusedRevoked
)

// refusedKindOf is the one decode: which part of owl wrote l's Refused.
func refusedKindOf(l savedLogin) refusedKind {
	if l.Refused == "" {
		return refusedNone
	}
	switch l.Agent {
	case "claude":
		return refusedClaude
	case "copilot":
		return refusedCopilot
	}
	return refusedRevoked
}

// claudeRefusedOf is the credential version Anthropic refused, when the
// record is a Claude account's and carries that mark.
func claudeRefusedOf(l savedLogin) (version string, ok bool) {
	if refusedKindOf(l) != refusedClaude {
		return "", false
	}
	return l.Refused, true
}

// setClaudeRefused keeps version as the credential Anthropic refused.
func setClaudeRefused(l *savedLogin, version string) { l.Refused = version }

// copilotRefusedOf is the GitHub tokens Copilot refused, by mark, when
// the record is a Copilot account's and carries that mark.
func copilotRefusedOf(l savedLogin) []string {
	if refusedKindOf(l) != refusedCopilot {
		return nil
	}
	return strings.Split(l.Refused, ",")
}

// setCopilotRefused keeps marks, the tokens Copilot refused, as the
// field does: comma separated, with no empty mark.
func setCopilotRefused(l *savedLogin, marks []string) {
	l.Refused = strings.Join(slices.DeleteFunc(marks, func(m string) bool { return m == "" }), ",")
}

// revokedRefusedOf is the credential mark a vendor revoked, when the
// record is one of the agents that keeps revokedPrefix.
func revokedRefusedOf(l savedLogin) (mark string, ok bool) {
	if refusedKindOf(l) != refusedRevoked {
		return "", false
	}
	return strings.CutPrefix(l.Refused, revokedPrefix)
}

// setRevokedRefused keeps mark as the credential a vendor revoked.
func setRevokedRefused(l *savedLogin, mark string) { l.Refused = revokedPrefix + mark }

// refusedAny says the record carries a mark of any kind (Claude's or
// Copilot's lapsed-with-no-mark is a Lapsed alone, not a mark).
func refusedAny(l savedLogin) bool { return l.Refused != "" }

// clearRefused takes away whichever mark the record carries, as a new
// sign-in, a refresh or a served request does.
func clearRefused(l *savedLogin) { l.Refused = "" }

// copyRefused moves a mark whole with the record it belongs to (a sign-in
// carried between logins.json files, signins_carry.go): the record's
// agent decides its kind, as it did where it came from.
func copyRefused(dst, src *savedLogin) { dst.Refused = src.Refused }
