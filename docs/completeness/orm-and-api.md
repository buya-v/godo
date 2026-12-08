# ORM, fields and model API — completeness review

Run 2026-12-08-completeness-review, task T1, fork base baa50a2.

## Verdict
The ORM core is real and broadly working: a typed Go registry (90 `registry.NewModel` sites, 988 `NewField` sites outside tests), function-style CRUD with per-call transactions on both REST and JSON-RPC, a correct prefix-notation domain compiler, x2many commands 0–6 with declared junctions, a typed compute/inverse/onchange engine and nested savepoints. What it lacks is depth in the declarative layer that module authors lean on. The single most important gap is **related fields**: the roadmap's run 3 has not started, no production field carries a `related` path, and every derived value is still a hand-written stored compute whose recompute failures are only logged. Second to that, `_inherits` delegation exists only as tested machinery that no production model uses, and the record cache is plumbing that nothing constructs. The web client's own API (REST plus the JSON-RPC methods it calls) is complete for what the client uses, which is the bar after the 2026-09-30 decision; SCOPE.md's "API" level wording still asks for Odoo-compatible shapes and contradicts that decision.
Scope items: 5 complete, 8 partial, 1 missing, 0 excluded/out of scope (14 SCOPE/scenario items; the 11 MATRIX rows are judged separately below).

