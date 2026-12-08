# Brief — run 2026-12-08-goal-reset

Read this in full before your TASK BLOCK.

## The owner decision this run implements (2026-12-08, binding)

> "Forget about odoo. The ultimate goal of the project is to build a modern
> business suite using the Go language."

godo is its own product. Odoo is no longer the goal, the yardstick or the
reference. This run (1) writes godo's own product scope, and (2) retires the
machinery that measured godo against Odoo, so later runs plan and accept work
against godo's scope.

## Positioning (owner decision 2026-12-08, binding; from docs/research/MARKET_ALTERNATIVES.md)

godo is a **fully open, single-binary business suite for public bodies, NGOs
and cooperatives**. Cooperative and membership management is the flagship.
Accounting stays deliberately narrow: invoicing, taxes, payments, a basic
ledger, exports — integrate rather than build payroll, deep localisation, bank
feeds and e-invoicing networks. CRM and Project are "integrated, good enough"
(no feature race with Twenty or Huly); their value is the shared contact,
product and organisation model and the realtime bus. Not built: manufacturing,
POS, e-commerce, HR/payroll. Differentiators to state: one-binary self-hosting,
a fully open licence with no enterprise tier, typed Go modules with safe,
bundled upgrades. Performance is a supporting point, never the headline.

## Standing facts

- Product scope decisions that STILL hold (they are product scope now, not
  parity choices): mail, followers, activities, templates and the realtime
  bus are in; taxes (percent and fixed) are in; timesheets are out; report
  rendering keeps godo's own layout (no QWeb, no CJK font work); project
  tasks have many assignees (`user_ids`); the scoping entity is called
  **Organisation** in user-facing text.
- The included application families today: Contacts/Product, CRM, Sales,
  Inventory, Accounting/Invoicing, Project, plus Mail/Discuss and the
  godo-only Cooperative (`coop.*`) extension and workflow engine
  (`ir.workflow.*`).
- The 2026-12-08 completeness review (`docs/completeness/REPORT.md` and the six
  area reports) is the current measured state. It is a dated record: do not
  edit it.
- The Odoo 18 reference environment does not exist on this host; every
  differential test already skips. Retiring them removes no running check.
- Retiring the differential suite removes the only end-to-end proof some flows
  had. That is accepted: replacing it with always-run scenario tests is a
  later run, and the new scope must say so.

## Scope IN / OUT for every task

OUT, in every task, even where adjacent:
- **Renaming wire identifiers** (`res.company`, `res_company`, `company_id`,
  `company_ids`, `allowed_company_ids`, any table or column, any model name).
  The owner has not asked for it; it is a separate decision.
- **Applied migrations** — never edited, even if their file names say odoo18.
- **Code comments** that mention Odoo or a MATRIX row id (240 Go files). Not
  this run; only the few comments that point at a FILE this run deletes are
  re-pointed, and only where a task lists them.
- `backend/internal/api/jsonrpc/odoo_error.go` — it is godo's own wire format
  for errors, used by godo's client.
- The OpenHands tooling (`scripts/oh-*.sh`, `tasks/`) — a separate owner
  decision about internal tooling. Leave it, even if a doc it reads is deleted.
- `docs/completeness/` and `.softhouse/runs|handoff|briefs|patterns-archive.md`
  — dated records; never edited by this run.
- Running servers, docker, or the browser specs.

## Test discipline

- Backend tests: ONLY through the project's serialized form
  `go test -p 1 -parallel 1 -count=1 <packages>` and only the packages you
  touched; the orchestrator runs the full suite.
- Script checks live in `scripts/tests/` as Python `unittest` files and run
  with `python3 -m unittest <file>`.

## What the reviews will attack

- A deleted file still referenced by something that runs (CI, `verify-run.sh`,
  a Makefile, `docker-compose*.yml`, a script, a Go import, a test).
- A retired gate leg whose removal also removed a leg that is NOT Odoo-related
  (go build/vet, backend integration, frontend tsc/vitest/lint/build, browser
  specs must all survive).
- A doc that now links to a deleted file.
- Anything in OUT above.

## Handoff

`.softhouse/handoff/2026-12-08-goal-reset/<Tn>.md`, ≤40 lines: Changes /
Acceptance (paste your Done-when output) / Decisions / Review answers (protected
tasks) / Blockers-Not-done / Tokens.
Do NOT commit: in this run the orchestrator gates and commits your work.
