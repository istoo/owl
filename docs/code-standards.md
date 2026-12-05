# Code standards

What a review checks that no test can. What a guard test or CI step
enforces is not repeated here: its failure message says what to do. The
history behind each rule is in git and in
[`internal/gateway/testdata/prose`](../internal/gateway/testdata/prose).

## What a change contains

- A change does only what its goal needs; refactors, extra features and
  policy changes go in a change of their own.
- A fix covers exactly the cases it means to; different errors are not
  handled as one, and a mark or error class covers only what it describes.
- A change holds on the whole path: follow it from the user's input through
  callers, saved state and side effects to the result (a pick saved under
  one id and read under another; a button that updates a binary that isn't
  the one running).
- A fix reaches every sibling of the bug: grep the same pattern across
  agents, subcommands, guards of the same shape, the operation's other
  branches and every message naming the same rule.
- A change re-derives everything built on what it changes: every caller,
  saved copy and test that assumed the old formula, list, breakpoint or
  timing.
- A failed read, parse or hash means "unknown", never empty, none or
  equal: keep the last good value, copy an unparsable file aside before
  writing over it, and fail closed where access is decided.
- Another app's values come from that app (its data, binary, merge code or
  docs), not from its field names.
- Nothing that can block runs under a lock its reader needs; set shared
  state before the handoff that lets another goroutine see it. A change that
  starts a goroutine or timer runs `-race`.
- owl's default never overrides a value the user set: list everywhere the
  setting is read, test with a user-set value present.
- A size budget is met by moving code out, not raised to fit.
- Checks cover the edges the change touches: boundaries for numbers, each
  OS for paths, races and stale state for concurrency.

## Tests

- A fix comes with a test that fails without it: put the old code back and
  see a real `FAIL` that names the behaviour.
- Fixtures are real inputs: real requests, serialized output and files,
  with missing fields, empty values and defaults.
- Tests check behaviour, not implementation, unless exact bytes are the
  requirement.
- A test that fails on `main` is a bug to fix now, at its cause, or an issue
  that names the cause; "fails the same on main" is not a baseline.
- Before filing or shipping past a red, search its test's name and read its
  issue to the last comment; a patch posted there is taken first.
- A check that a value is gone looks past text owl or the test made up
  (placeholders, ports, ids, random names).
- Whatever a test starts ends when the test does.
- A timing test leaves room on both sides: wait for state, never a
  duration; reproduce a timing failure by injecting the delay.

## Before merging or releasing

Say what was run and what it printed; a check not run is listed as not run.

1. The new test fails without the change and passes with it.
2. `go test` of every package touched, plus `go test .`, and the guard
   packages for what the change adds (a route: `internal/cli`,
   `internal/gateway`; an agent: `internal/library`; a label:
   `internal/tui`). `gofmt -l`, `go vet` for darwin, linux (`-tags nogui`)
   and windows.
3. A change to `internal/gui/assets` runs the GUI files it can reach, in
   Chromium and WebKit, through `scripts/gui-suite.sh`; the whole suite when
   it adds an API call, a shared selector or class, a CSS feature older
   WebKit lacks, or a breakpoint.
4. A change to a provider, subscription or agent is tried against the real
   thing in a sandbox HOME with copied credentials, never the live gateway;
   a platform report is checked on that platform. What wasn't tried is said,
   and not built on.
5. A change under `site/public/docs` runs `node search-index.mjs` in
   `site/`, then `node --test site/*.test.mjs` from the root.

A PR is merged only at the head that was reviewed
(`gh pr merge --match-head-commit <sha>`), after a maintainer merged it onto
current `main` and ran the checks above; the record goes on the PR before
the merge. A tag waits for a green Test run at that commit (a cancelled run
is not one) and `git fetch --tags` first; a tag is not a release until the
release exists with its assets. A plugin version is checked with
`npm view <pkg>@<v> --prefer-online` before a mover's `min` names it, and a
plugin version for a moved subscription raises that `min` the same day.

## Reviewing a PR

- Run it: pull the head, merge it onto current `main`, run the checks.
- Break it on purpose in several ways and see the new tests catch each.
- Check the vendor's own source or a real upstream, not the PR's account.
- Check each platform and architecture (`int` on amd64, Windows errors).
- A preview or dry run writes nothing.
- Product decisions (the scroll guard, cursors, layout) are the
  maintainer's; a PR that changes one waits for them.
- A reference is checked against the code it links.

## Go

- A comment says what the code is for in a sentence or two; name functions,
  not line numbers.

## GUI

- Every string the user sees goes through `t()` with its translations in
  `i18n.js`.
- A click never scrolls the page (`scrollOnPurpose`).
- No colored left-border stripes; mark state with a dot or a swatch.

## Commits

- The subject names the area, then what the user now sees:
  `gateway: a 429 that says the balance is spent is out of credit`. Give the
  issue or reporter.
- The body records what was run and which test fails without the change; a
  pointer to push notes or a chat is not a record.
- One commit, one goal; a fix found on the way is a commit of its own.
- Work in a worktree of your own. A commit's tree is origin/main plus its
  change: a file in `git show --stat` the goal doesn't name is a stale tree,
  so rebase instead of pushing it.
