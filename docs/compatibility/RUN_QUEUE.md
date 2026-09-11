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

- [ ] APP-SALE-001: No quotation -> order -> cancel/confirm lifecycle scenario is compared with the reference. On both systems create a quotation with two lines, call action_confirm, and compare state, the order name sequence form, amount_total and date_order handling; then action_cancel and, on a draft, unlink rules (the reference refuses to unlink a confirmed order). Record each step as equivalent or divergent in the APP-SALE-001 MATRIX row; fix a divergence only if it is small and well understood. Facts from run 39 (stopped at 27 minutes with no diff after probing): the reference names orders "S00001" (sequence prefix S, five digits) where godo names them "SO00229"; the reference's action_confirm sets date_order to the confirmation time (_prepare_confirmation_values), godo's action_confirm (internal/models/methods.go) only writes state; an explicit date_order on create is kept by both before confirmation. In godo_ref_apps confirming an order whose products are storable creates stock pickings and moves that must be cancelled and removed before the products can be deleted -- create the test products as consumables that are not storable (type "consu", is_storable false) so confirm creates no picking. Do not spend the run re-probing these: write the differential first (new file internal/compatdiff/sale_lifecycle_differential_test.go, modelled on sale_differential_test.go), then fix the divergences it shows.
- [ ] WEB-002: onchange results over JSON-RPC still return many2one values as bare ids and empty values as null, while read/search_read now answer [id, display_name] and False (wire_values.go, 0735a1b). The reference's onchange "value" uses the same wire form as read. Apply formatRelationalFields (and the date formatting already applied there) to the onchange envelope's values in internal/api/jsonrpc/model_service.go, and extend the lifecycle differential's onchange scenario (TestDifferentialLifecycle) with a many2one field -- for example sale.order.line product_id onchange carrying the product -- compared on both systems. The React client uses REST onchange; keep REST unchanged.
- [ ] APP-CRM-001: A quotation created from crm.lead.action_new_quotation does not record where it came from: the reference's context carries default_opportunity_id and default_origin (the lead name), and sale.order has opportunity_id (many2one crm.lead) and origin (char) fields that godo lacks. Add both fields to sale.order in the sales module (a sales migration adding the columns, opportunity_id nullable with ON DELETE SET NULL; since sales does not depend on crm, check how the reference sale_crm module adds opportunity_id and put the field where the dependency allows), return default_origin and default_opportunity_id from action_new_quotation, and extend TestDifferentialLeadToQuotation to compare the quotation's origin and opportunity.
- [ ] SEC-004: godo scopes every read to one environment company, while the reference scopes to all allowed_company_ids in the call context (default: all of the user's companies). Recorded as "not compared" in the SEC-004 row. Probe the reference with a user allowed companies A and B: search_read as that user with no context, with context allowed_company_ids [A], and [A, B]; compare with godo, where the company comes from the company_id query parameter or the user's default. Record each case as equivalent or divergent; implement allowed_company_ids from the JSON-RPC context (company.AddCompanyDomain with an "in" over the allowed set, membership-checked) only if small and well understood, keeping REST's company_id parameter working for the React client.
- [ ] E2E-001: multi-company.spec.ts:222 ("(d) an out-of-membership company_id falls back to the default") failed once under parallel load with companies.spec.ts: the restricted user's list showed a company-B partner and the switcher showed an unrelated company (CURRENT_STATUS.md, "OPEN: multi-company.spec (d)"). Reproduce by running the two specs together at --workers=2 several times; log which company_id the partners list request carries; find why the list can use a company other than the default when the requested one is rejected (frontend company switcher state versus the middleware fallback in internal/api/middleware/security.go); fix the race, and make the spec assert the switcher shows the default company before counting rows. Do not add retries.

## Done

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
