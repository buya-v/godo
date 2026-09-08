#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
lock_dir="$repo_root/.compat-task.lock"
owner_file="$lock_dir/pid"

# Recover locks left behind when an OpenHands process is closed abruptly. The
# mkdir remains atomic, while the owner PID lets us distinguish an active run
# from a stale lock created by an interrupted terminal session.
while ! mkdir "$lock_dir" 2>/dev/null; do
  owner_pid=""
  if [[ -f "$owner_file" ]]; then
    owner_pid="$(<"$owner_file")"
  fi
  if [[ "$owner_pid" =~ ^[0-9]+$ ]] && kill -0 "$owner_pid" 2>/dev/null; then
    echo "another compatibility task is already running (pid $owner_pid)" >&2
    exit 2
  fi
  rm -f "$owner_file"
  if ! rmdir "$lock_dir" 2>/dev/null; then
    echo "compatibility task lock is busy and its owner could not be verified" >&2
    exit 2
  fi
done
echo "$$" > "$owner_file"
trap 'rm -f "$owner_file"; rmdir "$lock_dir" 2>/dev/null || true' EXIT

cd "$repo_root"
task_prompt=$(cat <<'PROMPT'
Work in the current repository on exactly one highest-priority unchecked item
from IMPROVEMENT_PLAN.md. Read docs/compatibility/TASK_TEMPLATE.md first.
Read docs/compatibility/CURRENT_STATUS.md before choosing the capability; use
its priority queue to avoid rediscovering completed work.
Use MATRIX.md as the execution status source: prefer a capability marked
Investigating, Implementing, or Not started. Do not revisit a Locally verified
capability unless MATRIX.md names a specific unresolved sub-gap for this run.
Choose one capability ID, implement the smallest vertical slice, add tests,
run the required verification commands, and update MATRIX.md with evidence.
Do not claim full Odoo parity. Do not modify unrelated files. If credentials,
approval, or external Odoo access is required, stop and report the blocker.
PROMPT
)

exec openhands --headless --llm-approve --json --task "$task_prompt"
