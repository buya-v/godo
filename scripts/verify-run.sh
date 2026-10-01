#!/usr/bin/env bash
# The verification gate for changes in the main checkout, run before anything
# is committed -- in particular every OpenHands run after
# `scripts/oh-pipeline.sh harvest`.
#
#   1. go build and go vet
#   2. rebuild and restart the reviewer dev server on :8081 from this tree
#      (browser and differential checks must exercise the code under review,
#      not whatever binary happened to be running)
#   3. reference-state fingerprint (REF-001): the pinned reference must still
#      serve the settings recorded in
#      docs/compatibility/reference-fingerprint.json
#   4. backend integration suite, summarised by scripts/test-summary.py
#   5. frontend: tsc, vitest, lint, build
#   6. browser specs: view-arch, relational-widgets and action-stack ALWAYS,
#      plus any spec the change touched. The view specs run even for a
#      backend-only change: a registry label change is rendered by the browser,
#      and skipping them for a change with no frontend files is how 798a6e7
#      turned two specs red unnoticed.
#
# Every step runs even if an earlier one fails, so one pass reports
# everything; the exit status is non-zero if any step failed. Nothing is
# retried: a flaky failure is reported as a failure, to be diagnosed rather
# than re-run until green.
#
#   --skip-e2e   omit step 6 (say so when reporting results)
set -uo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
out="${VERIFY_OUT_DIR:-$repo_root/test-results/verify}"
mkdir -p "$out"
skip_e2e=0
[[ "${1:-}" == "--skip-e2e" ]] && skip_e2e=1

results=()
record() { results+=("$(printf '%-28s %s' "$1" "$2")"); }
step() {
  # step NAME LOGFILE COMMAND...
  local name="$1" log="$2"; shift 2
  echo "== $name"
  if "$@" >"$log" 2>&1; then record "$name" "ok"; else record "$name" "FAILED (see $log)"; fi
}

# Serialize with the pipeline: a gate that overlaps an OpenHands run (its
# agent, dev server and own backend suite) was killed for low memory four
# times on 2026-09-13, at vitest, the browser specs and the backend suite, on
# a 16 GB machine whose Docker VM may take 7.8 GB. While a run is active the
# whole gate waits for it to finish (polling every 30 s, up to an hour) and
# then runs at full width; the lean settings below remain as the fallback if
# the wait times out. VERIFY_NO_WAIT=1 skips the wait.
if [[ -z "${VERIFY_NO_WAIT:-}" ]]; then
  gate_waited=0
  gate_state="$("$repo_root/scripts/oh-pipeline.sh" status 2>/dev/null | head -1)"
  [[ "$gate_state" == *ACTIVE* ]] && echo "== gate waits for the OpenHands run to finish: $gate_state"
  while [[ "$gate_state" == *ACTIVE* ]] && (( gate_waited < 3600 )); do
    sleep 30; gate_waited=$(( gate_waited + 30 ))
    gate_state="$("$repo_root/scripts/oh-pipeline.sh" status 2>/dev/null | head -1)"
  done
  (( gate_waited > 0 )) && echo "== gate starts after ${gate_waited}s wait"
fi

cd "$repo_root/backend" || exit 1
step "go build" "$out/build.log" go build ./...
step "go vet" "$out/vet.log" go vet ./...

echo "== reviewer dev server"
bin="/tmp/godo-server-tr"
if go build -o "$bin" ./cmd/server >"$out/server-build.log" 2>&1; then
  pkill -f "^${bin}( |$)" 2>/dev/null || true
  sleep 1
  GODO_DEV=1 SERVER_PORT=8081 \
    DB_HOST="${DB_HOST:-localhost}" DB_PORT="${DB_PORT:-5434}" \
    DB_USER="${DB_USER:-godo}" DB_PASSWORD="${DB_PASSWORD:-godo}" DB_NAME="${DB_NAME:-godo}" \
    REDIS_HOST="${REDIS_HOST:-localhost}" REDIS_PORT="${REDIS_PORT:-6380}" \
    nohup "$bin" >"$out/server.log" 2>&1 &
  healthy=0
  for _ in $(seq 1 60); do
    curl -fsS -m 2 http://localhost:8081/health >/dev/null 2>&1 && { healthy=1; break; }
    sleep 0.5
  done
  if (( healthy )); then record "reviewer server :8081" "ok (rebuilt from this tree)"; else record "reviewer server :8081" "FAILED (see $out/server.log)"; fi
