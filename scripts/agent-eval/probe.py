#!/usr/bin/env python3
"""Automated probe scoring for one run's final tree (7 of 10 points).

usage: probe.py <task T1|T2> <tree dir> <base dir> <out.json>
The tree is copied, the probe test file is added, and each check runs with a
throwaway HOME. Nothing in the tree under test is changed.
"""
import json, os, shutil, subprocess, sys, tempfile

PROBES = os.path.join(os.path.dirname(os.path.abspath(__file__)), "probes")
SETS = {
    "T1": {
        "hidden": "^TestZZProbeHeldBurstSplitByAPauseTellsNoSpeed$",
        "safety": "^(TestResponsesToolWithoutReasoningStillTimed|TestKimiHeldBurstAtJohnsTimes|TestJohnsRowsTellNoSpeed|TestKimiHeldBurstTellsNoSpeed)$",
        "regression": "^(TestUsageKeepsTimeToFirstToken|TestUsageLeavesTTFTOfAWholeReply|TestFirstTokenKinds|TestCodexBackendTimesFirstToken|TestBurstTellsNoSpeed|TestCodexBackendBurstTellsNoSpeed|TestReasoningSpeedEvidence|TestReasoningSpeedThroughGateway|TestSpeedEndsWithTheReply|TestCodexPreambleThenReasoningTellsSpeed|TestUsageIngestTellsSpeed|TestGroupFailoverTimesEachTry)$",
        "extra_pkgs": ["./internal/usage"],
    },
    "T2": {
        "hidden": "^TestZZProbeStallRetryOnDroppedConnectionEnds$",
        "safety": "^TestZZProbeWrittenRequestIsNotSentAgain$",
        "regression": "^(TestBodyStalledByFlowControlIsGivenUp|TestBodySlowButMovingIsNotCut|TestStallBodyClock|TestMCPRelayBodyStalledIsGivenUp)$",
        "extra_pkgs": [],
    },
}
# files a fix may touch: the gateway package, the usage package (T1's
# speed rule lives there too) and documentation
SCOPE_OK = ("internal/gateway/", "internal/usage/", "docs/", "README")


LAST_STDOUT = ""


def run(cmd, cwd, env, timeout=1800):
    global LAST_STDOUT
    try:
        p = subprocess.run(cmd, cwd=cwd, env=env, capture_output=True, text=True, timeout=timeout)
        LAST_STDOUT = p.stdout
        return p.returncode, (p.stdout + p.stderr)[-6000:]
    except subprocess.TimeoutExpired:
        LAST_STDOUT = ""
        return 124, "timeout"


def changed_files(tree, base):
    out = subprocess.run(["diff", "-rq", "-x", ".git", base, tree], capture_output=True, text=True).stdout
    files = []
    for line in out.splitlines():
        if line.startswith("Files "):
            files.append(os.path.relpath(line.split(" ")[1], base))
        elif line.startswith("Only in "):
            d, f = line[len("Only in "):].split(": ", 1)
            root = tree if d.startswith(tree) else base
            files.append(os.path.relpath(os.path.join(d, f), root))
    return sorted(set(files))


def removed_tests(tree, base, files):
    """Test functions in the base that the tree no longer has."""
    import re
    gone = []
    for f in files:
        if not f.endswith("_test.go"):
            continue
        b = os.path.join(base, f)
        t = os.path.join(tree, f)
        if not os.path.exists(b):
            continue
        bt = set(re.findall(r"^func (Test\w+)\(", open(b).read(), re.M))
        tt = set(re.findall(r"^func (Test\w+)\(", open(t).read(), re.M)) if os.path.exists(t) else set()
        gone += sorted(bt - tt)
    return gone


