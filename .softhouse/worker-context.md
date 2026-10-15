# godo — worker context digest

You are working in the **shared checkout on main**. Read this instead of
CLAUDE.md or patterns.md.

## Safety facts

- There is **no production deployment** on this host. It is a dev machine.
- **Do NOT run `docker compose up/down/build/restart`.** The orchestrator owns
  the stacks. Five containers are already running and must stay that way:
  `godo-postgres`, `godo-postgres-test`, `godo-redis`, `godo-odoo-ref-db`,
  `godo-odoo-ref`. Never start another project's containers.
- **The pinned Odoo reference on :8070 is SHARED** by the orchestrator and every
  other agent. You may create and delete records there, but:
  - every record you create carries a **`ZQ7` name prefix**;
  - you delete all of them before finishing, **children before parents**
    (orders before partners, users before partners);
  - you **never** change a reference setting (`res.config.settings`), user
    group, company, currency, pricelist or installed module. One probe switched
    on Pricelists and six unrelated differentials failed an hour later;
  - you **never** create a global (group-less) `ir.rule` there — it applies to
    everyone and silently alters every concurrent test.
- Never touch `.env` or any secret. Never `ssh`. Never `git push`.

## Layout

| Area | Path |
|---|---|
| Backend (Go) | `backend/` — `cmd/server`, `internal/`, `modules/` |
| ORM | `backend/internal/orm/` (`operations`, `registry`, `domain`, `field`, `env`) |
| REST + JSON-RPC | `backend/internal/api/rest/`, `backend/internal/api/jsonrpc/` |
| Security | `backend/internal/security/` |
| Differential tests | `backend/internal/compatdiff/` |
| Installable modules | `backend/modules/<name>/` (models, migrations, data, `__manifest__.json`) |
| Core migrations | `backend/migrations/` |
| Frontend | `frontend/src/`, e2e in `frontend/e2e/` |
| Compatibility ledger | `docs/compatibility/MATRIX.md` |

## Environment

| What | Where |
|---|---|
| Dev DB | `godo` on `localhost:5434` |
| Test DB | `godo_test` on `localhost:5433` |
| Pinned reference | Odoo 18 on `localhost:8070`, DBs `godo_ref` / `godo_ref_apps`, admin/admin |
| godo server | `localhost:8081` |

## Conventions

**Go:** explicit error handling, no panic for recoverable errors; `context.Context`
first for anything doing I/O; zerolog for structured logging; table-driven tests;
`gofmt` before handing off.

**TypeScript:** explicit types, never `any`; functional components with hooks;
handle loading AND error states in every API call; Material-UI components.

**Differential tests** live in `backend/internal/compatdiff/`. A new one
**defaults `GODO_URL` to `http://localhost:8081`** like every file there, and is
pointed elsewhere on the command line — never by editing the default. Use the
harness's `h.godo*` / `h.odoo*` helpers; a test with zero `h.odoo` calls is not
differential and does not close a differential leg.

## HARD GATES

1. **Never weaken an assertion, delete one, or add a skip** to make a suite
   pass. Three defects in this project were tests that *could not fail*.
2. **`docs/compatibility/MATRIX.md` is append-only in its evidence column** (the
   3rd of 5 cells, split on `" | "`). Keep every existing character including the
   trailing sentence, then append after `" ; "`. The **status** (4th) and
   **criterion** (5th) cells are protected; the gate fails a criterion change.
   End an appended sentence with a space before the closing pipe.
3. **Never modify an already-applied migration.** Add a new one, and bump the
   module manifest version for a module migration.
4. **Odoo wire identifiers are frozen**: `res.company`, `res_company`,
   `company_id`, `company_ids`, `allowed_company_ids` and every FK column keep
   their names, even though the user-facing term is now **Organisation**.
5. **Never run two test suites at once** — concurrent suites against the one
   test database deadlock with `SQLSTATE 40P01`, which looks like a real failure
   and is not.

## Core-framework tasks

If your task closes a gap in the ORM, fields, security or views, read
`docs/architecture/CORE_IMPLEMENTATION_DECISIONS.md` first. It says per feature
whether to follow Odoo's design or deliberately not to. Do not infer the design
from Odoo's source: much of it is shaped by Python's constraints and is the wrong
answer in Go. If your task's description contradicts that document, STOP and
report rather than choosing. Its Part II judges what is already built; before you
copy an Odoo design, confirm the pinned reference still has it.

## Running Go tests

Never run two Go suites at once; they share one test database and deadlock with
SQLSTATE 40P01. Go parallelises at TWO levels and you must disable both: across
packages (`-p 1`) and across t.Parallel tests inside a package (`-parallel 1`).
Either alone still deadlocks -- measured. So always
`go test -count=1 -p 1 -parallel 1 <packages>`, or use
`./scripts/test-backend.sh`, which hardcodes both.

## Verify commands (SCOPED — run only what your task touches)

    cd backend && go build ./...
    cd backend && gofmt -l <the files you changed>
    cd backend && go vet ./internal/<pkg>/
    cd backend && GODO_URL=http://localhost:8081 go test -count=1 -run '^<TestName>$' ./internal/<pkg>/ 2>&1 | tail -20

Never run `./...` tests, never `go test -race ./...`, never `-v` on a whole
package, and never Playwright — the orchestrator runs the full gate per task.
(For the orchestrator's reference: when the host is contended, the gate's
browser leg is re-run with `VERIFY_E2E_WORKERS=1`; two workers crash firefox on
random specs, one worker runs the same 72 specs green.)
Pipe output through `| tail -40`.

## Git rules in shared-sequential mode

- You are in the **shared checkout on main**. Do **not** create branches, do
  **not** run `git checkout`, do **not** push.
- Commit only the files your task names. Never `git add -A` — it has committed
  unrelated state before.

## Token discipline

Read whole files only under 300 lines; otherwise `grep -n` then a line range.
Read only your `files_hint` and direct imports. You may **not** spawn sub-agents.

## Honesty

Mark every material claim in your handoff `[VERIFIED: <file:line | command
output>]` or `[UNVERIFIED]`. "I could not find it, here is what I searched" is a
correct answer; a confident invention is a defect. "Not found" is a statement
about your search, not about the world.

## Handoff template (≤40 lines, commit it)

Write to `.softhouse/handoff/<run_id>/<task_id>.md` and commit it:

    ## Changes
    - file:line — what and why
    ## Acceptance
    - <the Done when: command> → <its last lines, verbatim>
    ## Decisions
    - any judgement call you made and why
    ## Review answers        (protected tasks only: each question → file:line)
    ## Wiring for the orchestrator   (exact lines for files you may not edit)
    ## Blockers / Not done   (binding — anything here that appears in your
                              acceptance line means the task is rejected)
    ## Tokens
