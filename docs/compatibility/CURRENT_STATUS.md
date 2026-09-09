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
- The Odoo differential reference checkout lives at `./odoo` (gitignored, never
  committed -- see `reference/README.md`). It is a shallow clone of
  `github.com/odoo/odoo` now detached at the pinned commit
  `4cadc97d771824843449550b31250220b856218d`, so this passes:

  ```sh
  ODOO_REFERENCE_DIR=/Users/buv/godo/odoo ./scripts/verify-odoo-reference.sh
  ```

  Export `ODOO_REFERENCE_DIR=/Users/buv/godo/odoo` for any differential run. If
  the pin ever moves, re-fetch with
  `git -C odoo fetch --depth=1 origin <commit> && git -C odoo checkout --detach FETCH_HEAD`
  (the clone is shallow, so an arbitrary commit will not already be present).
- **The pinned reference server now exists.** `docker-compose.odoo-ref.yml` plus
  `scripts/odoo-reference.sh` run Odoo from the pinned checkout:

  ```sh
  ./scripts/odoo-reference.sh up      # start, init godo_ref on first run, verify
  ./scripts/odoo-reference.sh verify  # re-check before trusting any differential run
  ./scripts/odoo-reference.sh down
  ```

  It serves JSON-RPC on `http://localhost:8070`, database `godo_ref`,
  `admin`/`admin` (uid 2) -- exactly what `internal/compatdiff`'s `OdooAdapter`
  needs (`Authenticate` then `ExecuteKW`). Both calls are confirmed working.
  Port 8070 avoids the unrelated `odoo-asla` stack on 8069, and its database is
  separate from `godo-postgres` so a reference run cannot touch dev data.
- **Two traps this setup exists to avoid.** The `odoo:18` image supplies only the
  Python dependencies; the Odoo that runs is the mounted pin. Left alone the
  image would contaminate the run two ways: its `/etc/odoo/odoo.conf` injects its
  own addons path (hence `-c /dev/null`), and because `odoo.addons` is a
  namespace package Python merges BOTH `odoo/addons` directories on `sys.path`
  even with an explicit `--addons-path`, so the image's bundled Odoo is moved
  aside at startup. `scripts/odoo-reference.sh verify` fails loudly if either
  protection is missing, if the checkout drifts off the pin, or if JSON-RPC auth
  is rejected. The `odoo-asla-web-1` and `odoobench-runner-1` containers are
  nightly `18.0-20260723` builds, over a month behind the pin -- never certify
  against them.
- **Two reference databases, deliberately separate.** `godo_ref` has ONLY `base`
  installed and is what every existing differential suite targets
  (`ODOO_REFERENCE_DB` default). `godo_ref_apps` additionally has `crm`,
  `sale_management`, `stock` and `account`, for the `APP-*` capabilities whose
  models do not exist in a base-only Odoo.

  They must stay separate. Installing `account` into the shared database made a
  field mandatory on `res.partner`, so `create` began failing with "a mandatory
  field is not set" and every existing differential scenario broke at seeding.
  Point `APP-*` work at `godo_ref_apps` via `ODOO_REFERENCE_DB`; leave
  `godo_ref` base-only.

  To rebuild the apps reference from scratch:

  ```sh
  docker exec godo-odoo-ref bash -lc "python3 /mnt/odoo/odoo-bin -c /dev/null \
    --addons-path=/mnt/odoo/addons,/mnt/odoo/odoo/addons \
    --db_host=odoo-ref-db --db_user=odoo --db_password=odoo --data-dir=/var/lib/odoo \
    -d godo_ref_apps -i crm,sale_management,stock,account --stop-after-init --without-demo=all"
  ```

  Note that partner creation in `godo_ref_apps` needs a chart of accounts
  configured first, which is why the base-only database is kept for ORM work.
- Modules are installed on demand by their own E2E specs, not preinstalled. As
  of this writing `crm` is installed in the dev database and `project` is not;
  `frontend/e2e/crm.spec.ts` installs `crm` in `beforeAll` and its created lead
  does persist to `crm_lead`. A module appearing uninstalled is therefore not
  evidence that its spec is vacuous.
- Rows still say local-only until a capability's fixture is actually executed
  against this server; standing it up removes the blocker but proves nothing on
  its own.
- The `admin` account had drifted to `is_superuser = false` with no group
  memberships, which made `global-setup.ts` seeding and `partners.spec.ts`
  creates fail with a correct-but-confusing 403 `ACCESS_DENIED`. Restored to the
  state migration `000002_add_is_superuser.up.sql` intends
  (`UPDATE res_users SET is_superuser = TRUE WHERE login = 'admin'`). If those
  403s reappear, check this flag first.
- The dev database carries heavy test debris: ~260 `res_users` rows, mostly
  `test_user_e2e_*` / `testuser_*` leaks, and `res_groups` 1 and 7 have been
  renamed "Updated Group Name" by a test that mutated shared fixtures. Specs
  must seed their own uniquely-named data and must not assume group names.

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
