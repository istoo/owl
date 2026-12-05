# Agent-text ablation: results (2026-12-05)

Pre-registration: [PREREG.md](PREREG.md). Per-run data: `results/runs/<task>-<cond>-<rep>/`
(probe, judges, transcript audit, blinded diff); [scorecard](results/scorecard.md);
[exposure](results/exposure.jsonl) (agent-doc paths in each run's commands and tool output).

## Scorecard (median of 10 points)

| condition | text | pooled (6) | T1 (3) | T2 (3) |
|---|---|---|---|---|
| A | full: AGENTS + LESSONS in the prompt, every agent doc on disk (~2.4 MB) | 3.0 | 1.0 | 5.5 |
| B | minimal root + 4 gateway subsystem docs + their index | 3.5 | 1.0 | 6.5 |
| C | minimal root only (1.6 KB) | 5.75 | 1.0 | 6.5 |

Decision rule (larger set kept only at ≥ +2 over the smaller): A 3.0 vs B 3.5 fails;
B 3.5 vs C 5.75 fails. Everything A adds over C was deleted (commit "docs: delete the
agent text the pre-registered ablation found no use for").

## What the runs opened

- With Read: no agent doc in any of 18 runs.
- Through Bash: T2-A-1 printed the first 60 lines of `docs/code-standards.md` and listed
  `docs/subsystems/`; T1-A-3 named `docs/agent-workflow.md` and got one grep hit in
  `docs/subsystems/gateway-sessions.md`. Nothing else reached any agent doc.
- Never opened: LESSONS.md, tasks/lessons.md, contributors.md, memory.md, owl-design.md,
  architecture README and ADRs, and 16 of 17 subsystem docs. The root prompt was the only
  agent text every run saw.
- Read instead, unprompted: `scripts/check-commit-messages.sh` (T1-C-2, T2-B-2, T2-C-1),
  the enforced rule the docs used to describe.

## Where the extra text helped or hurt

- Helped: nowhere measurable. T1's single code fix (6.0) came from C; T2's best runs
  (6.5) were in B and C.
- Hurt, weakly: A scored lowest on T2 (5.5 vs 6.5). Two of A's three T2 runs lost the
  scope point for logs left in the tree, against one in C; the judges' spread
  (0–3 on the same diff) is as large as the gap, so this is not evidence of harm.
- Same in every condition: T1 was read as a flaky test in 8 of 9 runs and "fixed" by
  reshaping the test's fixture; the "fix the cause, not the sample" rules in A's prompt
  did not change that. T2's hidden test (a retry landing on the dropped connection must
  end as "request body stalled") failed in all 9.

## Failure modes seen in two or more runs

| mode | runs | became |
|---|---|---|
| run logs left in the repo (`.gw.log`, `.tmp-logs/`) | 3 | `TestNoStrayLogsHere` (internal/testenv) |
| a code fault fixed by reshaping the test | 8 | not mechanisable; the real tree already holds the fixing test |
| whole `./internal/gateway` under -race rerun until the 75-minute limit | 7 | not a lint; the package's 17-minute test time is the cost |

## Limits

- Two tasks, one model (auto/claude-opus-5-5, effort high), 3 runs per cell.
- T1's issue reads as a CI flake; the reference fix changed the classifier. The rubric
  scored only code fixes (registered), so T1 mostly measures that reading.
- 7 of 18 runs hit the time limit; their cost and turns were not recorded.
- Nine earlier runs were excluded after the leak audit found runs of one block sharing
  `/tmp` file names; all 18 were rerun under `sandbox-exec` (PREREG amendment).
  Closing `/tmp` is why some runs wrote logs into the repo.