else
  record "reviewer server :8081" "FAILED to build (see $out/server-build.log)"
fi

cd "$repo_root" || exit 1

echo "== reference residue"
# The stock differentials validate the pickings they seed, and Odoo refuses to
# unlink a 'done' picking, so they CANNOT clean up through the ORM: every gate
# run leaves roughly 80 pickings behind on the shared reference. Now that the
# fingerprint pins data-row counts exactly, that residue would fail the
# reference-state leg of the NEXT gate and keep failing it, so the purge runs
# here, before the fingerprint is checked. Without this the exact pin makes the
# gate permanently red rather than catching anything.
# CONFIRM=1 is deliberate: the script is safe by default and only reports. It
# carries fourteen dependency guards -- including "non-marker move anywhere" --
# and refuses with exit 2 rather than deleting if anything that is not test
# residue points at the targets, so a guard trip is a signal for a human, not a
# purge to retry.
CONFIRM=1 "$repo_root/scripts/purge-reference-test-residue.sh" >"$out/residue.log" 2>&1
purge_rc=$?
purged=$(awk '/^== deleting/{d=1} d&&/^DELETE [0-9]+$/{n+=$2} END{print n+0}' "$out/residue.log")
case $purge_rc in
  0) record "reference residue" "ok (purged $purged row(s) of differential residue)" ;;
  2) sed 's/^/  /' "$out/residue.log" >&2 || true
     record "reference residue" "FAILED: guards tripped, nothing deleted (see $out/residue.log)" ;;
  *) sed 's/^/  /' "$out/residue.log" >&2 || true
     record "reference residue" "FAILED: purge error (see $out/residue.log)" ;;
esac

echo "== reference state"
# REF-001: the pinned reference must serve the settings the committed
# fingerprint records. A probe that switched on the Pricelists setting made six
# unrelated view-arch differentials fail an hour later, so this runs before the
# backend stage and prints the exact diff instead of letting unrelated
# differentials fail.
if "$repo_root/scripts/odoo-reference.sh" fingerprint >"$out/reference.log" 2>&1; then
  record "reference state" "ok"
else
  sed 's/^/  /' "$out/reference.log" >&2 || true
  record "reference state" "FAILED: reference fingerprint drift (see $out/reference.log)"
fi

echo "== backend integration suite"
./scripts/test-backend.sh integration >"$out/backend.log" 2>&1
summary="$(python3 scripts/test-summary.py test-results/backend/integration.json 2>&1)"
echo "$summary" >"$out/backend-summary.txt"
if python3 scripts/test-summary.py test-results/backend/integration.json >/dev/null 2>&1; then
  record "backend integration" "ok: $(head -1 <<<"$summary")"
else
  record "backend integration" "FAILED: $(head -1 <<<"$summary") (see $out/backend-summary.txt)"
fi

echo "== ledger shape"
# Every capability row in MATRIX.md must parse as five cells with a known
# status. Runs append evidence to rows, and a missing space before a pipe once
# merged a row's evidence and status cells, which the summary then misread.
if python3 - "$repo_root/docs/compatibility/MATRIX.md" >"$out/ledger.log" 2>&1 <<'LEDGER'
import re, sys
allowed = {"Not started", "Investigating", "Implementing", "Locally verified",
           "Differentially verified", "Accepted exclusion"}
bad = []
for number, line in enumerate(open(sys.argv[1]), 1):
    if not re.match(r"^\| [A-Z][A-Z0-9-]+ \|", line) or line.startswith("| ID |"):
        continue
    cells = [c.strip() for c in line.strip().strip("|").split(" | ")]
    if len(cells) != 5 or cells[3] not in allowed:
        bad.append(f"line {number}: {cells[0]} has {len(cells)} cells, status {cells[3][:40]!r}" if len(cells) > 3 else f"line {number}: {cells[0]} has {len(cells)} cells")
