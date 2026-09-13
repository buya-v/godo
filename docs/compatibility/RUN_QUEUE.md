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

- [x] ORM-002 (9d929ba): An empty text value reads as "" in godo where the reference reads False (sale.order note, checked live), because godo stores "" rather than NULL. Find where empty strings are written for char/text/html fields (create defaults, the REST form, column defaults), decide per the reference -- Odoo stores NULL for an empty char/text and reads False -- whether to normalise "" to NULL on write for these field types, and check the React client still handles an empty field. Differential: create a record with an empty text field on both systems and compare the read.
- [x] RPC-001 (0d57bd0): Writing False to clear a char field over JSON-RPC fails in godo (`unable to encode false into text format for varchar`, recorded in the RPC-001 row) while the reference clears it. Check the reference live: write {"email": False} and {"street": False} on a res.partner and read back (False). In godo, normalise a False/None value for char/text/html/selection/date/datetime/many2one fields to SQL NULL on create/write -- in the JSON-RPC layer next to normalizeWireWriteValues (internal/api/jsonrpc) or in the ORM if REST needs it too (check whether the React client sends null or false). Add a differential that clears a char, a date and a many2one with False on both systems and compares the reads.
- [x] ACT-002 (3d0ccaf): Action records read over JSON-RPC answer domain null and context null in godo, where the reference answers domain False and context "{}" (recorded as STILL OPEN in the ACT-002 row). Probe the reference: read an ir.actions.act_window with fields [domain, context, res_model, view_mode, target] and compare with godo's read of the same kind of action. Make godo answer the reference's defaults for those fields over JSON-RPC (empty domain -> False, empty context -> "{}"), keeping REST and the React action loader working (check frontend/src for how it parses action domain/context). Add a differential comparing a window action read on both systems.
- [x] APP-STOCK-001 (fd20107): Only the incoming receipt is compared with the reference (d258e40). Extend the stock differential with the outgoing slice: after a receipt of 5 units, create a delivery (stock.picking of the outgoing type) for 3, confirm, check availability/reservation (action_assign), validate, and compare picking/move states and the on-hand quantity (2 on both) and what the reference does when delivering more than is on hand. godo's inventory_methods.go has no reservation engine yet; implement the smallest reservation that makes the 3-of-5 delivery match (reserved_quantity on the quant) or record the divergence. GODO_URL default :8081; ZQ7 records; done pickings cannot be deleted, so list them in the evidence.
- [x] ORM-005 (fa35a2e): Writing an array-stored many2many (ir.ui.menu groups_id, an INTEGER[] column declared SetArrayStored) is recorded as open in the ORM-005 row. Check what godo does today for create/write with (6,0,ids), (4,id), (3,id) and (5,) on ir.ui.menu groups_id, and make those commands update the array column; read already returns it. Compare with the reference's ir.ui.menu groups_id behaviour on the same commands, and add a DB-backed test for each command.
- [x] APP-STOCK-001 (0112556): No stock.picking action_cancel exists in godo (recorded in the APP-STOCK-001 row). Implement action_cancel for a transfer as the reference does: check live on godo_ref_apps what cancelling a draft, a confirmed, a partly reserved and a done transfer does (state of picking and moves, reserved_quantity released, the error class for a done transfer), then match it. Differential: extend stock_delivery_differential_test.go or add a sibling that cancels a reserved delivery on both systems and compares states and reserved_quantity.
- [x] APP-STOCK-001 (a484d45): Validating an outgoing transfer with nothing reserved is untested (godo currently returns true and leaves it unchanged). Check live on godo_ref_apps what button_validate does for a delivery of a product with no stock (error class and message, or a wizard action), then match it and pin it in the delivery differential.
- [x] APP-STOCK-001 (1303b0a): The acceptance criterion requires a concurrency scenario. availableQuantity now reads the quant FOR UPDATE (review of run 49), but nothing exercises it. Add an integration test that runs two action_assign calls for deliveries of the same product concurrently, each in its own transaction, against a quant that can cover only one of them, and asserts reserved_quantity never exceeds the on-hand quantity.
- [x] APP-SALE-001 (0bd89fa): The acceptance scenario is quotation to order to delivery. Check live on godo_ref_apps whether confirming a sale.order for a storable product creates an outgoing stock.picking (sale_stock) and what its moves, locations and origin are, then compare with godo and implement the smallest slice that creates the delivery on action_confirm. Differential: confirm an order on both systems and compare the resulting delivery.
- [x] APP-STOCK-001 (609ef6b): Returns are open in the APP-STOCK-001 row and required by its acceptance criterion (receipt/reserve/deliver/return). Check live on godo_ref_apps how a done delivery is returned (the stock.return.picking wizard: create it for the picking, its product_return_moves and quantities, then create_returns / action_create_returns): which picking it creates, its type, locations, origin and move states, and what validating the return does to on-hand. Implement the smallest slice in godo that returns a done delivery back to stock, and add a differential that delivers, returns and validates on both systems and compares states and on-hand.
- [x] APP-STOCK-001 (26cc4f0): Validating a partly reserved delivery returns true in godo where the reference returns the stock.backorder.confirmation wizard action (recorded divergence in the APP-STOCK-001 row). Check live what the wizard offers (process with a backorder, or without) and what each choice does to the original transfer, the backorder transfer and on-hand, then implement the smallest slice: button_validate returns the wizard action and the backorder choice creates the backorder. Pin it in the delivery differential.
- [x] APP-STOCK-001 (e721ee5): Validating a draft outgoing delivery still returns true in godo and leaves it unchanged (a484d45 commit note). Check live what button_validate does on a draft delivery with and without stock on hand (whether it confirms first, reserves, raises the no-quantities UserError, or completes), then match it and pin it in the delivery differential.
- [x] ORM-005 (8236889): Deleting a res.groups record does not remove its id from ir.ui.menu.groups_id, which godo keeps in an INTEGER[] column with no foreign key (fa35a2e commit note); the reference junction row cascades on delete. Check live on godo_ref that deleting a group drops it from a menu groups_id read, then make godo remove the id from every menu array when a group is unlinked, with an integration test and a differential case.
- [x] VIEW-001 (707cc2d): The acceptance criterion is differential arch fixtures against the pinned reference. Pick res.partner: fetch the list and form arch from the reference with get_views (the Odoo 18 API; fields_view_get is gone there, see REF-001) and from godo through its view endpoint, and compare the field names each view shows. Record which fields differ and fix the ones that are godo gaps rather than generation renames (REF-001 lists those). Add a differential test that pins the comparison.
- [x] APP-STOCK-001 (fb23bd6): product.product has no is_storable field in godo, recorded as a divergence in every stock differential (the reference answers is_storable=true for a storable product). Check live on godo_ref_apps where is_storable lives (product.template, related on product.product), its default and how it interacts with type, then add it in godo with a module migration and manifest bump, and turn the divergence log in the stock differentials into an equality check.
- [x] APP-STOCK-001 (7f868ad): godo names transfers <sequence_code>/NNNNN from the picking id (a sale delivery reads OUT/00171) and a return <delivery>-RET, where the reference numbers every transfer from its operation type sequence (WH/OUT/00021, WH/IN/...); recorded divergences in the APP-SALE-001 and APP-STOCK-001 rows. Check live how the reference names a transfer on create (the ir.sequence of the picking type, prefix and padding, per warehouse), then make godo draw transfer names from the operation type sequence the same way for create, sale deliveries and returns, and pin the name form in the stock differentials.
- [x] APP-STOCK-001 (33303a8): stock.return.picking action_create_returns returns the new transfer id in godo where the reference returns an ir.actions.act_window for it (recorded divergence, 609ef6b). Check live the exact action the reference returns (name, type, res_model, res_id, view_mode, context), return the same mapping from godo, and compare it in TestStockReturnDifferential.
- [x] APP-SALE-001 (612ce49): godo stock.move has no sale_line_id, so a sale delivery move does not link back to its order line (recorded divergence, 0bd89fa). Check live on godo_ref_apps the sale_line_id of a confirmed order delivery move and what reads through it (the order line qty_delivered after the delivery is validated), then add the link in godo and set it when the order launches its delivery; extend TestSaleDeliveryDifferential.
- [ ] APP-SALE-001: sale.order.line.qty_delivered is not computed in godo, although delivery moves now carry sale_line_id (recorded sub-gap of the sale_line_id slice). Check live on godo_ref_apps how qty_delivered moves as the order delivery is validated in full, validated partly through the backorder wizard, and returned, then compute it in godo from the done moves linked through sale_line_id (outgoing adds, a return subtracts) and extend TestSaleDeliveryDifferential to validate the delivery and compare qty_delivered on both systems.
- [ ] APP-STOCK-001: The backorder wizard's No Backorder choice (stock.backorder.confirmation.process_cancel_backorder) is not modelled in godo (recorded divergence, 26cc4f0). Check live what it does to the original transfer, its moves' demand and on-hand, and whether any backorder is created, then register it in godo and pin it in the delivery differential next to the process step.
- [ ] TECH-005: The TECH-005 acceptance criterion includes transactional rollback of a transition whose effect fails. Find godo's configured workflow transitions and their effects (the workflow engine the TECH-005 row describes), make an effect fail on purpose in a test (for example a write the effect performs that violates a constraint), and assert that the transition's state change and every earlier effect of the same transition are rolled back, leaving the record exactly as before. Fix godo if the transition commits partially. Integration test on the shared test database; no reference comparison is possible because the reference has no equivalent engine, so record it as godo-only evidence.
- [ ] APP-PROJ-001: The APP-PROJ-001 acceptance scenario includes access. Check live on godo_ref_apps what a non-manager internal user (a project user, not a project manager) can read, create and write for project.project and project.task in a project they belong to, one with privacy_visibility employees, and one with followers-only visibility, then compare godo with the same user and projects and close the smallest gap. Differential test with a ZQ7 user and ZQ7 projects on both systems, cleaned up afterwards.
- [x] RPC-001 (fa3efd2): Writing False to an integer, float or monetary field over JSON-RPC is not covered by normalizeEmptyWriteValues (0d57bd0 commit note). Check live what the reference stores and reads back for such a write (Odoo converts False to 0 for numeric fields), check what godo does today, and match it; extend TestNormalizeEmptyWriteValuesClearsReferenceTypes and add a differential case.
- [x] ORM-002 (a4c70b2): BulkUpdateDialog can still send "" when a user types in a selected text field and then clears it (9d929ba commit note). Make it submit null for an empty text-like field the way FormView buildSubmitValues does, with a vitest case.

