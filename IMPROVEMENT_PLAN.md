# godo Development Plan

**Revised:** 2026-09-01

**Basis:** [Verified godo vs Odoo audit](docs/architecture/GODO_VS_ODOO_COMPARISON.md)

## Objective

Develop godo into a behaviorally verified replication of a deliberately scoped Odoo core baseline.

The project will no longer use self-assigned completion percentages. Progress is measured through traceable capabilities and executable compatibility tests.

## Planning principles

1. **Define before implementing.** Every parity task must name the reference Odoo behavior and acceptance test.
2. **Behavior over surface area.** A model, route, field type, or component is not complete until its important semantics and integrations work.
3. **Repair foundations first.** A reliable test environment, security enforcement, transactions, and module lifecycle precede more application modules.
4. **Differential verification.** Where practical, run the same fixture and operation against Odoo and godo and compare results.
5. **Vertical slices.** Each milestone must finish backend, security, API, UI, migrations, documentation, and tests for the scoped behavior.
6. **Explicit exclusions.** Deliberately unsupported Odoo behavior must be documented rather than counted as complete.

## Definition of done

A capability is complete only when:

- its Odoo 18 reference behavior and exclusions are documented;
- implementation, migration, security, API, and UI work are integrated where applicable;
- unit and PostgreSQL-backed integration tests pass;
- differential tests pass against the frozen reference Odoo instance;
- required browser flows pass against a live stack;
- install, upgrade, restart, and uninstall behavior is tested when module data is involved;
- errors, concurrency, rollback, multi-company, and access-control cases are covered;
- no required test is silently skipped.

## Phase 0 — establish a trustworthy baseline

**Priority:** P0

**Exit gate:** CI can produce an unambiguous green or red result for every required suite.

### 0.1 Freeze compatibility scope

- [x] Pin the Odoo Community version to an exact 18.0 commit/container image.
- [x] List included core addons and business applications.
- [x] List explicit exclusions such as XML-RPC, website, or particular addons if they are not goals.
- [x] Define whether source/API compatibility, behavioral compatibility, data compatibility, or all three are required.
- [x] Create `docs/compatibility/SCOPE.md`.

### 0.2 Repair the backend test harness

The current full backend run fails when PostgreSQL at `localhost:5433` is unavailable, then many tests continue with nil database pools and panic.

- [x] Make database setup fail once with `t.Fatal` or explicitly skip before test code executes.
- [x] Remove nil-pool continuation paths and background goroutine panics.
- [x] Provide a one-command isolated PostgreSQL test environment.
- [x] Apply migrations and fixtures automatically.
- [x] Separate unit, integration, and destructive lifecycle suites.
- [x] Report executed, passed, failed, and skipped tests independently.
- [x] Run `go test -race ./...` locally; translation fixtures now use isolated resource IDs and the full suite passes.

### 0.3 Stabilize frontend verification

- [x] Keep the current 392 frontend tests green.
- [x] Eliminate uncontrolled network calls during unit tests with a deterministic default fetch stub.
- [x] Fix remaining React `act(...)` warnings in asynchronous component tests.
- [x] Remove the i18n dynamic-import chunking warning.
- [x] Opt into React Router v7 future flags to remove route deprecation warnings.
- [x] Add deterministic coverage for async relation widgets (initial option load and typed search domain).
- [x] Stabilize relation-widget option loading by using a referentially stable empty domain.
- [x] Run the production build and unit tests in CI.

### 0.4 Establish full-stack smoke tests

- [x] Start PostgreSQL, Redis, backend, and frontend from the local reproducible stack; clean-checkout CI confirmation remains pending.
- [x] Install base and selected modules through supported lifecycle APIs.
- [x] Add Playwright smoke flows for login, navigation, CRUD, permissions, import/export, reports, attachments, cron, and each selected business module. Full Chromium suite passes 136/136 serially (`--workers=1`); `npx vitest run` 403/403, `npm run lint` and `npm run build` clean (see `MATRIX.md` E2E-001).
- [x] Preserve logs, screenshots, traces, and database state on failure (see `MATRIX.md` E2E-ART-001; server logs are captured alongside the existing screenshot/video/trace/database-snapshot artifacts).

