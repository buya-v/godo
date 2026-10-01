#!/usr/bin/env bash
# Watchdog: keep the compatibility pipeline from sitting idle when nobody is
# awake to harvest. Every INTERVAL seconds it checks three things and, only if
# all three hold, parks the finished run's work on a branch and launches the
# next unclaimed queue item:
#
#   1. no OpenHands run is active,
#   2. no gate (scripts/verify-run.sh) is running, so a launch cannot race one,
#   2b. main has no uncommitted changes -- a harvest in progress must never have
#       the worktree parked and reset underneath it,
#   3. RUN_QUEUE.md still has an unclaimed "- [ ] <ID>:" item.
#
# park-launch never discards work: it commits the worktree to branch oh-run-N
# (recorded in .oh-runs/parked-N) before resetting, so the harvest, its gate and
# its commit still happen by hand later. This only removes dead waiting; it
# verifies nothing and weakens nothing.
set -uo pipefail
cd "$(dirname "$0")/.."
INTERVAL="${OH_AUTOLAUNCH_INTERVAL:-300}"
LOG=".oh-runs/autolaunch.log"
say() { echo "$(date '+%F %T') $*" >> "$LOG"; }
# Only THIS project's run counts. A global `pgrep -f "openhands --headless"`
# also matches other projects' OpenHands processes on the same machine, which
# silently held the launch for as long as an unrelated run lived. The pipeline
# already owns a per-worktree lock; ask it the same question it asks itself.
OH_WT="${OH_WORKTREE:-$(dirname "$PWD")/godo-oh}"
run_pid() {
  local pid="" f="$OH_WT/.compat-task.lock/pid"
  [[ -f "$f" ]] && pid="$(<"$f")"
  if [[ "$pid" =~ ^[0-9]+$ ]] && kill -0 "$pid" 2>/dev/null; then echo "$pid"; return 0; fi
  return 1
}
# Docker recovery. Docker Desktop has now died twice under memory pressure; the
# 2026-09-18 crash idled the pipeline ~16.5h because every launch failed at the
# isolated dev-server step with no way back. Decided with the user 2026-09-19:
# the watchdog brings the daemon back and starts ONLY this project's five
# containers. Other projects' containers are never started by name here -- any
# that return do so through their own restart policy, which is Docker's call.
GODO_CONTAINERS=(godo-postgres godo-postgres-test godo-redis godo-odoo-ref-db godo-odoo-ref)
# A single container exiting is NOT the same failure as the daemon dying, and
# until 2026-10-01 nothing caught it: godo-odoo-ref was OOM-killed ("Killed
# python3 /mnt/odoo/odoo-bin", exit 127) and sat dead for hours while the daemon
# stayed up, so the health check inside ensure_docker -- which only runs after a
# daemon restart -- was never reached. Runs and gates kept going against a dead
# reference, and because the differentials SKIP when it is unreachable a gate
# reported pass=3856 skip=112 instead of failing loudly. This restarts any of
# the five that is not running, on every cycle, and holds the launch if one
# stays down. The containers also carry restart=unless-stopped now, so this is
# the second line of defence rather than the first.
containers_ok() {
  local c down=() state
  for c in "${GODO_CONTAINERS[@]}"; do
    state="$(docker inspect -f '{{.State.Running}}' "$c" 2>/dev/null || echo missing)"
    [[ "$state" == "true" ]] || down+=("$c")
  done
  [[ ${#down[@]} -eq 0 ]] && return 0
  say "godo container(s) not running: ${down[*]}; restarting"
  for c in "${down[@]}"; do
    docker start "$c" >/dev/null 2>&1 && say "  started $c" || say "  FAILED to start $c"
  done
  local i
  for i in $(seq 1 24); do
    [[ "$(docker ps --filter health=healthy --format '{{.Names}}' 2>/dev/null | grep -c '^godo-')" -ge 5 ]] && break
    sleep 5
  done
  for c in "${GODO_CONTAINERS[@]}"; do
    [[ "$(docker inspect -f '{{.State.Running}}' "$c" 2>/dev/null)" == "true" ]] || {
      say "$c is still down; holding launch"; return 1; }
  done
  say "all five godo containers running again"
  return 0
}
ensure_docker() {
  docker info >/dev/null 2>&1 && return 0
  say "docker daemon is DOWN; starting Docker Desktop"
  open -a Docker >/dev/null 2>&1 || { say "could not launch Docker Desktop"; return 1; }
  local i
  for i in $(seq 1 60); do
    docker info >/dev/null 2>&1 && break
    sleep 5
  done
  if ! docker info >/dev/null 2>&1; then
    say "docker daemon still down after 300s; holding launch"
    return 1
  fi
  say "docker daemon back up; starting only the five godo containers"
  local c
  for c in "${GODO_CONTAINERS[@]}"; do
    docker start "$c" >/dev/null 2>&1 && say "  started $c" || say "  FAILED to start $c"
  done
  for i in $(seq 1 36); do
    [[ "$(docker ps --filter health=healthy --format '{{.Names}}' 2>/dev/null | grep -c '^godo-')" -ge 5 ]] && break
    sleep 5
  done
  say "godo containers healthy: $(docker ps --filter health=healthy --format '{{.Names}}' 2>/dev/null | grep -c '^godo-')/5"
  return 0
}
# Credit floor. Decided with the user 2026-09-19: hold launches below $2 rather
# than let a run die mid-flight with a half-finished slice in the worktree. At
# roughly $0.40 a run that leaves a few runs of headroom to notice and top up.
CREDIT_FLOOR="${OH_CREDIT_FLOOR:-2.00}"
# Load floor. Added 2026-10-01 after a thrashing host produced three bad
# results in a row: the pinned Odoo container was OOM-killed and sat dead for
# hours, one gate process was killed outright after "go vet", and another gate
# reported 18 failures across three packages that pass cleanly standalone and
# together. None was a code defect; the host was at load 18.4 with 7.4GB of 8GB
# swap consumed while sharing the machine with another project's pipeline.
# Launching into that burns credit to produce results that cannot be trusted,
# so this holds the same way the credit floor does. The default ceiling is
# deliberately generous -- this is meant to catch thrashing, not ordinary busy.
LOAD_CEILING="${OH_LOAD_CEILING:-12.0}"
load_ok() {
  local load
  load="$(uptime | sed -E 's/.*load averages?: *//' | awk '{print $1}' | tr -d ',')"
  if [[ -z "$load" ]]; then
    say "could not read load average; continuing"
    return 0
  fi
  if awk -v l="$load" -v c="$LOAD_CEILING" 'BEGIN{exit !(l > c)}'; then
    say "load $load is above the $LOAD_CEILING ceiling; holding launch until the host is quieter"
    return 1
  fi
  return 0
}
credit_ok() {
  local out bal
  out="$(./scripts/oh-pipeline.sh balance 2>/dev/null | tail -1)"
  bal="$(printf '%s' "$out" | grep -oE '[0-9]+\.[0-9]+' | head -1)"
  # An unreadable balance must not silently stop the pipeline: log and continue.
  if [[ -z "$bal" ]]; then
    say "could not read credit balance (got: ${out:-nothing}); continuing"
    return 0
  fi
  if awk -v b="$bal" -v f="$CREDIT_FLOOR" 'BEGIN{exit !(b < f)}'; then
    say "credit \$$bal is below the \$$CREDIT_FLOOR floor; holding launches until topped up"
    return 1
  fi
  return 0
}
say "autolaunch started (interval ${INTERVAL}s, pid $$)"
while true; do
  if ! ensure_docker || ! containers_ok; then
    :
  elif oh_pid="$(run_pid)"; then
    say "run active (pid ${oh_pid}); holding launch"
  elif ! load_ok; then
    :
  elif ! credit_ok; then
    :
  elif pgrep -f "bash scripts/verify-run.sh" >/dev/null; then
    say "gate running; holding launch"
  elif ! git diff --quiet || ! git diff --cached --quiet; then
    say "main has uncommitted changes (harvest in progress); holding launch"
  elif ! grep -qE '^- \[ \] [A-Za-z0-9][A-Za-z0-9-]*:' docs/compatibility/RUN_QUEUE.md; then
    say "queue has no unclaimed item; nothing to launch"
  else
    # The pipeline's pick_item skips any queue line already recorded in a
    # .oh-runs/task-N marker, so the item it launches is NOT necessarily this
    # head line -- log the head only as context, and let park-launch's own
    # "run N launched ... on: <item>" line be the record of what actually ran.
    item=$(grep -oE '^- \[ \] [A-Za-z0-9][A-Za-z0-9-]*:' docs/compatibility/RUN_QUEUE.md | head -1)
    say "no run active; park-launch (queue head: ${item}; pick_item skips already-claimed items)"
    ./scripts/oh-pipeline.sh park-launch >> "$LOG" 2>&1
    say "park-launch exit=$?"
  fi
  sleep "$INTERVAL"
done
