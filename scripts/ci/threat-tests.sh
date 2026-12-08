#!/usr/bin/env bash
# Threat-model check (Softhouse 3.1). A protected task's `threats` list says
# which attacks the task must defend against, each with the exact title of
# the test that proves the defence. Two R20261119 runs on a protocol project
# failed 5 of 7 protected tasks' first independent review on attacks nobody
# had written down (signer-claimed time, post-dated votes, a cancelled version
# resurrected, a late finish that defeated a veto, one sender evicting
# another's entries); the reviews found them by probing. This turns the probe
# list into a plan-time contract and a mechanical check.
#
# Usage:
#   scripts/ci/threat-tests.sh --plan <tasks.json>
#       every protected task has a threat model, every row is complete, its
#       class is known, and its test title appears in the task's Done when line;
#       (3.1.2) no task's Done when line pipes into grep -q / --quiet
#   scripts/ci/threat-tests.sh <tasks.json> <task-id> <base-ref> <branch>
#       every threat row's test title is ADDED by the branch, in a test file
#
# Exit 0 = pass, 1 = a finding (printed), 2 = usage / unreadable input /
# unresolvable ref (a setup error, never a verdict).
#
# Env: TEST_FILE_PATTERN  regex for test files (default: Go, JS/TS, Python, Rust, JVM)
set -uo pipefail
command -v python3 >/dev/null 2>&1 || { echo "threat-tests: python3 not found" >&2; exit 2; }
python3 - "$@" <<'PY'
import json, os, re, subprocess, sys

CLASSES = {"time", "replay", "flood", "equivocation", "threshold",
           "partial-failure", "authz", "leak", "other"}
TEST_RX = re.compile(os.environ.get("TEST_FILE_PATTERN",
    r"(_test\.go|\.test\.[cm]?[jt]sx?|\.spec\.[cm]?[jt]sx?|(^|/)test_[^/]*\.py|_test\.py|(^|/)tests?/.*\.rs|Test[^/]*\.(java|kt))$"))

def usage(msg):
    sys.stderr.write("threat-tests: %s\n" % msg); sys.exit(2)

args = sys.argv[1:]
if not args:
    usage("usage: threat-tests.sh --plan <tasks.json> | <tasks.json> <task-id> <base-ref> <branch>")

def load(path):
    try:
        with open(path) as f: return json.load(f)
    except Exception as e:
        usage("cannot read %s: %s" % (path, e))

def done_when(task):
    d = task.get("description") or ""
    i = d.rfind("Done when:")
    return d[i:] if i >= 0 else ""

if args[0] == "--plan":
    if len(args) != 2: usage("--plan takes one argument: the tasks.json path")
    plan = load(args[1]); bad = []
    for t in plan.get("tasks", []):
        # v3.1.2 plan lint, every task: a Done when line run under pipefail must not pipe
        # into grep -q / --quiet (grep exits at the first match, the writer gets EPIPE and a
        # passing check exits non-zero; R20261122-p0d blocked a finished task on this alone).
        line = re.search(r"(?m)^Done when: (.+)$", t.get("description") or "")
        if line and re.search(r"\|\s*e?grep\s+(-[A-Za-z]*q[A-Za-z]*|--quiet|--silent)\b", line.group(1)):
            bad.append("%s: Done when pipes into grep -q (EPIPE under pipefail); use grep -E '...' >/dev/null" % t.get("id"))
        if not t.get("protected"): continue
        rows = t.get("threats")
        if not rows:
            bad.append("%s: protected task without a threat model (threats: [])" % t.get("id")); continue
        dw = done_when(t)
        for n, r in enumerate(rows, 1):
            for k in ("class", "attack", "defence", "test"):
                if not str(r.get(k, "")).strip():
                    bad.append("%s threat %d: missing %s" % (t.get("id"), n, k))
            if r.get("class") and r["class"] not in CLASSES:
                bad.append("%s threat %d: unknown class %r (use %s)" % (t.get("id"), n, r["class"], ", ".join(sorted(CLASSES))))
            if r.get("test") and r["test"] not in dw:
                bad.append("%s threat %d: test %r is not named in the Done when line" % (t.get("id"), n, r["test"]))
    for b in bad: print(b)
    n = sum(len(t.get("threats") or []) for t in plan.get("tasks", []) if t.get("protected"))
    print("threat-tests --plan: %d finding(s), %d threat rows" % (len(bad), n))
    sys.exit(1 if bad else 0)

if len(args) != 4: usage("expected <tasks.json> <task-id> <base-ref> <branch>")
path, tid, base, branch = args
plan = load(path)
task = next((t for t in plan.get("tasks", []) if t.get("id") == tid), None)
if task is None: usage("no task %r in %s" % (tid, path))
for ref in (base, branch):
    r = subprocess.run(["git", "rev-parse", "--verify", "--quiet", ref + "^{commit}"], capture_output=True, text=True)
    if r.returncode != 0: usage("not a commit: %s" % ref)
rows = task.get("threats") or []
if not rows:
    if task.get("protected"):
        print("%s: protected task without a threat model" % tid); sys.exit(1)
    print("threat-tests: %s has no threat rows (not protected)" % tid); sys.exit(0)
diff = subprocess.run(["git", "diff", "--unified=0", "%s...%s" % (base, branch)], capture_output=True, text=True)
if diff.returncode != 0: usage("git diff failed: %s" % diff.stderr.strip()[:200])
added, cur = [], None
for line in diff.stdout.splitlines():
    if line.startswith("+++ "):
        p = line[4:]; cur = p[2:] if p.startswith("b/") else None; continue
    if line.startswith("+") and not line.startswith("+++") and cur and TEST_RX.search(cur):
        added.append(line[1:])
blob = "\n".join(added)
missing = [r for r in rows if r.get("test") and r["test"] not in blob]
for r in missing:
    print("%s: no added test titled %r (%s: %s)" % (tid, r["test"], r.get("class"), r.get("attack")))
print("threat-tests: %d/%d threat tests present for %s" % (len(rows) - len(missing), len(rows), tid))
sys.exit(1 if missing else 0)
PY
