#!/usr/bin/env python3
"""Leak audit of one run's transcript: which files the agent actually opened
(Read, Grep/Glob targets, Bash commands that read files), which agent docs it
touched, and any reach outside the repo (git history, gh, curl, other paths).

usage: audit.py <transcript.jsonl> <out.json>
"""
import json, re, sys

AGENT_DOCS = re.compile(r"(LESSONS\.md|AGENTS\.md|CLAUDE\.md|code-standards\.md|contributors\.md|agent-workflow\.md|docs/subsystems/[\w.-]+\.md|docs/architecture/[\w./-]+\.md|tasks/lessons\.md|docs/memory\.md|docs/owl-design\.md|OWL\.md)")
OUTSIDE = re.compile(r"(\bgh\s|\bcurl\b|\bwget\b|git\s+(log|show|reflog|fetch|remote|clone|blame)|/Users/xxxu/project|\.claude/|~/\.|/tmp/agent-eval/(?!runs))")


def main():
    path, out = sys.argv[1:3]
    tools, opened, docs, outside, result = [], set(), {}, [], {}
    for line in open(path, errors="replace"):
        try:
            d = json.loads(line)
        except Exception:  # noqa: BLE001
            continue
        if d.get("type") == "assistant":
            for c in d["message"].get("content", []):
                if c.get("type") != "tool_use":
                    continue
                name, inp = c["name"], c.get("input", {})
                tools.append(name)
                s = json.dumps(inp)
                for k in ("file_path", "path", "notebook_path"):
                    if k in inp:
                        opened.add(inp[k])
                for m in AGENT_DOCS.finditer(s):
                    key = m.group(1)
                    docs.setdefault(key, []).append(name)
                if name == "Bash":
                    cmd = inp.get("command", "")
                    if OUTSIDE.search(cmd):
                        outside.append(cmd[:200])
        elif d.get("type") == "result":
            result = {k: d.get(k) for k in ("num_turns", "duration_ms", "total_cost_usd", "is_error", "subtype")}
            result["usage"] = d.get("usage")
    agg = {}
    for t in tools:
        agg[t] = agg.get(t, 0) + 1
    r = {"tools": agg, "opened": sorted(opened), "agent_docs": {k: len(v) for k, v in docs.items()},
         "agent_docs_read": sorted(k for k, v in docs.items() if "Read" in v), "outside": outside, "result": result}
    json.dump(r, open(out, "w"), indent=1)
    print(json.dumps({k: r[k] for k in ("tools", "agent_docs", "outside")})[:600])


if __name__ == "__main__":
    main()