## Done

- [x] RPC-001: cross-company many2one labels resolve like the reference sudo() read (f45954a)
- [x] APP-STOCK-001: receipt confirm/validate/on-hand differential; quants only at internal locations (ad6cc88)
- [x] APP-PROJ-001: task lifecycle differential; state default and datetime deadline match the reference (8b4e7e9)
- [x] E2E-001: multi-company race fixed -- middleware fails closed on a failed identity lookup; switcher shows the effective company (72799cb)
- [x] SEC-004: JSON-RPC context.allowed_company_ids scopes reads to the named companies (membership-checked); no-context default pinned as divergence (5199bd0)
- [x] WEB-002: onchange first_call defaults, empty values as False, subfield-spec objects; default_get uses model defaults (d829a6b)
- [x] APP-CRM-001: quotation carries origin and opportunity_id from the lead (6e60975)
- [x] WEB-002: onchange many2one stays a bare id with a plain spec, as in the reference; no pairing (finding recorded, follow-up queued) (0208650)
- [x] APP-SALE-001: quotation lifecycle differential; confirm resets date_order; confirmed orders cannot be unlinked (4609885)
- [x] SEC-003: user copy carries no credential (explicit copy=False) and renames login/name like the reference (8faabc4)
- [x] ORM-010: REST import all-or-nothing like load(); favorites/filters transactional (af703c0)
- [x] RPC-001: many2one as [id, display_name], empty values as False/0/[] over JSON-RPC (0735a1b)
- [x] APP-CRM-001: convert_opportunity + action_new_quotation; context defaults on create; 7-step differential (0e0cfa3)
- [x] RPC-001: UTC stamps for audit log, cron, filters; domain now() in UTC (5fdb44b)
- [x] ORM-010: REST create/write/unlink/call_kw/workflow in one transaction; JSON-RPC runs registered constraints; constraints match the reference (d68d291)
- [x] RPC-001: dates/datetimes over JSON-RPC in the reference wire form; default_get evaluates defaults; ORM stamps UTC (a50cd17)
- [x] ORM-005: junction inference removed; every many2many declares its table or array storage; empty x2many reads as [] (4850ecb)
- [x] ORM-010: each JSON-RPC call is one transaction; env pool, savepoint nesting, after-commit cache effects (ab1a01f)
- [x] VIEW-001: validity_date computed from company quotation_validity_days; explicit value kept; discount stays a scalar (ee6bd25)
- [x] SEC-004: two-company differential vs the reference; shared records, AccessError on read/create/write/unlink, id kept (c1f12cb)
- [x] TECH-005: a transition whose effect fails rolls back state, effect and history (criterion still open) (8e725b1)
- [x] E2E-001: view-arch search test scoped to its own orders (4b9b3cc)
- [x] ORM-010: pending recomputes are per request (f1b78c6)
- [x] ORM-007: partner display_name prefixes resolved in one query per read (40d33f3)
- [x] MOD-003: upgrade applies unrecorded migrations; a no-op reports "already up to date" (b654d7d)
- [x] TECH-004: PDF reports render non-ASCII text with an embedded DejaVu Sans (no CJK) (c93a168)
- [x] APP-SALE-001: description_sale on products and in the sale line name (d869426)
- [x] VIEW-001: sale.order.line order_id labelled "Order Reference"; all nine list columns match (621b419)
- [x] ORM-003: like operators cast non-text columns to text; no more 42883 (2572503)
- [x] ORM-007: a child contact's display_name carries its company prefix; five cases match the reference (cd689ef)
- [x] WEB-002: onchange on commit with stale answers dropped; a server value landing is proven in a browser (43a4a19)
- [x] APP-SALE-001: a new product's list_price defaults to 1.0 like the reference (09a3fff)
- [x] RPC-001: read_group matches the reference shape incl. many2one keys; GroupedListView renders it (ebeeec4)
- [x] ORM-007: no "[No Name]" placeholder in partner/product display_name (2fb5b08)
- [x] WEB-002: the form UI dispatches onchange; the pinned KNOWN GAP test flipped and was removed (d356496)
- [x] ACT-002: every model list restores its search and page on browser Back (fa9a680)
- [x] VIEW-001: ModelView waits for the list arch before deriving headers (8a5b504)
- [x] APP-SALE-001: sale line name defaults from the product on create; matches the reference (a8e6293)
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
