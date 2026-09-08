# godo vs Odoo Core — Verified Capability Audit

**Audit date:** 2026-09-01

**godo revision:** `a4c6375` (clean tree before this report edit)

**Baseline:** Odoo 18 Community framework and the Community applications named below

**Goal evaluated:** full replication of Odoo core

## Verdict

**The goal is not complete.** godo is a credible early ERP/application framework with working CRUD, a model registry, domains, access control, dynamic views, modules, technical services, a React client, and small business modules. It is not a full replication of Odoo core in framework semantics or application depth.

The previous claim **“Overall Core Platform: 100% Complete” was unsupported**. The old report:

- counted the existence of a type, model, route, or component as Odoo-equivalent behavior;
- contradicted itself about modules, reports, cron, sequences, attachments, and workflows;
- assigned percentages without a denominator or compatibility tests;
- published performance claims without benchmark evidence.

This revision uses evidence-based maturity labels:

| Label | Meaning |
|---|---|
| **Implemented** | Meaningful path exists with direct automated coverage; not necessarily Odoo-compatible. |
| **Partial** | Useful behavior exists, but important Odoo semantics, integration, or proof is missing. |
| **Skeleton** | Surface exists, but behavior is narrow, placeholder, or mostly generic CRUD. |
| **Missing** | No meaningful implementation was found. |
| **Not verified** | This audit could not prove the claim. |

## Audit evidence

- Reviewed backend/frontend source, migrations, manifests, server wiring, and tests.
- Found eight modules: `base`, `product`, `crm`, `sales`, `inventory`, `accounting`, `project`, and `cooperative`.
- Found 136 Go test files and 118 frontend test/spec files.
- Verification commands: `./scripts/test-backend.sh integration`, `go test -race ./...`, `npm test -- --run`, and `npm run build`.
- Frontend result: **28 test files / 392 tests passed**; production build passed without the prior dynamic-import chunking warning. Focused Chromium/Firefox/WebKit smoke suites also pass for login, CRUD, settings, advanced-search, and browser-console checks; transient cross-browser navigation/test-data races were corrected.
- Backend result: **green for the current automated scope**. The latest PostgreSQL integration wrapper produced **3,000 pass events, 0 failures, 40 explicit skips**; full `go test -race ./...` also passes. This proves the harness and covered behavior, not complete Odoo parity.

This is a repository audit, not compatibility certification. Certification requires a reference Odoo instance and shared differential tests.

## Capability matrix

