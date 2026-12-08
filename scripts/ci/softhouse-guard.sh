#!/usr/bin/env bash
# Softhouse 3.0 PreToolUse hook: the rules a model could skip, enforced by
# Claude Code before the tool runs. "A guard that only works when someone
# remembers to run it enforces nothing" (field review, P-45).
#
# Install into the project as scripts/ci/softhouse-guard.sh and register it in
# the project's .claude/settings.json (templates/claude-settings.json; STEP 0
# 4h does both). Claude Code pipes the tool call as JSON on stdin; when the
# call comes from a subagent (a Softhouse worker) the JSON carries agent_id.
#
# Workers (agent_id present):
#   - no sub-agents (Agent tool)
#   - no branch-moving or remote git: checkout, switch, merge, rebase, pull,
#     push, reset --hard, stash, worktree   (use `git restore <file>`); the one
#     exception is creating a branch (checkout -b / switch -c) inside a linked
#     worktree, which engine "agent" workers do on their first step
#   - no stack or remote-host commands: docker compose up/down/build/restart/rm,
#     ssh, scp
#   - no writes to secret files (.env*, *.pem, *.key, id_rsa*, *.p12, credentials.json)
# Everyone:
#   - no force push
#   - `git merge` only while the repo is on its default branch
#   - `git push` runs scripts/ci/secret-scan.sh over the commits being pushed
#   - the orchestrator writing a secret file is ASKED, not blocked: executor
#     routing gives .env work to the orchestrator, but a person confirms it
#
# Exit 0 = allow (or a JSON "ask" decision on stdout); exit 2 = block, stderr
# is shown to Claude. Fails CLOSED: if the guard cannot parse its input it
# blocks, so a broken guard is noticed. `--self-test` checks the prerequisites
# (STEP 0 runs it).
set -uo pipefail

if ! command -v python3 >/dev/null 2>&1; then
  echo "softhouse-guard: python3 not found; the guard cannot run, so it blocks. Install python3 (xcode-select --install on macOS) or remove the hook from .claude/settings.json knowingly." >&2
  exit 2
fi
if [ "${1:-}" = "--self-test" ]; then
  # Run the interpreter for real: on macOS without the command line tools,
  # /usr/bin/python3 is a stub that only offers an install dialog.
  if ! PYV=$(python3 -c 'import json, re, shlex, subprocess, sys; print(sys.version.split()[0])' 2>&1); then
    echo "softhouse-guard: python3 does not run here ($PYV); the guard would block every call." >&2; exit 2
  fi
fi

