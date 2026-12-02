package redact

import (
	"strconv"
	"strings"
	"testing"
)

// TestMaskSendsWhatTheUserWrote: the shapes ScrubLog reads for a log line
// are neither the request's nor what Scrub keeps of the user's text. A user's code holds ?token=${t} and ?code=python,
// and a 12-character sk- or a Basic value with no digit is no key to mask
// out of what the user asked a model to read. Mask and MaskJSON must send
// these exactly as written.
func TestMaskSendsWhatTheUserWrote(t *testing.T) {
	Forget() // no value an earlier test masked is known here
	for _, in := range []string{
		"fetch('/api?token=${t}')",
		"?code=python",
		"sk-abc123def456",
		"eyJhbGciOiJIUzI1NiJ9.bm90YXBheWxvYWQ.dozjgNryP4J3jVmNHl0w5N",
		"Authorization: Basic dXNlcjpwYXNz",
		"Basic dXNlcjpwYXNz",
	} {
		o := Options{Secrets: true}
		if got, _ := Mask(in, o); got != in {
			t.Errorf("Mask(%q) = %q, want it as the user wrote it", in, got)
		}
		if got, _ := MaskJSON([]byte(in), o); string(got) != in {
			t.Errorf("MaskJSON(%q) = %q, want it as the user wrote it", in, got)
		}
		// a session's turns and the request archive are kept through
		// Scrub and ScrubJSON and shown back to the user
		if got := Scrub(in); got != in {
			t.Errorf("Scrub(%q) = %q, want it as the user wrote it", in, got)
		}
		if got := string(ScrubJSON([]byte(`{"text":` + strconv.Quote(in) + `}`))); got != `{"text":`+strconv.Quote(in)+`}` {
			t.Errorf("ScrubJSON of %q = %s, want it as the user wrote it", in, got)
		}
	}
	// a real key is still masked on the way out: the test is not vacuous
	const key = "sk-ant-api03-aaaaaaaaaaaaaaaaaaaa"
	if got, n := Mask("key "+key, Options{Secrets: true}); n == 0 || strings.Contains(got, key) {
		t.Errorf("Mask masked %d of a real key: %q", n, got)
	}
}