### 0.5 Create the compatibility ledger

- [x] Add `docs/compatibility/MATRIX.md`.
- [x] Give every capability a stable ID, Odoo reference, godo implementation, tests, status, and exclusions.
- [x] Link tasks and pull requests to capability IDs.
- [x] Generate summary counts from the ledger; do not manually write percentages (`scripts/compatibility-summary.sh`, wired into CI).

## Phase 1 — ORM and model compatibility

**Priority:** P1

**Dependency:** Phase 0

**Exit gate:** scoped ORM differential suite passes across values, errors, ordering, side effects, transactions, users, and companies.

### 1.1 Model inheritance and registry lifecycle

- [x] Implement and test model extension equivalent to `_inherit`.
- [x] Define support for delegation inheritance (`_inherits`), abstract models, and mixins.
- [x] Support deterministic registry rebuild after module install/upgrade.
- [x] Detect conflicting fields, invalid relations, and dependency cycles.

### 1.2 Environment, context, cache, and transactions

- [ ] Complete user, company, language, timezone, and arbitrary context propagation.
- [ ] Define and test `sudo`, user switching, and company switching.
- [ ] Implement predictable prefetch and flush behavior.
- [x] Implement cache invalidation and deterministic recompute ordering.
- [x] Test nested savepoints, rollback, retries, concurrent updates, and cancellation (local PostgreSQL/race coverage; Odoo differential tests remain open).
- [ ] Remove request-time fallbacks that conceal transactional errors.

### 1.3 Field semantics

- [ ] Complete stored/non-stored computed fields, dependency graphs, inverse and custom search methods.
- [ ] Complete related fields across relation updates and access boundaries.
- [ ] Complete reference validation and deletion behavior.
- [ ] Implement transient-model expiry and cleanup.
- [ ] Complete defaults, required/read-only/copy/index attributes, translated fields, and company-dependent properties.
- [ ] Differentially test every x2many command and cascade combination.

### 1.4 Record API and domains

- [ ] Complete default, onchange, copy, display-name, name-search/create, exists, and ensure-one semantics.
- [ ] Complete domain normalization, relational traversal, hierarchy operators, null/false behavior, dates, and context expressions.
- [ ] Apply stable ordering and pagination semantics.
- [ ] Align validation and exception responses with the frozen compatibility contract.

## Phase 2 — security and multi-company integrity

**Priority:** P1

**Dependency:** Phase 1 environment contract

**Exit gate:** automated access matrix passes for every read/mutation/automation route.

### 2.1 Centralize authorization

- [ ] Inventory every REST, JSON-RPC, report, import/export, attachment, action, workflow, cron, metadata, relation-loading, and custom-method path.
- [ ] Require model ACLs, record rules, and field access through one auditable enforcement layer.
- [ ] Prevent server actions and cron handlers from accidentally bypassing caller/job identity.
- [ ] Add negative tests for data inference through counts, grouping, sorting, errors, and relation names.

### 2.2 Complete group and rule semantics

- [ ] Implement implied/inherited groups.
- [ ] Verify global-rule intersection and group-rule union behavior.
- [ ] Test inactive rules, superuser boundaries, shared records, and rule cache invalidation.
- [ ] Add portal/public roles only if included in scope.

### 2.3 Complete multi-company behavior

- [x] Implement allowed-company propagation and deterministic default-company backfill.
- [x] Persist explicit user/company memberships with atomic admin REST management.
- [ ] Add company-dependent/property fields.
- [ ] Enforce company consistency on relations.
- [ ] Test shared versus isolated records for every scoped model.
- [ ] Add two-company adversarial E2E scenarios.

### 2.4 Authentication hardening