## Scope coverage
| Item | Source | Status | Evidence | Notes |
|---|---|---|---|---|
| Model registry | SCOPE §framework 1 | Complete | `backend/internal/orm/registry/registry.go:454` (Register), `backend/internal/orm/registry/registry.go:472` (Extend); test `backend/internal/orm/registry/rebuild_test.go:66` | Snapshot/rebuild, validation and abstract flags present. `Inherit`/`Delegates`/`SetAbstract` have 0 production call sites (see inheritance row). |
| Field types and attributes (fields_get coverage) | SCOPE §framework 1 | Partial | serializer `backend/internal/api/jsonrpc/model_service.go:542`–`:599`; tests `backend/internal/api/jsonrpc/model_service_test.go:34`, `:550` | godo can emit 13 of the reference's 35 keys (type, string, required, readonly, store, relation, help, depends, company_dependent, translate, related, relation_field, selection) plus non-Odoo `inverse`. `related` is emitted only for `_inherits` delegates, and no production model delegates, so in practice 12. Missing 22 incl. `domain`, `context`, `digits`, `size`, `groupable`, `sortable`, `searchable`, `aggregator`, `change_default`, `exportable`, `manual`, `sanitize*`. No `monetary` field type in any model (0 of 988). Selection options declared on 20 of 75 selection fields. |
| Environments / recordsets | SCOPE §framework 1 | Complete | `backend/internal/orm/env/env.go:51`, `backend/internal/orm/env/env.go:140` (Sudo); test `backend/internal/orm/env/env_test.go:81` | Env travels on `context.Context` (22 importing files). The Odoo-style recordset was deliberately deleted (`470c47c`, CORE_IMPLEMENTATION_DECISIONS Part II "orm/recordset — DELETE"); id slices + `ExistingIDs` (`backend/internal/orm/operations/missing.go:34`) replace it. Not a gap. |
| CRUD | SCOPE §framework 1 | Complete | `backend/internal/orm/operations/create.go:21`, `backend/internal/orm/operations/write.go:62`; tests `backend/internal/orm/operations/write_test.go:18`, `backend/internal/orm/operations/unlink_test.go:11` | Create/read/write/unlink/copy with company scope, guards and post hooks. |
| Domains | SCOPE §framework 1 | Partial | compiler `backend/internal/orm/domain/parser.go:138`, operators `backend/internal/orm/domain/parser.go:14`; test `backend/internal/orm/domain/parser_test.go:1206` | Full prefix semantics (mixed `&`/`\|`/`!`), `=?`, like family, `child_of`/`parent_of`, dotted traversal. Missing Odoo 17+ `any` / `not any` (grep `'"(not )?any"'` in orm+api → 0 hits). |
| Computed fields and recomputation | SCOPE §framework 1 | Partial | `backend/internal/orm/computed/integration.go:10`, write wiring `backend/internal/orm/operations/write.go:505`–`:532`; tests `backend/internal/orm/computed/recompute_store_test.go:70`, `backend/internal/orm/operations/write_test.go:92` | Typed compute/inverse/prepare (30 `RegisterComputedField` sites). Holes: every write recomputes **all** stored computes of the model and of every many2one parent, not just dependents; recompute errors are logged and swallowed (`write.go:531`, `create.go:322`); cross-model dependents need an explicit `AddRelatedDependency` (2 production sites). |
| Related fields | SCOPE §framework 1 | Missing | grep `SetRelated\|relatedPath\|related_path` over `backend` → 0 hits; only delegate path at `backend/internal/api/jsonrpc/model_service.go:574` | Roadmap run 3 not started (`git log --since=2026-10-11` shows no related-field commit). Decision binding: read-time join, build-time path resolution. |
| Constraints | SCOPE §framework 1 | Partial | `backend/internal/orm/constraint/constraint.go:79`, registrations `backend/internal/models/constraints.go:18`; test `backend/internal/orm/constraint/constraint_test.go` exists (1,110 lines) | Only 2 declarative constraints registered in production; selection validation separate. No post-write `@api.constrains`-style hook on merged record state; module rules use write/unlink guards (1 + 2 sites). Python-style evaluator splits on `or` but ANDs every part (`backend/internal/orm/constraint/constraint.go:384`), unused today. |
| Defaults and onchange | SCOPE §framework 1 | Partial | default_get `backend/internal/api/jsonrpc/model_service.go:601`, `:1290`; generic onchange `backend/internal/orm/computed/onchange.go:26`, attached `backend/internal/models/computed_fields.go:926`; tests `backend/internal/orm/computed/onchange_test.go:22` | Defaults come only from DB column DEFAULTs (one information_schema query per field), context `default_*`, and hooks (9 create-default, 3 model-default sites). No field-level default on `registry.Field`, no `ir.default`. Onchange: generic recompute of dependent computes plus model-specific layers on 2 models (res.users, sale.order.line); generic handler never returns domain/warning. |
| Inheritance (_inherit / _inherits) | SCOPE §framework 1 | Partial | `_inherit` via Extend used 4× e.g. `backend/modules/crm/models/res_partner_extension.go:18`; `_inherits` engine `backend/internal/orm/operations/delegation.go:47`, tests `backend/internal/orm/operations/delegation_test.go:85` | `_inherits` has 0 production users: res.users stores its own `name` (`backend/modules/base/models/res_users_model.go:15`) beside `partner_id` (`:28`); product.product is flat. `Inherit` (class inheritance into a new model) also 0 production users. |
| Transactions and savepoints | SCOPE §framework 1 | Complete | REST `backend/internal/api/rest/transaction.go:31` (12 call sites), JSON-RPC `backend/internal/api/jsonrpc/model_service.go:179`; savepoints `backend/internal/db/transaction.go:101`; tests `backend/internal/db/transaction_test.go:437` | After-commit effects deferred correctly. REST rollback end-to-end test needs a live server and skips without one (`backend/internal/compatdiff/rest_transaction_integration_test.go:40`). |
| Cache | SCOPE §framework 1 | Partial | invalidation `backend/internal/orm/operations/cache.go:22`; `backend/internal/orm/env/env.go:347` (SetCache) | `env.SetCache` has 0 non-test callers and `cache.NewManager` is never constructed outside `internal/cache`, so there is no record cache and record-key eviction is a no-op. Only the security-rule reload (`backend/internal/orm/operations/security_cache.go:37`) does real work. Reads are always fresh, so this is a performance/design gap, not staleness. |
| JSON-RPC model operations used by the included web client | SCOPE §framework 7 / decision 2026-09-30 | Complete | route `backend/cmd/server/main.go:418` (JWT); client `frontend/src/services/api.ts:272`; callers `frontend/src/components/FormView.tsx:197`, `frontend/src/pages/ModelForm.tsx:88` | Client calls default_get, onchange, search_read, message_post, activity_schedule, action_feedback over `/jsonrpc`; everything else over REST (`backend/internal/api/rest/router.go:167`–`:177`). All dispatched methods present in `model_service.go`. Tests `backend/internal/api/jsonrpc/model_service_test.go:34`. SCOPE wording contradiction: see Verdict. |
| Scenario 1: inheritance, defaults, onchange, relational commands, constraints, rollback | SCOPE scenario 1 | Partial | legs: `backend/internal/compatdiff/x2many_command_differential_test.go`, `constraint_differential_test.go`, `transaction_rollback_differential_test.go`, `sale_order_line_onchange_differential_test.go` (all skip: `backend/internal/compatdiff/account_company_incoterm_differential_test.go:35` pattern) | No single scenario test; each leg's only end-to-end proof is a differential that cannot run on this host. Local unit coverage exists per leg (rows above). Inheritance leg cannot cover `_inherits` on a real model since none uses it. |
| Registry and model definitions | MATRIX ORM-001 | Complete | as "Model registry" row; `backend/modules/crm/models/res_partner_extension.go:18` | Audit-uid divergence the row records was later closed (`backend/migrations/000035_odoo18_audit_uid_columns.up.sql`, `backend/internal/orm/operations/create.go:149`). |
| Scalar CRUD | MATRIX ORM-002 | Complete | as CRUD row | Row's "Differentially verified" rests on a differential that skips here. |
| Search, domains and ordering | MATRIX ORM-003 | Partial | `backend/internal/orm/domain/parser.go:138` | Prefix gap the row lists is closed; `any`/`not any` missing. |
| Recordset behavior | MATRIX ORM-004 | Complete | `backend/internal/orm/operations/missing.go:34`, `backend/internal/orm/operations/ensure_one.go:15` | Row cites a deleted package; see Ledger contradictions. |
| x2many commands | MATRIX ORM-005 | Complete | `backend/internal/orm/operations/x2many_commands.go:12`; test `backend/internal/orm/operations/many2many_junction_test.go:21` | Opcodes now named constants (Part II REWORK done). |
| Computed/related fields | MATRIX ORM-006 | Partial | as computed and related rows | Related missing; selection validated on 20/75. |
| Defaults/onchange/name/copy | MATRIX ORM-007 | Partial | as defaults/onchange row | Name APIs and copy present. |
| Model inheritance/extension | MATRIX ORM-008 | Partial | as inheritance row | Row itself records that no production model delegates. |
| Environment/context/sudo/company | MATRIX ORM-009 | Complete | as environments row; `backend/internal/orm/env/env_test.go:98` | |
| Transactions/cache/recompute ordering | MATRIX ORM-010 | Partial | `backend/internal/orm/computed/recompute.go:343` (ordering), cache row | Cache unwired; recompute errors swallowed. |
| Odoo-compatible JSON-RPC model calls | MATRIX RPC-001 | Complete | as JSON-RPC row | Judged as "godo's client works"; Odoo-client compatibility no longer a criterion (2026-09-30). |

