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

- [ ] SEC-004: Multi-company isolation has browser coverage but its criterion's Odoo differential comparison is still open. Add a differential suite in backend/internal/compatdiff that sets up the same two-company fixture on the pinned reference (godo_ref) and godo -- two companies, a user allowed only one, a company-scoped record in each -- and compares, as that user, search_read results, a read of the other company's record (the reference raises AccessError; compare the error class), and a create with the other company's company_id. Record each scenario as equivalent or divergent in the SEC-004 MATRIX row; fix a divergence only if it is small and well understood, otherwise record it. Facts from run 29 (stopped by an API credit error, no diff) and a manual probe: as the restricted user, godo's search_read already returns only the own-company partner (equivalent); a read of the other company's partner returns an empty list in godo where the reference raises odoo.exceptions.AccessError; a create with the other company's company_id is refused in godo but as the generic -32000 envelope ("access denied: company N is not allowed for user", raised in create.go/write.go/relation_company.go) where the reference raises AccessError -- operations.ClassifiedError with Class OdooAccessError (606f21d) reports that class over JSON-RPC. godo has no res.users.company_ids field: set memberships as admin with PUT /api/v1/user-memberships/user/:id {"company_ids":[...]}; godo has no base.group_user, so give the fixture user a group with an ir.model.access row on res.partner (res.groups create + ir.model.access create over JSON-RPC as admin); groups_id over JSON-RPC needs the declared-junction fix (res_groups_users_rel). Compare names, not company_id values: godo's read returns many2one as a bare id where the reference returns [id, name].
- [ ] VIEW-001: sale.order validity_date and sale.order.line discount are stored scalars in godo, while the reference computes validity_date from the company's quotation validity days and discount from pricelist rules. Read the reference's _compute_validity_date (odoo/addons/sale/models/sale_order.py) and _compute_discount (sale_order_line.py), implement validity_date's default/compute as far as godo has the inputs (company quotation_validity_days, or record the missing field), leave discount a plain editable field if godo has no pricelist, and record what is and is not replicated in the VIEW-001 MATRIX row with a differential check for validity_date.
- [ ] ORM-010: No JSON-RPC or REST call runs in a transaction, so a call that fails part-way leaves what it already wrote (a create whose many2many link fails keeps the parent row; a write over several ids stops half-done), where each Odoo RPC call is one transaction. db.Pool.WithTx (8e725b1) gives a pool view bound to a transaction and is already used by the workflow engine. Wrap each execute_kw call in internal/api/jsonrpc (and the REST model handlers) in one transaction through a tx-bound pool, rolling back on error; check the security service and recompute manager, which hold their own pool references, see the transaction's rows; add DB-backed tests that a failing create and a failing multi-id write leave nothing behind.
- [ ] ORM-005: many2many fields without a declared junction still infer <model>_<relation>_<field>_rel and try several column layouts (internal/orm/operations/many2many.go, read.go). Declared junctions (SetRelationTable) cover res.users.groups_id, crm.lead.tag_ids, crm.team.member_ids, ir.actions.report.groups_id, project.task.depend_on_ids and ir.workflow.transition.group_ids. Audit the rest -- coop.meeting.attendee_ids and coop.election.candidate_ids have no table at all, ir.ui.menu.groups_id is an int array column -- declare or create their tables, then remove the inference so an undeclared many2many is a registration error rather than a guess.
- [ ] APP-CRM-001: No lead-to-opportunity-to-quotation scenario exists. crm.lead has type lead/opportunity (backend/modules/crm/models/crm_lead_model.go). Implement the smallest slice of the reference's conversion: convert a lead to an opportunity (the reference's crm.lead.convert_opportunity or the crm.lead2opportunity.partner wizard's core effect -- type becomes opportunity, a partner is linked or created) and create a quotation (sale.order) from an opportunity carrying its partner. Compare the resulting records against the reference for the same fixture with a differential test, and record the covered and uncovered parts of the scenario in the APP-CRM-001 MATRIX row.

## Done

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