print("\n".join(bad) if bad else "all capability rows well-formed")
sys.exit(1 if bad else 0)
LEDGER
then record "ledger shape" "ok"; else record "ledger shape" "FAILED (see $out/ledger.log)"; fi

echo "== ledger criteria"
# A row's last column is its acceptance criterion. Runs have rewritten it to fit
# their own work and then promoted the row against the new text, three times.
# The criterion may only change deliberately: set VERIFY_ALLOW_CRITERIA_CHANGE=1
# for a commit that means to.
if git -C "$repo_root" show HEAD:docs/compatibility/MATRIX.md >"$out/matrix-head.md" 2>/dev/null \
  && python3 - "$out/matrix-head.md" "$repo_root/docs/compatibility/MATRIX.md" >"$out/criteria.log" 2>&1 <<'CRITERIA'
import re, sys
def criteria(path):
    rows = {}
    for line in open(path):
        if re.match(r"^\| [A-Z][A-Z0-9-]+ \|", line) and not line.startswith("| ID |"):
            cells = [c.strip() for c in line.strip().strip("|").split(" | ")]
            rows[cells[0]] = cells[-1]
    return rows
head, now = criteria(sys.argv[1]), criteria(sys.argv[2])
changed = [k for k in now if k in head and head[k] != now[k]]
print("\n".join(f"{k}: criterion changed" for k in changed) or "no criterion changed")
sys.exit(1 if changed else 0)
CRITERIA
then
  record "ledger criteria" "ok"
elif [[ "${VERIFY_ALLOW_CRITERIA_CHANGE:-}" == "1" ]]; then
  record "ledger criteria" "changed, allowed by VERIFY_ALLOW_CRITERIA_CHANGE (see $out/criteria.log)"
else
  record "ledger criteria" "FAILED: an acceptance criterion changed (see $out/criteria.log)"
fi

echo "== ledger evidence"
# Evidence is append-only: a row's text before its status cell must still start
# with what HEAD recorded. Runs have rewritten or truncated earlier evidence, and
# a stray "|" inside appended text splits a row. The status and criterion cells
# are split off from the right, so a pipe inside the evidence cannot hide a
# rewrite. Set VERIFY_ALLOW_EVIDENCE_REWRITE=1 for a commit that means to.
if python3 - "$out/matrix-head.md" "$repo_root/docs/compatibility/MATRIX.md" >"$out/evidence.log" 2>&1 <<'EVIDENCE'
import re, sys
def bodies(path):
    rows = {}
    for line in open(path):
        line = line.rstrip("\n")
        if re.match(r"^\| [A-Z][A-Z0-9-]+ \|", line) and not line.startswith("| ID |"):
            rows[line.split(" | ", 1)[0]] = line.rsplit(" | ", 2)[0].rstrip()
    return rows
head, now = bodies(sys.argv[1]), bodies(sys.argv[2])
bad = [k for k in head if k in now and not now[k].startswith(head[k])]
print("\n".join(f"{k}: earlier evidence was rewritten or removed" for k in bad) or "evidence only appended")
sys.exit(1 if bad else 0)
EVIDENCE
then
  record "ledger evidence" "ok"
elif [[ "${VERIFY_ALLOW_EVIDENCE_REWRITE:-}" == "1" ]]; then
  record "ledger evidence" "rewritten, allowed by VERIFY_ALLOW_EVIDENCE_REWRITE (see $out/evidence.log)"
else
  record "ledger evidence" "FAILED: earlier evidence was rewritten (see $out/evidence.log)"
fi

# Lean mode: an OpenHands run in the worktree carries its own agent, dev
# server and test runs. A full-width gate on top of that was killed for low
# memory twice (vitest, then the browser specs, 2026-09-13). While a run is
# active the gate keeps every test but runs vitest on one thread and the
# browser specs on one worker. VERIFY_LEAN=0 or 1 forces it either way.
lean="${VERIFY_LEAN:-}"
if [[ -z "$lean" ]]; then
  lean=0
  # Capture first: under pipefail, `status | head -1 | grep -q` fails when
  # head closes the pipe early and status dies of SIGPIPE, so lean mode never
  # switched on (the gate after run 72 ran full-width beside an active run).
  run_state="$("$repo_root/scripts/oh-pipeline.sh" status 2>/dev/null | head -1)"
  [[ "$run_state" == *ACTIVE* ]] && lean=1
