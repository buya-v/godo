# godo — worker context digest

You are working in the **shared checkout on main**. Read this instead of
CLAUDE.md or patterns.md.

## Safety facts

- There is **no production deployment** on this host. It is a dev machine.
- **Do NOT run `docker compose up/down/build/restart`.** The orchestrator owns
  the stacks (`godo-postgres`, `godo-postgres-test`, `godo-redis`). Never start
  another project's containers.
- godo is its own product (owner decision 2026-12-08): `docs/PRODUCT_SCOPE.md`
  defines what is in scope and when a flow is done. Odoo is not the goal,
  yardstick or reference; there is no reference server.
- Never touch `.env` or any secret. Never `ssh`. Never `git push`.

## Layout

| Area | Path |
|---|---|
| Backend (Go) | `backend/` — `cmd/server`, `internal/`, `modules/` |
| ORM | `backend/internal/orm/` (`operations`, `registry`, `domain`, `field`, `env`) |
| REST + JSON-RPC | `backend/internal/api/rest/`, `backend/internal/api/jsonrpc/` |
| Security | `backend/internal/security/` |
| Installable modules | `backend/modules/<name>/` (models, migrations, data, `__manifest__.json`) |
| Core migrations | `backend/migrations/` |
| Frontend | `frontend/src/`, e2e in `frontend/e2e/` |
| Product scope | `docs/PRODUCT_SCOPE.md` |

## Environment

| What | Where |
|---|---|
| Dev DB | `godo` on `localhost:5434` |
| Test DB | `godo_test` on `localhost:5433` |
| godo server | `localhost:8081` |

## Conventions

**Go:** explicit error handling, no panic for recoverable errors; `context.Context`
first for anything doing I/O; zerolog for structured logging; table-driven tests;
`gofmt` before handing off.

**TypeScript:** explicit types, never `any`; functional components with hooks;
handle loading AND error states in every API call; Material-UI components.

## HARD GATES

1. **Never weaken an assertion, delete one, or add a skip** to make a suite
   pass. Three defects in this project were tests that *could not fail*.
2. **Never modify an already-applied migration.** Add a new one, and bump the
   module manifest version for a module migration.
3. **Wire identifiers keep their names**: `res.company`, `res_company`,
   `company_id`, `company_ids`, `allowed_company_ids` and every FK column stay,
   even though the user-facing term is **Organisation**. Renaming needs an
   explicit owner decision.
4. **Never run two test suites at once** — concurrent suites against the one
   test database deadlock with `SQLSTATE 40P01`, which looks like a real failure
   and is not.

## Core-framework tasks

If your task closes a gap in the ORM, fields, security or views, read
`docs/architecture/CORE_IMPLEMENTATION_DECISIONS.md` first for its design
reasoning (it is historical since 2026-12-08: ignore its instructions to compare
against a reference or record in a ledger). Do not infer a design from another
product's Python source: much of it is shaped by Python's constraints and is the
wrong answer in Go. If your task's description contradicts that document's
reasoning, STOP and report rather than choosing.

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
