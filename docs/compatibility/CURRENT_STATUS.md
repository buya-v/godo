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

## Where this stands (2026-09-09)

The queue as originally written is finished. Every item is either completed or
assessed with its blocker named. What remains does NOT split by capability -- it
splits by whether a human decision is required.

### Blocked on a decision (nothing can proceed without it)

1. **REF-001 -- which Odoo version is the target?** godo is a coherent
   implementation of an OLDER Odoo generation (~15/16) being measured against
   the 18.0 pin. Twelve renames were measured across ~20 models and the full
   JSON-RPC surface: five `project.task` fields, `res.users.groups_ids`,
   `stock.move.quantity_done`, `stock.location.parent_id`,
   `res.company.registration_number`/`tax_id`, `ir.rule.domain`/`groups_ids`,
   `ir.ui.menu.action_id`/`action_type`, plus the removed `name_get` and
   `fields_view_get` methods and the system-wide `created_at`/`updated_at`
   audit-column convention.

   None are defects in godo's own terms; its code is internally consistent.
   Renaming piecemeal would leave the codebase half migrated between two
   generations, and several would break godo's own readers and writers
   (renaming `groups_ids` breaks the REST write path today).

   This gates the project's first *Differentially verified* row: ORM-003 now has
   all five acceptance areas covered against the pinned reference and is held at
   *Locally verified* only for this reason.

2. **TECH-004 -- how should PDF reports resolve?** The engine has no renderer and
   serves HTML labelled `application/pdf`. Nine `ir_actions_report` rows are
   `report_type = 'pdf'` and `reports_test.go` asserts that content type, so all
   three resolutions (fail explicitly / serve HTML honestly / add a renderer)
   change existing behaviour.

### Not blocked, but feature work rather than compatibility fixes

- `stock.picking` -- absent; APP-STOCK-001's whole acceptance is built on it
- `res.currency` -- absent; APP-ACC-001 and APP-SALE-001 depend on it
- Workflow effects (TECH-005) -- `send_email` is blocked on an absent mail
  subsystem; `update_fields` needs the ORM threaded through `NewEngine`
- MAIL-001/002, BUS-001 -- not started
- The five `APP-*` lifecycle scenarios -- need model surface, not specs

### Known flaky, do not misread as regression

Three `Product*` tests in `internal/api/rest` fail intermittently under the full
`-p 1` run and pass in isolation (roughly 3 occurrences in ~15 full runs). They
reference nothing that recent changes touched. This could not be reproduced
across four isolated runs plus two full runs when investigated directly, so it
is recorded rather than fixed -- but it repeatedly cost time distinguishing
"my change broke this" from "it is flaky". If it recurs with capturable error
text, that is the moment to act.

## Method note

Nineteen defects were found and fixed in this session. Not one was findable by
reading godo's code or running its own tests -- every one surfaced from executing
the same call against both systems and comparing. Several had survived a fully
green suite for the same structural reason: the tests asserted on domain/AST
*shape* rather than on generated SQL or observed behaviour. Two were latent
production failures rather than compatibility gaps (driver parameter ceilings),
invisible at this database's 131-partner scale.

The standing rule that follows: assert on generated SQL or observed behaviour,
never on an intermediate representation.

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
