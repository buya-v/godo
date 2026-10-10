# Core framework — implementation decisions

**Status:** active. Written 2026-10-10.
**Scope:** how to build each remaining core-framework gap. Not *what* is missing —
for that see the measured comparisons referenced at the end.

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
| **DIVERGE (semantics)** | Observably different. Allowed, but record it in `MATRIX.md` as a deliberate divergence, with the reasoning. |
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

### `depends`, `translate`, `company_dependent` — COPY, and it is nearly free

The `Field` struct in `internal/orm/registry/registry.go` already carries
`depends []string`, `translate bool` and `companyDependent bool`.
`fields_get` (`internal/api/jsonrpc/model_service.go`) serialises ten attributes
and none of those three is among them.

So **four of the twenty-seven missing attributes are a serialiser change, not a
feature** (`name` is the field's own key). This also makes two recorded ledger
divergences obsolete: the notes saying godo "never emits `depends`" describe a
reporting gap, not a capability gap.

Do this first. It is cheap, it is verifiable, and it measurably moves the
10-of-37 attribute count.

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
  rather than coded.

---

## Consequences for planning

1. **"Implement related fields" is not a well-specified task.** It must say
   read-time join, build-time path resolution, and *not* stored-and-recomputed,
   or a worker will build the Odoo version from Odoo's documentation.
2. **Every DIVERGE (semantics) decision owes the ledger a note.** Record it in
   the relevant `MATRIX.md` evidence cell as deliberate, with the reasoning, so a
   later audit does not read it as an open gap. The evidence column is
   append-only; status and criterion cells are protected.
3. **Some criteria can never be met as worded**, and that is a finding rather
   than a backlog item. `ORM-010` demands six differential legs where retry and
   cache are structurally invisible over RPC.

## References

- `docs/architecture/GODO_VS_ODOO_COMPARISON.md` — the 2026-09-08 capability
  audit. Its P0 (differential tests, traceability matrix, PostgreSQL CI) is now
  complete, and its measurements are superseded by the figures above.
- `docs/compatibility/MATRIX.md` — the capability ledger, 62 rows. Evidence is
  append-only.
- `.softhouse/patterns.md` — the hard gates a contributor or agent must satisfy.