## Gaps

### G1. Related fields do not exist — P1
- **What is missing:** declarative related fields (path resolved at build time, read-time join), and with them `related` in `fields_get` for anything but a delegate.
- **Evidence:** `grep -rniE 'SetRelated|relatedPath|related_path' backend --include='*.go'` → 0 hits; the only `related` emission is the delegate branch at `backend/internal/api/jsonrpc/model_service.go:574`; `.softhouse/roadmap-core-framework.md` run 3 has no commit since planning.
- **Why it matters:** every derived display value in Sales/Accounting/Inventory is a hand-written stored compute, which inherits G2's staleness risk; module authors pay this on every new field.
- **Size:** M–L (resolver + path validation pass, then serialiser/differential; the decision is already made).

### G2. Stored-compute recomputation is brute-force and fails silently — P1
- **What is missing:** dependency-driven recompute and error propagation. Every write marks every stored compute of the model and of every many2one parent (`backend/internal/orm/operations/write.go:515`–`:526`, `:536`–`:560`); a failing recompute is logged and the write still succeeds (`backend/internal/orm/operations/write.go:531`, `backend/internal/orm/operations/create.go:322`). Cross-model dependents query with `context.Background()` (`backend/internal/orm/computed/recompute.go:119`) and swallow query errors (`:122`).
- **Evidence:** lines above; `AddRelatedDependency(` has 2 production call sites.
- **Why it matters:** a compute that returns a Go error leaves a stored total stale with only a log line; a SQL error aborts the transaction and surfaces at commit instead. Grandparent totals (two hops) are not refreshed unless explicitly wired.
- **Size:** M (propagate errors, recompute only `GetAllDependents`, add the multi-hop path).

