# godo — Softhouse patterns archive

Postmortems live here. `patterns.md` holds only promoted rules, capped at 150
lines.

<!-- LEARNED PATTERNS START -->

### Run 2026-10-09-orm010-savepoint — ORM-010 savepoint differential + leg re-attribution (2026-10-09)

- **What worked**: The scout step (STEP 0.6) cut a third of the plan before any
  agent ran. I had briefed a recompute differential; grepping found
  `TestComputedFieldsDifferential` already creates a dependency chain, writes a
  dependency and compares the recomputed totals on both sides. The prior audit
  had declared that leg uncovered by dismissing the test as "ORM-006 value
  parity, not ORM-010 ordering" — but the criterion word is *recompute*, and
  that same audit concluded only value parity is observable over RPC. Scouting
  also established that the savepoint API has no production caller and that
  savepoint semantics are reachable only through the nested `BeginTx` in the CSV
  import row loop, which gave T1 a real target instead of an impossible one.
  Shared-sequential mode was the right call: concurrent suites deadlock on the
  single test database, so parallel workers were never an option here.
- **What failed / caught in review**: Nothing from the workers. Four defects
  were found and **two of them were mine, in the task brief**. (1) I claimed
  godo's savepoint API has zero callers; the grep that established it was
  `grep -v 'internal/db/transaction'`, which silently excluded
  `transaction_test.go` — six `tx.Savepoint()` calls. (2) I named a symbol
  `RollbackTo` that **does not exist anywhere in the Go source**; it appears in
  this repository only inside MATRIX.md, because the brief invented it and the
  note restated it. My first correction then *repeated* the phantom symbol, and
  only the delta review caught that. (3) The `later_rows_still_checked` guards
  are count-based (`>= 2` per side) and do not attribute reports to distinct
  rows, so "both failures surfaced" is a floor rather than a proof — I had
  waved those floors through in my own review; the independent reviewer pushed
  harder. (4) A stale docstring in T1's new test still described subtest 1 as
  asserting the valid row's *presence*, contradicted by its own MEASURED
  paragraph and by the code.
- **New knowledge**: Both godo's `/import` and the reference's `res.partner.load()`
  are **all-or-nothing at the import boundary** — neither keeps the valid row
  when a sibling fails. So the savepoint property observable over RPC is "a
  failing row does not prevent later rows being evaluated", not sibling
  survival. `RollbackTo` never existed. `MAX_TRIES_ON_CONCURRENCY_FAILURE = 5`
  on both sides (`odoo/service/model.py:26`, `model_service.go:110`).
- **Planning advice**: A brief that asserts a symbol name or a "no callers"
  fact must have grep-verified it, including test paths, before a worker builds
  on it. T1's premise was wrong and the worker reported that instead of bending
  the test — the stop-and-report instruction is what made that safe.
- **UAT pass rate**: 2/2 tasks passed acceptance on first attempt.
- **CX scores**: n/a — no frontend task.
- **Design gate**: n/a — no UI task.
- **Backlog carried forward**: 3 items (savepoint API unwired → keep; the
  count-based assertion needing distinct-row attribution → keep, blocking any
  future promotion argument on this leg; the audit-under-crediting lesson →
  promoted to patterns.md).
- **Escalations applied**: none — `metrics.jsonl` was empty on the first run.
- **What the independent reviewer caught**: PASS, then DELTA PASS, with four
  findings — two orchestrator errors (the test-excluding grep and the phantom
  `RollbackTo`), one soft assertion I had accepted, one stale docstring. It
  verified each credited leg by opening the test and tracing helpers to raw
  `execute_kw` rather than accepting "all two-sided". It was worth every token.
- **Claims marked UNVERIFIED**: T2 flagged that the retry/cache constants came
  from the brief rather than source; the orchestrator then verified both at
  source. None outstanding.
- **Rules promoted to patterns.md**: 3 (see below).
- **Recurring lesson, no gate**: none yet — first run.

## Run 2026-10-15-ir-model-mirror — postmortem (pipeline 2.10, shared-sequential)

**Requirement.** Make the DB's model metamodel a faithful, maintained mirror of
the authoritative Go registry. The registry stays authoritative and `fields_get`
keeps answering from it; the mirror exists so access rules, field permissions
and user-added fields have rows to reference.

**Shipped.** 8 tasks approved (T1–T8), T9 is an owner decision still open.
Commits `a86527e`, `0b2cb52`, `a802f5b`, `fae8db6`, `ca4e8c8`, `9af6204`,
`464508b`, `8dcfb29`.

