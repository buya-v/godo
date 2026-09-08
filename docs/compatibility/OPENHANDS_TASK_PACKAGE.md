# OpenHands godo parity task package

This package is the bounded execution contract for completing the remaining
godo/Odoo compatibility work. The authoritative status is
`docs/compatibility/MATRIX.md`; the authoritative plan is `IMPROVEMENT_PLAN.md`.

## Operating rules

1. Work on exactly one capability ID per run.
2. Read `docs/compatibility/TASK_TEMPLATE.md` before editing.
3. Preserve existing user changes; do not reset, clean, or rewrite unrelated files.
4. Add or update tests with every implementation change.
5. Run the required focused tests, then the relevant full suite.
6. Update the matching `MATRIX.md` row with commands, results, exclusions, and risks.
7. Never mark a capability differentially verified without executing the same fixture against pinned Odoo.
8. Stop and report when credentials, external access, destructive migration, or architectural scope is required.

## Verification gates

- Backend changes: `go test ./...` and `go test -race ./...`.
- Frontend changes: `cd frontend && npm test -- --run`, `npm run lint`, and `npm run build`.
- Browser changes: focused Playwright project/spec with artifacts preserved.
- Database changes: PostgreSQL-backed integration tests and rollback coverage.
- Differential claims: use `backend/internal/compatdiff` and the pinned reference only.

## Priority queue

### P0 — finish verification foundations

- [ ] `PHASE0-LIFECYCLE`: install base/selected modules through supported lifecycle APIs.
- [ ] `PHASE0-E2E`: add missing smoke flows for permissions, import/export, reports, attachments, cron, and scoped applications.
- [ ] `PHASE0-ARTIFACTS`: preserve logs, screenshots, traces, and database state on browser failure.
- [ ] `PHASE0-LEDGER`: link implementation tasks/PRs to capability IDs.

### P1 — ORM and security foundations

- [ ] `ORM-001/008`: complete `_inherit`, delegation/mixins, deterministic registry rebuild, and dependency-cycle validation.
- [ ] `ORM-009`: complete timezone/arbitrary context, sudo/user/company switching, and differential identity tests.
- [ ] `ORM-010`: complete prefetch/flush semantics and Odoo differential transaction/cache/recompute tests.
- [ ] `ORM-005`: complete x2many cascade and all-command differential coverage.
- [ ] `ORM-006`: complete computed/related/reference/transient/property-field semantics.
- [ ] `ORM-003/004/007`: complete domain edge cases, record API semantics, validation errors, and differential lifecycle tests.
- [ ] `SEC-001/002/003`: audit every route through centralized ACL/rule/field enforcement and add inference-negative tests.
- [ ] `SEC-004`: implement company-dependent properties, complete relation consistency, and two-company adversarial E2E.
- [ ] `AUTH-001`: decide and test session, CSRF, fixation, revocation, rate limiting, and token policy scope.

### P1 — module, view, and action lifecycle

- [ ] `MOD-001/002/003`: dependency ordering, external IDs/noupdate, atomic install/upgrade/uninstall, and failure recovery.
- [ ] `VIEW-001/002`: XML conversion, XPath inheritance, modifiers, actionable errors, and differential compilation.
- [ ] `ACT-001/002/003`: action context/view resolution, client action stack, and secure server-action execution.
- [ ] `WEB-002`: onchange/default round trips, nested x2many editing, discard/validation, and relational widgets.

### P1/P2 — platform capabilities

- [ ] `TECH-004/005`: real HTML-to-PDF rendering and transactional workflow effects.
- [ ] `TECH-002/003`: sequence edge cases and multi-worker cron locking/retry/context behavior.
- [ ] `MAIL-001/002`: threads, messages, followers, activities, templates, notifications, and scoped chatter.
- [ ] `BUS-001`: realtime invalidation/notification transport if included in scope.

### P2 — scoped business applications

- [ ] `APP-CRM-001`: lead/opportunity conversion, activities, access, and reporting.
- [ ] `APP-SALE-001`: quotation/order lifecycle with pricing, tax, delivery, and invoicing integration.
- [ ] `APP-STOCK-001`: reservations, pickings, transfers, returns, valuation, and concurrency.
- [ ] `APP-ACC-001`: balanced posting, invoices, payments, reconciliation, locking, and localization.
- [ ] `APP-PROJ-001`: task stages, assignments, activities, timesheets, dependencies, and billing.

### Release hardening

- [ ] `OPS-001`: upgrade/rollback, backup/restore, observability, security scans, SLO baselines, and rolling deployment tests.
- [ ] `SCOPE-001`: explicitly include or exclude deferred Odoo applications before planning implementation.

## Completion rule

After each run, report the capability ID, files changed, tests run, exact
results, remaining risks, and the next queue item. Do not claim full Odoo core
replication until every included ledger capability is differentially verified
or recorded as an accepted exclusion.
