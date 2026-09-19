#!/usr/bin/env bash
# Drive OpenHands compatibility runs as a pipeline.
#
# Each run works in its own git worktree, with its own test database, dev
# database and dev server (scripts/oh-dev-server.sh), so run N+1 can proceed
# while run N is verified in the main checkout. Before this, verification and
# the next run were strictly serial -- they shared one test database, and two
# suites against it deadlock -- so every review left OpenHands idle.
#
#   status          active run, its task, elapsed time, log age and diff
#   next [ID]       show the queue item launch would pick, without launching
#   launch [ID]     start the next run in the worktree on the first unclaimed
#                   docs/compatibility/RUN_QUEUE.md item, or on the item for ID
#   harvest         move a finished run's changes into the main checkout,
#                   uncommitted, for review; then reset the worktree to main
#   stop            stop the active run and clear its lock
#
#   OH_WORKTREE     worktree path          (default: <main checkout>/../godo-oh)
#   OH_RUN_DIR      logs and run metadata  (default: <main checkout>/.oh-runs)
#
# One-time setup the script expects (it checks and says what is missing):
#   git worktree add -B oh/work ../godo-oh main
#   ln -s <main checkout>/frontend/node_modules ../godo-oh/frontend/node_modules
#   databases godo_oh (dev) and godo_test_oh (test), cloned from godo/godo_test
set -euo pipefail

die() { echo "oh-pipeline: $*" >&2; exit 1; }

common_dir="$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --path-format=absolute --git-common-dir)"
main_root="$(dirname "$common_dir")"
wt="${OH_WORKTREE:-$(dirname "$main_root")/godo-oh}"
runs="${OH_RUN_DIR:-$main_root/.oh-runs}"
queue="$main_root/docs/compatibility/RUN_QUEUE.md"
lock_pid_file="$wt/.compat-task.lock/pid"
mkdir -p "$runs"

active_pid() {
  local pid=""
  [[ -f "$lock_pid_file" ]] && pid="$(<"$lock_pid_file")"
  if [[ "$pid" =~ ^[0-9]+$ ]] && kill -0 "$pid" 2>/dev/null; then
    echo "$pid"
    return 0
  fi
  return 1
}

clear_stale_lock() {
  # The runner execs openhands, so its EXIT trap never fires and the lock
  # outlives every run. Only remove it when its owner is gone.
  if ! active_pid >/dev/null; then
    rm -f "$lock_pid_file"
    rmdir "$wt/.compat-task.lock" 2>/dev/null || true
  fi
}

latest_run() {
  local n=0 f base
  for f in "$runs"/task-*; do
    [[ -e "$f" ]] || continue
    base="${f##*task-}"
    [[ "$base" =~ ^[0-9]+$ ]] && (( base > n )) && n=$base
  done
  echo "$n"
}

