# Compatibility Work Status

Generated for OpenHands task handoff. Refresh with:

```sh
./scripts/compatibility-summary.sh
```

## Ledger snapshot (2026-09-07)

- Total capability rows: 62
- Locally verified: 47
- Implementing: 9
- Investigating: 3
- Not started: 3
- Differentially verified against pinned Odoo: 0

## Priority implementation queue

1. `ORM-009` — environment/context, sudo, user/company switching
2. `SEC-004` — record rules, field access, cache invalidation
3. `VIEW-001`, `ACT-002` — view compilation and action behavior; `ACT-003` server actions are Locally verified and need only the typed-outcome differential fixture
4. `APP-CRM-001` → `APP-SALE-001` → `APP-STOCK-001` → `APP-ACC-001`
5. `MAIL-001`, `MAIL-002`, `WEB-002`, `BUS-001`

## Execution rules

- One capability ID per OpenHands run.
- Keep changes scoped to the capability and its tests/evidence.
- Run focused tests first; run `go test -race -p 1 ./...` only at milestone boundaries.
- Never mark a capability differentially verified without the pinned Odoo fixture.
- Preserve unrelated dirty-tree changes and do not commit automatically.
