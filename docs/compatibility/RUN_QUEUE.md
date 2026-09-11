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



- [ ] RPC-001: read_group returns a different shape from the reference. godo answers sale.order read_group([], ['amount_total:sum'], []) with [{"sum_amount_total": 0}]; the pinned reference (godo_ref_apps) answers [{"__count": 2, "amount_total": 360.0, "__domain": []}] -- the aggregate is keyed by the field name, and __count and __domain are present. Find godo's read_group (JSON-RPC model service and operations), match the reference envelope for aggregates, groupby keys and __count/__domain, and add a differential scenario in backend/internal/compatdiff with and without a groupby.
- [ ] APP-SALE-001: a new product.product's list_price defaults to 0 in godo and 1.0 in the pinned reference (create with only a name, then read list_price). Check the reference's default for list_price and standard_price and match it.

- [ ] WEB-002: Two follow-ups to the FormView onchange dispatch. (1) It fires on every keystroke with no ordering guard: frontend/src/components/FormView.tsx handleChange calls dispatchOnchange per change and merges each answer into state, so a slow earlier response can overwrite a later one. Odoo's form client sends onchange when a text input commits (change/blur), not per keypress, and ignores stale answers. Dispatch on commit for text inputs (immediate for selects, checkboxes and many2one picks) and drop any response older than the latest request; add vitest coverage for an out-of-order response. (2) No browser test shows a server onchange value landing in a form -- relational-widgets.spec.ts only observes the request, because the generic res.users form renders no fields (no arch) and sale.order has no onchange with a visible result. Add an arch-backed form path where a real server onchange changes another field (res.users login -> email is the simplest: give res.users a form arch with login and email) and an E2E asserting the value appears.

- [ ] ORM-007: A child contact's display_name differs from the reference. The reference's res.partner._get_complete_name (odoo/odoo/addons/base/models/res_partner.py) prefixes a contact that is not a company with its company -- a partner "DNP John" with parent "DNP Acme" displays as "DNP Acme, DNP John" -- and names a nameless contact of a displayed type after that type; godo's partnerDisplayName (backend/internal/models/computed_fields.go) returns only the stripped name, so it shows "DNP John". Checked live against godo_ref_apps. Implement the parent prefix (commercial_company_name, falling back to the parent's name) and add the child-contact case to the display_name differential scenario in lifecycle_differential_test.go.

## Done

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