### G3. `_inherits` delegation is unused by every production model — P1
- **What is missing:** res.users and product.product model the reference's delegation as flat tables; res.users keeps its own stored `name` next to `partner_id`.
- **Evidence:** `backend/modules/base/models/res_users_model.go:15`, `:28`; `grep '\.Delegates(\|\.Inherit('` outside tests → 0; product variant default patched by hand because of it (`backend/modules/product/create_defaults.go:18`).
- **Why it matters:** user name and partner name can diverge (no res.users write-post hook syncs them; `RegisterWritePost` has one production user, res.partner) [UNVERIFIED end-to-end]; scenario 1's inheritance leg can only be exercised on test models.
- **Size:** L (data migration of two core tables plus every reader).

### G4. Constraint framework is thin — P2
- **What is missing:** a post-write validation hook over the merged record (`@api.constrains` analogue); only 2 declarative constraints are registered (`backend/internal/models/constraints.go:18`, `:26`). The expression evaluator ANDs `or` branches (`backend/internal/orm/constraint/constraint.go:384`), unused but a trap.
- **Evidence:** `grep -rn 'AddConstraint(' backend --include='*.go' | grep -v _test` → 2 call sites + the definition; `RegisterWriteGuard` 1 production user.
- **Why it matters:** business rules must be hand-coded per write path; a rule checking two fields only sees the incoming values (`ValidateWithExclude` at `backend/internal/orm/operations/write.go:180`).
- **Size:** M.

