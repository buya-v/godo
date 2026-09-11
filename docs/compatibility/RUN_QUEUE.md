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

- [ ] E2E-001: multi-company.spec.ts:222 ("(d) an out-of-membership company_id falls back to the default") failed once under parallel load with companies.spec.ts: the restricted user's list showed a company-B partner and the switcher showed an unrelated company (CURRENT_STATUS.md, "OPEN: multi-company.spec (d)"). Reproduce by running the two specs together at --workers=2 several times; log which company_id the partners list request carries; find why the list can use a company other than the default when the requested one is rejected (frontend company switcher state versus the middleware fallback in internal/api/middleware/security.go); fix the race, and make the spec assert the switcher shows the default company before counting rows. Do not add retries.
- [ ] APP-PROJ-001: No project/task lifecycle scenario is compared with the reference (godo_ref_apps has project and sale_project installed; godo has backend/modules/project). Write the differential first (internal/compatdiff/project_lifecycle_differential_test.go, GODO_URL default :8081): on both systems create a project, create a task in it, move the task through two stages (project.task.type, created per project if needed), assign a user, set a deadline, mark it done/closed the way each system models it, and delete the task. Compare state/stage names, the assigned user, the deadline wire form and whether deleting is allowed at each step. Record each step as equivalent or divergent in the APP-PROJ-001 MATRIX row; fix only small, well-understood divergences. Prefix every reference record with ZQ7 and delete them before finishing.
- [ ] APP-STOCK-001: No inventory operation is compared with the reference (godo_ref_apps has stock installed; godo has backend/modules/inventory). Write the differential first (internal/compatdiff/stock_receipt_differential_test.go, GODO_URL default :8081): on both systems create a storable product, create an incoming receipt (stock.picking of the receipt type) for 5 units, confirm it, validate it, and compare the picking states in order (draft -> assigned/ready -> done), the product's on-hand quantity afterwards, and whether a done picking can be deleted. Record each step as equivalent or divergent in the APP-STOCK-001 MATRIX row; fix only small, well-understood divergences. Clean up the reference carefully: done moves cannot be deleted, so archive the product and leave done pickings, prefixed ZQ7 and listed in the MATRIX evidence.
- [ ] RPC-001: A many2one whose target belongs to another company reads as [id, ""] over JSON-RPC, because wire_values.go resolves labels with Read, which applies the environment's company scope even as superuser; the reference labels it with the target's display_name (Many2one.convert_to_read reads value.sudo()). Resolve the labels without the company scope -- a context flag the read-scope code honours, or a plain SELECT of the relation's name columns for the label only -- and add a differential: a partner in company A whose parent is a company-B partner, read as a user of A on both systems, comparing the parent label.
- [ ] ORM-002: An empty text value reads as "" in godo where the reference reads False (sale.order note, checked live), because godo stores "" rather than NULL. Find where empty strings are written for char/text/html fields (create defaults, the REST form, column defaults), decide per the reference -- Odoo stores NULL for an empty char/text and reads False -- whether to normalise "" to NULL on write for these field types, and check the React client still handles an empty field. Differential: create a record with an empty text field on both systems and compare the read.

## Done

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
