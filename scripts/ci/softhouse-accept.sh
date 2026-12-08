#!/usr/bin/env bash
# Acceptance gate run for ONE task branch (Softhouse 3.1.1, SKILL STEP 5 4b).
#
# Runs, in the task's worktree: the task's `Done when:` line through bash -c,
# the project's build and full test suite, the type gate against the run's
# baseline, the threat-test check, the protected-path / swallowed-error /
# secret scans, and any project-specific extra gates. Writes
# .softhouse/uat-evidence/<run_id>/<task-id>-acceptance.log ending with
# `PRELIM: PASS|FAIL`; the orchestrator appends the independent review verdict
# and the final `RESULT:` line.
#
# Runs are SERIALIZED per repository by an flock: in the Аравт slice C run
# (R20261121-p0c) three green branches all showed failures when their full
# suites ran in parallel (timeouts), and the orchestrator lost time chasing
# them. The lock is held by this process, so a crashed run never leaves it
# behind.
#
# Usage (from the main checkout):  scripts/ci/softhouse-accept.sh <task-id> <branch>
#
# Project commands come from .softhouse/gates.json (STEP 0 4g2):
#   {"build": "npm run build", "test": "npm test",
#    "extra": ["scripts/ci/no-wallclock.sh \"$BASE\" \"$BRANCH\""]}
# build/test may be null. Each extra gate runs with env ROOT, WORKTREE, BASE,
# BRANCH, TASK_ID set; a non-zero exit fails the task.
# The type gate uses tasks.json `type_baseline` ({command, file}) when present.
#
# scripts/ci/softhouse-accept.sh --type-baseline '<command>'   (STEP 0 4g)
# runs the type checker on the main checkout and writes its error lines,
# normalized exactly as the type gate compares them, to
# .softhouse/type-baseline.txt.
#
# Exit 0 = PRELIM PASS, 1 = PRELIM FAIL (see the log), 2 = setup error
# (usage, no gates.json, no worktree for the branch, unknown task, lock wait
# timed out) — never a verdict on the task.
#
# Env: SOFTHOUSE_ACCEPT_LOCK_WAIT  seconds to wait for the lock (default 3600)
set -uo pipefail
command -v python3 >/dev/null 2>&1 || { echo "softhouse-accept: python3 not found" >&2; exit 2; }
HERE="$(cd "$(dirname "$0")" && pwd)"
python3 - "$HERE" "$@" <<'PY'
import fcntl, hashlib, json, os, re, subprocess, sys, tempfile, time

def die(msg):
    print("softhouse-accept: " + msg, file=sys.stderr); sys.exit(2)

here, args = sys.argv[1], sys.argv[2:]
baseline_mode = len(args) == 2 and args[0] == "--type-baseline"
if len(args) != 2:
    die("usage: softhouse-accept.sh <task-id> <branch> | --type-baseline '<command>'")
tid, branch = (None, None) if baseline_mode else args

def git(*a, cwd=None):
    r = subprocess.run(["git", *a], cwd=cwd, capture_output=True, text=True)
    return r.returncode, r.stdout.strip()

rc, root = git("rev-parse", "--show-toplevel")
if rc: die("not inside a git repository")
_, gd = git("rev-parse", "--absolute-git-dir", cwd=root)
_, cd = git("rev-parse", "--path-format=absolute", "--git-common-dir", cwd=root)
if os.path.realpath(gd) != os.path.realpath(cd):
    die("run this from the main checkout, not from a linked worktree")

def norm(l):
    return re.sub(r"\(\d+,\d+\)|:\d+:\d+(?=:)|:\d+(?=:)", "", l).strip()

def type_errors(text):
    return {norm(l) for l in text.splitlines() if re.search(r"\berror\b", l, re.I)}

if baseline_mode:
    r = subprocess.run(["bash", "-c", args[1]], cwd=root, capture_output=True, text=True)
    if r.returncode in (126, 127): die(f"type checker did not run (exit {r.returncode}): {args[1]}")
    errs = sorted(type_errors(r.stdout + r.stderr))
    f = os.path.join(root, ".softhouse", "type-baseline.txt")
    os.makedirs(os.path.dirname(f), exist_ok=True)
    open(f, "w").write("".join(e + "\n" for e in errs))
    print(f"{len(errs)} type error line(s) -> {f}")
    sys.exit(0)

tasks_path = os.path.join(root, ".softhouse", "tasks.json")
try:
    plan = json.load(open(tasks_path))
except Exception as e:
    die(f"cannot read {tasks_path}: {e}")
task = next((t for t in plan.get("tasks", []) if t.get("id") == tid), None)
if task is None: die(f"no task '{tid}' in tasks.json")
m = re.search(r"(?m)^Done when: (.+)$", task.get("description", ""))
if not m: die(f"task {tid} has no 'Done when:' line")
done_when = m.group(1)

gates_path = os.path.join(root, ".softhouse", "gates.json")
try:
    gates = json.load(open(gates_path))
except FileNotFoundError:
    die(".softhouse/gates.json is missing: write the project's build/test commands there (STEP 0 4g2)")
except Exception as e:
    die(f"cannot read .softhouse/gates.json: {e}")

if git("rev-parse", "--verify", "-q", branch + "^{commit}", cwd=root)[0]:
    die(f"not a commit: {branch}")
rc, base = git("merge-base", "main", branch, cwd=root)
if rc: die(f"no merge-base between main and {branch}")

