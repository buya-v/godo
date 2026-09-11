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







- [ ] MOD-003: Guard against the two module-upgrade traps found verifying run 22. (1) backend/internal/modules/installer.go Upgrade returns nil when the installed version equals the manifest version, and cmd/godo prints "upgraded successfully" for that no-op; report "already up to date" instead, and log or fail loudly when the module has migration files not recorded in ir_module_migration (a migration added without a version bump). (2) Add a check (a Go test over every module directory) that fails when a module's migrations/ directory gains a file while its __manifest__.json version is unchanged relative to the last recorded migration -- or simpler and sufficient: Upgrade applies unrecorded migrations even when the version is unchanged. Choose the second if it keeps upgrade semantics otherwise intact, and cover it with an installer test.

- [ ] ORM-007: res.partner display_name costs one query per record. partnerParentPrefix (backend/internal/models/computed_fields.go, cd689ef) runs a recursive parent-chain CTE for each partner read, so reading n partners issues n extra queries -- every partner list and many2one label pays it. Batch it: resolve the prefixes for all records of one Read in a single recursive query keyed by the starting ids, and have the per-record compute look them up (the compute already runs inside operations.Read, which holds the whole id set). Keep the five live-verified cases identical (company; child; grandchild through a contact takes the nearest company; child of a non-company takes its direct parent; nameless child gives "Acme,"), and add a test asserting one query for a multi-partner read.
- [ ] ORM-010: Pending recomputes are shared across requests. One RecomputeManager serves every REST and JSON-RPC request (e6b531f made its map thread-safe), so one request's ProcessPending can recompute records another request marked, under the first request's context. Make pending work per request -- a manager (or a pending set) scoped to the request/transaction, created where the routers call Create/Write/Unlink -- while the dependency graph and method registry stay shared. Keep TestRecomputeManagerConcurrentMarkAndProcess and add a test that two concurrent requests each process only their own marks.
- [ ] E2E-001: view-arch.spec.ts:151 races across browser projects. It records a baseline count of sale orders, filters, clears the filter and expects the baseline back; the three browser projects seed and delete their own orders concurrently, so the count moves mid-test (seen as 'Expected: 20, Received: 18'). Assert on the test's own scoped records instead of a table-wide count -- the same fix bulk-operations.spec.ts got in ae2f7ec. Browser specs are run during review.

## Done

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
