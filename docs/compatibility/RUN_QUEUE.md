# OpenHands run queue

Pre-selected tasks for `scripts/oh-pipeline.sh launch`, which gives the first
unclaimed `- [ ]` item to the next OpenHands run. Choosing the task up front
saves each run the several minutes it otherwise spends surveying the plan and
ledger, and keeps runs on the work that matters rather than the nearest tidy-up.

Each item is one line: `- [ ] CAPABILITY-ID: brief`, where the brief carries the
facts a run needs so it does not rediscover them. Mark an item `- [x]` with the
commit that closed it once the work is verified and pushed. To retry a claimed
item, pass its ID explicitly: `scripts/oh-pipeline.sh launch ORM-004`.

Order is by value. Differential suites come first: nothing in MATRIX.md is yet
Differentially verified, and turning Locally verified capabilities into proven
ones needs no new product code.

## Queue

- [ ] ORM-004: Add differential scenarios for the record API to backend/internal/compatdiff/lifecycle_differential_test.go, run against the pinned reference and godo with the same fixtures. Cover: write on a missing id, unlink on a missing id, unlink of a mixed [existing, missing] batch (the reference raises MissingError naming only the missing id and deletes nothing), read on a missing id, and exists() if godo exposes it. godo gained MissingError-equivalent behaviour in e3ccdd3 (REST returns 404 NOT_FOUND); check what godo JSON-RPC returns for the same calls and make it match the reference error class. Record which scenarios match and which diverge in the ORM-004 MATRIX row.
- [ ] ORM-003: Make the domain differential suite robust and extend it. The not-equal and less-than scenarios in backend/internal/compatdiff/differential_test.go are unscoped and fetch with limit 500, so when the shared database holds more than about 500 partners sorting ahead of the ZQ7Diff- fixtures, godo returns an empty window and the test reports a false divergence (this happened; see CURRENT_STATUS.md). Scope those scenarios to the fixture prefix without weakening what they assert. Then add scenarios for =like, =ilike, not ilike, in with an empty list, not in with an empty list, =? with False, and negation with !, each checked against the reference.
- [ ] APP-SALE-001: sale.order.line amounts are wrong. godo computes price_subtotal as product_uom_qty * price_unit (backend/modules/sales/logic.go computeOrderLineSubtotal) and ignores discount; the reference computes the untaxed subtotal as qty * price_unit * (1 - discount/100). price_total and price_tax exist as columns (backend/modules/sales/migrations/000001_create_sales_tables.up.sql) but nothing computes them; price_total is registered readonly in backend/modules/sales/models.go. Make price_subtotal honour discount and compute price_total (and price_tax if godo has line taxes; if it has none, price_tax is 0 and price_total equals price_subtotal -- record the absent tax model as a gap, do not invent one). Check the order-level amount_untaxed/amount_total that sum the lines. Verify against the reference with a line that has a discount.
- [ ] ORM-007: The reference res.partner overrides name_create to parse "Name <email@example.com>" with tools.parse_contact_from_email (odoo/odoo/addons/base/models/res_partner.py) and sets both name and email; godo name_create (backend/internal/api/jsonrpc/model_service.go) writes only the name field. Implement the res.partner override and add a differential subtest next to the existing name_create one in lifecycle_differential_test.go. Delete any records the test creates on both systems.
- [ ] ACT-002: List search/filter/page state is restored on browser Back only for the Partners page (frontend/src/hooks/useListStatePersistence.ts, wired in frontend/src/pages/Partners.tsx). Wire the same hook into the generic list view (frontend/src/pages/ModelView.tsx) so every model list restores its state, keyed by route. Add vitest coverage for ModelView restoring state. Browser specs are run during review.
- [ ] WEB-002: The form UI never dispatches onchange: backend onchange works and matches the reference (JSON-RPC onchange, ecef2a8), but FormView does not call it when a field changes. frontend/e2e/relational-widgets.spec.ts pins this with test.fail() on the KNOWN GAP test. Call onchange from FormView when a field with dependants changes, send the fields_spec for the fields on the form, and apply the returned value map. Add vitest coverage with a mocked API. Leave the test.fail() marker for the reviewer to remove after running the browser spec.

## Done

- [x] VIEW-001: nested x2many fields resolve against the relation's model (1c10529)
- [x] ORM-007: onchange envelope and fields_spec match Odoo 18 (ecef2a8)
- [x] ORM-007: name_create over JSON-RPC (739b480)
- [x] VIEW-001: register arch-declared sale fields missing from the registry (798a6e7)
- [x] ACT-002: restore the Partners list state on browser Back (54eec3a)
