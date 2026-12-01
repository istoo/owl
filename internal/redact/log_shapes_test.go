package redact

import (
	"strings"
	"testing"
)

// TestScrubMasksEveryLogShape holds Scrub to the shapes applog's own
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
		if got := Scrub(c.in); strings.Contains(got, c.secret) {
			t.Errorf("%s: Scrub left %q in %q", c.what, c.secret, got)
		}
	}

	// Lines with nothing secret in them come back as they were.
	for _, in := range []string{
		"gateway: claude/claude-sonnet-4-5 200 in 1.2s (codex, 3 tries)",
		"provider: sk-short is not a key",
		"GET https://x.example/v1/models?alt=sse&page=2",
	} {
		if got := Scrub(in); got != in {
			t.Errorf("Scrub changed a line with no secret: %q -> %q", in, got)
		}
	}
}
