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

# Task selection. A pre-selected task (COMPAT_TASK, normally supplied by
# scripts/oh-pipeline.sh from docs/compatibility/RUN_QUEUE.md) skips the survey
# of the plan and ledger that otherwise costs every run several minutes, and
# keeps runs on the work that matters rather than the nearest tidy-up.
if [[ -n "${COMPAT_TASK:-}" ]]; then
  selection="Work on this pre-selected task and nothing else:

${COMPAT_TASK}

Read docs/compatibility/TASK_TEMPLATE.md first, then only the parts of
docs/compatibility/CURRENT_STATUS.md and MATRIX.md that concern this
capability. Do not survey the rest of the plan."
else
  selection=$(cat <<'PROMPT'
Work in the current repository on exactly one highest-priority unchecked item
from IMPROVEMENT_PLAN.md. Read docs/compatibility/TASK_TEMPLATE.md first.
Read docs/compatibility/CURRENT_STATUS.md before choosing the capability; use
its priority queue to avoid rediscovering completed work.
Use MATRIX.md as the execution status source: prefer a capability marked
Investigating, Implementing, or Not started. Do not revisit a Locally verified
capability unless MATRIX.md names a specific unresolved sub-gap for this run.
Choose one capability ID.
PROMPT
)
fi

common=$(cat <<'PROMPT'
Implement the smallest vertical slice, add tests, run the required verification
commands, and update MATRIX.md with evidence.
Do not claim full Odoo parity. Do not modify unrelated files. If credentials,
approval, or external Odoo access is required, stop and report the blocker.

Known facts about this environment (learned from earlier runs):
- The pinned Odoo reference (godo_ref, godo_ref_apps) is shared by every run and
  every differential. Probes may create, read and delete ZQ7-prefixed records
  there, but must never change its settings (res.config.settings), user
  groups, companies, currencies, pricelists or installed modules: on
  2026-09-14 one probe switched on the Pricelists setting and six unrelated
  view differentials failed an hour later. If a behaviour only appears with
  a setting on, record that as a divergence instead of turning it on.
- Probes may create and delete ZQ7 records on the reference but must never
  change its settings, groups, companies or installed modules; `scripts/
  odoo-reference.sh fingerprint` records that state and fails on any drift,
  and `fingerprint --update` is the only way to record a deliberate change.
- You have a hard limit of 500 steps. Runs 93, 109 and 113 spent all of them
  reading the test harness, the module installer or the migration runner and
  changed nothing. Use the facts, file paths and helper names the task gives
  you instead of re-deriving them, read only what the change needs, and be
  editing the files the task names within roughly your first 60 steps. If a
  fact is missing, answer it with one small probe, not a survey.
- Never run two test suites at once. Concurrent runs against one test
  database deadlock with SQLSTATE 40P01, which looks like a real failure and
  is not. Run scripts/test-backend.sh integration once, alone, and summarise
  it with scripts/test-summary.py.
- Run `go test -race` only on the packages you changed, not ./...; the full
  race run is slow enough to exhaust the session.
- Frontend unit tests: `CI=true npx vitest run <file>`. If a vitest process
  seems to hang, do not spend the session on it -- note it and move on.
- Update the MATRIX.md row for the capability with evidence before you finish; a
  run that changes code without updating the ledger is incomplete. Append to
  the evidence column only: keep every existing character of it, including
  its final sentence (often "This slice does not claim full Odoo parity."),
  and add your note after it, separated by " ; ". Never edit the last column (the required
  acceptance evidence) and never set a status above Implementing: the
  reviewer decides promotion against the unchanged criterion.
- Do not git commit or push. Leave every change in the working tree; it is
  reviewed and re-verified before anything is committed.
- A differential test you add must default GODO_URL to http://localhost:8081
  like every other file in internal/compatdiff; run it against your isolated
  server with GODO_URL=http://localhost:8082 set in the command, never by
  changing the default. Run 40 wrote :8082 into the test and it failed in
  review once that server was running the code of another run.
- The pinned reference (godo_ref, godo_ref_apps) is shared by every run and by
  the reviewer. Name every record you create there with a "ZQ7" prefix and
  delete all of them before you finish -- orders before their partners, users
  and companies before their partners. Runs 29, 35 and 36 left probe
  partners, leads and an order behind that the reviewer had to remove.
PROMPT
)

# Isolated mode (OH_ISOLATED=1, set by scripts/oh-pipeline.sh): the run works in
# its own git worktree with its own test database, dev database and dev server,
# so it can proceed while the previous run is verified in the main checkout.
if [[ "${OH_ISOLATED:-}" == "1" ]]; then
  export TEST_DB_NAME="${TEST_DB_NAME:-godo_test_oh}"
  export GODO_URL="${GODO_URL:-http://localhost:8082}"
  env_facts=$(cat <<'PROMPT'
- Your environment is isolated from the reviewer. Your test database is
  godo_test_oh (TEST_DB_NAME is already exported, so scripts/test-backend.sh
  uses it). Your dev server is http://localhost:8082 on the godo_oh database;
  after changing backend code restart it with scripts/oh-dev-server.sh.
  GODO_URL already points the differential tests at it. Never touch the
  server on :8081 or the godo and godo_test databases.
- Do not run Playwright. Its specs and dev server are wired to :8081 and
  :4000, which belong to the reviewer; browser specs are run during review.
PROMPT
)
else
  env_facts="- The dev server on :8081 is shared. Do not replace it with your own build."
fi

task_prompt="${selection}

${common}
${env_facts}"

exec openhands --headless --llm-approve --json --task "$task_prompt"
