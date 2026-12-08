# Core framework — implementation decisions

**Status:** historical since 2026-12-08. Written 2026-10-10; Part II added 2026-10-11.
On 2026-12-08 godo stopped measuring itself against Odoo (see `docs/PRODUCT_SCOPE.md`):
the differential suite and the capability ledger this document relies on were retired.
The design reasoning below (which mechanisms to keep, simplify or avoid) still informs
godo's own decisions, but every instruction to compare against the reference, run a
differential or record something in the ledger is historical and cannot be followed.
**Scope:** how to build each remaining core-framework gap (Part I), and what to do
with the core framework already built (Part II). Not *what* is missing — for that
see `docs/PRODUCT_SCOPE.md` (Current gaps).

This document exists because the default way to close a gap in godo is to read
Odoo's source and reimplement it in Go. That is sometimes right and often wrong,
and the difference is not obvious from the Odoo code, which is shaped by Python's
constraints rather than by the design being good. Each decision below records the
call and the reasoning, so the next contributor does not silently rebuild the
Odoo way.

The owner retired Odoo RPC compatibility as a requirement on 2026-09-30. That
removed an obligation; it did not make divergence free. See the constraint below.

---

## The constraint: the differential suite is the quality instrument

129 differential tests compare godo's observable behaviour against a pinned
Odoo 18 (commit `4cadc97d`) over RPC. In the month to 2026-10-09 that instrument
found ten real defects, including record rules that failed open for any rule
created through the API, reads that silently dropped undeclared fields, and a
kanban board that had never grouped as designed.

It works by comparing what the two systems *do*. When godo's observable
semantics drift, the suite stops being a comparison and becomes a list of
differences, which is worth considerably less.

**So: diverge freely on mechanism, deliberately and sparingly on observable
semantics.** Mechanism is invisible to the suite. Semantics are the suite.

Every decision below is therefore tagged one of three ways:

| Tag | Meaning |
|---|---|
| **COPY** | Odoo's design is good; reimplement the same shape in Go. |
| **DIVERGE (mechanism)** | Same observable result, better internals. Free — the suite still compares. |
| **DIVERGE (semantics)** | Observably different. Allowed, but record it in the capability ledger as a deliberate divergence, with the reasoning. |
| **STRICTER** | godo deliberately refuses what Odoo permits. The suite records it; godo is on the correct side. |

The STRICTER category already has two members, both measured: under two
concurrent reservations against a one-unit quant, Odoo 18 grants both and godo
grants one, because godo reads the quant `FOR UPDATE`; and godo refuses to move
an A-only user's partner into company B where the reference permits it. Being
deliberately stricter than the reference is a coherent position, not a bug.

---

## The decision test: compile time or runtime?

Odoo's ORM is a **runtime metamodel** — model classes assembled at import, fields
as descriptors, almost everything late-bound. That is not primarily a design
choice; it is what Python offers. Go's advantage is the opposite: static types
and code generation.

For every feature, ask:

- **Known at build time?** Model definitions, field types, relations, related
  paths, compute wiring. → **Generate it.** A wrong path becomes a build error
  instead of a runtime surprise, and the hot path carries no string lookups.
- **Must be dynamic?** Security rules, view customisation, user-added fields,
  scheduled jobs. → **Keep it in the database**, which is what godo already does.

Odoo cannot make that split. godo can, and that is the strongest single argument
for not following the Odoo way. `entgo.io/ent` is the nearest reference design;
godo hand-rolls a good deal of what Ent generates.

---

## Decisions

| Feature | Call | One-line reason |
|---|---|---|
| Related fields | **DIVERGE (mechanism)** | Resolve as a read-time join, not a stored value plus recompute. |
| Field `domain` | **DIVERGE (semantics)** | Ship structured JSON or answer server-side; never a Python expression string. |
| Field `groups` | **COPY the question, keep godo's answer** | godo's `ir.model.fields.access` rows are better than Odoo's compiled attribute. |
| `depends`, `translate`, `company_dependent` | **COPY** | Already in the registry; only the serialiser is missing. |
| Polymorphic reference | **STRICTER** | Keep `res_model`+`res_id`, add the referential integrity Odoo lacks. |
| Reports / QWeb | **DIVERGE (semantics)** | Go-native templates to HTML to PDF. Accepted exclusion since 2026-09-14. |
| Dynamic properties | **COPY** | Odoo 17+ `jsonb` plus a definition record is already the modern design. |
| View arch | **COPY, for now** | XML plus xpath is dated but works; revisit only when something forces it. |
| Compute binding | **already Go-native** | Do not "fix" — see below. |

