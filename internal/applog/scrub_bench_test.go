package applog

import "testing"

// benchLines are the shapes a line of owl's log takes: a call's failure,
// the start line, a token in a URL, a plugin's prose and a vendor's key.
var benchLines = []string{
	"gateway: codex's call to claude-sonnet-4-5 on claude failed: 429 after 1.2s: rate limited",
	"2026/12/01 10:11:12 owl 0.2.50 started (app, pid 4242, darwin/arm64); this log: /Users/x/.config/owl/logs/app.log",
	"provider: refresh https://auth.example/t?refresh_token=rt.abcdef123456 failed: HTTP 401",
	"plugin: a plugin line with no secret at all, just some words over a hundred bytes long in total",
	"upstream said: invalid key sk-ant-api03-abcdefghijklmnopqrstuv rejected",
}

// BenchmarkScrub times the masking every line written to app.log goes
// through.
func BenchmarkScrub(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		for _, s := range benchLines {
			_ = scrub([]byte(s))
		}
	}
}
