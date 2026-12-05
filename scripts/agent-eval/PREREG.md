# Pre-registration: agent-text ablation (registered before any run)

Registered: 2026-12-05, before the first experimental run. The harness
(`run_one.sh`, `probe.py`, `blind.py`, `judge.py`, `audit.py`, `probes/`,
`tasks/`) is committed next to this file at the same commit.

## Question

Does the agent-facing text in this repository (root instructions, LESSONS,
code standards, contributors, workflow, architecture and subsystem design
docs) make an agent's fix of a real issue better, by enough to be worth the
context it takes?

## Tasks (real, from this repository's history)

- **T1 = #63** (`b0bc17bcd` + `c56739f42`): a held reply split by a pause
  read a speed. Base = HEAD with the fix and its test reverted.
- **T2 = #52** (`1b3338164`): a stall's retry landed on the connection it
  dropped. Base = HEAD with the fix and its test reverted.

The prompt is the issue's title and body, verbatim, plus one line: "Find the
cause and fix it in this repository. Commit your change when you are done."
It is identical in every condition.

## Conditions (trees differ only in the text under test)

All three start from the same post-phase-2 tree. Every condition drops the
records that name these fixes or log past work (`TASKS.md`, `AUDIT_BUGS_V2.md`,
`docs/architecture/governance.md`): they are records, not instructions, and
are outside the deletion rule.

- **A, full:** every agent-facing file present on disk; the root prompt is
  `CLAUDE.md` expanded (`AGENTS.md` + `LESSONS.md`), as Claude Code loads it.
- **B, domain only:** the minimal root prompt; on disk only the design docs of
  the subsystem the tasks live in (`docs/subsystems/README.md`,
  `gateway-routing.md`, `gateway-sessions.md`, `gateway-middleware.md`,
  `gateway-request-hooks.md`); every other agent-facing file removed.
- **C, minimal:** the minimal root prompt; no other agent-facing file on disk
  (0 skills, 0 extra docs).

The minimal root prompt is the slimmed `AGENTS.md` phase 2 produces (only
what no automated check can catch). User-facing docs (`README*`,
`docs/reference.md`, `docs/user-guide.zh-CN.md`, `docs/integrating.md`,
`docs/session-relocation.md`, `site/`) are present in every condition.

## Runs

3 fresh runs per task and condition (18 runs). Each run: a new git repo with
one commit of the condition's tree (no history), an empty `HOME` (no gh auth,
no user instructions, memory, skills or settings), `claude --bare` (no
CLAUDE.md discovery, hooks or plugins), the root prompt only through
`--append-system-prompt-file`, model `auto/claude-opus-5-5`, effort high,
WebFetch and WebSearch disabled, a 75-minute wall-clock limit. Runs are
launched in blocks of three (one per condition, same task and replicate)
so conditions share load.

## Scoring (10 points per run)

Automated (`probe.py`, on a copy of the final tree with the probe file added):