- [ ] Decide compatibility scope for Odoo sessions/database selection, password reset, OAuth, 2FA, and API keys.
- [ ] Add CSRF/session fixation/logout/revocation tests where applicable.
- [ ] Review rate limiting, secrets, token rotation, audit logging, and production defaults.

## Phase 3 — module, data, view, and action lifecycle

**Priority:** P1

**Dependency:** Phases 1–2

**Exit gate:** representative modules pass clean install, upgrade, failure rollback, restart, and uninstall tests.

### 3.1 Module lifecycle

- [ ] Complete dependency ordering, version comparison, categories, hooks, demo data, translations, static assets, and migration discovery.
- [ ] Implement external-ID and `noupdate` semantics.
- [ ] Track module-owned schema/data for safe upgrade and uninstall.
- [ ] Make install/upgrade atomic with recovery after process failure.
- [ ] Add fixtures for dependency cycles, malformed data, duplicate IDs, and partial migrations.

### 3.2 XML data and view inheritance

- [ ] Complete XML value conversion, references, eval/context rules, and validation.
- [ ] Complete XPath selectors, positions, priority, extension chains, groups, and modifier merging.
- [ ] Produce actionable errors containing module, file, record, and XML location.
- [ ] Differentially compile representative Odoo view fixtures.

### 3.3 Actions and client behavior

- [ ] Complete action binding, context/domain evaluation, targets, view resolution, and action-stack restoration.
- [ ] Implement scoped client actions.
- [ ] Complete server-action states and secure execution semantics.
- [ ] Replace frontend `modelService.callMethod` placeholder with the supported RPC contract.
- [ ] Test breadcrumbs, dialogs, redirects, refresh, notifications, and failure recovery.

## Phase 4 — web-client parity

**Priority:** P1/P2

**Dependency:** Phase 3 contracts

**Exit gate:** scoped view/widget flows pass differential fixtures and browser tests.

### 4.1 Generic views

- [ ] Complete form/list/kanban/calendar/graph/pivot/gantt arch parsing and modifiers.
- [ ] Implement onchange and dependent/default value round trips.
- [ ] Complete inline editing, nested x2many editing, relational commands, validation, and discard behavior.
- [ ] Add search views, facets, group-by, favorites, search panels, pagination, and action context parity.
- [ ] Add map and activity views only if included in scope.

### 4.2 Client infrastructure

- [ ] Implement consistent action, notification, dialog, title, navigation, and error services.
- [ ] Add realtime invalidation/notification transport.
- [ ] Add accessibility, keyboard, responsive/mobile, timezone, locale, and RTL tests.
- [ ] Define an extension API for module-provided widgets, views, menus, services, and assets.

### 4.3 Mail, chatter, and activities

- [ ] Implement thread/message/follower/activity foundations.
- [ ] Add chatter to scoped business records.
- [ ] Implement templates, notification preferences, outbound mail, and delivery tracking.
- [ ] Add aliases/inbound mail and realtime updates only if included in scope.

## Phase 5 — finish technical services

**Priority:** P1/P2

**Dependency:** Phases 1–3 security and execution context

### 5.1 Reports

- [ ] Replace the current non-PDF fallback with real HTML-to-PDF generation.
- [ ] Define template, layout, paper-format, localization, asset, filename, and attachment behavior.
- [ ] Enforce record/field access during render.
- [ ] Add golden HTML/PDF tests and browser print flows.

### 5.2 Workflow and automation

- [ ] Replace log-only workflow update, method-call, and email effects with transactional implementations.
- [ ] Define rollback and idempotency for multi-effect transitions.
- [ ] Complete server-action execution context and allowed operations.
- [ ] Add audit history and actionable failure reporting.

### 5.3 Cron

- [ ] Add database locking so multiple workers cannot execute the same job.
- [ ] Implement scoped model-method dispatch, user/company context, batching, timeout, retries, failure counters, and deactivation policy.
- [ ] Test crash recovery, concurrent workers, long jobs, and graceful shutdown.

