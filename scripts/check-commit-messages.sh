#!/usr/bin/env bash
# Fails when a commit pushed to main carries a placeholder instead of the
# record of what was run. LESSONS.md names the placeholders that reached
# main anyway: "wip" subjects, "Full suite: SUITE_LINE", "body rewritten at
# ship", "TODO: record". A commit's body is the only record of what a push
# ran, and a placeholder says nothing.
#
# Usage: check-commit-messages.sh <before-sha> <after-sha> [repo]
#
# The range is GitHub's push event's before..after. A first push (all-zero
# before), a deleted branch (all-zero after) and a checkout that doesn't
# have the before commit (needs fetch-depth: 0) are named; the last is an
# error, not a pass, since the range cannot be checked.
set -euo pipefail

before=${1:?usage: check-commit-messages.sh <before-sha> <after-sha> [repo]}
after=${2:?usage: check-commit-messages.sh <before-sha> <after-sha> [repo]}
repo=${3:-.}

zero=0000000000000000000000000000000000000000
if [ "$before" = "$zero" ] || [ -z "$before" ]; then
  echo "commit messages: first push or no base, nothing to check"
  exit 0
fi
if [ "$after" = "$zero" ] || [ -z "$after" ]; then
  echo "commit messages: branch deleted, nothing to check"
  exit 0
fi

cd "$repo"
if ! git cat-file -e "$before^{commit}" 2>/dev/null; then
  echo "commit messages: $before is not in this checkout; fetch the push's range (fetch-depth: 0)" >&2
  exit 2
fi

# A placeholder is a word or the named phrase: wip (any case, as a word),
# SUITE_LINE, TODO: record, "rewritten at ship". The boundaries keep a
# real word such as "wipes" or "SUITE_LINES" out.
pattern='(^|[^[:alnum:]_])(wip|suite_line|todo:[[:space:]]+record)([^[:alnum:]_]|$)|rewritten at ship'

failed=0
while IFS= read -r sha; do
  [ -n "$sha" ] || continue
  msg=$(git log -1 --format=%B "$sha")
  if line=$(printf '%s\n' "$msg" | grep -Ein -m1 "$pattern"); then
    printf 'commit messages: %s has a placeholder: %s\n' "${sha:0:12}" "$line" >&2
    failed=1
  fi
done < <(git rev-list "$before..$after")

if [ "$failed" -ne 0 ]; then
  echo "commit messages: replace each placeholder with what was run, or say what was not tried" >&2
  exit 1
fi
echo "commit messages: ${before:0:12}..${after:0:12} is clean"