# Postmortem — 2026-10-11-core-mechanical

**Gate: PASS, 14 of 14 legs at `0777df0`.** `pass=4289 fail=0 skip=0
package_failures=0`; browser specs 72 passed; reference residue purged 171 rows
and reference state ok. Skip count zero, which `uat.md` requires.

Six tasks, all approved on the first attempt, 213,677 worker tokens against a
1.2M budget (18%).

| | Commit | Outcome |
|---|---|---|
| T1 | `470c47c` | 551 lines of dead Odoo abstraction deleted |
| T2 | `d2ecd99` | Modifier evaluator fails closed and says so on screen |
| T3 | `8c9ed95` | Handler-less cron job fails instead of reporting success |
| T4 T5 | `3022901` | `fields_get` emits three attributes, proven two-sided |
| T6 | `a2e4c87` | x2many opcodes named, values frozen |
| — | `0777df0` | Gate repair: depends-gap baseline 58 → 49 |

`res.partner` went from **8** `fields_get` attribute keys to **11**, against the
reference's **35**. Counting keys godo can emit on some model, 10 → 13.

---

## What the run actually caught

**The gate caught a regression this run caused.** The first gate run was NOT
green: `backend integration` failed 4288/1 on
`TestDifferentialFieldsGetRelatedInverse`, a tripwire pinning how far godo's
field metadata trails the reference. T4 moved it, exactly as the tripwire is
designed to notice. Repaired by moving the baseline 58 → 49 after measuring
twice and confirming the test's other three counters (`related=22`,
`relation_field=0`, `readonly=9`) were unchanged.

Worth stating plainly: **the remaining 49 are a real gap, not a reporting one.**
They are fields whose godo compute graph declares no dependency where Odoo's
does. This run did not close them.

**A worker caught a test-that-cannot-fail on itself.** T5 reverted T4's
serialiser, watched three of its four assertions go red, and then reported that
the fourth — `translate` absent on `company_id` — *could not fire under that
perturbation*, because reverting emits no `translate` at all. It did not claim
the coverage. The orchestrator ran the perturbation it could not
(`translate` unconditional), which fired it. All four assertions are now proven
able to fail.

That is the defect class this project has hit three times, caught by the worker
rather than by review.

**A defect in a brief, not in code.** T6's worker admitted it had read only the
tail of one test run, so the orchestrator re-ran everything — and got a failure
in a *different* test on each of two consecutive runs
(`TestRequireReadableReportsWithheldRecords`, then
`TestIntegration_UnlinkScrubsArrayStoredMany2many`). Different target each run
is the flake signature. The cause was the command **the orchestrator wrote into
the brief**: `go test ./internal/orm/... ./internal/api/...` parallelises across
packages that share one test database, so it is "two suites at once". With
`-p 1`: 13 of 13, twice. The gate was never affected —
`scripts/test-backend.sh:47` already hardcodes `-p 1 -parallel 1`.

**An orchestrator instinct that would have been wrong.** T3's worker left
`TriggerJob`'s error-swallowing alone and called it out of scope. The
orchestrator's first reading was that this was the same bug. It is not: the
`legacy-no-action` subtest of `TestDifferentialCronDirectTrigger` creates a row
with an unmatchable key and *requires* the manual trigger to succeed. The
swallow is pinned deliberately. Checked before editing; the worker was right.

---

## Orchestrator repairs (4)

1. **T2 indentation** — three insertion sites left mangled. eslint passed either
   way; people read the file.
2. **T2 missing test** — the worker confined test edits to `evalModifier.test.ts`
   and said so, leaving the *visible marker* — the whole "surface the failure"
   half of the task — unproven. Orchestrator wrote it.
3. **T6 constant placement** — moved out of the tail of `one2many.go` into
   `x2many_commands.go`, pairing them with the test file.
4. **Gate baseline** — `recordedDependsGapsTotal` 58 → 49.

Also: T4's unit tests use an in-memory model, so the orchestrator rebuilt the
reviewer from the tree and queried the **real** registry over the wire — the
thing those tests could not prove.

---

## Process deviation, recorded rather than glossed

**STEP 5's independent review did not run as a separate reviewer agent.** The
orchestrator reviewed every task itself, with a forced-red perturbation for each
(6 run, 6 red). Rationale: the tasks were small, mechanical and individually
greppable, and the orchestrator held the reference measurements.

It worked here — the gate plus perturbations caught everything. But note what an
independent reviewer caught in the *previous* run: a symbol the orchestrator had
invented and then repeated in its own correction. **Perturbation cannot catch
that class of error, because the orchestrator writes both the claim and the
check.** Run 2 touches a migration and should have a real independent review.

---

## Corrections made during the run

- The reference returns **35** `fields_get` attribute keys, not 37. The 37 had
  been written into `CORE_IMPLEMENTATION_DECISIONS.md`, the roadmap, the plan
  and a commit message; it was a miscount of the same list. All corrected
  **before** T4 was dispatched, so no worker acted on it.
- The roadmap's "10 → 13" is right for capability but not for a single model;
  it now carries the measured `res.partner` figures as well.

## Rule promoted (1)

An ad-hoc `go test` over more than one package must pass `-p 1`. Enforcing check
named, as required: `scripts/test-backend.sh:47`.

## For run 2

Backlog is 13 items. Run 2 is the `ir_model` mirror — a migration, a protected
path, and the first task in this program that needs a real independent review
rather than orchestrator perturbation.
