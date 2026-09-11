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

- [ ] RPC-001: godo's JSON-RPC returns NUMERIC columns as strings where the reference returns numbers. Reading sale.order.line price_subtotal/price_total and sale.order amount_* over execute_kw read gives "18.00" and "0" from godo but 18.0 and 0.0 from the pinned reference (godo_ref_apps), so an Odoo client doing arithmetic on them breaks. The values come from Postgres NUMERIC columns (pgtype.Numeric) and are serialized as strings somewhere between operations.Read and the JSON-RPC response. Make float/monetary fields serialize as JSON numbers over JSON-RPC (check the REST path too and keep it consistent), and add a differential scenario in backend/internal/compatdiff that reads a monetary field from both systems and compares the JSON type, not only the value.
- [ ] APP-SALE-001: godo requires sale_order_line.name (NOT NULL) and rejects a line created without one; the reference fills name from the product (the product display name, plus description_sale when set). Creating a line with only order_id/product_id/qty/price_unit therefore succeeds on the reference and fails on godo with SQLSTATE 23502. Default name from the product on create when it is not supplied, and add a differential check that creates a line without a name on both systems.
- [ ] ACT-002: List search/filter/page state is restored on browser Back only for the Partners page (frontend/src/hooks/useListStatePersistence.ts, wired in frontend/src/pages/Partners.tsx). Wire the same hook into the generic list view (frontend/src/pages/ModelView.tsx) so every model list restores its state, keyed by route. Add vitest coverage for ModelView restoring state. Browser specs are run during review.
- [ ] WEB-002: The form UI never dispatches onchange: backend onchange works and matches the reference (JSON-RPC onchange, ecef2a8), but FormView does not call it when a field changes. frontend/e2e/relational-widgets.spec.ts pins this with test.fail() on the KNOWN GAP test. Call onchange from FormView when a field with dependants changes, send the fields_spec for the fields on the form, and apply the returned value map. Add vitest coverage with a mocked API. Leave the test.fail() marker for the reviewer to remove after running the browser spec.

- [ ] VIEW-001: ModelView shows the wrong column headers while the list view definition is loading. frontend/src/pages/ModelView.tsx derives fallback columns from the first record's keys whenever viewFields is empty (alphabetical, e.g. "Order Id", "Product Uom Qty"), and replaces them with the arch columns when GET /api/v1/views/<model>/list returns. When records arrive first -- common under load -- the user sees the record-key headers until the arch lands, and permanently if the view request fails. relational-widgets.spec.ts:284 caught this mid-state on firefox under load (passed 3/3 alone). Only fall back to record keys once the view request has settled with no arch; while it is pending, render no derived columns. Add vitest coverage for the records-before-arch ordering. Browser specs are run during review.

- [ ] ORM-007: godo's res.partner display_name compute (backend/internal/models/computed_fields.go) returns "[No Name]" for a partner with an empty name; the pinned reference returns an empty string (seen via name_create("   "), which creates a partner named "" on both systems: display_name is "" on the reference and "[No Name]" on godo). The product.product compute does the same. Check the reference's _compute_display_name for res.partner and product.product, match it, update the unit tests in computed_fields_test.go that assert "[No Name]" against the reference's value, and check the frontend does not depend on the placeholder to render nameless records.

## Done

- [x] ORM-007: res.partner name_create parses "Name <email>"; nine inputs match the reference (bd9c411)
- [x] APP-SALE-001: sale line amounts honour discount; invented 10% order tax removed (e9071e2)
- [x] ORM-003: like/ilike semantics match Odoo; domain suite differential, 29 scenarios (e8d032f)
- [x] ORM-004: MissingError over JSON-RPC and exists(); missing-record semantics differential (72a6422)
- [x] VIEW-001: nested x2many fields resolve against the relation's model (1c10529)
- [x] ORM-007: onchange envelope and fields_spec match Odoo 18 (ecef2a8)
- [x] ORM-007: name_create over JSON-RPC (739b480)
- [x] VIEW-001: register arch-declared sale fields missing from the registry (798a6e7)
- [x] ACT-002: restore the Partners list state on browser Back (54eec3a)