# The hook JSON stays on stdin, so the program is passed with -c. It is read
# with `read -d ''` from a plain heredoc: macOS bash 3.2 mis-parses quotes in a
# heredoc inside $( ... ), and one apostrophe in the program broke the whole
# guard in 3.0.1. Any exit other than 0 (allow) or 2 (block) means the
# interpreter itself failed: block.
IFS= read -r -d '' PROG <<'PY' || true
import sys
SRC = r'''
import json, os, re, shlex, subprocess, sys

def block(msg):
    sys.stderr.write("softhouse-guard: " + msg + "\n"); sys.exit(2)

try:
    ev = json.load(sys.stdin)
except Exception as e:
    block("could not read the hook input (%s); blocking. Check the hook registration." % e)

tool = ev.get("tool_name") or ""
ti = ev.get("tool_input") or {}
worker = bool(ev.get("agent_id"))
cwd = ev.get("cwd") or os.getcwd()

SECRET = re.compile(r"(^|/)(\.env(\.(?!example$|sample$|template$)[^/]+)?|[^/]+\.pem|[^/]+\.key|id_rsa[^/]*(?<!\.pub)|[^/]+\.p12|credentials\.json)$")

if tool in ("Write", "Edit", "MultiEdit", "NotebookEdit"):
    path = ti.get("file_path") or ti.get("notebook_path") or ""
    if SECRET.search(path):
        if worker:
            block("workers never write secret files (%s). Executor routing gives this to the orchestrator." % path)
        print(json.dumps({"hookSpecificOutput": {"hookEventName": "PreToolUse",
            "permissionDecision": "ask",
            "permissionDecisionReason": "Softhouse: %s is a secret file; confirm this orchestrator write." % path}}))
    sys.exit(0)

if tool == "Agent":
    if worker:
        block("workers may not spawn sub-agents; plan, edit, verify and hand off yourself.")
    sys.exit(0)

if tool != "Bash":
    sys.exit(0)

cmd = ti.get("command") or ""
# Look at each simple command of a compound line separately.
parts = [p.strip() for p in re.split(r"&&|\|\||;|\n|\|", cmd) if p.strip()]

def words(p):
    try: return shlex.split(p)
    except ValueError: return p.split()

def git_sub(w):
    """For a git invocation return (subcommand, args, -C dir or None)."""
    if not w or os.path.basename(w[0]) != "git": return None
    i, cdir = 1, None
    while i < len(w) and w[i].startswith("-"):
        if w[i] == "-C" and i + 1 < len(w): cdir = w[i+1]; i += 2; continue
        if w[i] in ("-c",) and i + 1 < len(w): i += 2; continue
        i += 1
    if i >= len(w): return None
    return w[i], w[i+1:], cdir

def run(args, d):
    try:
        r = subprocess.run(args, cwd=d, capture_output=True, text=True, timeout=60)
    except Exception as e:  # missing directory, missing git, timeout
        return 127, "", str(e)
    return r.returncode, r.stdout.strip(), r.stderr.strip()

def unexpanded(path):
    return path is not None and ("$" in path or "`" in path)

INSPECTED = ("push", "merge", "checkout", "switch")

here = cwd
here_unknown = False   # a `cd` to a shell variable: we cannot know where we are
for p in parts:
    w = words(p)
    if not w: continue
    if w[0] == "cd" and len(w) > 1:
        if unexpanded(w[1]):
            here_unknown = True; continue
        here = os.path.normpath(os.path.join(here, os.path.expanduser(w[1]))); here_unknown = False; continue
    g = git_sub(w)
    if g and g[0] in INSPECTED and (unexpanded(g[2]) or (g[2] is None and here_unknown)):
        block("`git %s` names its repository through a shell variable, which this hook cannot expand (it sees the command before the shell does). Write the literal absolute path: `git -C /abs/path/to/repo %s ...`." % (g[0], g[0]))
    if worker:
        creates = g and g[0] in ("checkout", "switch") and any(a in ("-b", "-B", "-c", "-C") for a in g[1])
        if creates:
            d = os.path.normpath(os.path.join(here, os.path.expanduser(g[2]))) if g[2] else here
            _, gd, _ = run(["git", "rev-parse", "--absolute-git-dir"], d)
            _, cd_, _ = run(["git", "rev-parse", "--path-format=absolute", "--git-common-dir"], d)
            if gd and cd_ and os.path.normpath(gd) != os.path.normpath(cd_):
                continue  # creating your own branch inside a linked worktree (engine "agent") is fine
            block("workers create branches only inside their own linked worktree; this is the shared checkout. A worker once ran `git checkout -b` here and four merges landed on the wrong branch.")
        if g and (g[0] in ("checkout", "switch", "merge", "rebase", "pull", "push", "stash", "worktree")
                  or (g[0] == "reset" and "--hard" in g[1])):
            block("workers may not run `git %s`: your branch already exists in your worktree, and moving branches in a shared checkout once put four merges on the wrong branch. Use `git restore <file>` to undo a file; commit to your own branch only." % g[0])
        if os.path.basename(w[0]) in ("ssh", "scp"):
            block("workers never reach other hosts (%s); that is an orchestrator task." % w[0])
        if os.path.basename(w[0]).startswith("docker"):
            joined = " ".join(w)
            if re.search(r"\bcompose\b", joined) or w[0].endswith("docker-compose"):
                if re.search(r"\b(up|down|build|restart|rm|stop|start)\b", joined):
                    block("workers do not run stacks (docker compose up/down/build/restart); the orchestrator owns them. Verify with the scoped commands in WORKER CONTEXT.")
    if not g: continue
    sub, rest, cdir = g
    repo = os.path.normpath(os.path.join(here, os.path.expanduser(cdir))) if cdir else here
    if sub == "push":
        if any(a in ("-f", "--force", "--force-with-lease", "--mirror") or a.startswith("--force") or a.startswith("+") or ":+" in a for a in rest):
            block("force push is never part of a Softhouse run. If history must be rewritten, the user does it.")
        if worker: continue
        scan = os.path.join(run(["git", "rev-parse", "--show-toplevel"], repo)[1] or repo, "scripts", "ci", "secret-scan.sh")
        if not os.path.exists(scan):
            continue  # not a Softhouse project yet; STEP 0 4f2 installs the scanner
        rc, up, _ = run(["git", "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}"], repo)
        if rc != 0:
            rc, dflt, _ = run(["git", "symbolic-ref", "--short", "refs/remotes/origin/HEAD"], repo)
            up = dflt if rc == 0 else ""
        if not up:
            continue  # first push of a repo with no remote branch: nothing to diff against
        rc, base, _ = run(["git", "merge-base", "HEAD", up], repo)
        if rc != 0:
            block("could not compute the merge-base of HEAD and %s for the pre-push secret scan." % up)
        # The scanner documents the patterns it looks for, so its own file would match.
        rc, out, err = run(["bash", scan, base, "HEAD", "--skip", "scripts/ci/secret-scan.sh"], repo)
        if rc == 2:
            block("the pre-push secret scan could not run (exit 2: %s). Fix the setup; a scan that did not run is not a clean scan." % (err or out)[:300])
        if rc != 0:
            block("secret scan found credentials in the commits being pushed (tag secret-in-diff):\n" + out[:2000])
    if sub == "merge" and not worker and not any(a in ("--abort", "--continue", "--quit") for a in rest):
        rc, cur, _ = run(["git", "branch", "--show-current"], repo)
        rc2, dflt, _ = run(["git", "symbolic-ref", "--short", "refs/remotes/origin/HEAD"], repo)
        default = dflt.split("/", 1)[1] if rc2 == 0 and "/" in dflt else None
        allowed = {default} if default else {"main", "master"}
        if cur not in allowed:
            _, gd, _ = run(["git", "rev-parse", "--absolute-git-dir"], repo)
            _, cd_, _ = run(["git", "rev-parse", "--path-format=absolute", "--git-common-dir"], repo)
            if gd and cd_ and os.path.normpath(gd) != os.path.normpath(cd_):
                block("`git merge` is running inside a linked worktree (%s, branch %r), not the main checkout. If an earlier `cd` moved the session there, run the merge as `git -C <absolute path of the main checkout> merge ...`; the orchestrator never changes directory into a worktree." % (repo, cur))
            block("merges land only on the default branch, and this checkout is on %r. Run `git -C <repo> checkout %s` first (a worker once moved HEAD and four merges landed on the wrong branch)." % (cur, sorted(allowed)[0]))
sys.exit(0)
'''
try:
    exec(compile(SRC, 'softhouse-guard', 'exec'), {'__name__': 'softhouse_guard'})
except SystemExit:
    raise
except BaseException as e:
    sys.stderr.write('softhouse-guard: internal error (%s: %s); blocking. A guard that crashes must not let the call through.\n' % (type(e).__name__, e))
    sys.exit(2)
PY
run_guard() { python3 -c "$PROG"; }
if [ "${1:-}" = "--self-test" ]; then
  # Exercise the real program, not just the interpreter: 3.0.1's self-test
  # passed while the program could not even be parsed.
  if out=$(printf '%s' '{"tool_name":"Read","tool_input":{}}' | run_guard 2>&1); then
    echo "softhouse-guard ok (python $PYV)"; exit 0
  fi
  echo "softhouse-guard: the guard program does not run ($out)" >&2; exit 2
fi
run_guard
rc=$?
if [ "$rc" -ne 0 ] && [ "$rc" -ne 2 ]; then
  echo "softhouse-guard: the guard exited $rc without a verdict; blocking." >&2
  exit 2
fi
exit "$rc"
