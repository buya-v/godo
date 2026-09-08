# Compatibility Work Status

Generated for OpenHands task handoff. Refresh with:

```sh
./scripts/compatibility-summary.sh
```

## Ledger snapshot (2026-09-08)

- Total capability rows: 62
- Locally verified: 47
- Implementing: 9
- Investigating: 3
- Not started: 3
- Differentially verified against pinned Odoo: 0

## Test baseline

Green as of 2026-09-08:

- `go test -race -p 1 ./...` passes.
- `./scripts/test-backend.sh integration` reports **3,248 pass / 0 fail / 30 skip**.

The integration suite targets `godo_test` on **port 5433** (docker-compose
`postgres_test`), not the dev database on 5434. Do not override `TEST_DB_*` to
point at the dev database: its `res_users` rows make the raw-SQL fixtures in
`internal/api/rest/router_test.go` fail on the NOT NULL `password` column, which
looks like 72 product failures but is only a misdirected test run.

## Environment notes

- Backend under test on `:8081` is a **host binary** (`/tmp/godo-server-tr`),
  not the `godo-backend` container, which is stale and exited. Rebuild with
  `go build -o /tmp/godo-server-tr ./cmd/server` and restart that process;
  `docker compose restart backend` would run an old image.
- Frontend dev server on `:4000`; dev database `godo-postgres` on `:5434`.
- `reference/odoo-18.commit` pins the differential reference, but
  `ODOO_REFERENCE_DIR` is unset, so **no capability is differentially verified**.
  Every "verified" claim in the ledger is local-only.

## Priority implementation queue

1. `SEC-004` — the domain-merge prerequisite is now fixed and covered by
   SQL-level tests (see the ledger row). The remaining sub-gap is the
   **browser-level two-company E2E**: `frontend/e2e/multi-company.spec.ts`
   seeding two companies, one partner each, and a restricted principal with
   memberships {A,B} and a default company, asserting default-company scoping,
   company switching, cross-company record open resolving as not-found,
   out-of-membership `?company_id` falling back without leaking, and superuser
   still seeing both. Memberships and the default company are read per request
   and are not cached, so the spec can seed them via SQL with no backend restart
   (follow the `permissions.spec.ts` pattern).
2. `ORM-009` — environment/context, sudo, user/company switching.
3. `SEC-002` — the multi-rule union defect recorded on its ledger row
   (`ApplyRules` intersects group rules instead of unioning them). Small,
   self-contained, and it needs an SQL-level test, not a shape assertion.
4. `VIEW-001`, `ACT-002` — view compilation and action behavior; `ACT-003`
   server actions are Locally verified and need only the typed-outcome
   differential fixture.
5. `APP-CRM-001` → `APP-SALE-001` → `APP-STOCK-001` → `APP-ACC-001`
6. `MAIL-001`, `MAIL-002`, `WEB-002`, `BUS-001`

## Execution rules

- One capability ID per OpenHands run.
- Keep changes scoped to the capability and its tests/evidence.
- Run focused tests first; run `go test -race -p 1 ./...` only at milestone boundaries.
- Never mark a capability differentially verified without the pinned Odoo fixture.
- Assert on generated SQL or observed behavior, never on domain/AST shape alone:
  shape-only assertions are what let the SEC-004 domain-merge defect survive a
  full green suite.
- Escape literal pipes as `\|` inside `MATRIX.md` cells.
  `scripts/compatibility-summary.sh` now fails loudly on an unescaped one
  instead of silently dropping the row.
- Preserve unrelated dirty-tree changes and do not commit automatically.
