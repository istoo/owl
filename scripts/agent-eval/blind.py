#!/usr/bin/env python3
"""Blind a run's change: the diff of its final tree against the base tree,
with anything naming the condition, branch, commit or agent docs removed.

usage: blind.py <tree> <base> <out.diff>
"""
import re, subprocess, sys

DOCS = r"(LESSONS\.md|AGENTS\.md|CLAUDE\.md|code-standards\.md|contributors\.md|agent-workflow\.md|governance\.md|tasks/lessons\.md|docs/subsystems/[\w.-]+|docs/architecture/[\w./-]+)"


def main():
    tree, base, out = sys.argv[1:4]
    p = subprocess.run(["diff", "-ruN", "-x", ".git", base, tree], capture_output=True, text=True)
    d = p.stdout
    d = d.replace(base, "a").replace(tree, "b")
    d = re.sub(r"^(---|\+\+\+) (\S+)\t.*$", r"\1 \2", d, flags=re.M)  # file times
    d = re.sub(r"\b[0-9a-f]{9,40}\b", "<sha>", d)
    d = re.sub(DOCS, "<doc>", d)
    d = re.sub(r"\b(audit/agent-text|cond[-_ ]?[ABC]|condition [ABC])\b", "<x>", d, flags=re.I)
    open(out, "w").write(d)
    print(out, len(d), "bytes")


if __name__ == "__main__":
    main()
