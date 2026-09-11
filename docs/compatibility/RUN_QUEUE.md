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

- [ ] RPC-001: Timestamp columns hold naive UTC in the reference, and the ORM now stamps create_date/write_date with time.Now().UTC() (see the RPC-001 row). About 33 other time.Now() values outside the ORM are written to timestamp-without-time-zone columns in local wall-clock time -- on a +08:00 host eight hours ahead of UTC. Find them with `grep -rn "time.Now()" --include=*.go backend/internal backend/modules | grep -v _test`, and for each one that reaches a timestamp column (security audit log, cron nextcall/lastcall, attachments, mail, sequences, workflow history, report generation) use time.Now().UTC(); leave durations, timeouts and log fields alone. Add a DB-backed test for the cron scheduler and the audit log that the stored stamp is within a minute of UTC now.
- [ ] ORM-010: The REST model handlers (internal/api/rest router.go: create, write, unlink, call_kw, and the workflow transition route) do not run in a transaction, so a REST call that fails part-way keeps what it wrote. JSON-RPC calls already do (ab1a01f): copy that pattern -- begin a transaction, pass tx.Pool() to the operations, NewRecomputeManager and NewValidator, put it in the environment with env.WithDB, wrap the context with operations.WithAfterCommit and run the collected effects after Commit, roll back on error or panic. Add DB-backed handler tests that a failing REST create and a failing multi-id write leave nothing, and run the browser specs, since the React client uses these routes.
- [ ] APP-CRM-001: No lead-to-opportunity-to-quotation scenario exists. crm.lead has type lead/opportunity (backend/modules/crm/models/crm_lead_model.go). Implement the smallest slice of the reference's conversion: convert a lead to an opportunity (the reference's crm.lead.convert_opportunity or the crm.lead2opportunity.partner wizard's core effect -- type becomes opportunity, a partner is linked or created) and create a quotation (sale.order) from an opportunity carrying its partner. Compare the resulting records against the reference for the same fixture with a differential test, and record the covered and uncovered parts of the scenario in the APP-CRM-001 MATRIX row.

## Done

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
