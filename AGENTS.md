# Notes for coding agents

Only what no test or CI step here checks. What a check enforces is left
out on purpose: run the tests of every package you touch, and `go test .`
plus the packages whose guards read the whole tree.

## A change

- Reproduce the reporter's exact case (their provider, agent, OS and GUI,
  TUI or CLI) before calling it fixed, with fixtures from their literal
  bytes.
- Fix the cause and every sibling of it (grep the same pattern), not the
  sample; a vendor's rule stays scoped to that vendor.
- A failed read, parse or hash is "unknown": keep the last good value, and
  fail closed where access is decided. owl's default never overrides a
  value the user set.
- A test you add fails on the old code: put the old code back and see it red.
- Heavy runs (a whole package's `go test`, GUI suites, benchmarks) go
  through `scripts/heavy.sh` (GUI: `scripts/gui-suite.sh`), one per machine
  at a time. Never kill processes by name.
- A red on main is a bug to fix now: find its cause by injecting the
  delay, not by rerunning, or file it with its output.

## Retired subscriptions

Antigravity, Command Code, Cursor, Devin, Factory, Grok, Kiro, MiMo, Qoder,
WorkBuddy, ZCode and Zed are served by community OpenCode plugins (`movers`
in `internal/provider/migrate*.go`). A bug in one is fixed in
magpie-community/plugins (`packages/<name>`), published, and the mover's
`min` raised to that version the same day. Antigravity's subscription
proxies (`opencode-antigravity-auth`, `opencode-agy-cli-auth`) break Google's
terms and are blocked (`internal/plugin/withdrawn.go`): never suggest or wire
either; point to a Gemini API key, Vertex AI or the official Antigravity app.

## Upstream

owl is independent of yetone/magpie: send it nothing (no issues, PRs or
reports).