### G5. Selection values validated on 20 of 75 selection fields — P2
- **What is missing:** `SetSelection` on the remaining 55 selection fields.
- **Evidence:** `grep -rn '\.SetSelection(' backend | grep -v _test` → 20; selection `NewField` sites → 75; validation only applies when options are declared (`backend/internal/orm/operations/selection_validation.go`).
- **Why it matters:** the API stores out-of-range states (ORM-006's `"banana"` case) for 55 fields; the UI's own dropdowns mostly prevent it.
- **Size:** S–M (mechanical, per field).

### G6. Record cache is unwired plumbing — P2
- **What is missing:** any constructed `cache.Manager`; `env.SetCache` is never called.
- **Evidence:** `backend/internal/orm/env/env.go:347` has 0 non-test callers; `grep -rn 'cache.NewManager\|NewRedisCache\|NewMemoryCache' backend/cmd backend/internal` outside `internal/cache` → 0; eviction at `backend/internal/orm/operations/cache.go:45` therefore always returns early.
- **Why it matters:** no correctness impact today; it is dead code that ORM-010 presents as working, and a future contributor wiring it risks stale reads.
- **Size:** S to delete, M to wire properly.

### G7. Defaults and onchange are column/compute-driven only — P2
- **What is missing:** field-level defaults in the registry, user-set defaults (`ir.default`: `grep -rln 'ir\.default\|ir_default' backend` → 0), and onchange domain/warning output from the generic handler (`backend/internal/orm/computed/onchange.go:74` returns nil for both).
- **Evidence:** `backend/internal/api/jsonrpc/model_service.go:1295` (one `information_schema` query per requested field).
- **Why it matters:** a new model's defaults need a migration DEFAULT or a Go hook; model-specific onchange logic exists for only 2 models.
- **Size:** M.

### G8. fields_get reports 13 of 35 attribute keys — P2
- **What is missing:** 22 keys incl. `domain`, `context`, `digits`, `size`, `sortable`, `groupable`, `searchable`, `aggregator`; no `monetary` field type in use.
- **Evidence:** `backend/internal/api/jsonrpc/model_service.go:550`–`:598`; reference list in `.softhouse/uat-evidence/2026-10-11-core-mechanical/reference-fields_get-res.partner.log`.
- **Why it matters:** low after 2026-09-30: the web client reads metadata from `/views`, not `fields_get` (`frontend/src/services/api.ts:616`). Matters only for third-party API consumers.
- **Size:** M (most keys need registry attributes first).

### G9. Domain `any` / `not any` operators absent — P2
- **What is missing:** Odoo 17+ sub-domain operators on x2many/many2one.
- **Evidence:** operator set `backend/internal/orm/domain/parser.go:14`–`:31`; grep for `"any"` → 0.
- **Why it matters:** filters like "orders with a line for product X" need a hand-written traversal.
- **Size:** S–M.

### G10. Parallel dead field model `internal/orm/field` — P2
- **What is missing:** a single field abstraction; `backend/internal/orm/field/field.go:6` defines 18 types (incl. `related`, `monetary`, `json`) used only by the CLI scaffolder (`backend/cmd/godo/scaffold.go`), not by the registry.
- **Evidence:** importers of `orm/field` = `cmd/godo/model.go`, `cmd/godo/scaffold.go` and its own `types/` subpackage.
- **Why it matters:** same trap Part II named for `orm/recordset`: a contributor may adopt it.
- **Size:** S.

## Strengths worth keeping
- Domain compiler implements Odoo's real prefix semantics, with table tests for mixed flat operators (`backend/internal/orm/domain/parser_test.go:1222`) and `id = ANY($1)` beyond 100 ids.
- Per-call transactions on both APIs with after-commit side effects (`backend/internal/api/rest/transaction.go:31`, `backend/internal/api/jsonrpc/model_service.go:179`) and per-request recompute managers (no shared mutable state).
- Compute binding is typed (`MethodRegistry`), not name-resolved, as Part I intended; onchange reuses it with unit tests for ordering and failure tolerance (`backend/internal/orm/computed/onchange_test.go:167`).
- x2many commands use named opcodes and declared junction tables (`backend/internal/orm/operations/x2many_commands.go:12`).
- Nested savepoints with distinct names and rollback stack (`backend/internal/db/transaction_test.go:299`).

## Ledger contradictions
- **ORM-004** evidence leads with `internal/orm/recordset`; that package was deleted in `470c47c` and no longer exists. Behaviour now lives in `backend/internal/orm/operations/missing.go:34` and `ensure_one.go`.
- **ORM-010** evidence says `internal/cache` invalidation is "wired into create/write/unlink"; the call exists, but no cache manager is ever constructed or attached (`backend/internal/orm/env/env.go:347` has no production caller), so it evicts nothing.
- **ORM-003** evidence still lists the `processLogicalGroup` string-operand gap as open; that function no longer exists and the replacement compiler handles mixed operators (`backend/internal/orm/domain/parser.go:173`).
- **RPC-001** title "Odoo-compatible JSON-RPC model calls" and SCOPE.md's API level (`docs/compatibility/SCOPE.md:21`) still state Odoo compatibility as the criterion, contradicting the 2026-09-30 owner decision. A finding for the synthesis, not a code gap.

## Unverified
- Every "Differentially verified" status in ORM-002/003 and RPC-001: the pinned reference is gone and those tests skip. `[UNVERIFIED — needs reference]`.
- That res.users `name` and its partner's `name` actually diverge after a user rename: read from the absence of a sync hook, not observed. Verify with a write on a dev DB.
- That the REST rollback test (`backend/internal/compatdiff/rest_transaction_integration_test.go:31`) passes: it needs a live godo server, not run (tests are out of scope).
- Whether any module enforces constraints through service-method code paths I did not enumerate; I counted only registry/guard extension points.
- Translation storage (`translate` attribute backed by `ir_translation`, roadmap run 4) is left to the i18n audit.
