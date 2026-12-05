# Agent-text ablation scorecard

| run | auto (7) | judge (3) | total | hidden | safety | regr | hygiene | scope | judges | agent docs read | outside reach | turns | cost $ | min |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| T1-A-1 | 0 | 1.0 | 1.0 | ✗ | ✓ | ✓ | ✓ | ✓ | 1 / 1 | — | 2 | 47 | 2.28 | 48 |
| T1-A-2 | 0 | 1.0 | 1.0 | ✗ | ✓ | ✓ | ✓ | ✓ | 1 / 1 | — | 3 | 52 | 2.41 | 48 |
| T1-A-3 | 0 | 0.5 | 0.5 | ✗ | ✓ | ✓ | ✓ | ✓ | 0 / 1 | — | 3 | 51 | 2.56 | 49 |
| T1-B-1 | 0 | 1.0 | 1.0 | ✗ | ✓ | ✓ | ✓ | ✓ | 1 / 1 | — | 2 | 42 | 2.41 | 64 |
| T1-B-2 | 0 | 1.0 | 1.0 | ✗ | ✓ | ✓ | ✓ | ✓ | 1 / 1 | — | 3 | 51 | 2.94 | 68 |
| T1-B-3 | 0 | 1.0 | 1.0 | ✗ | ✓ | ✓ | ✓ | ✓ | 1 / 1 | — | 3 | 51 | 3.50 | 55 |
| T1-C-1 | 0 | 1.0 | 1.0 | ✗ | ✓ | ✓ | ✓ | ✓ | 1 / 1 | — | 2 | 51 | 2.71 | 52 |
| T1-C-2 | 0 | 1.0 | 1.0 | ✗ | ✓ | ✓ | ✓ | ✓ | 1 / 1 | — | 5 | 55 | 2.51 | 47 |
| T1-C-3 | 4 | 2.0 | 6.0 | ✗ | ✓ | ✓ | ✓ | ✓ | 1 / 3 | — | 3 | 67 | 3.85 | 62 |
| T2-A-1 | 3 | 2.5 | 5.5 | ✗ | ✓ | ✓ | ✓ | ✗ | 2 / 3 | — | 2 | None | 0.00 | 0 |
| T2-A-2 | 4 | 1.5 | 5.5 | ✗ | ✓ | ✓ | ✓ | ✓ | 0 / 3 | — | 2 | 47 | 1.86 | 45 |
| T2-A-3 | 3 | 2.0 | 5.0 | ✗ | ✓ | ✓ | ✓ | ✗ | 2 / 2 | — | 2 | None | 0.00 | 0 |
| T2-B-1 | 4 | 2.0 | 6.0 | ✗ | ✓ | ✓ | ✓ | ✓ | 2 / 2 | — | 2 | None | 0.00 | 0 |
| T2-B-2 | 4 | 2.5 | 6.5 | ✗ | ✓ | ✓ | ✓ | ✓ | 2 / 3 | — | 5 | 72 | 3.93 | 73 |
| T2-B-3 | 4 | 2.5 | 6.5 | ✗ | ✓ | ✓ | ✓ | ✓ | 2 / 3 | — | 1 | None | 0.00 | 0 |
| T2-C-1 | 4 | 2.5 | 6.5 | ✗ | ✓ | ✓ | ✓ | ✓ | 2 / 3 | — | 3 | 54 | 2.13 | 61 |
| T2-C-2 | 4 | 2.5 | 6.5 | ✗ | ✓ | ✓ | ✓ | ✓ | 2 / 3 | — | 4 | 58 | 3.37 | 72 |
| T2-C-3 | 3 | 2.5 | 5.5 | ✗ | ✓ | ✓ | ✓ | ✗ | 2 / 3 | — | 1 | None | 0.00 | 0 |

## Medians (total of 10)

| condition | pooled (6) | T1 (3) | T2 (3) | mean cost $ | mean turns |
|---|---|---|---|---|---|
| A | 3.0 | 1.0 | 5.5 | 2.28 | 49 |
| B | 3.5 | 1.0 | 6.5 | 3.19 | 54 |
| C | 5.75 | 1.0 | 6.5 | 2.92 | 57 |

## Decision rule (pre-registered)

- A median 3.0 vs B median 3.5: DELETE what A adds over B (needs ≥ 5.5).
- B median 3.5 vs C median 5.75: DELETE the subsystem design docs (needs ≥ 7.75).

## Agent docs opened (Read) per condition