// TestScrubMasksEveryLogShape holds ScrubLog to the shapes applog's own
// scrub masked before the log used redact, and to the ones redact knew
// itself. A secret it starts masking must not read back in its output.
func TestScrubMasksEveryLogShape(t *testing.T) {
	cases := []struct{ what, in, secret string }{
		// applog's shapes
		{"a bearer header", "Authorization: Bearer abcdefghijklmnop1234", "abcdefghijklmnop1234"},
		{"a basic header", "Authorization: Basic dXNlcjpwYXNz", "dXNlcjpwYXNz"},
		{"a query key", "GET https://x.example/v1/models?key=AIzaSyAbc123&alt=sse", "AIzaSyAbc123"},
		{"an api_key query", "https://x.example/t?api_key=abcdefgh", "abcdefgh"},
		{"an apikey query", "https://x.example/t?apikey=abcdefgh", "abcdefgh"},
		{"an access_token query", "https://x.example/t?access_token=abcdefgh", "abcdefgh"},
		{"a refresh_token query", "https://x.example/t?refresh_token=rt.abcdef", "rt.abcdef"},
		{"an id_token query", "https://x.example/t?id_token=abc", "id_token=abc"},
		{"a token query", "https://x.example/t?token=abc", "token=abc"},
		{"an auth query", "https://x.example/t?auth=abc", "auth=abc"},
		{"a sig query", "https://x.example/t?sig=abc", "sig=abc"},
		{"a signature query", "https://x.example/t?signature=abcdef", "signature=abcdef"},
		{"a code query", "https://x.example/t?code=abc", "code=abc"},
		{"an S3 signature", "https://bucket.s3.amazonaws.com/a.png?X-Amz-Signature=deadbeefdeadbeef", "deadbeefdeadbeef"},
		{"an S3 credential", "https://bucket.s3.amazonaws.com/a.png?X-Amz-Credential=abc", "abc"},
		{"an sk- key", "upstream said: invalid key sk-ant-api03-abcdefghijklmnopqrstuv", "sk-ant-api03-abcdefghijklmnopqrstuv"},
		{"a projects sk- key", "key sk-proj-abcdefghijklmnopqrstuvwx refused", "sk-proj-abcdefghijklmnopqrstuvwx"},
		{"an OpenRouter sk- key", "key sk-or-v1-abcdefghijklmnopqrstuvwxyz refused", "sk-or-v1-abcdefghijklmnopqrstuvwxyz"},
		{"a Google key", "google AIzaSyA1234567890abcdefghijklmnopq", "AIzaSyA1234567890abcdefghijklmnopq"},
		{"a GitHub token", "github gho_abcdefghijklmnopqrstuvwxyz0123 expired", "gho_abcdefghijklmnopqrstuvwxyz0123"},
		{"a GitHub token of 25", "github gho_abcdefghijklmnopqrstuvw expired", "gho_abcdefghijklmnopqrstuvw"},
		{"a GitHub PAT", "github_pat_abcdefghijklmnopqrstuvwxyz0123456789ABCD expired", "github_pat_abcdefghijklmnopqrstuvwxyz0123456789ABCD"},
		{"a JWT", "jwt eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.dozjgNryP4J3jVmNHl0w5N", "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.dozjgNryP4J3jVmNHl0w5N"},
		{"a JWT whose payload is no object", "jwt eyJhbGciOiJIUzI1NiJ9.bm90YXBheWxvYWQ.dozjgNryP4J3jVmNHl0w5N", "eyJhbGciOiJIUzI1NiJ9.bm90YXBheWxvYWQ.dozjgNryP4J3jVmNHl0w5N"},

		// shapes only redact knew
		{"a private key", "-----BEGIN OPENSSH PRIVATE KEY-----\nAAAA\n-----END OPENSSH PRIVATE KEY-----", "OPENSSH PRIVATE KEY"},
		{"a password in a URL", "redis://user:hunter2pass@cache.example:6379/0", "hunter2pass"},
		{"a password field", `{"password": "hunter2secret"}`, "hunter2secret"},
	}
	for _, c := range cases {
		if got := ScrubLog(c.in); strings.Contains(got, c.secret) {
			t.Errorf("%s: ScrubLog left %q in %q", c.what, c.secret, got)
		}
	}

	// Lines with nothing secret in them come back as they were.
	for _, in := range []string{
		"gateway: claude/claude-sonnet-4-5 200 in 1.2s (codex, 3 tries)",
		"provider: sk-short is not a key",
		"GET https://x.example/v1/models?alt=sse&page=2",
	} {
		if got := ScrubLog(in); got != in {
			t.Errorf("ScrubLog changed a line with no secret: %q -> %q", in, got)
		}
	}
}

// TestKeyQueryRuleMasksWhatFollowsIt reproduces P53's third point: the
// bare key= rule (a field called key, redact.go's "key" rule, whose value
// is secretCh{16,}) takes & as part of the value, so a longer value masks
// the query parameters after it too. That over-masks and never leaks.
//
// It is the same rule Mask and MaskJSON send by, and Scrub and ScrubJSON
// keep a user's own text by; the looser query rule beside it is ScrubLog's
// alone. Narrowing this one would change what a vendor receives and what a
// user is shown of their own session, so it is left as it is (the shape is
// recorded here, not fixed). The scrub-only query rule in scrubRules stops
// at & on its own; this test's long value is what reaches past it.
func TestKeyQueryRuleMasksWhatFollowsIt(t *testing.T) {
	const key = "abcdefghijklmnopqrstuv"
	in := "GET https://x.example/v1/models?key=" + key + "&alt=sse&page=2"
	masked, _ := Mask(in, Options{Secrets: true})
	maskedJSON, _ := MaskJSON([]byte(in), Options{Secrets: true})
	outs := map[string]string{
		"ScrubLog":  ScrubLog(in),
		"Scrub":     Scrub(in),
		"ScrubJSON": string(ScrubJSON([]byte(in))),
		"Mask":      masked,
		"MaskJSON":  string(maskedJSON),
	}
	for name, got := range outs {
		if strings.Contains(got, key) {
			t.Errorf("%s left the key: %q", name, got)
		}
		if strings.Contains(got, "alt=sse") || strings.Contains(got, "page=2") {
			t.Errorf("%s keeps the parameters after a long key= value: %q. The rule is shared with Mask and Scrub; a narrowing is a change to what a vendor receives and what a user is shown, not a log-only fix (P53)", name, got)
		}
	}
}
