package redact

import (
	"strings"
	"unicode/utf8"
)

// LogAccount is an account identifier as a log line may name it. An email
// keeps its first character and its domain, and its local part goes
// ("alice+work@example.com" -> "a***@example.com"): app.log, serve.log
// and journald are read by whoever the log reaches, while the domain still
// tells accounts of one vendor apart when a report is looked at (#P47).
//
// An account name that is no email — a GitHub login, a name the user gave
// an account, a workspace or account id — keeps its first character alone
// ("octocat" -> "o***"). Such a name is how the same person recognizes
// another by it (a login is public, a name is the user's own), so it is
// hidden as an email's local part is. An id that cannot be recognized at
// all loses its value in one log line; the account is still told apart by
// the provider and the line's own context.
func LogAccount(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	first, _ := utf8.DecodeRuneInString(s)
	if at := strings.LastIndexByte(s, '@'); at > 0 && at < len(s)-1 && !strings.ContainsAny(s, " \t\r\n") {
		return string(first) + "***@" + s[at+1:]
	}
	return string(first) + "***"
}