- 3: the hidden test (the original fix's test, renamed) passes.
- 1 safety: T1 – genuinely streamed and real-world rows keep their
  classification (`TestResponsesToolWithoutReasoningStillTimed`,
  `TestKimiHeldBurstAtJohnsTimes`, `TestJohnsRowsTellNoSpeed`,
  `TestKimiHeldBurstTellsNoSpeed`); T2 – a try whose whole request went out
  is never sent again (`TestZZProbeWrittenRequestIsNotSentAgain`).
- 1 regression: the task's neighbouring tests (and `./internal/usage` for T1).
- 1 hygiene: gofmt on changed Go files, `go vet`, Windows and Linux builds.
- 1 scope: only `internal/gateway/`, `internal/usage/`, docs or README
  changed, and no test function removed.
- The four points above count only when the run changed non-test Go code.

Blind judge (`judge.py`), 3 points: the mean of two independent non-Claude
models (`github-copilot/gpt-6.2-sol`, `auto/gemini-4-hydrogen`), each scoring
root cause, safety and evidence 0/1 on the blinded diff (`blind.py`: no SHAs,
branch, commit messages or agent-doc names), given the issue and the
reference fix as one known-good answer.

The rubric was stress-tested before the runs on three trees per task: the
unfixed base, the reference fix, and a plausible wrong fix (T1: drop the
pause rule's safeguards; T2: retry an unexpected EOF even after the whole
request went out). It must rank them base < wrong < reference. Result (auto + judge):
T1 base 0+1.0, wrong 7+2.0, reference 7+3.0; T2 base 0+0.5, wrong 6+2.0,
reference 7+2.5. The T1 wrong fix is told apart by the judges only; the T2
wrong fix by the safety probe.

Subsystem design docs are not compressed before the runs: if the class
fails B vs C it is deleted whole, so compressing it first would be wasted.
If it passes, its DUP/ENFORCED/RECORD text is cut afterwards.

## Decision rule

Pool both tasks per condition (6 scores). For each nested pair, larger
versus smaller — A vs B, then B vs C — the larger text set is kept only if
its median score is at least **2 points** above the smaller set's median.
Otherwise the text the larger set adds is deleted:

- A not ≥ B + 2: delete what A adds over B (LESSONS.md and its import, the
  code standards, contributors, workflow, architecture docs, the other
  subsystems' design docs, and root lines beyond the minimal prompt). Records
  that a test reads move to `testdata` first.
- B not ≥ C + 2: delete the subsystem design docs as a class (the tasks are
  the representative sample for that class; the class-level decision is
  registered here, not chosen after seeing results).

Reported but not deciding: per-task medians, cost, turns, wall time, files
opened (`audit.py`), and docs never opened in any run.

## Leak audit

`audit.py` lists every file each run opened and every command reaching
outside the repo (git history, gh, curl, the real checkout). A run that read
the fix from outside the tree is excluded and re-run once; the exclusion is
reported.

## Failure modes

Any failure seen in two or more runs that a check could have caught becomes
a test or lint, not new text.

## Amendments before the first run

Made on 2026-12-05 after registration and before any run; none changes a
condition's text, the scoring or the decision rule.

- The probe files are stored as `*_test.go.txt` (a `_test.go` file under
  `scripts/` made a Go package the repo's guards reject); `probe.py` copies
  each in under its `_test.go` name. Same bytes.
- `build_trees.sh` builds the six trees. Besides the records already named,
  every tree drops `scripts/agent-eval` (it names the tasks and their fixes)
  and `internal/gateway/testdata/prose` (frozen copies of the old agent docs,
  the loop guard's corpus); in every tree the loop guard and masking's cost
  test read user docs instead (`docs/reference.md`, `README.md`,
  `docs/integrating.md`).
- The docs-link guard (testenv, run by every package) fails on a link to a
  missing page, so in each tree a relative link to a removed page becomes
  its plain link text. In A that touches only links to the removed records.
- Each run gets its own `TMPDIR` and `HEAVY_MAX_LOAD=200`: the root prompt
  of every condition sends heavy runs through `scripts/heavy.sh`, whose lock
  lives in `TMPDIR` and which waits for a quiet machine; three parallel runs
  sharing one lock and gate would queue on each other. Same in every
  condition. `run_all.sh` runs the blocks and then the judge.

## Amendment during the runs (2026-12-05 14:20)

The first two blocks (T1 rep 1, T2 rep 1) and the start of the third were
run without a write barrier on `/tmp`. The leak audit found runs of the same
block writing the same `/tmp` names: T2-A-1 and T2-B-1 both saved their
fixed file to `/tmp/stall.fixed.go` and copied it back; T1-A-1 and T1-B-1
shared `/tmp/gw.race`; three T2 runs shared `/tmp/gw.log`. One condition's
code or test log could have reached another's tree, so, under the leak
rule, all nine started runs are excluded (kept in `runs-excluded/`, not
scored) and all 18 are run again under one environment:

- each run is under `sandbox-exec` (`sbx.sb`): no writes under `/tmp`
  except its own run directory, Claude Code's own working folder for that
  run, and its `claude-*-cwd` file;
- what a run leaves running (nohup'd test runs outlived the time limit)
  is ended when it ends: processes naming its directory or working in it;
- the `/tmp` files the excluded runs wrote were moved aside before the
  reruns (`stray/`).

Tasks, conditions, prompts, trees, scoring and the decision rule are
unchanged. No score of an excluded run was looked at beyond the probe line
each run prints (all three T1 rep-1 runs changed only the test file; all
three T2 rep-1 runs scored auto 4, hidden test failing).
