# Core framework — run roadmap

> **Superseded 2026-12-08.** godo no longer measures itself against Odoo; plan from
> `docs/PRODUCT_SCOPE.md` (Current gaps). The parity targets below (fields_get key
> counts, ledger rows, differentials, the pinned reference on :8070) no longer apply;
> the ORM defects it names are still real where PRODUCT_SCOPE.md lists them.

**Written 2026-10-11.** The program behind
`docs/architecture/CORE_IMPLEMENTATION_DECISIONS.md`. Part I of that document
says how to build each gap; Part II says what to do with what exists. This file
says in what order, and why that order.

Scope is the **core framework only** — ORM, fields, security, views, i18n,
modules. Business modules are out.

## What "complete" is measured against

There is no completion percentage, and the September audit's framing is the one
that held up: measure against a frozen baseline. Two instruments:

- **`fields_get` attribute coverage.** The pinned Odoo 18 returns **35** distinct
  attribute keys for `res.partner`, 36 across `res.partner`/`res.users`/`ir.model`
  (measured 2026-10-15; an earlier note in this file said 37, which was a
  miscount of the same list). On `res.partner` godo returned **8** before run 1
  and returns **11** after it, measured over JSON-RPC against a reviewer rebuilt
  from the tree. Counting the keys godo *can* emit on some model — `related` for
  an `_inherits` delegate, `relation_field`/`inverse` for a one2many with a
  declared inverse — it is **13 of 35**, up from 10.
- **`docs/compatibility/MATRIX.md`** — 62 rows, 41 capability and 21
  infrastructure. 8 capability rows are Differentially verified.

Both are append-only records, not scores to optimise. The standing position is
unchanged: stop grinding the ledger, spend effort on measured defects.

## Run 1 — the six completions that need no design

`.softhouse/runs/2026-10-11-core-mechanical.json`, 6 tasks, planned.

| Task | What |
|---|---|
| T1 | Delete `orm/recordset` — 551 lines, 0 importers |
| T2 | `evalModifier` fails closed and surfaces the failure |
| T3 | A cron job with no handler fails instead of reporting success |
| T4 | `fields_get` emits `depends`, `translate`, `company_dependent` |
| T5 | Differential test for those three attributes (depends on T4) |
| T6 | Name the x2many command opcodes |

Chosen because none needs a migration, a design decision or an owner answer, and
every one has a greppable red measured on 2026-10-11. T4 is also the prerequisite
for run 3: `related` needs a serialiser that emits field attributes at all.

## Run 2 — the `ir_model` mirror

Needs a migration, which is why it is not run 1.

`bootstrap_models.go:25` mirrors models with `ON CONFLICT (model) DO NOTHING`, so
the mirror is **write-once** — the measured root cause of the 2026-10-09
activity-label discrepancy. Three changes: make it a real upsert; set
`state='base'` for registry-defined entries and reserve `'manual'` for runtime
additions (**141 of 143** rows are mislabelled today, against **0 of 140** in the
reference); and mirror `ir_model_fields`, which holds **8** rows against the
reference's **1641**.

The Go registry stays authoritative — `fields_get` keeps answering from it. The
mirror exists only so other tables have something to point at.

**Unblocks** the field-level-access decision, which cannot be answered while the
table it keys on is empty.

## Run 3 — related fields

The largest developer-facing gap in the framework: no godo field returns a
`related` path except an `_inherits` delegate, so every module author hand-rolls
a stored compute for every derived value.

Part I's decision is already made and is not negotiable in the task: **read-time
join with the path resolved at build time**, not a stored column with
invalidation. The task text must say so in those words. A worker told merely to
"implement related fields" will build the stored-and-recomputed version, because
that is what Odoo's documentation describes.

Likely two runs: a resolver and path-validation pass, then the `fields_get`
`related` emission and the differential. Needs run 1's T4 landed first.

## Run 4 — translations to `jsonb`

The only **REPLACE** in the audit. `ir_translation` does not exist in the pinned
Odoo 18 — Odoo deleted it in 16 for `jsonb` columns — and godo's copy holds 0
rows while the whole schema has one `jsonb` column. Needs a design and a
migration.

Three things in one change, because they share the read path: the storage move,
the **43** hardcoded `"en_US"` sites that make English the absence of translation
rather than a language, and the discarded error at `read.go:543`.

Last of the four because nothing else depends on it — but it should not wait
behind new features, since every translatable field added meanwhile is wired to a
dead table.

## Two owner decisions, not engineering tasks

Neither is scheduled, because the answer changes whether the work exists.

1. **Does godo ship view inheritance?** `xpath_simple.go` is 461 lines behind one
   regex, patching views by string surgery on markup; **0 of godo's 95 views**
   set `inherit_id`, against 16 of the reference's 246. If yes, it is a rewrite as
   typed patches over a parsed tree. If no, delete it.
2. **Does godo ship field-level access?** `ir_model_fields_access` holds **0
   rows**. Part I called the design better than Odoo's compiled `groups`
   attribute, which overstated a design as an implementation.

Also still open from earlier work: whether godo declares a global `ir.rule`
(SEC-002's AND-composition is blocked permanently otherwise), and whether
structurally unsatisfiable criteria get reworded under
`VERIFY_ALLOW_CRITERIA_CHANGE`.

## Deliberately not scheduled

- **Field `domain` as structured JSON or a server-side answer** — Part I's
  decision stands, but run 1's T2 is the same lesson in the same place, so take
  T2's measured outcome before designing it.
- **Polymorphic reference integrity** (per-target cleanup triggers generated at
  install) — STRICTER, blocked on nothing, low frequency. Queue it when the
  duplicate `crm.activity` model is retired.
- **Dynamic properties** — COPY, and only matters when end users must add fields
  without a developer.
- **QWeb** — accepted exclusion since 2026-09-14. The consequence is permanent:
  no Odoo report or email template will ever port.
- **View arch as JSON patches** — a rewrite to do when something else forces it.

## The rule this program exists to enforce

Before copying an Odoo design, **check the pinned reference still has it**. Three
subsystems in godo reimplement an Odoo that no longer exists. The reference runs
on :8070 and `to_regclass` answers in one query.