### Related fields — DIVERGE (mechanism)

A related field is a projection over another table. Odoo stores it and
recomputes on dependency change because Python cannot push the resolution into
SQL. godo can emit a join.

Build it as a **read-time join with the path resolved at build time**, not as a
stored column with invalidation. Two things follow. First, it deletes an entire
class of bug — the recompute did not run, so the stored value is stale — rather
than inheriting it. Second, a path like `product_tmpl_id.name` becomes
compiler-checked instead of a string that fails at runtime.

Measured state as of 2026-10-10: **no godo field returns a `related` path at
all**, and `product.product.name` is stored directly where Odoo relates it to
`product_tmpl_id.name`. This is the largest developer-facing core gap: without
it every module author hand-rolls a stored compute for every derived value.

The plumbing already exists — `compute`, `depends`, and a dependency-ordered
recompute engine. **A worker told to "implement related fields" will build the
stored-and-recomputed version**, because that is what Odoo's documentation
describes. Say so in the task.

### Field `domain` — DIVERGE (semantics)

Odoo returns `domain` from `fields_get` as a **Python-expression string the
client must evaluate**. That is why the Odoo web client carries an expression
engine. It is a client-side evaluator over server-authored code: an injection
surface and a portability trap.

godo already has a structured domain parser and treats domains as JSON. Ship
JSON. Better still, make it server-authoritative: an endpoint answering *which
records may this field accept, given this record's state*, rather than handing
the client an expression to run.

Record as a deliberate divergence. Note the consequence: a generic Odoo client
reading godo's `fields_get` will not be able to constrain a relation.

### Field `groups` — COPY the question, keep godo's answer

Odoo compiles a group list into the field definition. godo stores field
permissions as rows in `ir.model.fields.access`, which is queryable and editable
at runtime without a redeploy.

**godo's design is the better one. Do not replace it.** Answer the question
clients ask — effective visibility for this field and this user — and derive the
answer from the existing rows.

**Corrected 2026-10-11:** the *shape* is better; the table holds 0 rows and the
field table it keys on holds 8. See Part II, which makes this a DECIDE rather
than a claimed advantage.

### `depends`, `translate`, `company_dependent` — COPY, and it is nearly free

The `Field` struct in `internal/orm/registry/registry.go` already carries
`depends []string`, `translate bool` and `companyDependent bool`.
`fields_get` (`internal/api/jsonrpc/model_service.go`) serialises ten attributes
and none of those three is among them.

