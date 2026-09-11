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

- [ ] VIEW-001: ModelView shows the wrong column headers while the list view definition is loading. frontend/src/pages/ModelView.tsx derives fallback columns from the first record's keys whenever viewFields is empty (alphabetical, e.g. "Order Id", "Product Uom Qty"), and replaces them with the arch columns when GET /api/v1/views/<model>/list returns. When records arrive first -- common under load -- the user sees the record-key headers until the arch lands, and permanently if the view request fails. relational-widgets.spec.ts:284 caught this mid-state on firefox under load (passed 3/3 alone); it has since failed three consecutive verification gates (relational-widgets:284 twice, view-arch:129 on sale.order), so it is now the main source of gate noise. Only fall back to record keys once the view request has settled with no arch; while it is pending, render no derived columns. Add vitest coverage for the records-before-arch ordering. Browser specs are run during review.
- [ ] APP-SALE-001: godo requires sale_order_line.name (NOT NULL) and rejects a line created without one; the reference fills name from the product (the product display name, plus description_sale when set). Creating a line with only order_id/product_id/qty/price_unit therefore succeeds on the reference and fails on godo with SQLSTATE 23502. Default name from the product on create when it is not supplied, and add a differential check that creates a line without a name on both systems.
- [ ] ACT-002: List search/filter/page state is restored on browser Back only for the Partners page (frontend/src/hooks/useListStatePersistence.ts, wired in frontend/src/pages/Partners.tsx). Wire the same hook into the generic list view (frontend/src/pages/ModelView.tsx) so every model list restores its state, keyed by route. Add vitest coverage for ModelView restoring state. Browser specs are run during review.
- [ ] WEB-002: The form UI never dispatches onchange: backend onchange works and matches the reference (JSON-RPC onchange, ecef2a8), but FormView does not call it when a field changes. frontend/e2e/relational-widgets.spec.ts pins this with test.fail() on the KNOWN GAP test. Call onchange from FormView when a field with dependants changes, send the fields_spec for the fields on the form, and apply the returned value map. Add vitest coverage with a mocked API. Leave the test.fail() marker for the reviewer to remove after running the browser spec.


- [ ] ORM-007: godo's res.partner display_name compute (backend/internal/models/computed_fields.go) returns "[No Name]" for a partner with an empty name; the pinned reference returns an empty string (seen via name_create("   "), which creates a partner named "" on both systems: display_name is "" on the reference and "[No Name]" on godo). The product.product compute does the same. Check the reference's _compute_display_name for res.partner and product.product, match it, update the unit tests in computed_fields_test.go that assert "[No Name]" against the reference's value, and check the frontend does not depend on the placeholder to render nameless records.
- [ ] RPC-001: read_group returns a different shape from the reference. godo answers sale.order read_group([], ['amount_total:sum'], []) with [{"sum_amount_total": 0}]; the pinned reference (godo_ref_apps) answers [{"__count": 2, "amount_total": 360.0, "__domain": []}] -- the aggregate is keyed by the field name, and __count and __domain are present. Find godo's read_group (JSON-RPC model service and operations), match the reference envelope for aggregates, groupby keys and __count/__domain, and add a differential scenario in backend/internal/compatdiff with and without a groupby.
- [ ] APP-SALE-001: a new product.product's list_price defaults to 0 in godo and 1.0 in the pinned reference (create with only a name, then read list_price). Check the reference's default for list_price and standard_price and match it.

## Done

- [x] RPC-001: NUMERIC columns serialize as JSON numbers; differential JSON-type check (6adae83)
- [x] ORM-007: res.partner name_create parses "Name <email>"; nine inputs match the reference (bd9c411)
- [x] APP-SALE-001: sale line amounts honour discount; invented 10% order tax removed (e9071e2)
- [x] ORM-003: like/ilike semantics match Odoo; domain suite differential, 29 scenarios (e8d032f)
- [x] ORM-004: MissingError over JSON-RPC and exists(); missing-record semantics differential (72a6422)
- [x] VIEW-001: nested x2many fields resolve against the relation's model (1c10529)
- [x] ORM-007: onchange envelope and fields_spec match Odoo 18 (ecef2a8)
- [x] ORM-007: name_create over JSON-RPC (739b480)
- [x] VIEW-001: register arch-declared sale fields missing from the registry (798a6e7)
- [x] ACT-002: restore the Partners list state on browser Back (54eec3a)
