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

- [ ] APP-CRM-001: No lead-to-opportunity-to-quotation scenario exists. crm.lead has type lead/opportunity (backend/modules/crm/models/crm_lead_model.go). Implement the smallest slice of the reference's conversion: convert a lead to an opportunity (the reference's crm.lead.convert_opportunity or the crm.lead2opportunity.partner wizard's core effect -- type becomes opportunity, a partner is linked or created) and create a quotation (sale.order) from an opportunity carrying its partner. Compare the resulting records against the reference for the same fixture with a differential test, and record the covered and uncovered parts of the scenario in the APP-CRM-001 MATRIX row.
- [ ] RPC-001: Over JSON-RPC, godo answers a many2one as a bare id and an empty field as null, where the reference answers [id, display_name] and False. Checked live: godo sale.order read -> {"partner_id": 5760, "company_id": null}; the reference (godo_ref_apps) -> {"partner_id": [3, "Administrator"], "company_id": [1, "My Company"]}. In the JSON-RPC layer only (internal/api/jsonrpc, next to date_format.go), after read/search_read/web_read/web_search_read, turn every registered many2one value into [id, display_name] -- resolve display names for all ids of one relation in one batched read (the relation's display_name, else name), not one query per row -- and every null/absent-valued field in the result into false (Odoo returns False for empty char, many2one, date, datetime and selection fields; numeric fields read 0, x2many []). REST and the React client keep bare ids and null and must not change. Also accept a [id, name] pair on create/write. Add a differential comparing the raw values for a set and an empty many2one and an empty char field.
- [ ] ORM-010: REST Import (router.go Import, ~line 1000) and the favorites/filters handlers still write on the root pool outside a per-call transaction. Import: decide by the reference -- base_import's load() is all-or-nothing (any row error rolls the whole import back and reports every error); check the reference with a CSV where one row fails, then make godo match, running the import through runInTransaction (internal/api/rest/transaction.go). Wrap the filters create/update/delete handlers too. DB-backed tests for a failing import row and a successful import.
- [ ] SEC-003: Copying a res.users record copies its password hash; in the reference password has copy=False, so a copied user has no password (and the copy's login gets " (copy)"). Check the reference's res.users.copy() output live, then make godo's copy (internal/api/jsonrpc model_service.go "copy", and any REST copy) skip fields the reference does not copy -- password at least; if the registry has no copy attribute, add Field.SetCopy(false) and honour it in copy. Differential: copy a user on both systems and compare login and whether the copy can log in with the original password.
- [ ] APP-SALE-001: No quotation -> order -> cancel/confirm lifecycle scenario is compared with the reference. On both systems create a quotation with two lines, call action_confirm, and compare state, the order name sequence form, amount_total and date_order handling; then action_cancel and, on a draft, unlink rules (the reference refuses to unlink a confirmed order). Record each step as equivalent or divergent in the APP-SALE-001 MATRIX row; fix a divergence only if it is small and well understood.

## Done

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