So **four of the missing attributes are a serialiser change, not a feature**
(`name` is the field's own key). This also makes two recorded ledger divergences
obsolete: the notes saying godo "never emits `depends`" describe a reporting gap,
not a capability gap.

Do this first. It is cheap, it is verifiable, and it measurably moves the
attribute count.

**Measured 2026-10-15, correcting an earlier figure of 37 in this document:** the
pinned reference returns **35** distinct attribute keys for `res.partner` (36
across `res.partner`, `res.users` and `ir.model`). godo emits **10** of them, and
this change takes it to 13. The presence rules are exact: `depends` and
`company_dependent` appear on every field (70 of 70 on `res.partner`), and
`translate` appears on exactly the `char`, `html` and `text` types and on no
other — 27 of 70 fields. Evidence:
`.softhouse/uat-evidence/2026-10-11-core-mechanical/reference-fields_get-res.partner.log`.

### Polymorphic reference — STRICTER

Odoo's `many2one_reference` is a `res_model` char plus a `res_id` integer with
no foreign key, so orphaned mail and attachment rows are normal there.

For a framework where any module may attach activities to any model, the
discriminator pair is still the pragmatic shape — an exclusive-arc design with
one nullable FK per target would need a schema change every time a module adds a
model. **Keep the pair, and add what Odoo lacks:** godo already generates
migrations per module, so it can generate **per-target cleanup triggers at
install time**, making an unlink remove the dependent activities and messages.
Same observable shape, real referential integrity.

Measured state: `many2one_reference` is declared on exactly one field
(`mail.activity.res_id`) and has no implemented semantics —
`internal/orm/operations/one2many.go` requires the inverse to be a literal
`many2one`. This is what blocked retiring the duplicate `crm.activity` model.

### Reports — DIVERGE (semantics), already decided

Odoo renders XML templates through Python into wkhtmltopdf. It is the most dated
part of the framework. godo has its own Go PDF engine; keep it, and template in
a Go-native engine rendering HTML, then HTML to PDF.

QWeb has been an accepted exclusion since 2026-09-14. **The permanent
consequence, which should be stated rather than drift into:** no Odoo report or
email template will ever port to godo.

### Dynamic properties — COPY

Odoo 17+ `properties` / `properties_definition` is a `jsonb` column plus a
definition held on a parent record. That is the modern design and worth copying
directly.

Where godo can beat it: Odoo's properties search poorly. Postgres offers GIN
indexes over `jsonb` and generated columns for the hot keys.

Low priority — this only matters when end users must add fields without a
developer.

### View arch — COPY, for now

XML plus xpath inheritance is dated; JSON with RFC 6902 patches is the modern
equivalent, diffable and type-checkable. But the current design works, the
frontend parses it, and runtime view customisation is genuinely valuable.

This is a rewrite to do when something else forces it, not on its own merits.

---

## Already Go-native — do not "fix" these

Worth recording, because they look like places a Python-ism would leak in and do
not:

- **Compute binding.** `MethodRegistry.Register(model, field, fn)` in
  `internal/orm/computed/methods.go` stores a typed `ComputeFunc`. The `compute`
  string on the field is only a label; nothing is resolved by method name at
  runtime the way Odoo resolves `_compute_amount`. This is the pattern to repeat
  for related-path resolvers and inverse methods.
- **Field-level access as data** (`ir.model.fields.access`), discussed above.
- **A workflow engine as data** — `ir.workflow`, `.state`, `.transition`,
  `.history`. The pinned reference declares no workflow models; Odoo removed its
  own engine and uses per-module Python state machines. godo's is configurable
  rather than coded. (Part II adds the caveat: 39 test functions, 0 production
  rows.)

---

## Consequences for planning

1. **"Implement related fields" is not a well-specified task.** It must say
   read-time join, build-time path resolution, and *not* stored-and-recomputed,
   or a worker will build the Odoo version from Odoo's documentation.
2. **Every DIVERGE (semantics) decision owes the ledger a note.** Record it in
   the relevant capability-ledger evidence cell as deliberate, with the reasoning, so a
   later audit does not read it as an open gap. The evidence column is
   append-only; status and criterion cells are protected.
3. **Some criteria can never be met as worded**, and that is a finding rather
   than a backlog item. `ORM-010` demands six differential legs where retry and
   cache are structurally invisible over RPC.

## References

- `docs/PRODUCT_SCOPE.md` — godo's own scope. The 2026-09-08 capability audit and the
  62-row compatibility ledger that this document once cited were retired on
  2026-12-08; their history is in git.
- `.softhouse/patterns.md` — the hard gates a contributor or agent must satisfy.

---

# Part II — judging what godo already built

**Added 2026-10-11.** Part I judges the gaps. This part applies the same test to
the core framework godo has *already implemented*, because the same mistake is
available in the past tense: a subsystem built by reading Odoo's source and
reimplementing it, where Go offered something better.

Part I's four tags describe an intended design. Finished code needs verdicts
about what to do with it:

| Verdict | Meaning |
|---|---|
| **KEEP** | The call already made is the right one. Recorded so nobody "modernises" it. |
| **REWORK** | Right feature, Odoo's mechanism, where Go offered a better one. |
| **REPLACE** | Copied an Odoo design that Odoo itself has since deleted. |
| **DELETE** | Copied an Odoo abstraction that nothing uses. |
| **DECIDE** | Built to an Odoo interface and has no users. The question is whether the feature is wanted, not how to fix it. |

Every row below was measured against the pinned reference (Odoo 18 `4cadc97d`)
or the dev database on 2026-10-11, not read off the source.

## Findings

| Subsystem | Verdict | Measured |
|---|---|---|
| Translation storage | **REPLACE** | `ir_translation` does not exist in the reference. |
| Source language | **REWORK** | `"en_US"` hardcoded at 43 non-test sites. |
| `ir_model` / `ir_model_fields` mirror | **REWORK** | Write-once; 8 field rows vs the reference's 1641. |
| `ir_model_fields_access` | **DECIDE** | 0 rows. |
| View inheritance (xpath) | **DECIDE** | 461 lines, one regex, 0 views use it. |
| `orm/recordset` | **DELETE** | 551 lines, zero importers. |
| Client modifier language | **REWORK** | 354-line Python-subset parser that fails open. |
| x2many command opcodes | **REWORK (internals)** | Bare `case 0:`…`case 6:`. |
| Cron dispatch | **REWORK** | A missing handler reports success. |
| `ir.actions.server` `state='code'` | **KEEP** | Already diverged; undocumented. |
| Workflow engine | **KEEP** | 39 test functions, 0 production rows. |
| Odoo error reprs | **KEEP** | Mimicry the constraint pays for. |
| `ir.sequence` `%(year)s` | **KEEP** | A Python-ism worth keeping. |
| SSE bus, report engine, `invisible=` form | **KEEP** | Already Go-native or already current. |

### Translation storage — REPLACE

`internal/i18n/translator.go` reads and writes `ir_translation` (name, res_id,
lang, value, state) — seven query sites.

**`to_regclass('ir_translation')` is NULL in the pinned Odoo 18.** The reference
deleted the table in version 16 and stores translations as `jsonb` on the column
itself: `ir_model.name`, `res_country.name` and `res_country.vat_label` are all
`jsonb` there. godo implements the design Odoo abandoned two major versions ago.

godo's `ir_translation` holds **0 rows**, and godo's entire schema contains
exactly **one** `jsonb` column (`bus_bus.message`) — so nothing is lost by
changing course, and the Postgres feature the modern design rests on is unused.

Meanwhile the declarations are real: `SetTranslate(true)` appears on `name`,
`description`, `description_sale` and others across `crm` and `product`, and
both `read.go:534` and `write.go:266` branch on `field.Translate()`. So the
feature is wired end to end into an empty obsolete table.

One more defect on that path: `read.go:543` is
`_ = translation.TranslateFields(...)` — the error is discarded, so a failing
translation read is indistinguishable from an untranslated record.

**Do:** move to `jsonb` per translatable column, which is both the reference's
current design and the one Postgres indexes well. This is the only REPLACE in
the audit and the clearest case for doing work on existing code.

### Source language — REWORK

`internal/orm/translation/translation.go:14` short-circuits:
`if lang == "" || lang == "en_US" { return }`. `"en_US"` is hardcoded at **43
non-test sites**, including six separate defaults in `router_i18n_format.go`.

So English is not a language in godo; it is the absence of translation. A
deployment whose source language is not English cannot translate away from it,
and the `en_US` branch becomes dead. Odoo has the same historical wart and works
around it with an explicit source-language record. godo has no installed base to
protect and should name the source language in configuration instead.

Fix this alongside the `jsonb` move, not separately — both touch the same read
path.

### The `ir_model` mirror — REWORK

`internal/models/bootstrap_models.go:25` inserts each registered model with
`ON CONFLICT (model) DO NOTHING`. The consequence is structural: **the mirror is
write-once.** Change a model's `Description()` in Go and the database keeps the
old label forever. That is the root cause of the activity-label discrepancy
found on 2026-10-09, where the Go registry and `ir_model.name` disagreed.

Two further measurements:

- **141 of godo's 143 `ir_model` rows carry `state='manual'`**; all 140
  reference rows carry `'base'`. In Odoo `manual` means *a user created this and
  may delete it*. godo labels its own code-defined models as user data.
- **`ir_model_fields` holds 8 rows. The reference holds 1641.** Fields are
  essentially not mirrored at all.

The right call is not "mirror harder". `fields_get` already answers from the Go
registry, which is the authoritative source and should stay so. The DB mirror
exists for rows that must *reference* a model or field — access rules, field
permissions, user-added fields. So: make it a genuine upsert, set `state='base'`
for registry-defined entries and reserve `'manual'` for runtime additions, and
mirror fields because other tables need something to point at.

### `ir_model_fields_access` — DECIDE, and a correction to Part I

Part I says godo's field-permission rows are "the better design — do not replace
it". The shape is better than Odoo's compiled `groups` attribute. But the table
holds **0 rows**, and the field table it would key on holds 8. Part I overstated
a design as an implementation; this corrects that.

Decide whether field-level access is a feature godo ships. If yes, it needs the
field mirror above first. If no, say so and stop citing it as an advantage.

### View inheritance — DECIDE before fixing

`internal/modules/xpath_simple.go` is 461 lines gated on a single regex:

```go
var xpathPattern = regexp.MustCompile(`^//(\w+)\[@(\w+)=['"]([^'"]+)['"]\]$`)
```

Anything else returns `unsupported XPath pattern`. `ApplyModification` then
takes `xmlContent string` and returns a string — the patch is **string surgery on
markup**, not a tree operation, in a language with `encoding/xml` in its standard
library.

**0 of godo's 95 views set `inherit_id`. 16 of the reference's 246 do.** So this
is 461 lines of fragile reimplementation with no users.

That changes the question. Do not rewrite the xpath engine on its merits. Part I
calls view arch "COPY, for now"; the honest version is that view *inheritance*
specifically is unbuilt rather than built-and-dated, and the next person to want
it should build it as typed patches over a parsed tree — the thing Part I's
decision test prescribes for anything resolvable at build time.

### `orm/recordset` — DELETE

199 lines plus 352 lines of tests. `RecordSet{model string; ids []int64; env
interface{}}`, with `Browse()`, `First()`, `IsEmpty()` — Odoo's central
abstraction, transliterated. The `env interface{}` is the tell: it could not be
typed because it was ported from a language where it did not need to be, and
`.claude/rules/golang.md` says "avoid empty interface `interface{}`".

**Nothing imports it.** Not one non-test file; not one test outside the package.
Every real call path uses `operations.Search/Read/Create` with explicit
arguments, which is the Go-native shape and is better.

Delete the package. It is the only subsystem in this audit with no users *and* no
purpose, and leaving it invites a contributor to adopt it.

### Client-side modifier language — REWORK

`frontend/src/utils/evalModifier.ts`, 354 lines: a hand-written tokenizer and
recursive parser for a subset of Python expression syntax — `True`/`False`,
`field in ('a', 'b')`, `not in`, `and`/`or`/`not`, parentheses. This is exactly
the client-side expression engine Part I refuses to build for field `domain`,
already built for `invisible` and in production on 9 arches.

Two things are right about it. It uses **no `eval` and no `new Function`** —
verified, zero occurrences in `frontend/src` — so it is not an injection surface.
And the arches use Odoo 17+'s `invisible="expr"` attribute, not the `attrs={...}`
dict Odoo removed: `attrs=` appears **0 times** in godo's 95 views and 0 times in
the reference's 246. godo copied the current design, not the dead one.

One thing is wrong: its own doc comment says it *"returns false (i.e. visible)
for anything it cannot parse"*. **It fails open.** An expression one token
outside the supported subset silently shows the field. `invisible` is not a
security mechanism in either system — field access is — so this is a correctness
bug, not a hole. But it is the bug that cannot be observed: the field appears,
nothing errors, and the console message is logged once.

**Do:** make the server resolve modifiers, per Part I's `domain` decision —
`fields_get`/view read returns a structured condition, or the server answers
"visible for this record and user". Until then, at minimum fail **closed** on a
parse error and surface it, because a hidden field shown is worse than a visible
field hidden.

### x2many command opcodes — REWORK, internals only

`internal/orm/operations/many2many.go` dispatches `case 0:` through `case 6:`
with a trailing comment on each (`// CREATE`, `// REPLACE`). The numeric
command-tuple protocol is a pure untyped Python-ism — and **Odoo 17 wrapped it
itself**, in `Command.create()` / `Command.set()`, for the same reason.

Keep the opcodes **on the wire**: the frontend and the differential suite both
speak them, so changing the protocol would cost semantics for nothing. Name them
in Go. A declared `cmdCreate`/`cmdSet` constant set is a half-hour change that
makes every call site readable and makes an unhandled opcode a compile-time
concern instead of a comment.

### Cron dispatch — REWORK

`internal/cron/scheduler.go:279` builds `handlerKey := job.ModelName + "." +
job.Code` and looks it up in a `map[string]JobHandler`. **Exactly one handler is
registered anywhere in the tree** (`bus.GCMethod`).

The defect is the miss path. No handler logs a warning and leaves `execError`
nil, so `updateJobState` treats the run as a **success**: `failure_count` stays
0, `first_failure_date` stays empty, and the job reschedules cleanly. A cron row
with a misspelled `code` therefore does nothing, forever, and every observable
signal says it is healthy.

Note what happened here. The failure *bookkeeping* was built faithfully to the
reference — the comments say "as the reference does", and it deactivates after
both a failure count and a delay, correctly. Odoo resolves the method for real
and raises when it is absent. godo kept Odoo's late-bound string dispatch, which
is the part worth diverging from, and dropped the error, which is the part worth
copying. That is the shape of a bad COPY in one function.

**Do:** treat an unresolved handler as a failure, and validate `model.code`
against the registered set at install time, where it is a startup error rather
than a silent runtime no-op.

### `ir.actions.server` `state='code'` — KEEP, document it

`executeCodeAction` reads the action's `code` column and uses it as a **key into
a registered handler map**, erroring with `no handler registered for code: %s`
when absent. No Python, no eval, and unlike cron it fails loudly. This is the
divergence Part I's decision test prescribes, already made.

The undocumented part: **the column named `code` no longer holds code.** An Odoo
server action pasted into godo will not run, and the error will not explain why.
Record it as a deliberate semantic divergence in the ledger and consider naming
the column for what it holds.

### Workflow engine — KEEP

675 lines of engine, **39 test functions across 1875 lines** of tests, and
conditions evaluated through godo's own structured `dom.Domain` rather than an
expression string. Part I already lists it as Go-native, and the pinned reference
declares no workflow models at all — Odoo deleted its engine and writes per-module
Python state machines instead. godo's is configurable data.

The honest caveat Part I omitted: `ir_workflow`, `ir_workflow_state` and
`ir_workflow_transition` hold **0 rows each**. It is well-built and tested and
production-unexercised. Keep it — it has a clear purpose, which is what separates
it from `recordset`.

### Odoo error reprs — KEEP, and know why

`internal/api/jsonrpc/odoo_error.go`, 204 lines, reproduces Python recordset
`repr` byte-for-byte: the model name, the ids, the parenthesised form Odoo's
`fields.py` emits.

This is pure wire mimicry of a system godo stopped claiming compatibility with on
2026-09-30, and it is the one COPY in this audit justified by **the constraint
rather than by merit**: the differential suite compares error text, so this file
is load-bearing for the quality instrument. Keep it while that is true, and
retire it in the same change that retires the suite — not before, and not on the
grounds that RPC compatibility was dropped.

### `ir.sequence` date patterns — KEEP

`substituteDatePatterns` implements `%(year)s`, `%(month)s`, `%(range_year)s` —
Python's `%`-interpolation dialect, in Go, where it has no reason to exist except
one: it is a **data format**, it costs nothing, and an Odoo sequence
configuration pastes into godo and works. That is one of the very few places
where portability was actually achieved rather than assumed. Deliberate COPY.

## The two patterns worth naming

**1. Copying backwards.** Three findings reimplement an Odoo that no longer
exists: `ir_translation` (deleted in 16), naked x2many opcodes (wrapped in 17),
and — nearly — the `attrs={}` modifier dict, which godo happened to avoid. The
check was already available: the pinned reference is running on port 8070 and
`to_regclass` answers in one query. **Before copying an Odoo design, check the
pinned reference still has it.** That belongs in the worker digest.

**2. Copying an interface without its users.** Four subsystems were built to
Odoo's shape and have nothing in them: xpath inheritance (0 of 95 views),
`ir_model_fields_access` (0 rows), `recordset` (0 importers), the workflow engine
(0 rows). Together they are well over 2,000 lines.

The distinction that decides each one is *purpose*, not usage:

- `recordset` — no users, no purpose, and a better Go-native path already in use → **DELETE**.
- Workflow engine — no users, clear purpose, 39 tests → **KEEP**.
- xpath inheritance — no users, undecided purpose → **DECIDE**, then build it properly or drop it.
- Field access rows — no users, purpose asserted in Part I without evidence → **DECIDE**.

"It has no users" is a reason to ask the question, never the answer.

## What to do, in order

1. **Delete `orm/recordset`** (551 lines). No dependents, no risk, removes a trap.
2. **Fail closed in `evalModifier`** and surface the parse error. Small, and it
   converts an invisible bug into a visible one.
3. **Make cron's missing handler a failure**, and validate `model.code` at
   install time.
4. **Name the x2many opcodes.** Half an hour, every call site improves.
5. **Fix the `ir_model` mirror**: real upsert, `state='base'` for
   registry-defined rows, and mirror fields.
6. **Move translations to `jsonb` and name the source language.** The largest
   item, and the only REPLACE. It also unblocks nothing else, so it can wait
   behind 1–5 — but it should not wait behind new features, because every
   translatable field added meanwhile is wired to a dead table.
7. **Decide** on view inheritance and field-level access. These are owner
   decisions, not engineering tasks.

Items 1–4 are each under an hour and none of them needs a design. Item 5 needs a
migration. Item 6 needs a design and a migration. Items 1–6 all have a
differential or unit test shaped for them; item 6's is the `translate` read path,
which currently has no coverage that would notice the table being empty.
