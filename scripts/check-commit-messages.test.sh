#!/usr/bin/env bash
# Self-test for scripts/check-commit-messages.sh: a temporary git
# repository proves a placeholder commit is reported and a clean one (and
# a first push) passes. Run from anywhere:
#
#   bash scripts/check-commit-messages.test.sh
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
check="$here/check-commit-messages.sh"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

git -C "$tmp" init -q
git -C "$tmp" config user.email test@example.com
git -C "$tmp" config user.name test
printf 'one\n' >"$tmp/a"
git -C "$tmp" add a
git -C "$tmp" commit -qm "feat: a real record

Run: go test ./...
Not tried: the Windows box."
before=$(git -C "$tmp" rev-parse HEAD)

expect_pass() {
  local label=$1
  shift
  if ! bash "$check" "$@" "$tmp" >/dev/null 2>&1; then
    echo "FAIL: $label should pass" >&2
    exit 1
  fi
}
expect_fail() {
  local label=$1
  shift
  if bash "$check" "$@" "$tmp" >/dev/null 2>&1; then
    echo "FAIL: $label should fail" >&2
    exit 1
  fi
}

# first push: no base
expect_pass "a first push" 0000000000000000000000000000000000000000 "$before"

# a clean commit passes
printf 'two\n' >>"$tmp/a"
git -C "$tmp" commit -qam "fix: the second thing

Run: go test ./internal/proc
Not tried: nothing."
clean=$(git -C "$tmp" rev-parse HEAD)
expect_pass "a clean commit" "$before" "$clean"

# each placeholder fails, alone in the range
printf 'three\n' >>"$tmp/a"
git -C "$tmp" commit -qam "wip"
wip=$(git -C "$tmp" rev-parse HEAD)
expect_fail "a wip subject" "$clean" "$wip"

printf 'four\n' >>"$tmp/a"
git -C "$tmp" commit -qam "feat: a fourth thing

Full suite: SUITE_LINE"
suite=$(git -C "$tmp" rev-parse HEAD)
expect_fail "a SUITE_LINE placeholder" "$wip" "$suite"

printf 'five\n' >>"$tmp/a"
git -C "$tmp" commit -qam "feat: a fifth thing

TODO: record what was run"
todo=$(git -C "$tmp" rev-parse HEAD)
expect_fail "a TODO: record placeholder" "$suite" "$todo"

printf 'six\n' >>"$tmp/a"
git -C "$tmp" commit -qam "feat: a sixth thing

The body is rewritten at ship."
ship=$(git -C "$tmp" rev-parse HEAD)
expect_fail "a rewritten-at-ship body" "$todo" "$ship"

# a body that says something real must not trip on a substring
printf 'seven\n' >>"$tmp/a"
git -C "$tmp" commit -qam "fix: wipes a stale line

Run: go test ./internal/proc"
word=$(git -C "$tmp" rev-parse HEAD)
expect_pass "a real word containing wip" "$ship" "$word"

echo "check-commit-messages: all cases hold"