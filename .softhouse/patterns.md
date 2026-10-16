# godo — Softhouse project patterns

Environment topology, hard gates and codebase facts. Kept under 150 lines.

## HARD GATES

These are acceptance rules, not advice. A task that violates one is not done.

1. **`scripts/verify-run.sh` is the gate.** All fourteen legs must report `ok`:
   go build, go vet, reviewer server :8081, reference residue, reference state,
   backend integration, ledger shape/criteria/evidence, frontend
   tsc/vitest/lint/build, browser specs. Run it as
   `env VERIFY_NO_WAIT=1 VERIFY_LEAN=0 bash scripts/verify-run.sh`.
   A worker's self-reported green is not evidence; the orchestrator re-runs it.
2. **Never weaken an assertion, delete one, or add a skip** to make a suite pass.
   If a test must change expectation, say so explicitly and why. Three defects
   this project found were tests that *could not fail*: a selection predicate
   tested without its write path, a `res.groups.implied_ids` assertion reading an
   undeclared field, and a rule-composition cell whose broad rule subsumed the
   narrow one.
3. **`docs/compatibility/MATRIX.md` is append-only in its evidence column** (the
   3rd of 5 cells, split on `" | "`). Keep every existing character including the
   trailing sentence, then append after `" ; "`. The **status** cell (4th) and the
   **criterion** cell (5th) are protected: the gate fails a criterion change, and
   `VERIFY_ALLOW_CRITERIA_CHANGE=1` is the only sanctioned override. Runs
   rewrote criteria three times to fit their own work — hence the guard.
4. **Never modify an already-applied migration.** Add a new one. Core migrations
   live in `backend/migrations/` tracked by `schema_migrations`; module
   migrations in `backend/modules/<m>/migrations/` tracked by
   `ir_module_migration`, and each needs its module manifest version bumped.
5. **The pinned Odoo reference is SHARED** by every agent and the orchestrator.
   Probes may create and delete records there, but every record must carry a
   `ZQ7` name prefix and be deleted before finishing (children before parents:
   orders before partners, users before partners). Never change a reference
   setting (`res.config.settings`), user group, company, currency, pricelist or
   installed module — one probe switched on Pricelists and six unrelated view
   differentials failed an hour later. **Never create a global (group-less)
   `ir.rule` on the reference**: it applies to everyone and silently alters every
   concurrent differential.
6. **Never run two test suites at once.** Concurrent suites against one test
   database deadlock with `SQLSTATE 40P01`, which looks like a real failure and
   is not. This is why isolation is `shared-sequential`.
7. **Odoo wire identifiers are frozen.** `res.company`, the `res_company` table,
   `company_id`, `company_ids`, `allowed_company_ids` and every FK column keep
   their names, even though the user-facing term is now **Organisation**. ~123
   differential tests compare against the pinned reference and that comparison is
   the project's main quality baseline. Renaming a wire identifier forfeits it.
8. **A new differential test defaults `GODO_URL` to `http://localhost:8081`** like
   every file in `internal/compatdiff`, and is pointed elsewhere on the command
   line — never by editing the default.

## Before closing a core-framework gap

Read `docs/architecture/CORE_IMPLEMENTATION_DECISIONS.md`. It records, per
feature, whether to copy Odoo's design, diverge on mechanism, diverge on
semantics, or be deliberately stricter — and why. The default failure mode is
reimplementing Odoo's Python-shaped design in Go because that is what Odoo's
source shows. Two calls that a task MUST carry explicitly, because a worker will
otherwise build the Odoo version: related fields are **read-time joins with
build-time path resolution**, never stored-and-recomputed; and field `domain` is
**structured JSON or a server-side answer**, never a Python expression string.

HARD GATE: **an ad-hoc `go test` MUST pass BOTH `-p 1` AND `-parallel 1`.**
Every backend package shares the one test database, and Go parallelises at two
levels: across *packages* (`-p`) and across `t.Parallel` tests *within* a
package (`-parallel`). Either one alone still deadlocks with `SQLSTATE 40P01`.
Measured 2026-10-15, both halves the hard way: a bare multi-package selector
failed a DIFFERENT test on each of two consecutive runs
(`TestRequireReadableReportsWithheldRecords`, then
`TestIntegration_UnlinkScrubsArrayStoredMany2many`); and `-p 1` ALONE then
deadlocked `TestSetupTestSecurity` on 40P01, while `-p 1 -parallel 1` ran the
same five packages green. An earlier version of this rule said `-p 1` only and
was wrong. Enforcing check: `scripts/test-backend.sh:47` hardcodes exactly
`-p 1 -parallel 1`, which is why the gate was never affected -- prefer that
script, and never write a bare or half-serialised selector into a task brief.

HARD GATE: **check the pinned reference still has the design before copying it.**
Three subsystems in godo reimplement an Odoo that no longer exists — most plainly
`ir_translation`, which Odoo deleted in 16 and which `to_regclass` reports absent
on the pinned 18. One query against :8070 settles it. Part II of the decisions
document lists the rest and what to do with each.