### What was measured, before → after

| | before | after | reference |
|---|---|---|---|
| `ir_model` rows at `state='manual'` | 141 of 143 | **0** | 0 of 140 |
| `ir_model_fields` rows | 8 (all `ir.filters`) | **985** across 92 models | 1641 |
| `ir_model` upsert | `ON CONFLICT DO NOTHING` (write-once) | `DO UPDATE`, self-healing on every start | — |
| godo-only `UNIQUE (name)` | present | dropped (000066) | never had it |

### The constraint that distorted the product

`ir_model` carried a **godo-only** `UNIQUE (name)`. The pinned Odoo 18 has only
`UNIQUE (model)` and *violates* godo's version — four duplicate `en_US` labels.
Consequences traced to it, not guessed: `mail.activity` is labelled "Activity"
and `mail.activity.type` "Activity Type" — singular, diverging from the
reference's plurals — purely to dodge the constraint, and the code comments said
so. And `installer.go` substituted a model's **technical name** when its
description was taken. That substitution is the **root cause of the 2026-10-09
activity-label discrepancy**, which an earlier run characterised but never
explained. T6 removed it; the test that once asserted the degradation now
asserts two models may share a label, and perturbation confirms it fails
without the fix.

### Failures, all found by someone other than the author

1. **A false premise written into a migration twice.** The comment claimed
   `ir_model` has "exactly two writers outside `*_test.go`" — there are ten.
   The correction, "every one of them hard-codes `state='manual'`", was a
   universal **falsified by two of its own ten bullets twelve lines below**.
   Both were caught by the independent opus review (PASS → DELTA FAIL → DELTA
   PASS), not by the author. The lesson now lives in the migration file itself:
   *restating a premise more confidently is not the same as verifying it.*
2. **A promoted rule that was wrong.** The previous run promoted the test
   serialisation gate as `-p 1`; the regression run then deadlocked
   `TestSetupTestSecurity` on 40P01, because Go parallelises at **two** levels.
   Corrected to `-p 1 -parallel 1` with both measurements. The enforcing check
   already cited — `scripts/test-backend.sh:47` — had it right all along, which
   is the argument for naming an enforcing check rather than writing prose.
3. **Mid-run tasks got no briefs.** T6/T7 were added from review findings and
   the brief set was never regenerated, so T6 ran with none; its worker
   reported the gap instead of inventing context. T5 was then deferred and its
   brief went stale — still carrying a red result the run had already fixed.
4. **A wrong inference in T3**, corrected in the same pass: `state='base'` was
   added to the fields `DO UPDATE` claiming it fixed the 8 `ir.filters` rows.
   It cannot — `ir.filters` is not a registered Go model, so the statement
   never emits a row for it. The clause was kept (it gives field rows the
   self-healing property) and the comment now says it is defensive and
   unexercised; T4 covered the branch.
5. **A build broken by a comment.** Editing `testutil.go`, the comment contained
   backticks and the DDL lives inside a Go raw string literal.

### What a green test was worth

T5's differential passed on its first run, because T1 and T2 had already made
it true. A test that has never been seen to fail is not evidence, so the
orchestrator perturbed it (`res.company` → `'manual'`): it failed on the right
model with the right message. Restoring it by **restarting the reviewer**
returned the row to `'base'` with no manual UPDATE — T2's self-healing upsert
demonstrated at the server level, which nothing else in the run had shown end
to end.

### Structural findings worth not re-deriving

- **The test database does not use the migration chain.** `godo_test` has no
  `schema_migrations`; its schema comes from a hand-written idempotent
  `alterSQL` block in `testutil.go`. The two schemas drift silently, and
  `godo_test` holds 13,949 `ir_model` rows against dev's 143 because suites
  leave generated models behind and nothing prunes them.
- **`ir_model_fields` had diverged** in the test DB and nobody noticed, because
  `getFieldMetadata` (`views.go:813`) selects `imf.ttype`/`imf.relation` then
  does `if err == nil` — the query *always* failed and silently fell back to the
  registry, so **no test has ever exercised the `ir_model_fields` branch**. That
  swallowed error is a real production defect, left in the backlog deliberately.
  v2.10's swallowed-error scan misses it because the scan reads only lines a
  diff *adds*.