### 5.4 Sequences and attachments

- [ ] Add date ranges, interpolation rules, timezone handling, no-gap policy, and contention tests for sequences.
- [ ] Complete attachment tokens, access rules, streaming, limits, checksums, image variants, cleanup, backup/restore, and optional storage adapters.

## Phase 6 — deepen scoped business applications

**Priority:** P2

**Dependency:** Phases 1–5

**Rule:** Do not start additional applications until existing scoped flows are vertically complete.

### 6.1 Product and CRM

- [ ] Complete variants/attributes, UoM conversion, pricing foundations, contacts, teams, lead conversion, activities, chatter, and reporting.
- [ ] Verify archived records, duplicate handling, access, companies, imports, and upgrades.

### 6.2 Sales

- [ ] Complete quotation lifecycle, order confirmation, pricing/discount/tax calculations, delivery/invoicing policies, cancellations, returns, and portal/report behavior as scoped.
- [ ] Integrate sequences, products, CRM, inventory, accounting, mail, attachments, and reports.

### 6.3 Inventory

- [ ] Implement quants, reservations, pickings, operation types, routes/rules, receipts, deliveries, transfers, adjustments, lots/serials, returns, valuation, and costing as scoped.
- [ ] Add concurrency tests preventing double reservation and negative-stock violations.

### 6.4 Accounting

- [ ] Complete charts, taxes, fiscal positions, payment terms, invoices, payments, reconciliation, locking, currencies, analytic accounting, reports, and localization as scoped.
- [ ] Establish immutable posting and balanced-entry invariants.

### 6.5 Project

- [ ] Complete task stages, assignments, activities, dependencies, timesheets, billing integration, access/sharing, dashboards, and reporting as scoped.

### 6.6 Scope decision for absent applications

- [ ] Explicitly include or exclude Purchase, Manufacturing, HR, Website, E-commerce, Point of Sale, Expenses, Time Off, Recruitment, Maintenance, Repairs, Events, Surveys, and Marketing.
- [ ] Create plans only for applications accepted into the frozen compatibility scope.

## Phase 7 — production readiness and compatibility release

**Priority:** P2

**Exit gate:** all frozen-scope capability IDs pass release criteria.

- [ ] Test upgrade from every supported godo release and rollback/recovery from failed upgrades.
- [ ] Test database and filestore backup/restore.
- [ ] Add structured metrics, tracing, health/readiness, audit retention, and runbooks.
- [ ] Measure p50/p95/p99 latency, throughput, memory, startup, import/export, cron and report workloads.
- [ ] Define SLOs only after collecting repeatable baselines.
- [ ] Run security review, dependency/container scans, fuzzing, race detection and penetration scenarios.
- [ ] Test multiple backend instances, cache invalidation, job locking and graceful rolling deploys.
- [ ] Publish a compatibility release report generated from the ledger.

## Immediate execution backlog

Work in this order:

1. Fix PostgreSQL test setup and nil-pool panics.
2. Add reproducible integration-test infrastructure and CI result accounting.
3. Freeze the Odoo 18 commit/addon scope.
4. Create the compatibility ledger and first differential harness.
5. Add clean-install and login/CRUD/security Playwright smoke tests.
6. Audit authorization on every non-CRUD route.
7. Implement ORM inheritance/environment semantics.
8. Complete module upgrade/uninstall and view/action semantics.
9. Build mail/chatter/realtime foundations.
10. Finish reports, workflows, cron, sequences, and attachments.
11. Deepen one end-to-end business flow before expanding module count.

## Milestone reporting

Each milestone report must include:

- capability IDs completed and remaining;
- passing/failing/skipped unit, integration, differential, and E2E counts;
- migrations and compatibility notes;
- known deviations with owners;
- measured security/performance results when relevant;
- the next exit gate.

Do not report “Odoo core complete” until every frozen-scope capability has executable acceptance evidence.