# the worktree that has the branch checked out (shared-sequential: the main checkout)
wt, cur = None, None
for line in git("worktree", "list", "--porcelain", cwd=root)[1].splitlines() + [""]:
    if line.startswith("worktree "): cur = line[9:]
    elif line == "branch refs/heads/" + branch and cur: wt = cur
if wt is None: die(f"no worktree has {branch} checked out")

# ---- serialize gate runs for this repository
wait = int(os.environ.get("SOFTHOUSE_ACCEPT_LOCK_WAIT", "3600"))
lock_path = os.path.join(tempfile.gettempdir(),
    "softhouse-accept-" + hashlib.sha1(os.path.realpath(root).encode()).hexdigest()[:12] + ".lock")
lock = open(lock_path, "w")
start, told = time.time(), False
while True:
    try:
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB); break
    except BlockingIOError:
        if not told:
            print(f"softhouse-accept: waiting for another gate run ({lock_path})", file=sys.stderr); told = True
        if time.time() - start > wait: die(f"lock wait exceeded {wait}s ({lock_path})")
        time.sleep(1)

run_id = plan.get("run_id") or "no-run"
ev = os.path.join(root, ".softhouse", "uat-evidence", run_id)
os.makedirs(ev, exist_ok=True)
log_path = os.path.join(ev, f"{tid}-acceptance.log")
out, fail = [], []

def sh(cmd, cwd, env=None):
    e = dict(os.environ, **(env or {}))
    r = subprocess.run(["bash", "-c", "set -o pipefail; " + cmd], cwd=cwd, env=e,
                       capture_output=True, text=True)
    return r.returncode, (r.stdout + r.stderr)

def tail(s, n=20):
    return "\n".join(s.rstrip("\n").splitlines()[-n:])

def helper(name):
    for d in (os.path.join(root, "scripts", "ci"), here):
        p = os.path.join(d, name)
        if os.path.exists(p): return p
    return None

def section(title, rc, text, gate=True, label=None):
    out.append(f"## {title}")
    if text.strip(): out.append(tail(text))
    out.append(f"exit={rc}")
    if gate and rc != 0: fail.append(label or title)

out.append(f"# {tid} acceptance - branch {branch} @ {git('rev-parse','--short',branch,cwd=root)[1]}, "
           f"merge-base {base[:7]}, worktree {wt}")
dirty = git("status", "--porcelain", cwd=wt)[1]
out.append(f"## worktree clean: {len(dirty.splitlines()) if dirty else 0} dirty files")
if dirty: fail.append("dirty worktree")
out.append("## scope"); out.append(git("diff", "--stat", base, branch, cwd=root)[1] or "(no changes)")

rc, txt = sh(done_when, wt); section("Done when (verbatim, bash -c)", rc, txt)
for key in ("build", "test"):
    cmd = gates.get(key)
    if cmd:
        rc, txt = sh(cmd, wt); section(f"{key}: {cmd}", rc, txt, label=key)
    else:
        out.append(f"## {key}: not configured")

tb = plan.get("type_baseline")
if tb and tb.get("command"):
    rc, txt = sh(tb["command"], wt)
    errs = type_errors(txt)
    try:
        known = {l.strip() for l in open(os.path.join(root, tb.get("file", ".softhouse/type-baseline.txt")))}
    except FileNotFoundError:
        known = set()
    new = sorted(errs - known)
    out.append(f"## type gate vs baseline: {len(new)} new error line(s)")
    out.extend(new[:30])
    if new: fail.append("type-errors-added")

if task.get("threats"):
    p = helper("threat-tests.sh")
    if p:
        rc, txt = sh(f'"{p}" "{tasks_path}" "{tid}" "{base}" "{branch}"', root)
        section("threat tests", rc, txt, label="threat-test-missing")
    else:
        out.append("## threat tests: threat-tests.sh missing"); fail.append("threat-tests.sh missing")

p = helper("protected-paths-touched.sh")
if p and os.path.exists(os.path.join(root, ".softhouse", "protected-paths.txt")):
    rc, txt = sh(f'"{p}" "{base}" "{branch}"', root)
    out.append("## protected paths touched (non-empty: independent review applies)")
    out.append(txt.strip() or "none")
    if rc not in (0,): fail.append("protected-paths-touched.sh error")

p = helper("swallowed-errors.sh")
if p:
    rc, txt = sh(f'"{p}" "{base}" "{branch}"', root)
    out.append("## swallowed errors (a hit needs a Decisions justification, STEP 5 4h)")
    out.append(txt.strip() or "none")
    if rc == 2: fail.append("swallowed-errors.sh error")

p = helper("secret-scan.sh")
if p:
    rc, txt = sh(f'"{p}" "{base}" "{branch}"', root); section("secret scan", rc, txt, label="secret-in-diff")

env = {"ROOT": root, "WORKTREE": wt, "BASE": base, "BRANCH": branch, "TASK_ID": tid}
for cmd in gates.get("extra") or []:
    rc, txt = sh(cmd, wt, env); section(f"extra: {cmd}", rc, txt)

verdict = "FAIL" if fail else "PASS"
if fail: out.append("## failed: " + ", ".join(fail))
out.append(f"PRELIM: {verdict}")
open(log_path, "w").write("\n".join(out) + "\n")
print(f"{log_path}\nPRELIM: {verdict}" + (f" ({', '.join(fail)})" if fail else ""))
sys.exit(1 if fail else 0)
PY
