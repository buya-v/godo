# godo — Softhouse project patterns

Environment topology, hard gates and codebase facts. Kept under 150 lines.

## HARD GATES

These are acceptance rules, not advice. A task that violates one is not done.

1. **`scripts/verify-run.sh` is the gate.** All nine legs must report `ok`:
   go build/vet, reviewer :8081, backend integration, frontend
   tsc/vitest/lint/build, browser specs. `env VERIFY_NO_WAIT=1 VERIFY_LEAN=0 bash scripts/verify-run.sh`.
   A worker's self-reported green is not evidence; the orchestrator re-runs it.
2. **Never weaken an assertion, delete one, or add a skip** to make a suite pass.
   If a test must change expectation, say so and why. Three defects here were
   tests that *could not fail*: a selection predicate tested without its write
   path, a `res.groups.implied_ids` assertion reading an undeclared field, and a
   rule-composition cell whose broad rule subsumed the narrow one.
3. **`docs/PRODUCT_SCOPE.md` defines done** (owner decision 2026-12-08: godo is
   its own product; Odoo is not the goal, yardstick or reference). A flow is
   done only when secure by default, drivable from the web client, covered by
   an always-run test in CI on a fresh database, and documented.
4. **Never modify an already-applied migration.** Add a new one. Core migrations
   live in `backend/migrations/` (tracked by `schema_migrations`), module ones in
   `backend/modules/<m>/migrations/` (`ir_module_migration`), each needing its
   module manifest version bumped.
5. **Never run two test suites at once.** Concurrent suites against the one
   test database deadlock with `SQLSTATE 40P01`, which looks like a real
   failure and is not. Hence isolation `shared-sequential`.
6. **Wire identifiers keep their names.** `res.company`, `res_company`,
   `company_id`, `company_ids`, `allowed_company_ids` and every FK column stay,
   though the user-facing term is **Organisation**. Renaming is a large
   migration nobody has asked for; it needs an explicit owner decision.

## Before closing a core-framework gap

`docs/architecture/CORE_IMPLEMENTATION_DECISIONS.md` is historical since
2026-12-08 (its compare-against-the-reference instructions cannot be followed),
but its design reasoning still holds. Two calls a task MUST state explicitly, or
a worker builds the Python-shaped version: related fields are **read-time joins
with build-time path resolution**, never stored-and-recomputed; field `domain`
is **structured JSON or a server-side answer**, never a Python expression.

HARD GATE: **an ad-hoc `go test` MUST pass BOTH `-p 1` AND `-parallel 1`.**
Every backend package shares the one test database and Go parallelises at two
levels: across *packages* (`-p`) and across `t.Parallel` tests *within* one
(`-parallel`). Either alone still deadlocks with `SQLSTATE 40P01` — measured
2026-10-15: a bare selector failed a different test on each of two runs, then
`-p 1` alone deadlocked `TestSetupTestSecurity`, while `-p 1 -parallel 1` ran
the same five packages green. An earlier version of this rule said `-p 1` only
and was wrong. *Enforcing check:* `scripts/test-backend.sh:47` hardcodes both,
which is why the gate was never affected — prefer that script, and never write
a bare or half-serialised selector into a brief.

## Environment topology

| What | Where |
|---|---|
| Dev database | `godo` on `localhost:5434` (container `godo-postgres`) |
| Test database | `godo_test` on `localhost:5433` (container `godo-postgres-test`) |
| Reviewer server | `localhost:8081`, built from the tree under test |
| Frontend dev | `localhost:4000` |

Containers come from `docker-compose.yml` (`godo-postgres`, `godo-postgres-test`,
`godo-redis`; on 2026-12-08 none existed on the host — the orchestrator starts
them). Never start another project's containers.
`godo-backend` is stale and deliberately left down.

## Codebase facts worth not re-deriving

- **`ir_model` / `ir_model_fields` MIRROR the Go registry; they are not the
  authority.** `fields_get` answers from the registry — the tables exist so
  access rules, field permissions and user-added fields have rows to reference.
  `BootstrapModels` refreshes both on every start with `ON CONFLICT DO UPDATE`,
  writing `state='base'` and never blanking a label (57 of 143 labels come from
  seed migrations, not `Description()`). It was `DO NOTHING` until 2026-10-15,
  so a label changed in Go never reached an installed DB. The godo-only
  `UNIQUE (name)` is **gone** (000066) — real data
  violates a name-uniqueness rule in four places. `state`'s DEFAULT
  is still `'manual'`, so all-`base` is maintained by startup, not invariant.
- Record rules: `LoadRecordRules` selects `ir_rule.groups` (`int4[]`) as
  `::text` and parses the `{422}` literal. Without the cast, API-created rules
  fail open; seeded rules are unaffected.
- `read` refuses a projection naming an undeclared field (`id`/`display_name`
  stay implicit). Field-level access (SEC-003) is separate: a declared field
  the user may not see is filtered, not refused.

## Flakes that are not defects

The browser specs fail under host pressure with `page.goto: Target page,
context or browser has been closed` — a killed browser process, not an
assertion failure; six such reds now measured against zero code-caused ones.
**Telling them apart:** a crash hits *different* specs each run and they pass
standalone; a real regression hits the *same* spec across all three browsers.
Do not re-run above load ~12; wait for the host to quieten.
Before diagnosing one, re-run the gate with `VERIFY_E2E_WORKERS=1`: two workers
under contention crash firefox on random specs, one ran the same 72 specs green.
*enforced by:* the pre-flight in `.softhouse/uat.md` and `verify-run.sh`'s knob.

## Promoted rules (run 2026-10-15-ir-model-mirror)

- **A test that passed on its first run is not yet evidence.** When a task's
  acceptance is green immediately because earlier tasks already made it true,
  the orchestrator perturbs the thing under test and records the red. T5 passed
  instantly; one `UPDATE ... state='manual'` proved it fails on the right model
  with the right message. *enforced by:* a handoff whose acceptance passed on
  attempt 1 with no planning-time red must carry a perturbation transcript, and
  the orchestrator runs it — a worker may not mutate a shared database.
- **Restating a premise more confidently is not verifying it.** A migration
  comment claimed "exactly two writers"; the fix, "every one hard-codes
  state='manual'", was a universal falsified by two of its own ten bullets
  twelve lines below. Both were caught by review, not the author.
  *enforced by:* a protected task's review re-derives every counted claim from
  the tree, and the counting criterion is stated beside the count.
- **Regenerate every brief when a task is added or deferred mid-run, before
  dispatching.** T6/T7 came from review findings and ran with no brief at all;
  T5 was deferred and its brief had gone stale — it still carried a red result
  the run had already fixed. *enforced by:* STEP 3 refuses a task whose brief
  predates the newest commit on the run's branch.
