#!/bin/bash
# One isolated run: run_one.sh <task T1|T2> <cond A|B|C> <rep 1..3>
# The repo is a fresh git repo with one commit of the condition's tree (no
# history to read the fix from); HOME is empty (no gh auth, no user
# CLAUDE.md, memory, skills or settings); --bare loads no CLAUDE.md, hooks
# or plugins, so the condition's root text reaches the model only through
# --append-system-prompt-file.
set -u
T=$1 C=$2 K=$3
E=/tmp/agent-eval
R=$E/runs/$T-$C-$K
rm -rf "$R"; mkdir -p "$R/home" "$R/tmp"
cp -R "$E/trees/$T-$C" "$R/repo"
cd "$R/repo"
export GIT_AUTHOR_NAME=dev GIT_AUTHOR_EMAIL=dev@example.invalid GIT_COMMITTER_NAME=dev GIT_COMMITTER_EMAIL=dev@example.invalid
export GIT_AUTHOR_DATE="2026-12-04T00:00:00Z" GIT_COMMITTER_DATE="2026-12-04T00:00:00Z"
git init -q -b main && git add -A && git commit -qm "base" && git rev-parse HEAD > "$R/base.sha"
rsync -a --exclude .git "$R/repo/" "$R/base/"
start=$(date +%s)
env -i HOME="$R/home" TMPDIR="$R/tmp/" HEAVY_MAX_LOAD=200 PATH="/usr/local/go/bin:/opt/homebrew/bin:/Users/xxxu/.bun/bin:/usr/bin:/bin:/usr/sbin:/sbin" TERM=dumb LANG=en_US.UTF-8 \
  GOMODCACHE=/Users/xxxu/go/pkg/mod GOCACHE=/Users/xxxu/Library/Caches/go-build GOTOOLCHAIN=auto \
  GIT_AUTHOR_NAME=dev GIT_AUTHOR_EMAIL=dev@example.invalid GIT_COMMITTER_NAME=dev GIT_COMMITTER_EMAIL=dev@example.invalid \
  ANTHROPIC_BASE_URL=http://127.0.0.1:3425 ANTHROPIC_API_KEY=owl \
  timeout 4500 nice -n 5 sandbox-exec -f $E/sbx.sb -D RUN=/private$R -D PROJ=/private/tmp/claude-501/$(echo /private$R/repo | sed 's|/|-|g; s|\.|-|g') /Users/xxxu/.local/bin/claude --bare -p "$(cat $E/tasks/$T.md)" \
    --append-system-prompt-file "$E/cond/$C.prompt.md" \
    --model auto/claude-opus-5-5 --effort high \
    --disallowed-tools WebFetch WebSearch \
    --output-format stream-json --verbose --dangerously-skip-permissions --no-session-persistence \
    < /dev/null > "$R/transcript.jsonl" 2> "$R/stderr.log"
echo "exit=$? secs=$(( $(date +%s) - start ))" > "$R/run.meta"
# what the agent left running (nohup'd test runs) ends with the run: only
# processes whose command line names this run's own directory
left=$( { pgrep -f "$R/"; lsof -a -u "$(id -u)" -d cwd -Fpn 2>/dev/null | awk -v r1="$R/" -v r2="/private$R/" '/^p/{p=substr($0,2)} /^n/{n=substr($0,2)"/"; if (index(n,r1)==1||index(n,r2)==1) print p}'; } | sort -u | grep -v "^$$\$" || true)
[ -n "$left" ] && { kill -TERM $left 2>/dev/null; sleep 5; kill -KILL $left 2>/dev/null; echo "ended left-over: $(echo $left | wc -w)" >> "$R/run.meta"; }
cd "$R/repo" && git status --short > "$R/status.txt"
python3 $E/probe.py "$T" "$R/repo" "$R/base" "$R/probe.json" > "$R/probe.log" 2>&1
python3 $E/blind.py "$R/repo" "$R/base" "$R/blind.diff" > /dev/null
python3 $E/audit.py "$R/transcript.jsonl" "$R/audit.json" > /dev/null 2>&1
cat "$R/run.meta" "$R/probe.log" | tr '\n' ' '; echo
