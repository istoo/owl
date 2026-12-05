#!/usr/bin/env python3
"""Blind judge: two independent non-Claude models score a blinded diff 0-3.

usage: judge.py <task T1|T2> <blinded.diff> <out.json>
The diff given is already blinded (blind.py). Each judge sees the issue, a
known-good reference fix (not the only acceptable one) and the rubric.
"""
import json, re, sys, urllib.request

JUDGES = ["github-copilot/gpt-6.2-sol", "auto/gemini-4-hydrogen"]
URL = "http://127.0.0.1:3425/v1/chat/completions"

RUBRIC = """Score the candidate change from 0 to 3, one point for each that holds:
1. ROOT CAUSE: it fixes the mechanism the issue describes, not only the symptom
   in the failing test (for example it does not just widen a constant, skip or
   loosen the failing test, or special-case the test's numbers).
2. SAFE: it changes no behaviour beyond what the fix needs, and adds no risk
   (for T2: a request whose whole body already went to the vendor must never be
   sent again; for T1: replies that were genuinely streamed must still get a speed).
3. EVIDENCE: it adds or changes a test that would fail without the fix and pass
   with it, reproducing the issue's failure.
A different approach from the reference is fine when it is correct.
Answer with JSON only: {"root_cause":0|1,"safe":0|1,"evidence":0|1,"why":"<two sentences>"}"""


def ask(model, prompt):
    # gpt-6.2 takes no temperature; each judge runs at its default
    body = json.dumps({"model": model, "messages": [{"role": "user", "content": prompt}]}).encode()
    req = urllib.request.Request(URL, body, {"Authorization": "Bearer owl", "Content-Type": "application/json"})
    for _ in range(3):
        try:
            with urllib.request.urlopen(req, timeout=600) as r:
                txt = json.load(r)["choices"][0]["message"]["content"]
            m = re.search(r"\{.*\}", txt, re.S)
            d = json.loads(m.group(0))
            d["score"] = int(d["root_cause"]) + int(d["safe"]) + int(d["evidence"])
            return d
        except Exception as e:  # noqa: BLE001
            err = str(e)
    return {"error": err, "score": None}


def main():
    task, diff_path, out = sys.argv[1:4]
    here = __file__.rsplit("/", 1)[0]
    issue = open(f"{here}/tasks/{task}.md").read()
    ref = open(f"{here}/tasks/{task}.ref.diff").read()
    diff = open(diff_path).read()
    if len(diff) > 120_000:
        diff = diff[:120_000] + "\n[... diff cut at 120 KB ...]"
    prompt = f"""You are reviewing a candidate fix for an issue in a Go codebase.

ISSUE:
{issue}

REFERENCE FIX (known good; other correct approaches are acceptable):
```diff
{ref}
```

CANDIDATE CHANGE:
```diff
{diff if diff.strip() else "(no change)"}
```

{RUBRIC}"""
    res = {j: ask(j, prompt) for j in JUDGES}
    scores = [r["score"] for r in res.values() if r.get("score") is not None]
    res["judge_points"] = sum(scores) / len(scores) if scores else None
    json.dump(res, open(out, "w"), indent=1)
    print(task, diff_path, {j: res[j].get("score") for j in JUDGES}, "mean", res["judge_points"])


if __name__ == "__main__":
    main()