## Environment topology

| What | Where |
|---|---|
| Dev database | `godo` on `localhost:5434` (container `godo-postgres`) |
| Test database | `godo_test` on `localhost:5433` (container `godo-postgres-test`) |
| Pinned reference | Odoo 18 @ `4cadc97d` on `localhost:8070`, databases `godo_ref` and `godo_ref_apps`, admin/admin (container `godo-odoo-ref`, DB `godo-odoo-ref-db`) |
| Reviewer server | `localhost:8081`, built from the tree under test |
| Frontend dev | `localhost:4000` |

Five containers only: `godo-postgres`, `godo-postgres-test`, `godo-redis`,
`godo-odoo-ref-db`, `godo-odoo-ref`. Never start another project's containers by
name. `godo-backend` is stale and deliberately left down.

## Codebase facts worth not re-deriving

- The ledger is append-only, so **a note describing a gap is never edited when
  later work closes it**. Grepping it returns history, not current state:
  assume nothing in an evidence cell is still true and re-measure.
- **`ir_model` / `ir_model_fields` are a MIRROR of the Go registry, not the
  authority.** `fields_get` answers from the registry; the tables exist so
  access rules, field permissions and user-added fields have rows to reference.
  `BootstrapModels` refreshes both on every server start with `ON CONFLICT ...
  DO UPDATE`, writing `state='base'` and never blanking a label (57 of 143
  labels come from seed migrations, not `Description()`). Until 2026-10-15 it
  was `DO NOTHING` — write-once — so a label changed in Go never reached an
  installed database. The godo-only `UNIQUE (name)` is **gone** (migration
  000066): the reference has only `UNIQUE (model)` and violates the name one in
  four places. `state`'s column DEFAULT is still `'manual'`, so all-`base` is
  maintained by startup, not an invariant.
- Record rules: `LoadRecordRules` selects `ir_rule.groups` (an `int4[]`) as
  `::text` and parses the `{422}` literal. Without the cast, API-created rules
  fail open. Seeded rules are unaffected.
- `read` refuses a projection naming an undeclared field (`id` and
  `display_name` stay implicit). Field-level access (SEC-003) is separate: a
  declared field the user may not see is filtered, not refused.
- The stock differentials validate the pickings they seed and Odoo refuses to
  unlink a `done` picking, so they cannot clean up through the API. The gate's
  `reference residue` leg runs `scripts/purge-reference-test-residue.sh` before
  checking the fingerprint. The fingerprint pins thirteen data-row counts
  exactly; all are non-transient tables. **Never pin a transient model's count**
  (`account.payment.register`, `stock.backorder.confirmation`) — Odoo vacuums
  them and the fingerprint would flap.
- Some criteria are **not satisfiable over the RPC boundary** and that is a
  finding, not a gap to grind at: `ORM-010`'s retry leg (both dispatchers retry
  internally and mask the conflict) and cache leg (the reference's environment
  cache is per-request); model `transient`/`abstract`/`_order` and field
  `compute`/`digits`/`context`, which godo never emits in `fields_get`.

## Flakes that are not defects

The browser specs fail under host pressure with `page.goto: Target page,
context or browser has been closed` — a browser process killed, not an assertion
failure. Five such reds were measured against zero code-caused ones. **Telling
them apart:** a crash hits *different* specs each run and they pass standalone;
a real regression hits the *same* spec across chromium, firefox and webkit. Do
not re-run the browser suite above load ~12; wait for the host to quieten.
Before diagnosing one, re-run the gate with `VERIFY_E2E_WORKERS=1`: two workers
under contention crash firefox on random specs, one ran the same 72 specs green.
*enforced by:* the pre-flight in `.softhouse/uat.md` and `verify-run.sh`'s knob.

## Promoted rules (run 2026-10-09-orm010-savepoint)

- A brief or ledger note that asserts a SYMBOL NAME must have grep-verified the
  symbol exists in source first. A phantom `RollbackTo` reached the ledger twice
  because the brief invented it. *enforced by:* the independent reviewer verifies
  every cited symbol and `file:line` before looking further, and a protected
  task's `review_questions` require the citation.
- A grep used to establish "no callers" must not exclude test paths: `grep -v
  'internal/db/transaction'` silently hid six `tx.Savepoint()` calls in
  `transaction_test.go`. Scope such a claim to "no PRODUCTION caller" and show
  the test hits. *enforced by:* the reviewer re-runs any "no callers" grep
  without the exclusion and reports the delta.
- Before diagnosing a browser-spec failure, re-run the gate with
  `VERIFY_E2E_WORKERS=1`. Two workers under host contention crash firefox on
  random specs; one worker ran the same 72 specs green. *enforced by:* the
  pre-flight step in `.softhouse/uat.md` and `verify-run.sh`'s own knob.