| Area | Evidence in godo | Maturity vs Odoo core | Principal gap |
|---|---|---:|---|
| Registry/field metadata | Registry, models, field types, metadata API | **Partial** | Odoo model extension/inheritance and runtime metadata semantics |
| CRUD/search ORM | CRUD, search/read-group, recordsets | **Partial** | Environment, prefetch/cache/flush, decorators, lifecycle and full relational semantics |
| Domains | Parser/SQL generation and common operators | **Partial** | Full normalization, traversal, hierarchy operators, context and error parity |
| Computed/related/transient | Types, dependency manager, transient model flag | **Partial** | Recompute graph, inverse/search, cleanup, and wizard parity |
| Constraints/transactions | Validators, SQL constraints, helpers | **Partial** | Lifecycle ordering, savepoints, onchange integration, concurrency parity |
| ACLs/rules/field access | Security service and tests; explicit user-company membership migration, enforcement, and admin REST endpoints | **Partial** | Group implication, rule composition, adversarial multi-company differential coverage and cache invalidation proof |
| Authentication | JWT, sessions, passwords, rate limiting | **Partial** | Signup/reset, OAuth, 2FA, API keys and Odoo session/database flow |
| REST API | Broad custom REST surface | **Implemented (godo-specific)** | REST existence is not Odoo compatibility |
| JSON-RPC/model methods | Backend JSON-RPC and call endpoint | **Partial** | Odoo wire/semantic parity unproven; frontend arbitrary method call throws not implemented |
| XML-RPC | None found | **Missing** | External API compatibility |
| Generic web client | Form/list/kanban/calendar/graph/pivot/gantt | **Partial** | Full arch/modifiers/onchange/action/search/widget/service semantics |
| View inheritance | XML parser, cache, simplified XPath/merge | **Partial** | Complete XPath, validation, extension-chain and modifier semantics |
| Menus/window/URL actions | Models, APIs, dynamic navigation | **Partial** | Client actions and complete binding/context evaluation |
| Server actions | Registered handlers plus create/write/multi | **Partial** | No equivalent of Odoo's safe-eval environment; narrower states/context |
| Reports | Model, engine, templates, HTTP route | **Partial** | Source explicitly says actual PDF conversion is not implemented; no QWeb parity |
| Attachments | DB/filestore service and HTTP routes | **Partial** | Tokens, images, streaming, policies and exhaustive access-rule proof |
| Sequences | Formatting/generation/reset service and tests | **Partial** | Date ranges, no-gap/concurrency and API parity |
| Cron | Scheduler, expressions, handlers and tests | **Partial** | Worker locking, failures, batching, progress and arbitrary method dispatch |
| Config parameters | DB service and routes | **Partial** | Settings/group/company integration and Odoo API parity |
| Workflow | Models, engine, routes | **Skeleton** | Update, method-call and email effects explicitly log “not implemented” |
| Modules | Discovery, manifests, loader/installer/migrations | **Partial** | Upgrade/uninstall/data/asset/registry lifecycle parity |
| Internationalization | Backend/frontend translation and locale code | **Partial** | Translatable ORM fields, extraction, pluralization, RTL and lifecycle parity |
| Multi-company | Context/switching surfaces | **Partial** | Company properties, defaults, consistency and pervasive isolation |
| Mail/chatter | Narrow CRM activity model only | **Missing subsystem** | Threads, followers, messages, templates, aliases, notifications and chatter |
| Realtime bus | No equivalent found | **Missing** | Presence, notifications and live updates |
| Web/controllers/assets | Gin, React/Vite, limited module static support | **Partial** | Controller inheritance, website/public/portal, QWeb/OWL and asset bundles |
| Developer tooling | CLI binary, docs and tests | **Partial** | Shell, scaffold, upgrades, profiler, tours, inspector and lifecycle tooling |

## Detailed corrections

### ORM

Reference, related, and transient types now exist, so the old “missing” rows were stale. Their complete Odoo semantics are not proven. Full ORM parity also requires differential coverage for:

- `_inherit`, `_inherits`, mixins, abstract/delegated models and registry rebuild;
- `Environment`, `sudo`, user/company/context propagation, cache invalidation, prefetch, flush and recomputation order;
- defaults, onchange, inverse/custom-search methods, name APIs, copy behavior and converters;
- every x2many command/cascade combination, translated and company-dependent fields;
- exception, transaction/savepoint, concurrency and lifecycle-hook ordering.

### Security

Model permissions, record rules, field access, group checks and company context are real. “100% complete” is unjustified until imports, exports, grouping, metadata, reports, attachments, actions, cron, relation loading and custom methods are all proven to enforce identical rules. Group implication, global/group rule composition, public/portal users and advanced authentication remain incomplete or unverified.

### Client and views

The React client is substantial: generic views, relation widgets, dynamic navigation, imports/exports, favorites/recent records, filters, bulk editing, shortcuts, command palette and drag/drop exist. Gantt exists, correcting another stale row.

Presence of view components does not establish Odoo web-client parity. Complete XML arch/modifier semantics, onchange, search panels, editable nested relations, action stacks, client actions, notifications, chatter/activity view, mobile/accessibility and the broader widget/service ecosystem remain absent, narrow or unverified. Map and activity views were not found.

### Technical services

- **Reports:** real model/engine/route, but `backend/internal/report/engine.go` explicitly says actual PDF conversion is not implemented. The old “fully implemented PDF engine” statement was false.
- **Sequences:** real and tested, but date ranges, no-gap behavior and high-contention semantics are incomplete/unproven.
- **Cron:** real scheduler/handler framework, but not Odoo-equivalent locking, worker, failure, batching and dispatch behavior.
- **Attachments:** real DB/filestore CRUD and download/upload routes, but full tokens, image, streaming, policy and security semantics are not certified.
- **Server actions:** useful constrained executor, not Odoo safe-eval parity.
- **Workflow:** a skeleton; update fields, method calls and email effects are log-only placeholders.

