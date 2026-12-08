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


## Archived 2026-12-08 — run 2026-12-08-goal-reset (T6)

Reason: the owner retired Odoo as goal, yardstick and reference; the differential suite, ledger and reference tooling were deleted (T3–T5). Removed text, verbatim:

### patterns.md

1. **`scripts/verify-run.sh` is the gate.** All fourteen legs must report `ok`:
   go build/vet, reviewer :8081, reference residue and state, backend
   integration, ledger shape/criteria/evidence, frontend tsc/vitest/lint/build,
   browser specs.
---
3. **`docs/compatibility/MATRIX.md` is append-only in its evidence column** (the
   3rd of 5 cells, split on `" | "`): keep every existing character, then append
   after `" ; "`. The **status** (4th) and **criterion** (5th) cells are
   protected — the gate fails a criterion change, `VERIFY_ALLOW_CRITERIA_CHANGE=1`
   the only sanctioned override. Runs rewrote criteria three times to fit their
   own work; hence the guard.

---
5. **The pinned Odoo reference is SHARED** by every agent and the orchestrator.
   Probes may create and delete records, but each must carry a `ZQ7` prefix and
   be deleted before finishing (children first: orders before partners). Never
   change a reference setting, group, company, currency, pricelist or installed
   module — one probe switched on Pricelists and six unrelated differentials
   failed an hour later. **Never create a global (group-less) `ir.rule`** there:
   it applies to everyone and silently alters every concurrent differential.

---
7. **Odoo wire identifiers are frozen.** `res.company`, `res_company`,
   `company_id`, `company_ids`, `allowed_company_ids` and every FK column keep
   their names, though the user-facing term is now **Organisation**. ~123
   differentials compare against the reference — the project's main quality
   baseline. Renaming a wire identifier forfeits it.
8. **A new differential defaults `GODO_URL` to `http://localhost:8081`** like
   every file in `internal/compatdiff`, and is redirected on the command line,
   never by editing the default.


---
Read `docs/architecture/CORE_IMPLEMENTATION_DECISIONS.md`: it records per
feature whether to copy Odoo's design, diverge, or be stricter, and why. The
default failure mode is rebuilding Odoo's Python-shaped design in Go because
that is what its source shows. Two calls a task MUST state explicitly, or a
worker builds the Odoo version: related fields are **read-time joins with
build-time path resolution**, never stored-and-recomputed; field `domain` is
**structured JSON or a server-side answer**, never a Python expression.


---
HARD GATE: **check the pinned reference still has the design before copying it.**
Three subsystems in godo reimplement an Odoo that no longer exists — most plainly
`ir_translation`, which Odoo deleted in 16 and which `to_regclass` reports absent
on the pinned 18. One query against :8070 settles it. Part II of the decisions
document lists the rest and what to do with each.


---
| Pinned reference | Odoo 18 @ `4cadc97d` on `localhost:8070`, databases `godo_ref` and `godo_ref_apps`, admin/admin (container `godo-odoo-ref`, DB `godo-odoo-ref-db`) |

---
Five containers only: `godo-postgres`, `godo-postgres-test`, `godo-redis`,
`godo-odoo-ref-db`, `godo-odoo-ref`. Never start another project's containers.
---
- The ledger is append-only, so **a note describing a gap is never edited when
  later work closes it**. Grepping it returns history, not current state: assume
  nothing in an evidence cell is still true, and re-measure.

---
— the reference has only
  `UNIQUE (model)` and violates the name one in four places.
---
- The stock differentials validate the pickings they seed and Odoo refuses to
  unlink a `done` picking, so they cannot clean up over the API; the gate's
  `reference residue` leg runs `scripts/purge-reference-test-residue.sh` first.
  Its fingerprint pins thirteen data-row counts exactly, all non-transient.
  **Never pin a transient model's count** (`account.payment.register`,
  `stock.backorder.confirmation`) — Odoo vacuums them and it would flap.