- **`ir.ui.view` is not a registered model at all.** godo stores and loads views
  through raw SQL against `ir_ui_view` while the model is invisible to the ORM,
  to access rules and to every RPC client (`fields_get` returns "model
  ir.ui.view not found"). Filed as BL-14.

### Deviations from the pipeline, declared

- The skill says shared-sequential workers commit to main themselves. The
  orchestrator gated and committed instead, because *a worker's self-reported
  green is not evidence* is the stronger rule. Knowing deviation.
- Worktree isolation was not used: `pipeline.json` pins `shared-sequential` for
  a measured reason (40P01 deadlocks, per-worker reviewer ports).
- The design gate did not apply — no new user-visible UI element this run.

## Archived from patterns.md on 2026-10-16 (run 2026-10-15-ir-model-mirror, STEP 9)

Still binding. Moved only to hold patterns.md under its 150-line cap.

### Promoted rules, run 2026-10-09-orm010-savepoint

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
- (The third rule of that run, re-running the gate with `VERIFY_E2E_WORKERS=1`
  before diagnosing a browser-spec failure, was merged into patterns.md's
  "Flakes that are not defects" section rather than archived — it duplicated
  text already there.)

### Codebase fact: criteria not satisfiable over the RPC boundary

- Some criteria are **not satisfiable over the RPC boundary** — a finding, not
  a gap to grind at: `ORM-010`'s retry leg (both dispatchers retry internally,
  masking the conflict) and cache leg (the reference's cache is per-request);
  model `transient`/`abstract`/`_order` and field `compute`/`digits`/`context`,
  which godo never emits in `fields_get`.

### Run 2026-12-08-completeness-review — Completeness review of the godo project goal (2026-12-08)
- **What worked**: Six read-only audit tasks, one area each, scored against SCOPE.md as amended by recorded owner decisions (written once into the brief, so no worker re-opened a settled question). The shared `check-report.sh` acceptance (template headings in order, minimum scope rows, every cited path:line exists and is in range) was control-tested both ways before the first wave and caught nothing only because workers ran it themselves. Orchestrator re-verified all 12 reported P0s from the tree; all held.
- **What failed / caught in review**: One worker citation 14 lines off (T4, views.go:446 vs :460), micro-fixed. The orchestrator's own synthesis had two wrong SCOPE.md line refs and a wrong citation total (602 vs 476), caught by its self-check before acceptance — the synthesis is held to the same evidence rule as worker reports. Acceptance-log commits failed once: the repo ignores `*.log`, so evidence logs need `git add -f`; earlier runs never committed theirs.
- **New knowledge**: The pinned Odoo reference and the godo dev/test databases no longer exist on this host (no containers, volumes or images), so every differential skips and 8 "Differentially verified" rows cannot be re-checked. 19 MATRIX rows are contradicted by the code. SCOPE.md still states Odoo compatibility as the goal despite the 2026-09-30 decision. 11 distinct P0s: 8 security (i18n API open, caches never invalidated, default logins on every boot, constant JWT fallback, rules fail open on parse error, field access deny-all outside dev, attachments and mail.message ignore record scope), no UI path to any business transition, taxed invoices book the receivable ex-tax, and an Odoo SECURITY.md with no godo channel.
- **Planning advice**: For an audit run, require an exact `path:line` that shows the claim (not merely exists) — the checker can only prove existence; say so in the worker prompt (added from T5 on). Pass the run's cross-area facts (repo just went public; other areas' findings) to later workers to avoid double audits (T6).
- **UAT pass rate**: 7/7 tasks approved on the first attempt (one micro-fix). No live check: review ships Markdown only.
- **CX scores**: none (no frontend task).
- **Design gate**: none.
- **Backlog carried forward**: promote to next plan — security hardening run (P0s 1–8 + first-run admin); business-flow last mile (P0s 9–10, taxes in UI, picking views, always-run flow tests); goal/ledger/release hygiene (restate SCOPE.md, append re-measurements to 19 rows, quick starts, SECURITY.md). keep — owner decisions: security contact, reference restore vs retire, licensing, public internal tooling.
- **Escalations applied**: none (no failure tag repeated in the last three runs other than the excluded review-caught-defect).
- **What the independent reviewer caught**: no independent review ran (no protected task); orchestrator re-verification confirmed 12/12 P0 claims.
- **Claims marked UNVERIFIED**: everything that needs the absent reference; clean-machine docker boot; whether GitHub private vulnerability reporting is enabled; T5's stock.picking/project.task rendering.
- **Unverified assumptions**: no live check ran (verified=false); all findings are from code reading, none from executing a request.
- **Rules promoted to patterns.md**: none — patterns.md is at 148/150 lines and this run's lessons concern audit runs, not godo's codebase.
- **Recurring lesson, no gate**: none found in the archive for audit runs (first of its kind).

<!-- LEARNED PATTERNS END -->
