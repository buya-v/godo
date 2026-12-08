# Brief — run 2026-12-08-security-hardening

Read this in full before your TASK BLOCK.

## Goal

Close the eight P0 security gaps listed in `docs/PRODUCT_SCOPE.md` (Current
gaps, P0 rows 1–8) and give a production-mode first run a usable admin. godo
is public; every gap here is live in the public code. The measured detail for
each gap is in `docs/completeness/security-and-base.md` (G1–G6),
`docs/completeness/modules-actions-services.md` (G1, G2) and
`docs/completeness/release-readiness.md` (G2, G3). Those reports are dated
records: read them, never edit them.

The bar (PRODUCT_SCOPE "Definition of done", item 1): **secure by default** —
it works with a production configuration (no dev mode, no default logins, a
configured secret), enforces access rights, record rules and Organisation
scope, and **fails closed**.

## Modes, as they exist today

- Development mode = `config.Security.Development`, true when `DEVELOPMENT`,
  `GO_ENV=development`, `GODO_DEV=1` or `GODO_TEST=1`
  (`backend/internal/config/config.go:159`). docker-compose runs `GODO_DEV=1`.
  Dev mode accepts plaintext passwords (`backend/internal/auth/login.go:94`).
- Tests: `backend/internal/testutil` connects to `godo_test` on :5433
  (container `godo-postgres-test`, started by the orchestrator). **A missing DB
  makes tests SKIP**, so every test command in this run sets
  `TEST_DB_REQUIRED=true`.
- The browser specs and the compose dev stack log in as `admin`/`admin` and
  `test`/`test`. They must keep working in **development mode**. Production
  mode is what changes.

## Rules for every task

- Fail closed. When the code cannot decide (parse error, DB error, unknown
  model), deny and log; never skip a check.
- No new default credential or secret anywhere in the tree, including tests'
  production-mode paths and docs.
- Never weaken, delete or skip an existing test to make a suite pass. If an
  existing test asserted the insecure behaviour, change its expectation and say
  why in the handoff.
- Never modify an applied migration; the next core migration is
  `backend/migrations/000068_*` (only T7 adds one).
- Backend tests ONLY as
  `cd backend && TEST_DB_REQUIRED=true go test -p 1 -parallel 1 -count=1 <pkgs>`,
  for the packages you touched; the orchestrator runs the full suite.
- Write each THREAT's test first, watch it fail on the current tree (paste the
  red in the handoff), then fix.
- `gofmt`, `go build ./...` and `go vet ./...` clean before handing off.

## OUT, in every task

- Renaming wire identifiers (`res.company`, `company_id`, …).
- Self-service password change, token refresh, sessions (P1, a later run).
- Implied groups and per-operation rule modes (P1, a later run).
- Frontend changes, except where a task says so.
- Running docker, the reviewer server or the browser specs.

## Handoff

`.softhouse/handoff/2026-12-08-security-hardening/<Tn>.md`, ≤40 lines:
Changes / Acceptance (Done-when output + red-then-green of each threat test) /
Decisions / Review answers / Blockers-Not-done / Tokens.
Do NOT commit: the orchestrator gates, reviews and commits.
