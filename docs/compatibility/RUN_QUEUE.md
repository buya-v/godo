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




- [ ] WEB-002: Two follow-ups to the FormView onchange dispatch. (1) It fires on every keystroke with no ordering guard: frontend/src/components/FormView.tsx handleChange calls dispatchOnchange per change and merges each answer into state, so a slow earlier response can overwrite a later one. Odoo's form client sends onchange when a text input commits (change/blur), not per keypress, and ignores stale answers. Dispatch on commit for text inputs (immediate for selects, checkboxes and many2one picks) and drop any response older than the latest request; add vitest coverage for an out-of-order response. (2) No browser test shows a server onchange value landing in a form -- relational-widgets.spec.ts only observes the request, because the generic res.users form renders no fields (no arch) and sale.order has no onchange with a visible result. Add an arch-backed form path where a real server onchange changes another field (res.users login -> email is the simplest: give res.users a form arch with login and email) and an E2E asserting the value appears.

- [ ] ORM-007: A child contact's display_name differs from the reference. The reference's res.partner._get_complete_name (odoo/odoo/addons/base/models/res_partner.py) prefixes a contact that is not a company with its company -- a partner "DNP John" with parent "DNP Acme" displays as "DNP Acme, DNP John" -- and names a nameless contact of a displayed type after that type; godo's partnerDisplayName (backend/internal/models/computed_fields.go) returns only the stripped name, so it shows "DNP John". Checked live against godo_ref_apps. Implement the parent prefix (commercial_company_name, falling back to the parent's name) and add the child-contact case to the display_name differential scenario in lifecycle_differential_test.go.

- [ ] ORM-003: like/ilike/not like/not ilike on a non-text column errors in godo. search_count on res.partner with [["id","ilike","5"]] fails with SQLSTATE 42883 (operator does not exist: integer ~~* unknown) and a -32000 envelope, while the pinned reference returns a count: odoo/odoo/models.py _condition_to_sql casts the left side as (field)::text when the operator ends in 'like' and the field type is not char/text/html. Apply the same cast in backend/internal/orm/domain/parser.go buildLikeCondition (it needs the field type, so thread it from the registry or cast every non-text column), keeping the %value% wrapping, NULL and empty-value rules from e8d032f. Add a scenario to backend/internal/compatdiff/differential_test.go that runs ilike on an integer field against the reference, scoped to the fixture prefix.
- [ ] VIEW-001: sale.order.line order_id is labelled "Order" in godo (backend/modules/sales/models.go) and "Order Reference" in the pinned reference (fields_get on godo_ref_apps); the other eight sale.order.line list columns already match. Match the label, update the header expectations in frontend/e2e/view-arch.spec.ts and relational-widgets.spec.ts to the reference's label (browser specs are run during review), and check no other test asserts "Order" for that column.
- [ ] APP-SALE-001: The reference names a sale line from the product's display name plus "\n" + description_sale when the product has one; godo's product has no description_sale field, so only the display-name half is replicated (backend/modules/sales/create_defaults.go). Add description_sale to product.product (column via a product module migration and registry field, text type, label from the reference's fields_get), append it in the sale-line name default when set, and extend TestSaleOrderLineNameDefaultDifferential with a product that has one.
- [ ] TECH-004: PDF reports render text through pdfText (backend/internal/report/pdf.go), which transliterates everything outside ASCII, so a report containing "Ünïcode" or CJK text is printed wrong. Embed a Unicode TrueType font with go-pdf/fpdf's AddUTF8Font (a freely licensed font such as DejaVu Sans, vendored with its licence file) and render text unmodified; keep the ellipsis truncation measuring the real glyph widths. Extend pdf_text_test.go (it Flate-decompresses the output) with a non-ASCII string that must survive into the PDF.

## Done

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
