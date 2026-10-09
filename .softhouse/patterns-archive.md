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

<!-- LEARNED PATTERNS END -->
