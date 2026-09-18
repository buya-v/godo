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
say "autolaunch started (interval ${INTERVAL}s, pid $$)"
while true; do
  if oh_pid="$(run_pid)"; then
    say "run active (pid ${oh_pid}); holding launch"
  elif pgrep -f "bash scripts/verify-run.sh" >/dev/null; then
    say "gate running; holding launch"
  elif ! git diff --quiet || ! git diff --cached --quiet; then
    say "main has uncommitted changes (harvest in progress); holding launch"
  elif ! grep -qE '^- \[ \] [A-Za-z0-9][A-Za-z0-9-]*:' docs/compatibility/RUN_QUEUE.md; then
    say "queue has no unclaimed item; nothing to launch"
  else
    item=$(grep -oE '^- \[ \] [A-Za-z0-9][A-Za-z0-9-]*:' docs/compatibility/RUN_QUEUE.md | head -1)
    say "no run active; park-launch for ${item}"
    ./scripts/oh-pipeline.sh park-launch >> "$LOG" 2>&1
    say "park-launch exit=$?"
  fi
  sleep "$INTERVAL"
done