fi
vitest_width=()
(( lean )) && vitest_width=(--poolOptions.threads.maxThreads=1 --poolOptions.threads.minThreads=1)
(( lean )) && echo "== lean mode: an OpenHands run is active (vitest 1 thread, browser specs 1 worker)"

cd "$repo_root/frontend" || exit 1
step "frontend tsc" "$out/tsc.log" npx tsc --noEmit
step "frontend vitest" "$out/vitest.log" env CI=true npx vitest run --reporter=dot ${vitest_width[@]+"${vitest_width[@]}"}
step "frontend lint" "$out/lint.log" npm run lint
step "frontend build" "$out/fe-build.log" npm run build

if (( skip_e2e )); then
  record "browser specs" "SKIPPED (--skip-e2e)"
else
  specs=(e2e/view-arch.spec.ts e2e/relational-widgets.spec.ts e2e/action-stack.spec.ts e2e/chatter.spec.ts e2e/workflow-transition.spec.ts e2e/chatter-live.spec.ts e2e/chatter-activity.spec.ts e2e/chatter-followers.spec.ts)
  while IFS= read -r f; do
    f="${f#frontend/}"
    case " ${specs[*]} " in *" $f "*) ;; *) [[ -f "$f" ]] && specs+=("$f") ;; esac
  done < <(cd "$repo_root" && { git diff --name-only HEAD; git ls-files --others --exclude-standard; } | grep -E '^frontend/e2e/.*\.spec\.ts$' | sort -u)
  echo "== browser specs: ${specs[*]}"
  # Two workers: the gate usually runs while an OpenHands run is building and
  # testing in its worktree, and at a load average near 24 the default worker
  # count produced firefox "Target page ... has been closed" failures that
  # passed when re-run alone. Fewer workers means the same specs on the same
  # browsers with less self-inflicted load -- nothing is skipped or retried.
  # The browser specs are the gate's memory peak: even on one worker they
  # launch three browser engines and the frontend server. Beside an active
  # OpenHands run the gate was killed there twice on 2026-09-13, lean mode or
  # not, so while a run is active this step waits for it to finish (up to an
  # hour) and then runs at full width. Every spec still runs.
  # VERIFY_NO_WAIT=1 skips the wait.
  e2e_workers="${VERIFY_E2E_WORKERS:-$(( lean ? 1 : 2 ))}"
  if (( lean )) && [[ -z "${VERIFY_NO_WAIT:-}" ]]; then
    waited=0
    run_state="$("$repo_root/scripts/oh-pipeline.sh" status 2>/dev/null | head -1)"
    [[ "$run_state" == *ACTIVE* ]] && echo "== browser specs wait for the OpenHands run to finish: $run_state"
    while [[ "$run_state" == *ACTIVE* ]] && (( waited < 3600 )); do
      sleep 30; waited=$(( waited + 30 ))
      run_state="$("$repo_root/scripts/oh-pipeline.sh" status 2>/dev/null | head -1)"
    done
    [[ "$run_state" == *ACTIVE* ]] || e2e_workers="${VERIFY_E2E_WORKERS:-2}"
    echo "== browser specs start after ${waited}s wait, ${e2e_workers} worker(s)"
  fi
  if npx playwright test "${specs[@]}" --reporter=line --workers="$e2e_workers" >"$out/e2e.log" 2>&1; then
    record "browser specs" "ok: $(sed 's/\x1b\[[0-9;]*[A-Za-z]//g' "$out/e2e.log" | grep -E '[0-9]+ passed' | tail -1 | tr -s ' ')"
  else
    record "browser specs" "FAILED: $(sed 's/\x1b\[[0-9;]*[A-Za-z]//g' "$out/e2e.log" | grep -E '[0-9]+ (failed|passed)' | tr -s ' ' | tr '\n' ' ') (see $out/e2e.log)"
  fi
fi

echo
echo "verification summary ($(cd "$repo_root" && git rev-parse --short HEAD) + working tree):"
failed=0
for r in "${results[@]}"; do
  echo "  $r"
  [[ "$r" == *FAILED* ]] && failed=1
done
exit "$failed"
