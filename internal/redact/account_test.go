package redact

import (
	"strings"
	"testing"
)

// A log line's account keeps enough of it to tell two accounts apart and
// no more: an email's domain and first character, any other name's first
// character. Each case is a shape a real account has.
func TestLogAccount(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"alice@example.com", "a***@example.com"},
		{"alice+work@example.com", "a***@example.com"},
		{"alice@mail.example.com", "a***@mail.example.com"},
		{"Alice@Example.com", "A***@Example.com"},
		{"a@example.com", "a***@example.com"},
		{"octocat", "o***"},
		{"Claude Max", "C***"},
		{"", ""},
	} {
		if got := LogAccount(c.in); got != c.want {
			t.Errorf("LogAccount(%q) = %q, want %q", c.in, got, c.want)
		}
		if c.in != "" && strings.Contains(LogAccount(c.in), c.in) {
			t.Errorf("LogAccount(%q) kept the whole account: %q", c.in, LogAccount(c.in))
		}
	}
	// two accounts of one domain stay apart by their first character, and
	// names that are only one character long don't panic
	if LogAccount("alice@example.com") == LogAccount("bob@example.com") {
		t.Error("two accounts of one domain read alike")
	}
	if got := LogAccount("é@example.com"); got != "é***@example.com" {
		t.Errorf("a non-ASCII local part: %q", got)
	}
	// masking a masked name leaves it as it is
	for _, s := range []string{LogAccount("alice@example.com"), LogAccount("octocat")} {
		if got := LogAccount(s); got != s {
			t.Errorf("LogAccount(%q) = %q, want the net unchanged", s, got)
		}
	}
}