### worker-context.md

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

---
| Differential tests | `backend/internal/compatdiff/` |

---
| Compatibility ledger | `docs/compatibility/MATRIX.md` |

---
| Pinned reference | Odoo 18 on `localhost:8070`, DBs `godo_ref` / `godo_ref_apps`, admin/admin |

---
**Differential tests** live in `backend/internal/compatdiff/`. A new one
**defaults `GODO_URL` to `http://localhost:8081`** like every file there, and is
pointed elsewhere on the command line — never by editing the default. Use the
harness's `h.godo*` / `h.odoo*` helpers; a test with zero `h.odoo` calls is not
differential and does not close a differential leg.


---
2. **`docs/compatibility/MATRIX.md` is append-only in its evidence column** (the
   3rd of 5 cells, split on `" | "`). Keep every existing character including the
   trailing sentence, then append after `" ; "`. The **status** (4th) and
   **criterion** (5th) cells are protected; the gate fails a criterion change.
   End an appended sentence with a space before the closing pipe.

---
4. **Odoo wire identifiers are frozen**: `res.company`, `res_company`,
   `company_id`, `company_ids`, `allowed_company_ids` and every FK column keep
   their names, even though the user-facing term is now **Organisation**.
---
If your task closes a gap in the ORM, fields, security or views, read
`docs/architecture/CORE_IMPLEMENTATION_DECISIONS.md` first. It says per feature
whether to follow Odoo's design or deliberately not to. Do not infer the design
from Odoo's source: much of it is shaped by Python's constraints and is the wrong
answer in Go. If your task's description contradicts that document, STOP and
report rather than choosing. Its Part II judges what is already built; before you
copy an Odoo design, confirm the pinned reference still has it.



### uat.md

1. All five godo containers running and healthy:
   `docker ps --filter health=healthy --format '{{.Names}}' | grep -c '^godo-'` is 5.
   If one has exited, `docker start` it and wait for health — a single container
   dying is invisible to the daemon check and the differentials SKIP when the
   reference is unreachable, so a suite can report a cheerful `ok` with 100+
   skips while testing almost nothing.

---
3. Reference reachable: `curl -s -o /dev/null -w '%{http_code}' http://localhost:8070/web/login` is 303.

---
All fourteen legs `ok`.
---
A non-zero
  skip count is a FAILURE here, not a pass: skips mean the reference was
  unreachable or a guard fired.
---
- `reference state` must match the committed fingerprint, after the
  `reference residue` leg has purged.

---
## Residue

The gate purges reference residue itself. Afterwards confirm zero ZQ7 records
remain on both sides for every model the run touched, with `active_test=False`
where applicable — archived residue hides behind Odoo's default active filter.



## Postmortem 2026-12-08-goal-reset

- Planning greps for a symbol removal must use the bare symbol (`compatdiff`), not a path form (`internal/compatdiff`): T3 scope-stopped on a missed comment.
- When retiring an artifact, a doc that instructs readers to use it must be marked historical, not reworded to a vaguer name (T5 review reject).
- Backlog: config.yaml.example odoo creds; start.sh stale ports; oh-pipeline.sh calls deleted scripts (owner decision on OpenHands tooling).


## Postmortem 2026-12-08-security-hardening

- A test fixture that relies on the global model registry passes vacuously when the package does not register base models; prove red with the model registered (blank import of modules/base/models, or a private registry plus a global registration of the fixture model).
- Independent reviewers found two pre-existing bypasses outside the task's files (generic ORM attachment routes, JSON-RPC onchange sudo-read). For access-control work, scope at the ORM layer, not per endpoint, and grep every `WithSuperuser` read that returns field values.
- A worker's "residual" (dev-seeded credentials left behind) is not done: send it back.
- The pre-push secret scan flags constant names and planted test markers; add line-scoped allow entries, never path-wide.
- Backlog carried in .softhouse/tasks.json (idle) for the next run.