## Business applications

The prior report first said no business modules existed and later called several complete. Both claims were wrong.

| Module | Verified foundation | Maturity vs corresponding Odoo app |
|---|---|---:|
| Product | Products, categories and UoM | **Skeleton/Partial** |
| CRM | Leads, stages, teams, tags and activities | **Skeleton/Partial** |
| Sales | Quotations/orders/lines and limited logic | **Skeleton/Partial** |
| Inventory | Locations, warehouses, moves and stock foundations | **Skeleton/Partial** |
| Accounting | Accounts, journals, entries and lines | **Skeleton/Partial** |
| Project | Projects, stages and tasks | **Skeleton/Partial** |
| Cooperative | Custom domain models and UI/data | **Implemented custom module; no direct core parity target** |

These foundations do not replicate Odoo application breadth or integration: taxes/fiscal positions/payments/reconciliation, valuation/costing, quants/reservations/pickings/routes, procurement, pricing, delivery/invoicing policies, analytics/timesheets, portals, reports, localization, chatter and cross-module workflows are missing or unverified.

Purchase, manufacturing, HR, website, e-commerce, point of sale and many other Community applications are absent. The project must explicitly decide which addons “core” includes.

## Test/build interpretation

The suites provide meaningful evidence for godo's own contracts, not Odoo compatibility.

- Frontend tests emit extensive expected network/error output and React `act(...)`/MUI warnings; clean these so regressions are visible.
- PostgreSQL-backed tests now fail fast or explicitly skip when infrastructure is unavailable, and CI reports pass/fail/skip counts. The latest live integration run completed with 3,000 pass events, 0 failures, and 40 explicit skips; CI confirmation remains pending.
- This audit did not run live-stack Playwright, clean install/upgrade/uninstall, previous-release migration, adversarial security, multi-company isolation, backup/restore or load tests.
- Old latency, throughput, memory, startup, concurrency and “superior performance” claims are therefore **not verified**.

## Acceptance gate for “full replication”

1. Freeze the exact Odoo edition, version/commit, included addons and deliberate exclusions.
2. Inventory every included model, field, public ORM/RPC method, action, view, rule, module operation, job, report and user flow.
3. Run identical fixtures/operations against Odoo and godo; compare values, errors, access decisions, ordering, side effects and transactions.
4. Prove clean install, dependencies, upgrade, demo/data loading, `noupdate`, uninstall, rollback and restart recovery.
5. Prove security across anonymous/portal/internal/admin, groups, companies, fields, records, attachments, exports and automated jobs.
6. Prove scoped end-to-end business flows and cross-module accounting/inventory effects.
7. Prove migrations, backup/restore, concurrency, cron locking, cache invalidation, large files/imports and graceful recovery.
8. Require production builds and all mandatory integration/E2E/differential tests with no hidden skips.

## Priorities

### P0 — define and measure

- Freeze the Odoo scope and replace percentages with a traceability matrix.
- Add a reproducible PostgreSQL CI job that exposes skips.
- Add reference-Odoo differential tests and live-stack Playwright smoke flows.

### P1 — framework parity

- Complete model inheritance and ORM environment/cache/recompute semantics.
- Complete domains, related/computed/inverse/search/onchange/default/name/copy/x2many behavior.
- Complete view inheritance/modifiers/actions and the mail/chatter/activity/realtime subsystems.
- Finish true PDF reporting, workflow effects, cron dispatch/locking and sequence concurrency/date ranges.
- Audit security at every non-CRUD and automated boundary.

### P2 — application and operational depth

- Turn module foundations into integrated applications according to frozen scope.
- Complete i18n/RTL, multi-company properties/isolation and module upgrade/uninstall.
- Add migration, backup, resilience, accessibility, browser and measured load suites.

## Corrected bottom line

godo has progressed well beyond a CRUD prototype, and the recent tasks added real framework and UX capability. It is best described as an **early, partially implemented Odoo-inspired ERP platform**, not a complete Odoo core replica. The next milestone should be measured compatibility against a frozen Odoo baseline—not another aggregate completion percentage.