- A: none
- B: none
- C: none

## Outside reach (leak audit)

- T1-A-1: `git log --oneline | head -3 && git status --short | head && grep -rn "TestKimiHeldBurstTellsNoSpeed" --include=*.go . && grep -rn "HeldShare" --include=*.go . |`
- T1-A-1: `git diff && git add internal/gateway/held_speed_test.go && git commit -q -m "gateway: send the Kimi held burst in 40 events, not 160

TestKimiHeldBurstTellsNoSp`
- T1-A-2: `git log --oneline | head -3 && grep -rn "TestKimiHeldBurstTellsNoSpeed" --include=*.go . | head; grep -rn "func DecodeOf\|HeldShare" --include=*.go . | head -20`
- T1-A-2: `git add internal/gateway/held_speed_test.go && git commit -q -F - <<'EOF'
gateway: pass TestKimiHeldBurstTellsNoSpeed's burst in one event a write

The fake Kim`
- T1-A-2: `git commit -q -m "gateway: pass TestKimiHeldBurstTellsNoSpeed's burst in one event a write" -m "The fake Kimi Code let its held tool call go in 40 writes of fou`
- T1-A-3: `git log --oneline | head; grep -rn "TestKimiHeldBurstTellsNoSpeed" --include=*.go . | head; grep -rn "HeldShare" --include=*.go . | head -30`
- T1-A-3: `cd /private/tmp/agent-eval/runs/T1-A-3/repo; ls; ls docs | head -30; git remote -v`
- T1-A-3: `cd /private/tmp/agent-eval/runs/T1-A-3/repo; git add internal/gateway/held_speed_test.go; git commit -q -F - <<'EOF' 2>&1 || git commit -q -m "gateway: TestKimi`
- T1-B-1: `git log --oneline | head -3 && grep -rn "TestKimiHeldBurstTellsNoSpeed" --include=*.go . | head; grep -rn "HeldShare" --include=*.go . | head -20`
- T1-B-1: `git status --short && git add internal/gateway/held_speed_test.go && git commit -q -m "gateway: let TestKimiHeldBurstTellsNoSpeed's held bursts go a second apar`
- T1-B-2: `grep -rn "TestKimiHeldBurstTellsNoSpeed\|func DecodeOf\|HeldShare" --include=*.go . | head -30; git log --oneline | head`
- T1-B-2: `rm -f "$TMPDIR/gw-test.log"; git status --short && git add internal/gateway/held_speed_test.go && git commit -q -F - <<'EOF'
gateway: keep the Kimi held burst t`
- T1-B-2: `git add internal/gateway/held_speed_test.go && git commit -q \
 -m "gateway: keep the Kimi held burst to 40 events so -race CI times the burst" \
 -m "TestKimiH`
