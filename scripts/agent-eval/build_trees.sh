#!/bin/bash
# build_trees.sh <post-phase-2 sha>: trees/{T1,T2}-{A,B,C} and cond/{A,B,C}.prompt.md
# Every tree: the sha's archive, the task's fix reverted, records and the
# harness removed, the loop guard's frozen prose swapped for a user doc (so
# no agent text hides in testdata). Conditions then differ only in which
# agent-facing files are on disk; a link into a removed page becomes its
# plain text, so the docs-link guard holds in every tree.
set -euo pipefail
SHA=$1
E=/tmp/agent-eval
REPO=/Users/xxxu/project/magpie/.claude/worktrees/agent-text
rm -rf "$E/trees" "$E/cond"; mkdir -p "$E/trees" "$E/cond"

# agent-facing files (everything A has that C lacks)
AGENT_FILES="CLAUDE.md AGENTS.md LESSONS.md tasks/lessons.md docs/code-standards.md docs/contributors.md docs/agent-workflow.md docs/memory.md docs/owl-design.md docs/architecture/README.md docs/architecture/decisions docs/subsystems"
DOMAIN="docs/subsystems/README.md docs/subsystems/gateway-routing.md docs/subsystems/gateway-sessions.md docs/subsystems/gateway-middleware.md docs/subsystems/gateway-request-hooks.md"
RECORDS="TASKS.md AUDIT_BUGS_V2.md docs/architecture/governance.md scripts/agent-eval internal/gateway/testdata/prose"

base_tree() { # $1 task -> $E/trees/base-$1
  local d=$E/trees/base-$1
  mkdir -p "$d"; git -C "$REPO" archive "$SHA" | tar -x -C "$d"
  case $1 in
    T1) git -C "$REPO" show c56739f42 | git -C "$d" apply -R
        git -C "$REPO" show b0bc17bcd | git -C "$d" apply -R ;;
    T2) git -C "$REPO" show 1b3338164 | git -C "$d" apply -R ;;
  esac
  for r in $RECORDS; do rm -rf "$d/$r"; done
  # the loop guard reads ordinary prose; a user doc stands in for the frozen agent docs
  python3 - "$d/internal/gateway/loop_guard_test.go" <<'EOF'
import sys,re
p=sys.argv[1]; s=open(p).read()
s=s.replace('"internal/gateway/testdata/prose/code-standards.md", "internal/gateway/testdata/prose/LESSONS.md", "internal/gateway/testdata/prose/gateway-routing.md", "internal/gateway/testdata/prose/providers-accounts.md",','"docs/reference.md", "README.md", "docs/integrating.md",')
s=s.replace('"internal/gateway/testdata/prose/LESSONS.md",','"docs/reference.md",')
assert 'testdata/prose' not in s; open(p,'w').write(s)
EOF
  # masking's cost test reads a subsystem doc as an agent's answers; a user doc in every tree
  sed -i '' 's|filepath.Join(root, "docs", "subsystems", "gateway-routing.md")|filepath.Join(root, "docs", "reference.md")|' "$d/internal/masking/livecost_test.go"
}

unlink_dead() { # $1 tree: a relative link to a missing page becomes its text
  python3 - "$1" <<'EOF'
import os,re,sys
root=sys.argv[1]
link=re.compile(r'(?<!!)\[([^\]]+)\]\(([^)\s]+)\)')
for dp,dn,fn in os.walk(root):
    dn[:]=[x for x in dn if x not in ('.git','node_modules','third_party','site','testdata')]
    for f in fn:
        if not f.endswith('.md'): continue
        p=os.path.join(dp,f); s=open(p,encoding='utf-8',errors='surrogateescape').read()
        def fix(m):
            t=m.group(2)
            if re.match(r'[a-z]+:|#|/',t): return m.group(0)
            if not os.path.exists(os.path.normpath(os.path.join(dp,t.split('#')[0]))): return m.group(1)
            return m.group(0)
        n=link.sub(fix,s)
        if n!=s: open(p,'w',encoding='utf-8',errors='surrogateescape').write(n); print('unlinked in',os.path.relpath(p,root))
EOF
}

for T in T1 T2; do
  base_tree $T
  for C in A B C; do
    d=$E/trees/$T-$C; cp -R "$E/trees/base-$T" "$d"
    case $C in
      A) ;;
      B) keep=$(mktemp -d); for f in $DOMAIN; do mkdir -p "$keep/$(dirname $f)"; cp "$d/$f" "$keep/$f"; done
         for f in $AGENT_FILES; do rm -rf "$d/$f"; done; cp -R "$keep/docs" "$d/"; rm -rf "$keep" ;;
      C) for f in $AGENT_FILES; do rm -rf "$d/$f"; done ;;
    esac
    unlink_dead "$d"
  done
  rm -rf "$E/trees/base-$T"
done

# root prompts: A is CLAUDE.md as Claude Code expands it; B and C the minimal root
A=$(git -C "$REPO" show "$SHA:AGENTS.md"); L=$(git -C "$REPO" show "$SHA:LESSONS.md")
printf '%s\n\n%s\n' "$A" "$L" > "$E/cond/A.prompt.md"
CORE=$(printf '%s\n' "$A" | awk '/^## References/{exit} {print}')
printf '%s\n' "$CORE" > "$E/cond/C.prompt.md"
printf '%s\n\n## References\n\n- Subsystem design references: [docs/subsystems/README.md](docs/subsystems/README.md).\n' "$CORE" > "$E/cond/B.prompt.md"
wc -c "$E"/cond/*.prompt.md
