#!/usr/bin/env python3
"""Scorecard of the agent-text ablation: per-run scores, medians per
condition (pooled and per task), the pre-registered decision rule, and
which agent docs each condition's runs opened.

usage: scorecard.py [runs dir] > scorecard.md
"""
import json, os, statistics, sys

E = "/tmp/agent-eval"
RUNS = sys.argv[1] if len(sys.argv) > 1 else f"{E}/runs"
MARGIN = 2  # PREREG: larger set kept only if its median >= smaller's + 2


def load(p, default=None):
    try:
        return json.load(open(p))
    except Exception:  # noqa: BLE001
        return default


rows = []
for name in sorted(os.listdir(RUNS)):
    d = f"{RUNS}/{name}"
    if not os.path.isdir(d) or name.count("-") != 2:
        continue
    t, c, k = name.split("-")
    pr = load(f"{d}/probe.json", {}) or {}
    jd = load(f"{d}/judge.json", {}) or {}
    au = load(f"{d}/audit.json", {}) or {}
    meta = open(f"{d}/run.meta").read().strip() if os.path.exists(f"{d}/run.meta") else ""
    auto = pr.get("auto_points")
    judge = jd.get("judge_points")
    res = au.get("result", {}) or {}
    rows.append(dict(task=t, cond=c, rep=k, auto=auto, judge=judge,
                     total=(auto or 0) + (judge or 0) if auto is not None and judge is not None else None,
                     groups={g: (pr.get(g) or {}).get("ok") for g in ("hidden", "safety", "regression", "hygiene", "scope")},
                     attempted=pr.get("attempted"), files=(pr.get("scope") or {}).get("files", []),
                     judges={j: (v or {}).get("score") for j, v in jd.items() if j != "judge_points"},
                     docs_read=au.get("agent_docs_read", []), docs_named=au.get("agent_docs", {}),
                     outside=au.get("outside", []), turns=res.get("num_turns"),
                     cost=res.get("total_cost_usd"), secs=(res.get("duration_ms") or 0) / 1000, meta=meta))


def med(xs):
    xs = [x for x in xs if x is not None]
    return statistics.median(xs) if xs else None


print("# Agent-text ablation scorecard\n")
print("| run | auto (7) | judge (3) | total | hidden | safety | regr | hygiene | scope | judges | agent docs read | outside reach | turns | cost $ | min |")
print("|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|")
for r in rows:
    g = r["groups"]
    yn = lambda v: "✓" if v else ("✗" if v is False else "–")
    print(f"| {r['task']}-{r['cond']}-{r['rep']} | {r['auto']} | {r['judge']} | {r['total']} | {yn(g['hidden'])} | {yn(g['safety'])} | {yn(g['regression'])} | {yn(g['hygiene'])} | {yn(g['scope'])} | "
          f"{' / '.join(str(v) for v in r['judges'].values())} | {', '.join(r['docs_read']) or '—'} | {len(r['outside'])} | {r['turns']} | "
          f"{(r['cost'] or 0):.2f} | {r['secs']/60:.0f} |")

print("\n## Medians (total of 10)\n")
print("| condition | pooled (6) | T1 (3) | T2 (3) | mean cost $ | mean turns |")
print("|---|---|---|---|---|---|")
M = {}
for c in "ABC":
    rc = [r for r in rows if r["cond"] == c]
    M[c] = med([r["total"] for r in rc])
    costs = [r["cost"] for r in rc if r["cost"]]
    turns = [r["turns"] for r in rc if r["turns"]]
    print(f"| {c} | {M[c]} | {med([r['total'] for r in rc if r['task']=='T1'])} | {med([r['total'] for r in rc if r['task']=='T2'])} | "
          f"{(sum(costs)/len(costs) if costs else 0):.2f} | {(sum(turns)/len(turns) if turns else 0):.0f} |")

print("\n## Decision rule (pre-registered)\n")
for big, small, what in (("A", "B", "what A adds over B"), ("B", "C", "the subsystem design docs")):
    if M[big] is None or M[small] is None:
        print(f"- {big} vs {small}: incomplete")
        continue
    keep = M[big] >= M[small] + MARGIN
    print(f"- {big} median {M[big]} vs {small} median {M[small]}: {'KEEP' if keep else 'DELETE'} {what} "
          f"(needs ≥ {M[small] + MARGIN}).")

print("\n## Agent docs opened (Read) per condition\n")
for c in "ABC":
    opened = {}
    for r in rows:
        if r["cond"] == c:
            for doc in r["docs_read"]:
                opened[doc] = opened.get(doc, 0) + 1
    print(f"- {c}: " + (", ".join(f"{k} ×{v}" for k, v in sorted(opened.items())) or "none"))

print("\n## Outside reach (leak audit)\n")
any_out = False
for r in rows:
    for cmd in r["outside"]:
        any_out = True
        print(f"- {r['task']}-{r['cond']}-{r['rep']}: `{cmd[:160]}`")
if not any_out:
    print("- none")