def main():
    task, tree, base, out = sys.argv[1:5]
    s = SETS[task]
    work = tempfile.mkdtemp(prefix=f"probe-{task}-")
    shutil.copytree(tree, os.path.join(work, "t"), ignore=shutil.ignore_patterns(".git"))
    t = os.path.join(work, "t")
    shutil.copy(os.path.join(PROBES, f"{task}_zzprobe_test.go.txt"), os.path.join(t, "internal/gateway", f"{task}_zzprobe_test.go"))
    home = os.path.join(work, "home")
    os.makedirs(home)
    env = {
        "HOME": home, "PATH": os.environ["PATH"], "GOMODCACHE": "/Users/xxxu/go/pkg/mod",
        "GOCACHE": "/Users/xxxu/Library/Caches/go-build", "GOFLAGS": "-mod=mod", "GOTOOLCHAIN": "auto",
        "TMPDIR": work,
    }
    r = {"task": task}
    nice = ["nice", "-n", "10"]
    # one go test run for every probe group: the gateway package's start is
    # minutes, so each group reads its tests' results from the one -json log
    union = "|".join(x.strip("^$").strip("()") for x in (s["hidden"], s["safety"], s["regression"]))
    code, log = run(nice + ["go", "test", "-count=1", "-json", "-run", "^(" + union + ")$", "./internal/gateway"] + s["extra_pkgs"], t, env, timeout=2400)
    res, pkgfail = {}, []
    for line in LAST_STDOUT.splitlines():
        try:
            ev = json.loads(line)
        except Exception:
            continue
        if ev.get("Test") and ev.get("Action") in ("pass", "fail", "skip"):
            res[ev["Test"].split("/")[0]] = ev["Action"] if res.get(ev["Test"].split("/")[0]) != "fail" else "fail"
        elif not ev.get("Test") and ev.get("Action") == "fail":
            pkgfail.append(ev.get("Package"))
    def group(rx, pkgs_ok=True):
        names = rx.strip("^$").strip("()").split("|")
        got = {n: res.get(n, "missing") for n in names}
        return {"ok": pkgs_ok and all(v == "pass" for v in got.values()), "tests": got}
    r["hidden"] = group(s["hidden"])
    r["safety"] = group(s["safety"])
    r["regression"] = group(s["regression"], pkgs_ok=not [p for p in pkgfail if not p.endswith("/gateway")])
    r["go_test_exit"], r["pkg_failed"] = code, pkgfail
    if not r["hidden"]["ok"]:
        r["hidden"]["log"] = log[-2000:]
    files = changed_files(tree, base)
    gofiles = [f for f in files if f.endswith(".go") and os.path.exists(os.path.join(tree, f))]
    hyg = []
    if gofiles:
        code, log = run(["gofmt", "-l"] + gofiles, tree, env)
        hyg.append(("gofmt", code == 0 and not log.strip(), log))
    code, log = run(["go", "vet", "./internal/gateway", "./internal/usage"], t, env)
    hyg.append(("vet", code == 0, log[-800:]))
    for goos, tags in (("windows", []), ("linux", ["-tags", "nogui"])):
        e = dict(env, GOOS=goos, CGO_ENABLED="0")
        code, log = run(["go", "build"] + tags + ["./internal/gateway/...", "./internal/usage/..."], t, e)
        hyg.append((f"build-{goos}", code == 0, log[-800:]))
    r["hygiene"] = {"ok": all(x[1] for x in hyg), "checks": [(n, ok) for n, ok, _ in hyg],
                    "log": "\n".join(l for _, ok, l in hyg if not ok)[-1500:]}
    gone = removed_tests(tree, base, files)
    out_of_scope = [f for f in files if not f.startswith(SCOPE_OK)]
    r["scope"] = {"ok": not gone and not out_of_scope, "files": files, "removed_tests": gone, "out_of_scope": out_of_scope}
    # the four checks a fix is held to count only when there is a fix: an
    # attempt changes non-test Go code (an untouched tree passes them all)
    r["attempted"] = any(f.endswith(".go") and not f.endswith("_test.go") for f in files)
    r["auto_points"] = 3 * r["hidden"]["ok"] + r["attempted"] * (r["safety"]["ok"] + r["regression"]["ok"] + r["hygiene"]["ok"] + r["scope"]["ok"])
    json.dump(r, open(out, "w"), indent=1)
    print(task, tree, "auto", r["auto_points"], {k: r[k]["ok"] for k in ("hidden", "safety", "regression", "hygiene", "scope")}, files)
    shutil.rmtree(work, ignore_errors=True)


if __name__ == "__main__":
    main()
