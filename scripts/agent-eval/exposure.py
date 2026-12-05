#!/usr/bin/env python3
"""Exposure of agent docs in one run beyond what it opened: which agent-doc
paths appear in tool results (grep hits, ls listings, cat output), and every
Bash command that names one. Reporting only; no score reads it.

usage: exposure.py <run dir>...   (prints one JSON line per run)
"""
import json, re, sys

DOC = re.compile(r"((?:\./)?(?:LESSONS\.md|AGENTS\.md|CLAUDE\.md|tasks/lessons\.md|docs/(?:code-standards|contributors|agent-workflow|memory|owl-design)\.md|docs/subsystems/[\w.-]+\.md|docs/architecture/[\w./-]+\.md))(:\d+)?")


def run(d):
    named, in_output, hits = {}, {}, {}
    for line in open(f"{d}/transcript.jsonl", errors="replace"):
        try:
            m = json.loads(line)
        except Exception:  # noqa: BLE001
            continue
        if m.get("type") == "assistant":
            for c in m["message"].get("content", []):
                if c.get("type") == "tool_use":
                    for x in DOC.finditer(json.dumps(c.get("input", {}))):
                        k = x.group(1).lstrip("./")
                        named[k] = named.get(k, 0) + 1
        elif m.get("type") == "user":
            for c in m["message"].get("content", []):
                if isinstance(c, dict) and c.get("type") == "tool_result":
                    body = c.get("content")
                    text = body if isinstance(body, str) else json.dumps(body)
                    for x in DOC.finditer(text):
                        k = x.group(1).lstrip("./")
                        in_output[k] = in_output.get(k, 0) + 1
                        if x.group(2):  # a grep hit with a line number: the doc's text was shown
                            hits[k] = hits.get(k, 0) + 1
    return {"run": d.rstrip("/").split("/")[-1], "named_in_commands": named, "paths_in_output": in_output, "grep_lines_shown": hits}


for d in sys.argv[1:]:
    print(json.dumps(run(d)))