check_setup() {
  [[ -d "$wt" ]] || die "worktree $wt missing: git worktree add -B oh/work $wt main"
  [[ -e "$wt/frontend/node_modules" ]] || die "link node_modules: ln -s $main_root/frontend/node_modules $wt/frontend/node_modules"
  local db
  for db in "godo-postgres:godo_oh" "godo-postgres-test:godo_test_oh"; do
    docker exec "${db%%:*}" psql -U godo -d postgres -tAc \
      "select 1 from pg_database where datname='${db##*:}'" 2>/dev/null | grep -q 1 \
      || die "database ${db##*:} missing in ${db%%:*}"
  done
  # DeepSeek must be the primary model for godo runs. The OpenHands settings
  # in ~/.openhands are shared with another project's OpenHands, which has
  # switched the primary to Kimi and back (2026-09-11 16:55-17:14); a run
  # launched in such a window would silently use the other model.
  local model
  model="$(primary_model)"
  [[ "$model" == deepseek/* ]] \
    || die "OpenHands primary model is '${model:-unknown}', not DeepSeek (~/.openhands/agent_settings.json llm.model)"
  local balance
  balance="$(deepseek_balance)"
  [[ "$balance" != empty* ]] \
    || die "DeepSeek balance is exhausted (${balance#* } USD): top up before launching"
}

primary_model() {
  python3 -c 'import json,os; print(json.load(open(os.path.expanduser("~/.openhands/agent_settings.json")))["llm"]["model"])' 2>/dev/null
}

# deepseek_balance prints "<state> <USD balance>": ok, low (under 3 USD, about
# two hours of continuous runs at ~0.30 USD a run), empty (DeepSeek reports the
# account unavailable) or unknown (the query failed). An empty balance ended run
# 66 after 22 messages and then held the pipeline for 9.6 hours overnight
# (2026-09-12/13). The key is read from the shared OpenHands settings and sent
# only to DeepSeek; it is never printed.
deepseek_balance() {
  python3 - <<'BALANCE' 2>/dev/null || echo "unknown ?"
import json, os, urllib.request
llm = json.load(open(os.path.expanduser("~/.openhands/agent_settings.json")))["llm"]
req = urllib.request.Request("https://api.deepseek.com/user/balance",
                             headers={"Authorization": "Bearer " + (llm.get("api_key") or "")})
data = json.load(urllib.request.urlopen(req, timeout=15))
usd = next((float(b["total_balance"]) for b in data.get("balance_infos", []) if b.get("currency") == "USD"), None)
state = "empty" if not data.get("is_available") else ("low" if usd is not None and usd < 3 else "ok")
print(state, "?" if usd is None else f"{usd:.2f}")
BALANCE
}

cmd_status() {
  local n pid now
  n="$(latest_run)"
  now="$(date +%s)"
  if pid="$(active_pid)"; then
    echo "run $n ACTIVE (pid $pid, $(( (now - $(<"$runs/start-$n")) / 60 ))m elapsed)"
  elif (( n > 0 )); then
    if [[ -f "$runs/harvested-$n" ]]; then
      echo "run $n finished and harvested"
    else
      echo "run $n finished, NOT harvested"
    fi
  else
    echo "no runs yet"
    return 0
  fi
  echo "task: $(<"$runs/task-$n")"
  if [[ -f "$runs/run-$n.log" ]]; then
    echo "log: $runs/run-$n.log ($(wc -c <"$runs/run-$n.log" | tr -d ' ') bytes, last written $(( now - $(stat -f %m "$runs/run-$n.log") ))s ago)"
    grep -a '^exit=' "$runs/run-$n.log" || true
  fi
  echo "worktree changes:"
  git -C "$wt" status --porcelain | sed 's/^/  /'
  git -C "$wt" diff --stat | tail -1 | sed 's/^/  /'
}

pick_item() {
  # First "- [ ]" queue line whose text no earlier run claimed, or the first
  # "- [ ]" line for the requested capability ID (a deliberate retry).
  local want="${1:-}" line claimed f
  grep -E '^- \[ \] ' "$queue" | while IFS= read -r line; do
    line="${line#- \[ \] }"
    if [[ -n "$want" ]]; then
      [[ "${line%%:*}" == "$want" ]] && { echo "$line"; return 0; }
      continue
    fi
    claimed=0
    for f in "$runs"/task-*; do
      [[ -e "$f" ]] && [[ "$(<"$f")" == "$line" ]] && { claimed=1; break; }
    done
    (( claimed == 0 )) && { echo "$line"; return 0; }
  done
}

cmd_launch() {
  local want="${1:-}" pid item n
  check_setup
  if pid="$(active_pid)"; then die "run $(latest_run) is still active (pid $pid)"; fi
  [[ -z "$(git -C "$wt" status --porcelain)" ]] \
    || die "worktree has changes from run $(latest_run); harvest them first"
  clear_stale_lock

  item="$(pick_item "$want")"
  [[ -n "$item" ]] || die "no unclaimed item in $queue${want:+ for $want}"

  git -C "$wt" reset -q --hard main
  n=$(( $(latest_run) + 1 ))
  printf '%s\n' "$item" >"$runs/task-$n"
  date +%s >"$runs/start-$n"
  git -C "$main_root" rev-parse HEAD >"$runs/base-$n"
  primary_model >"$runs/model-$n"

  "$wt/scripts/oh-dev-server.sh"

  # Redirect the whole subshell, not just the runner: a background child that
  # keeps the caller's stdout open makes `launch` block until the run ends.
  # exec collapses subshell -> runner -> openhands into a single process.
  ( cd "$wt" && OH_ISOLATED=1 COMPAT_TASK="$item" exec nohup ./scripts/run-next-compat-task.sh ) \
    >"$runs/run-$n.log" 2>&1 </dev/null &
  sleep 3
  if pid="$(active_pid)"; then
    echo "run $n launched (pid $pid, model $(cat "$runs/model-$n")) on: $item"
  else
    die "run $n did not start; see $runs/run-$n.log"
  fi
}

cmd_harvest() {
  local n pid sha
  n="$(latest_run)"
  (( n > 0 )) || die "no runs to harvest"
  if pid="$(active_pid)"; then die "run $n is still active (pid $pid); stop it first"; fi
  clear_stale_lock
  if [[ -z "$(git -C "$wt" status --porcelain)" ]]; then
    # A clean worktree means one of two very different things: the run really
    # produced nothing, OR its work is already parked on oh-run-$n (park commits
    # the worktree and resets it, leaving it clean). Marking the second case
    # harvested is a lie that hides finished work: run 249's slice sat on its
    # branch for 16 hours while `status` reported "finished and harvested",
    # because status only tests that the marker file exists.
    if [[ ! -f "$runs/harvested-$n" ]] \
       && git -C "$main_root" rev-parse -q --verify "oh-run-$n" >/dev/null 2>&1; then
      echo "run $n is parked on oh-run-$n ($(git -C "$main_root" rev-parse --short "oh-run-$n")) and NOT harvested;"
      echo "  harvest it by hand and record .oh-runs/harvested-$n before launching anything else"
      return 1
    fi
    echo "run $n left no changes"
    touch "$runs/harvested-$n"
    return 0
  fi
  [[ -z "$(git -C "$main_root" status --porcelain)" ]] \
    || die "main checkout has uncommitted changes; commit or stash them before harvesting"

  if git -C "$wt" status --porcelain | grep -qE '(package(-lock)?\.json|go\.(mod|sum))$'; then
    echo "WARNING: run $n changed dependencies; node_modules in the worktree is a" >&2
    echo "symlink to the main checkout, so re-run npm install there after review" >&2
  fi

  git -C "$wt" add -A
  git -C "$wt" commit -q --no-verify -m "openhands run $n (unverified)"
  sha="$(git -C "$wt" rev-parse HEAD)"
  if ! git -C "$main_root" cherry-pick --no-commit "$sha" >/dev/null 2>&1; then
    # Every run edits MATRIX.md and its rows are adjacent lines, so two runs
    # that update neighbouring capabilities conflict textually. Merge that file
    # row by row; anything else, or both sides changing one row, is left for a
    # person -- with both checkouts restored exactly as they were.
    local conflicted matrix="docs/compatibility/MATRIX.md" tmp
    conflicted="$(git -C "$main_root" diff --name-only --diff-filter=U)"
    tmp="$(mktemp -d)"
    if [[ "$conflicted" == "$matrix" ]] \
      && git -C "$main_root" show ":1:$matrix" >"$tmp/base" 2>/dev/null \
      && git -C "$main_root" show ":2:$matrix" >"$tmp/ours" \
      && git -C "$main_root" show ":3:$matrix" >"$tmp/theirs" \
      && python3 "$main_root/scripts/merge-matrix-rows.py" "$tmp/base" "$tmp/ours" "$tmp/theirs" "$main_root/$matrix"; then
      git -C "$main_root" add "$matrix"
      echo "resolved a MATRIX.md conflict row by row"
    else
      rm -rf "$tmp"
      git -C "$main_root" cherry-pick --abort 2>/dev/null || git -C "$main_root" reset -q --merge
      # Undo the harvest commit so the run's work is back as uncommitted
      # changes in the worktree; `launch` then refuses until it is dealt with.
      git -C "$wt" reset -q --soft HEAD~1
      git -C "$wt" reset -q
      die "run $n does not apply cleanly to main (conflicts: ${conflicted:-unknown}); both checkouts restored; resolve by hand"
    fi
    rm -rf "$tmp"
  fi
  git -C "$main_root" cherry-pick --quit 2>/dev/null || true
  # Leave the changes unstaged in the main checkout, as a run would have.
  git -C "$main_root" reset -q
  git -C "$wt" reset -q --hard main
  echo "$sha" >"$runs/harvested-$n"
  echo "run $n harvested into $main_root (uncommitted, for review):"
  git -C "$main_root" status --porcelain | sed 's/^/  /'
}

cmd_park() {
  # Preserve a finished run's work on a branch without harvesting it, so the
  # next item can be launched immediately. `launch` resets the worktree to
  # main HEAD, which would throw the work away; parking commits it to
  # oh-run-N first. Harvest a parked run later by hand:
  #   git -C <worktree> diff <sha>~1 <sha> -- . ':(exclude)docs/compatibility/MATRIX.md' \
  #     | git apply --3way --index      # then splice the MATRIX rows by hand
  # Added 2026-09-16: the 09-15 and 09-16 reviews each lost a whole night to a
  # session that could not harvest, and an unharvested run blocks every later
  # launch. Parking caps that loss at one run.
  local n pid sha
  n="$(latest_run)"
  (( n > 0 )) || die "no runs to park"
  if pid="$(active_pid)"; then die "run $n is still active (pid $pid); stop it first"; fi
  clear_stale_lock
  if [[ -z "$(git -C "$wt" status --porcelain)" ]]; then
    # A clean worktree means one of two very different things: the run really
    # produced nothing, OR its work is already parked on oh-run-$n (park commits
    # the worktree and resets it, leaving it clean). Marking the second case
    # harvested is a lie that hides finished work: run 249's slice sat on its
    # branch for 16 hours while `status` reported "finished and harvested",
    # because status only tests that the marker file exists.
    if [[ ! -f "$runs/harvested-$n" ]] \
       && git -C "$main_root" rev-parse -q --verify "oh-run-$n" >/dev/null 2>&1; then
      echo "run $n is parked on oh-run-$n ($(git -C "$main_root" rev-parse --short "oh-run-$n")) and NOT harvested;"
      echo "  harvest it by hand and record .oh-runs/harvested-$n before launching anything else"
      return 1
    fi
    echo "run $n left no changes; nothing to park"
    touch "$runs/harvested-$n"
    return 0
  fi
  git -C "$wt" add -A
  git -C "$wt" commit -q --no-verify -m "openhands run $n (parked, unverified)"
  sha="$(git -C "$wt" rev-parse HEAD)"
  git -C "$wt" branch -f "oh-run-$n" >/dev/null
  echo "$sha" >"$runs/parked-$n"
  git -C "$wt" reset -q --hard main
  echo "run $n parked on branch oh-run-$n ($sha); harvest it by hand before closing its queue item"
}

cmd_stop() {
  local pid
  if pid="$(active_pid)"; then
    kill "$pid"
    sleep 3
    kill -0 "$pid" 2>/dev/null && kill -9 "$pid"
    echo "stopped run $(latest_run) (pid $pid)"
  else
    echo "no active run"
  fi
  clear_stale_lock
}

case "${1:-status}" in
  status)  cmd_status ;;
  next)    item="$(pick_item "${2:-}")"; echo "${item:-no unclaimed item}" ;;
  balance) deepseek_balance ;;
  launch)  cmd_launch "${2:-}" ;;
  harvest) cmd_harvest ;;
  park)    cmd_park ;;
  park-launch) cmd_park && cmd_launch "${2:-}" ;;
  stop)    cmd_stop ;;
  *) die "usage: $0 status|next [ID]|launch [ID]|harvest|park|park-launch [ID]|stop" ;;
esac
