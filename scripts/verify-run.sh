#!/usr/bin/env bash
# The verification gate for changes in the main checkout, run before anything
# is committed -- in particular every OpenHands run after
# `scripts/oh-pipeline.sh harvest`.
#
#   1. go build and go vet
#   2. rebuild and restart the reviewer dev server on :8081 from this tree
#      (the browser checks must exercise the code under review, not whatever
#      binary happened to be running)
#   3. backend integration suite, summarised by scripts/test-summary.py
#   4. frontend: tsc, vitest, lint, build
#   5. browser specs: view-arch, relational-widgets and action-stack ALWAYS,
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
#   --skip-e2e   omit step 5 (say so when reporting results)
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

echo "== backend integration suite"
./scripts/test-backend.sh integration >"$out/backend.log" 2>&1
summary="$(python3 scripts/test-summary.py test-results/backend/integration.json 2>&1)"
echo "$summary" >"$out/backend-summary.txt"
if python3 scripts/test-summary.py test-results/backend/integration.json >/dev/null 2>&1; then
  record "backend integration" "ok: $(head -1 <<<"$summary")"
else
  record "backend integration" "FAILED: $(head -1 <<<"$summary") (see $out/backend-summary.txt)"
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
