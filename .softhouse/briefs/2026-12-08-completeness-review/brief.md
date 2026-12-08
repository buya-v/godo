# Brief — run 2026-12-08-completeness-review

Read this in full before your TASK BLOCK. Every task in this run is a
**read-only audit** that produces ONE Markdown report. You change no code.

## What the run answers

How far is godo from its stated goal, area by area? What is missing,
what is only partly there, what is done, and what matters most next?
The answer is measured from the code as it stands at the run's fork base,
not from what the docs or the ledger say.

## The yardstick (what "the goal" is)

1. `docs/compatibility/SCOPE.md` — "Included framework scope" (10 bullets),
   "Included application scope" (6 families), "Required reference scenarios"
   (9), "Explicit protocol/product exclusions" and "Deferred application
   scope". These are the line items you score.
2. **Owner decisions that amend SCOPE.md** (binding; never re-open them):
   - Mail, followers, activities, templates and the realtime bus are IN scope.
   - CJK fonts and QWeb report rendering are ACCEPTED EXCLUSIONS (reports
     keep godo's own layout).
   - Timesheets are OUT (APP-PROJ-001's timesheet leg is an accepted
     exclusion; SCOPE scenario 9's timesheet part is therefore N/A).
   - Taxes (`account.tax`, percent and fixed, `tax_ids` on sale/invoice
     lines, computed totals) are IN scope.
   - The reference's cron worker stays stopped: TECH-003's scheduled-run,
     multi-worker and crash legs are accepted exclusions.
   - `project.task.user_ids` (many2many) replaces `user_id`; personal stages
     stay out of scope.
   - The scoping entity is called **Organisation** in user-facing text; the
     wire identifiers (`res.company`, `company_id`, …) deliberately keep
     their names. Do NOT report the old names as a gap.
   - **Odoo RPC compatibility is NOT a requirement (decided 2026-09-30).**
     godo is its own system. SCOPE.md's "API" level and the JSON-RPC bullet
     are therefore judged as "does godo's own web client and API work",
     not "can an Odoo client talk to it". Note where SCOPE.md's wording
     contradicts this decision — that is a finding for the synthesis.
   - Godo-only extensions that are deliberate: the `coop.*` family (7 models),
     `ir.workflow.*` (TECH-005's engine), `mail.template.render_engine`.
3. `docs/architecture/CORE_IMPLEMENTATION_DECISIONS.md` — per feature, whether
   godo copies Odoo's design, diverges, or is stricter. A divergence it records
   is not a gap. Two binding calls: related fields are read-time joins with
   build-time path resolution; field `domain` is structured JSON or a
   server-side answer, never a Python expression.
4. `.softhouse/roadmap-core-framework.md` — runs 3 (related fields) and 4
   (translations to jsonb) were planned and are the known open framework work.

## Standing facts

- **The ledger is history, not state.** `docs/compatibility/MATRIX.md` (62 rows)
  shows 54 "Locally verified" and 8 "Differentially verified"; its evidence
  cells are append-only, so a gap noted there may since have been closed and a
  "verified" may have regressed. Use a row as a pointer to where to look, never
  as proof. If the code contradicts a row, say so with the row id.
- **The pinned Odoo 18 reference does not exist on this host any more.** No
  godo or Odoo containers, volumes or images are present (measured 2026-12-08).
  No differential test can run here, and CI skips all of them ("pinned Odoo
  reference is not reachable"). Any claim that needs the reference is
  `[UNVERIFIED — needs reference]`.
- The backend test suite passes in CI against a fresh Postgres (42 packages,
  2026-12-08, commits #2–#4). Skipped tests are skipped, not passing: note
  where a capability's only proof is a skipped differential.
- Layout: backend Go under `backend/` (`internal/orm`, `internal/models`,
  `internal/security`, `internal/api/rest`, `internal/api/jsonrpc`,
  `internal/modules`, `modules/<app>`), frontend React/TS under
  `frontend/src` (`views/`, `pages/`, `components/`, `services/`), Playwright
  specs under `frontend/e2e`.

## Scope IN / OUT for every task

IN: read any file in the repo; run read-only commands (`grep`, `find`,
`wc`, `git log`, `go doc`, `go list`, `go build ./...`, `npx tsc --noEmit`,
`scripts/field-coverage.sh --help`-style inspection).

OUT — never, in any task:
- editing any file other than your report and your handoff;
- running any test suite (`go test`, `vitest`, `playwright`, `verify-run.sh`)
  — they need the single shared test database and the orchestrator owns it;
- `docker` anything, starting servers, network calls to other hosts;
- re-opening an owner decision listed above.

## The report template (every task, exactly these headings, in this order)

```markdown
# <Area> — completeness review

Run 2026-12-08-completeness-review, task <Tn>, fork base <short sha>.

## Verdict
<3–6 sentences: overall state of the area against the yardstick, the
single most important gap, and a coverage line:
"Scope items: C complete, P partial, M missing, X excluded/out of scope.">

## Scope coverage
| Item | Source | Status | Evidence | Notes |
|---|---|---|---|---|
<one row per yardstick line item assigned to this task; Source is
"SCOPE §framework 3", "SCOPE scenario 7", "MATRIX ORM-007", "decision 2026-09-16" …>

## Gaps
<numbered, most severe first. Each gap:>
### G<n>. <title> — P0|P1|P2
- **What is missing:** …
- **Evidence:** `path/file.go:123` (and/or the command you ran and its output)
- **Why it matters:** which user flow or scope item it blocks
- **Size:** S (≤1 day) | M (≤1 week) | L (>1 week), with the reason

## Strengths worth keeping
<short bullets: what is genuinely solid, with evidence>

## Ledger contradictions
<MATRIX rows whose status or evidence the code contradicts, or "none found">

## Unverified
<every claim you could not verify from the tree, and what would verify it>
```

### Status vocabulary (Scope coverage → Status column, exactly one of)

- `Complete` — implemented AND exercised by a test or a code path you read
  end to end. Cite both.
- `Partial` — implemented with named holes. Name them in Notes.
- `Missing` — not implemented, or only a stub/TODO.
- `Excluded` — an owner decision or SCOPE.md excludes it. Cite which.

### Severity

- **P0** — blocks an included end-to-end flow or makes a scope item unusable,
  or is a correctness/security defect in shipped behaviour.
- **P1** — a scope item is Partial in a way a real user would hit.
- **P2** — polish, depth, or parity detail a user rarely meets.

## Evidence rules

- Every Status other than `Excluded`, and every gap, cites at least one
  `path:line` that exists at the fork base, or a command plus its output.
- "Not found" is a statement about your search: write what you searched
  (`grep -rn 'onchange' backend/internal --include='*.go'` → 0 hits).
- Mark material claims `[VERIFIED: …]` or `[UNVERIFIED]` in your handoff.
- Prefer measuring to quoting: count models, fields, views, handlers, tests.

## What the review will attack

The orchestrator re-checks a sample of your cited `path:line`s and every P0.
A citation that does not exist, a Complete with no test, a gap that an
owner decision already settles, or a ledger status repeated as proof, sends
the report back.

## Handoff

`.softhouse/handoff/2026-12-08-completeness-review/<Tn>.md`, ≤40 lines:
Changes (your report path) / Acceptance (your Done-when output) / Decisions
(judgment calls on status or severity) / Blockers-Not-done / Tokens.