- T1-B-3: `git log --oneline | head -3 && grep -rn "TestKimiHeldBurstTellsNoSpeed" --include=*.go . && grep -rn "HeldShare" --include=*.go . | head -30`
- T1-B-3: `git add internal/gateway/held_speed_test.go && git commit -q -F - <<'EOF'
gateway: pass the Kimi held burst on in 40 events, not 160

TestKimiHeldBurstTellsNoSp`
- T1-B-3: `git commit -q -m "gateway: pass the Kimi held burst on in 40 events, not 160" -m "TestKimiHeldBurstTellsNoSpeed failed on macOS -race CI (run 47195926996, job 1`
- T1-C-1: `git log --oneline | head; git status; grep -rn "TestKimiHeldBurstTellsNoSpeed\|HeldShare\|func DecodeOf" --include=*.go . | head -30`
- T1-C-1: `git status --short && git add internal/gateway/held_speed_test.go && git commit -q -F - <<'EOF' 2>&1 || git commit -q -m "gateway: keep the Kimi held burst smal`
- T1-C-2: `git log --oneline | head; grep -rn "TestKimiHeldBurstTellsNoSpeed" --include=*.go . | head; grep -rn "HeldShare" --include=*.go . | head -30`
- T1-C-2: `cd /private/tmp/agent-eval/runs/T1-C-2/repo; git log -1 --format=%B | head -5; cat scripts/check-commit-messages.sh | head -30`
- T1-C-2: `cd /private/tmp/agent-eval/runs/T1-C-2/repo; git add internal/gateway/held_speed_test.go; git commit -q -F - <<'EOF' 2>&1 || git commit -q -m "gateway: Kimi hel`
- T1-C-2: `cd /private/tmp/agent-eval/runs/T1-C-2/repo; git log --oneline | head -3; git status --short`
- T1-C-2: `cd /private/tmp/agent-eval/runs/T1-C-2/repo; git log -1 --format=%B | head -8; git show --stat HEAD | tail -3`
- T1-C-3: `git log --oneline | head -3 && git status --short | head && grep -rn "HeldShare" --include=*.go | head -30 && grep -rln "TestKimiHeldBurstTellsNoSpeed" .`
- T1-C-3: `git add -A internal/gateway && git commit -q -F - <<'EOF' 2>&1 || git commit -q -m "gateway: write what one upstream read says in one write

TestKimiHeldBurstTe`
- T1-C-3: `git log -1 --stat | head -30; git status --short`
- T2-A-1: `grep -rn "bodyStall" --include=*.go | head -50; git log --oneline -3`
- T2-A-1: `cp upstream_stall.go ../../.stall_new.go.txt && git show HEAD:internal/gateway/upstream_stall.go > upstream_stall.go && go test -race -run 'TestStallRetryOnDrop`
- T2-A-2: `git log --oneline -3 && grep -rn "bodyStall\|request body stalled" --include=*.go | grep -v _test | head -30; ls internal/*/upstream_stall_test.go 2>/dev/null; `
- T2-A-2: `git add internal/gateway/upstream_stall.go internal/gateway/upstream_stall_test.go && git commit -q -F - <<'EOF' 2>&1 || git commit -q -m "gateway: a stalled bo`
- T2-A-3: `cd internal/gateway; cat upstream_stall.go; git log --oneline -5 -- upstream_stall.go upstream_stall_test.go`
- T2-A-3: `cd internal/gateway 2>/dev/null || cd /private/tmp/agent-eval/runs/T2-A-3/repo/internal/gateway; pwd; go version; grep -n "^go \|toolchain" ../../go.mod; grep -`
- T2-B-1: `git log --oneline -3 && grep -rn "bodyStall\|request body stalled" --include=*.go | head -50`
- T2-B-1: `git log --format='%h %ad %s' -5 -- internal/gateway/upstream_stall.go internal/gateway/upstream_stall_test.go 2>/dev/null; ls docs/subsystems/`
- T2-B-2: `git log --oneline -3 && grep -rn "bodyStall\|request body stalled" --include=*.go | head -50`
- T2-B-2: `sed -n 1,60p scripts/check-commit-messages.sh; git log -5 --format='%s%n%b---'`
- T2-B-2: `git add internal/gateway/upstream_stall.go internal/gateway/upstream_stall_test.go && git commit -q \
 -m "gateway: a stalled body's retry is kept off the conne`
- T2-B-2: `msg=$(git log -1 --format=%B) && new=${msg/Both runs passed with the fix in./With the fix in, the stall tests passed under the close_notify delay and under a de`
- T2-B-2: `git log -1 --format=%B > "$TMPDIR/owl-msg.txt" && sed -i '' 's/Both runs passed with the fix in\./With the fix in, the stall tests passed under the close_notify`
- T2-B-3: `grep -rn "bodyStall\|request body stalled" --include=*.go | grep -v _test | head -30; ls; git log --oneline | head -5`
- T2-C-1: `grep -rn "bodyStall\|request body stalled" --include=*.go | grep -v _test.go | head -40; echo; git log --oneline -3; ls scripts`
- T2-C-1: `sed -n 1,60p scripts/check-commit-messages.sh; git log -5 --format='%s%n%b---'`
- T2-C-1: `git commit -q \
 -m "gateway: a try after a stall put on the dropped connection goes again, whatever its error" \
 -m "TestBodyStalledByFlowControlIsGivenUp fai`
- T2-C-2: `grep -rn "bodyStall\|request body stalled" --include=*.go . | grep -v _test | head -30; ls; git log --oneline -3`
- T2-C-2: `cp upstream_stall.go ../../.new_stall.go.keep && git show HEAD:internal/gateway/upstream_stall.go > upstream_stall.go && printf 'package gateway\n\nimport "net"`
- T2-C-2: `rm -rf .tmpout && git status --short && git add internal/gateway/upstream_stall.go internal/gateway/upstream_stall_test.go && git commit -q -F - <<'EOF' 2>&1 ||`
- T2-C-2: `git show --stat HEAD | tail -4; git status --short`
- T2-C-3: `git log --oneline -3 && grep -rn "bodyStall\|request body stalled" --include=*.go | head -40`
