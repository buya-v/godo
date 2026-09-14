# Compatibility Work Status

Refresh the ledger snapshot with:

```sh
./scripts/compatibility-summary.sh     # ledger row counts
./scripts/field-coverage.sh            # per-model field comparison vs the pinned reference
./scripts/odoo-reference.sh verify     # confirm the reference is up and pinned
```

## Where the Odoo 18 migration stands (2026-09-10)

The version-target decision recorded on REF-001 was taken: **migrate godo to
Odoo 18** rather than re-pin the reference. That migration is now done as far
as measurement can take it.

Measured by `./scripts/field-coverage.sh` against the pinned reference
(`4cadc97d771824843449550b31250220b856218d`):

| | count |
|---|---|
| models with zero godo-only fields (goal state) | 30 |
| models still carrying godo-only fields | 14 |
| models registered but NOT READABLE | 0 |
| godo-only models (deliberate extensions) | 20 |

### Renames completed

Every rename that could be verified against the reference has been applied.
Each was checked field-by-field for type as well as name, and each is covered
by a guarded, re-runnable migration where a column had to move.

| model | before | after |
|---|---|---|
| stock.move | quantity_done | quantity |
| res.company | registration_number | company_registry |
| res.company | tax_id | vat |
| ir.rule | domain | domain_force |
| ir.rule | groups_ids | groups |
| project.task | planned_hours | allocated_hours |
| project.task | kanban_state | state |
| res.users | groups_ids | groups_id |
| ir.ui.menu | groups_ids | groups_id |
| ir.ui.menu | action_id + action_type | action (a single reference field) |
| all models | created_at / updated_at | create_date / write_date |
| all models | (absent) | create_uid / write_uid |
| stock.location | parent_id | location_id |
| sale.order.line | quantity | product_uom_qty |
| product.category | child_ids | child_id |
| crm.lead | lost_reason | lost_reason_id |

### What remains, and why it was not done

Nothing left is a rename. The remaining divergences need a decision, not a
measurement.

**Type changes** -- the field exists upstream under another name AND another
type, so moving it is a data migration, not a rename:

- `account.account.user_type_id` (many2one) -> `account_type` (selection)
- `account.account.company_id` (many2one) -> `company_ids` (many2many)
- `res.partner.country` (char) -> `country_id` (many2one to res.country)
- `ir.actions.report.binding_model` (char) -> `binding_model_id` (many2one)

**Ambiguous** -- same type, but the correspondence cannot be established:

- `res.partner.address` is labelled "Address", not "Street", and no row in
  the database holds a value, so whether it means Odoo's `street` (line one)
  or a whole formatted address is unknowable from the code or the data.
- `project.project.date_end` maps onto either `date` ("Expiration Date") or
  `date_start`; same class as the already-deferred `project.task.date_start`.

**Removed upstream** -- `ir.cron.doall`, `ir.cron.numbercall`.

**godo's own** -- absent from the reference entirely, so not drift:
`res.users.is_superuser`, `product.product.margin`/`margin_percent`,
`crm.lead`-adjacent extras, `ir.cron.cron_expression`,
`ir.actions.report.template`, `ir.actions.server.condition`,
`account.account.internal_type`, `ir.module.module.version` (godo already
carries `installed_version` and `latest_version` alongside it, so this is a
third column rather than a rename of either), and `active` on the
`ir.actions.*` family, `ir.attachment`, `ir.config_parameter` and
`product.category`.

## RESOLVED: five models were registered but had no table

`res.country`, `res.country.state`, `utm.campaign`, `utm.medium` and
`utm.source` were registered in the base module with **no migration anywhere
creating their tables**, so every read failed with "The requested resource type
does not exist". They were registered on purpose -- `crm.lead`'s
`source_id`/`medium_id`/`campaign_id` need their targets present for relation
validation -- but nothing ever created the tables.

This was invisible to the measurement: `fields_get` answers from the registry,
so a model with no table reported a full field list and **scored as fully
migrated**. All five were being counted at goal state while being unreadable.
`scripts/field-coverage.sh` now probes readability and reports NOT READABLE.

Fixed in 1615897 (migration 000037): the tables exist, the full ISO country set
is seeded from the reference, and `crm_lead`'s foreign keys are added by a
second migration in the crm module -- core migrations run before any module
installs, so guarded constraints in a core migration silently skip on a fresh
database and would never have appeared.

A related finding, corrected: several `ir_*` TABLES have no `ir_model` row in
dev either -- `ir_ui_view`, `ir_model_data`, `ir_translation`,
`ir_ui_view_custom`, `ir_module_migration`, `ir_favorite`, `ir_recent`. That is
not a bootstrap gap: none of them is a registered ORM model, so they are
deliberately outside the ORM and reached by hand-written SQL. It does explain
967 dangling `ir_model_data` external-ID references. Whether they SHOULD be ORM
models is a design question, not a missing-rows bug.


## Features delivered alongside the migration

- **TECH-004, PDF reports.** The PDF branch used to generate HTML, stamp
  `application/pdf` on it and hand back a file that no reader could open. It
  now renders a real paginated PDF (`github.com/go-pdf/fpdf`, pure Go, no
  external binary). Verified by `file(1)` and by macOS Quick Look rendering
  it. Unicode text is preserved rather than transliterated: DejaVu Sans
  (regular + bold, vendored with its licence) is embedded and registered as a
  UTF-8 font, and truncation measures the real glyph widths. Known limitation,
  asserted in a test: a custom HTML template is honoured for html/text output
  but NOT for PDF, which lays the record data out directly. DejaVu has no CJK
  glyphs, so CJK text currently reaches the content stream without a glyph and
  renders blank.
- **onchange dispatch.** The RPC envelope and the registry hook both existed
  but nothing ever registered a handler, so onchange echoed the caller's
  values back. It now recomputes dependent computed fields against the
  in-flight values and returns only what changed, matching the reference's
  response exactly on the cases tested.
- **res.currency.** 50 currencies seeded from the reference itself.
  `res_company.currency_id` had been a bare INTEGER with no model behind it
  since the initial schema.
- **stock.picking + stock.picking.type.** Moves had nothing to group them into.
- **Workflow effects.** `update_fields` and `call_method` were stubs that
  logged "not implemented" and returned nil; they now go through
  `operations.Write` and `operations.Call` so record rules, field access and
  the audit trail still apply. `send_email` returns an explicit error naming
  the absent mail subsystem rather than reporting success.
- **Explicit one2many inverses.** `Field.SetRelationField` (Odoo's
  `inverse_name`). godo previously guessed the inverse as
  `<field minus _ids>_id`, which silently returned nothing whenever the child
  column was named otherwise. Three fields were broken by this and now work.

## Test baseline

`./scripts/test-backend.sh integration`:

```
pass=3364 fail=0 skip=11 package_failures=0
```

Summarise a run with `python3 scripts/test-summary.py <event log>`; the suite
script now does this itself. Do NOT count action events by hand. A package that
panics or hits the test binary's timeout emits a package-level "fail" with no
Test field, so counting `"Action":"fail"` blends it into the test totals and a
run that lost every test in a package reports "0 fail". That happened here,
hiding 168 tests, and the script had the same defect until 02c010b.


## The suite needs an explicit timeout (not a flake)

`internal/modules` was recorded here as a flaky package whose runtime varied
between 93s and 192s. That was wrong twice over, and the correction is worth
keeping because the wrong version cost a long investigation.

Those figures were measured with `-run TestLifecycle_RegistryRebuildAfterInstallUpgradeUninstall`,
so they timed ONE test, not the package. The package installs, upgrades and
uninstalls real modules many times over and takes **638s on an unloaded
machine**, against go's **600s per-package default**. The suite therefore could
not pass on any machine. It was not marginal and it was not flaky.

The apparent variance was machine load. An unrelated container on the
development machine was measured holding 9.2 of 10 cores (load average 47),
under which the same package took 813s. Every timing taken during that window
was meaningless. If test timings start behaving strangely, check `uptime`
before theorising about the code -- three hypotheses were built and discarded
here before anyone looked at the machine.

`scripts/test-backend.sh` now passes `-timeout 1800s`. No assertion is weakened
and no test skipped; a genuine hang still fails, just later. The ceiling is
wide only because one package needs it: the next slowest is `internal/api/rest`
at 78s.

## Test-database hygiene

The fixture helpers leaked. `GetTestUserID` and `GetTestPartnerID` inserted a
row and never removed it, so the shared test database had accumulated 46,000
users, 305 leftover `test_*` tables and 4,684 `ir_model` rows. That is not
merely untidy: the module installer runs
`SELECT id FROM ir_model WHERE model LIKE $1` four times per uninstall, so the
bloat fed straight into the slowest package.

Both helpers now register a `t.Cleanup`, and three tests in
`internal/testutil/fixture_cleanup_test.go` pin the contract -- including one
asserting fixtures survive DURING the test that uses them, since a cleanup that
ran eagerly would be worse than the leak. Measured: a full run leaked 330 users
before the fix and 161 after.

The remaining 161 come from **98 hand-rolled `INSERT INTO res_users`**
statements in test files, concentrated in `internal/api/rest` (10 files) and
`internal/orm/operations` (9). They use bespoke logins (`user1_<ts>`,
`nil_reg_<ts>`, `m2o_test_<ts>`), NOT a shared prefix, so they cannot be swept
by pattern and have to be converted per call site.

`CleanupTestDB` closes the pool and cleans no data, despite the name.

## The test database is not a substitute for dev

Three conclusions in this work were drawn from the test database and were wrong
about the product, so: **check product state against dev.** The test harness
builds its schema inline and never runs `BootstrapModels`, so `ir_model` there
holds only what tests insert; it also carries whatever previous runs leaked. A
missing `ir_model` row there means nothing.


## Open findings from running the E2E suite

The E2E suite had never been run during this work. Running it found seven
things that no static check could reach, because each is a case where the
field names are all correct and the behaviour is still wrong.

**FIXED -- record rules had no effect until restart.** LoadRecordRules ran once
at boot and nothing re-read it, so a rule created through the Record Rules page
did nothing while the UI reported success, and a deleted rule went on being
enforced. Writes through the ORM now reload the cache (d09b7c7). Rows written
by RAW SQL still do not invalidate it, which is why permissions.spec.ts, which
seeds through psql, still fails. Closing that needs a TTL or a notification
channel.

**FIXED -- writing to a record that no longer exists reported success.** A
bulk-update E2E failure showed a dialog reading "An unexpected error occurred"
over a 500. Neither was the real story. `Write` discarded the result of its
UPDATE, so a statement that matched zero rows returned nil, and `Unlink` did the
same with its DELETE -- the API answered `Record deleted successfully`, HTTP
200, for a record that had never existed. The only reason the write path
surfaced anything at all is that the handler reads the record back afterwards
and that read failed; the delete path had no read-back and stayed silent.

Checked against the pinned reference before changing anything. Odoo 18 raises
`MissingError` for both, names only the ids that are actually gone, and applies
nothing: `unlink([existing, 999999])` leaves the existing record in place.
`Write` and `Unlink` now check existence up front and return a typed
`MissingRecordsError`, which the REST layer maps to 404 with the record named.

Two existing tests asserted the old behaviour outright -- `TestUnlinkNonExistent`
("should not error, just do nothing") and `TestUnlinkMixedExistNonExist` ("no
error for non-existing"). They were rewritten rather than deleted, each carrying
the reference result that shows why the old expectation was wrong. Confirmed the
new tests fail without the fix before keeping them.

This is the silent-drop class again, in a third place: unknown fields are
dropped from responses and ignored on writes, and now missing records were
accepted on write and delete. The shape is always the same -- godo answers
"fine" where the reference refuses.

**FIXED -- every partner write tried to persist display_name.** The server log
showed `column "display_name" of relation "res_partner" does not exist` on each
write to a partner, logged as a warning, so nothing surfaced it. The schema was
right: the pinned reference also has no display_name column and reports the
field `store: false`. The recompute path was wrong -- it issued an UPDATE for
every recomputed field regardless of store. Read already computes any field
with a compute and store=false per record and never selects its column, so
recompute now skips persisting under exactly that predicate. A test reproduces
the production error verbatim without the guard, and a counterpart confirms
stored computed fields (sale.order amounts) are still written.

Tracing it found a second fault in eight production field registrations
(res.partner and product.product display_name, product.product margin and
margin_percent, product.category complete_name, crm.lead day_open and
day_close, crm.activity state). Each passed the compute method name in the
`help` slot and a comma-joined depends string in the `compute` slot, so
`Compute()` returned e.g. `"list_price,standard_price"` and the help text was a
method name. Every test registration and the sales/cooperative ones used the
correct order. Nothing broke only because the call sites that register compute
functions pass the method name literally and check `Compute()` for
non-emptiness alone.

**FIXED -- the bulk-operations E2E suite raced against itself.** The failure
above was only visible because three browser projects run `fullyParallel`
against one database, and `should perform bulk delete` selected "the first two
rows" while `should perform bulk update` selected "the first row". The delete
in one worker removed the record the update in another had selected. Nothing
about the symptom pointed at test isolation: it presented as a 500 from the
update endpoint.

Each test now seeds its own partners under a unique scope and filters the list
to them, so no two concurrent tests can select the same record. Two further
things surfaced while fixing it. The row-selection locator
`tbody input[type="checkbox"]` also matched boolean data cells, so the delete
test's `nth(1)` was the first row's `is_company` cell rather than the second row
-- it had never selected two records. And every assertion sat behind an
`if (await x.isVisible())` guard, so the test passed whether or not it did
anything. Both are fixed; the guards are gone and the assertions now check the
record actually changed.

That fix introduced a leak of its own. Each test seeded three partners and
never removed them; after a few full runs 438 had built up in the dev database,
and 618 partners sorted ahead of the differential suite's `ZQ7Diff-*`
fixtures. Its unscoped `!=` and `<` scenarios fetch with limit 500, so godo
returned an empty window and reported a divergence from the reference that was
really only data volume. Every other operator still matched. The spec now
deletes whatever it seeded in afterEach (partner count identical before and
after a run), and the 438 were removed in one transaction. Those two
differential scenarios stay sensitive to any shared-dev-DB bloat; scoping them
to their own prefix would make them robust, but that is a change to the
differential suite and has not been made.

**FIXED -- module upgrades failed for every module with a menu.** Upgrades
run only through the CLI (`godo module upgrade <name>`), and the CLI never
imported the module packages whose init() registers their models. With an
empty registry the XML data loader could not tell that ir.ui.menu.action is a
reference field (000033 made it one), passed a bare id into that text column
and failed: "unable to encode (*int) into text format for varchar". The
upgrade then rolled back, so a new module migration never reached an
existing database. Found when a run added product migration 000002: on the
dev database the column never appeared and creating a product returned an
error while the row was still inserted. The CLI now blank-imports the same
module packages as cmd/server.

Two related traps, fixed since: Upgrade used to return early whenever the
installed version equalled the manifest version, so a migration added without
a version bump was never applied, and the CLI printed "upgraded successfully"
for that no-op. Upgrade now applies any unrecorded migration regardless of the
version (logging a warning), and a true no-op reports "already up to date".
The server still does not apply pending module migrations at start -- as in
Odoo, an existing install needs an explicit upgrade.

**FIXED -- concurrent requests could crash the whole server.** One
RecomputeManager was shared by every REST and JSON-RPC request, and its map
of pending recomputations had no lock. Two creates landing at once crashed
the process with `fatal error: concurrent map writes` -- a Go runtime fatal
error, which gin's recovery middleware cannot catch, so every connection
dropped. It surfaced only when the view browser specs were stress-run for
three browsers in parallel, and some earlier "flaky" browser failures
("fetch failed: other side closed") were probably this. In production it
was any two users saving at the same moment. The map is now mutex-guarded.
The shared manager was also wrong in a second way: one request's
ProcessPending could drain records another request had marked and recompute
them under the first request's context. Pending work is now scoped per
request -- the REST router, the JSON-RPC model service and the CLI shell each
construct their own manager next to Create/Write/Unlink, while the dependency
graph and compute-method registry stay process-wide and read-only. See
ORM-010 for the regression tests
(`TestConcurrentRequestsKeepSeparatePendingWork` and the PostgreSQL-backed
`TestConcurrentRequestsProcessOnlyTheirOwnMarks`).

**FIXED -- count-based E2E assertions race across browser projects.**
view-arch.spec.ts:151 used to record a baseline count of sale orders, filter,
clear the filter and expect the baseline back. The three browser projects run
the same specs concurrently and each seeds and removes its own sale orders, so
the count moved mid-test ("Expected: 20, Received: 18"). The test now scopes
the sale.order list to this worker's own uniquely-prefixed orders before it
counts: the search box builds a `['name','ilike',value]` domain, so the two
orders this worker seeded are the only rows that can match. It asserts that
scoped pair, narrows to the one matching order (asserting the other scoped
order is absent), then clears the search and asserts its own filtered-out
order reappears. That is the same shared-data fix bulk-operations.spec.ts got
(9327580 scoped each test to its own seed, ae2f7ec cleaned the seeds up), and
the per-worker seed prefix now carries a random suffix so two projects starting
in the same millisecond cannot share a scope. `npx eslint e2e/view-arch.spec.ts`
is clean; Playwright is wired to the reviewer's :8081/:4000 and is run during
review. The other failures the previous note recorded alongside this one
(view-arch:253, relational-widgets:284) are not count-based assertions and were
not part of this change.

**FIXED -- fresh module installs produced tables that could not be written.**
Migration 000035 added create_uid/write_uid to tables that existed then, and
the models registered the fields, but the seven module migrations that CREATE
module tables were never updated. Every fresh install of crm, sales, project,
inventory, accounting or product produced a module where creating any record
failed (ab9b078).

**FIXED -- seeded view definitions still named renamed fields.** Renaming a
field means updating the model, the module data XML, and the ir_ui_view rows
already seeded in existing databases. The third was missed, so the
sale.order.line list silently lost its Quantity column. Migration 000038, each
statement scoped by model: `quantity` is a real un-renamed field on stock.quant
and a blanket substitution would have broken working views.

**FIXED -- the view parser was depth-blind and misattributed nested fields.**
Fixed in OpenHands run 1, verified by hand before commit. parseViewFields now
keeps a stack of open <field> elements: a field nested inside an x2many is
resolved against the relation's model and attached to the parent as `fields`,
and one nested under a non-relational element is dropped rather than
misattributed. parseFormLayout does the same for list/tree/form editors. The
sale.order form now returns 12 top-level fields, not 18, with the six
sale.order.line columns under order_line and typed against sale.order.line.
ModelView takes its columns from the arch whenever one exists and derives them
from record keys only when there is none. Both tests below now pass in all
three browsers. Their header expectation changed from the derived,
alphabetical set to the arch's own order and labels. That is the contract, not
a weakening; the old expectation was itself the derived set and is what broke
when the rename sweep turned "Quantity" into "Product Uom Qty".

STILL OPEN from the same diagnosis: company_id and validity_date are in the
sale.order arch and not registered on sale.order, and sequence and discount are
in the order_line editor and not registered on sale.order.line, so all four come
back with no type. The parser now shows this plainly; it does not fix it.

The original diagnosis, kept for the record:
First diagnosed here as "the child columns never reach the client, ViewField has
nowhere to carry them". That was incidental. Reading parseViewFields
(internal/api/rest/views.go) shows the real shape: it is a FLAT token walk that
collects every <field> element at any depth, dedupes by name, and resolves each
one's metadata against the PARENT model.

So the sale.order form view returns 18 fields, eight of which carry no type
because they are not fields of sale.order at all. Six are sale.order.line
columns attached to the wrong model, and two (company_id, validity_date) are
simply not registered on sale.order:

    order_line        one2many                        correct
    sequence          (not a field of sale.order)  ]
    product_id        (not a field of sale.order)  ]  the nested <list>
    product_uom_qty   (not a field of sale.order)  ]  columns, flattened
    price_unit        (not a field of sale.order)  ]  into the parent
    discount          (not a field of sale.order)  ]
    price_subtotal    (not a field of sale.order)  ]

The child columns are present but misattributed, which is why `order_line`
itself carries none and the frontend falls back to deriving headers from
whatever keys the child records happen to have. That is why renaming a field
changed a visible column header from "Quantity" to "Product Uom Qty".

The same walk explains company_id and validity_date appearing with no type:
they are in the arch and are not registered on sale.order at all -- the silent
drop, in the view layer rather than the frontend.

Two tests asserted the correct behaviour and failed: view-arch.spec.ts:189 and
relational-widgets.spec.ts:269. They were LEFT FAILING on purpose until the
parser was fixed; editing them to expect the derived header would have recorded
the gap as intended behaviour.

Closing it is NOT the plumbing job it first looked like. It needs the parser to
track element depth, resolve a child's metadata against the RELATION's model
rather than the parent's, and a decision about the fields currently
misattributed -- the frontend has had them at top level all along and may rely
on it. That is a change to view semantics with real blast radius. VIEW-001 and
WEB-002.

## OPEN: fields_get reports store=False for nearly every field

`store` is the 6th argument to registry.NewField and is wrong across most model
declarations:

    stock.move       11 of 11 fields report store=True   (correct)
    sale.order        9 of 10
    res.partner       1 of 18   -- `name` reports store=False
    crm.tag           0 of  7
    ir.rule           0 of 11
    product.product   0 of 20

res.partner.name is stored in a column and reports store=False; display_name is
genuinely not stored and reports the same, so the flag carries no information.
An Odoo-compatible client uses store to decide what it can write.

The recompute fix does rely on `store`, and that is sound only for the subset
it touches. On computed fields the flag is not merely advisory: read already
treats `compute != "" && !store` as "compute per record, never select the
column", so for those fields `store` decides behaviour today whether or not it
matches the schema. Two computed fields declared store=false still have
leftover columns (crm_lead.day_open, crm_activity.state); read never uses them,
so skipping their persistence changes nothing observable. The general finding
above stands for non-computed fields, where `store` still carries no
information.

This also blocks a check worth having. A model/column contract check -- every
stored field must have a column -- would have caught the module-migration bug
immediately. One was written, and it reported zero problems while create_uid
was genuinely missing from crm_tag, because it trusted `store` to decide what
to check. It was discarded rather than committed: a check that cannot fail is
worse than no check, since the next person reads the green and stops looking.
Fixing `store` first would make that check possible, but it means auditing the
argument at over a thousand call sites and changes what fields_get reports to
every client.


**RESOLVED 2026-09-14.** Every non-computed field backed by a column now reports store=True, in six commits: a48ad2e (res.partner, product.product, crm.tag, ir.rule), d174d65 (CRM, product, UTM), c5f5273 (res.* models), f85f1a6 (ir actions, attachments, config, cron, menus, sequences) and e98d0ae (model metadata, access, modules, workflow). Measured live on :8081 afterwards, across every registered model: 4 column-backed fields still report store=False, and all 4 are computed in godo -- crm.lead day_open/day_close and crm.activity state (the leftover columns described above) and ir.actions.act_window views (computed at registration) -- so the flag now carries information. The model/column contract check this section says could not be written now exists: TestFieldsGetStoredFieldsHaveColumns (internal/compatdiff/fields_store_differential_test.go) fails when a field reporting store=True has no column, and TestDifferentialFieldsGetStore compares the flag with the pinned reference, listing each deliberate difference (fields godo keeps in a column that the reference relates or computes).
## RESOLVED: multi-company.spec (d) failed once under parallel load (2026-09-11, fixed 2026-09-12)

`e2e/multi-company.spec.ts:222` ("an out-of-membership company_id falls back
to the default and leaks nothing") failed once when run with
`companies.spec.ts` at two workers: with `?company_id=<CoC>` the restricted
user's list showed Partner A **and Partner B** (a CoB record, not a shared
one), and the company switcher displayed an unrelated company. It passed in
the next three runs (twice alone, once again alongside `companies.spec.ts`).
The SEC-004 change being verified at the time only admits records with no
company and adds AccessError to JSON-RPC read, neither of which can surface
a CoB record in a REST list, so this looks like an existing race in how the
list picks up the company context -- but that is not proven. Next step: make
the spec wait for the switcher to show the default company before asserting
the rows, and log which `company_id` the list request carried.

Root cause found and fixed (2026-09-12). `SecurityMiddleware`
(`backend/internal/api/middleware/security.go`) treated a failed `GetUserInfo`
-- a transient DB/identity error under parallel load -- as non-fatal and
continued with a zero-value `UserInfo`, so it built an environment with no
company scope and the list was filtered by no company at all; a malformed
`company_id` had the same effect because `companyID` stayed 0 and the
requested value was discarded. Independently, `CompanySwitcher` defaulted its
selection to the first company in the globally visible list, so it could show
a company that neither the URL nor the user's memberships identified. The
middleware now fails closed: a failed identity lookup returns HTTP 503
`Unable to resolve user context` instead of an unscoped environment, and a
malformed `company_id` falls back to the caller's default company; the
frontend `resolveEffectiveCompanyId` (`frontend/src/utils/companyContext.ts`)
and switcher mirror the same fallback, and login now returns
`company_id`/`company_ids`. Spec (d) asserts the switcher shows the default
CoA (and not CoB/CoC) before counting rows and logs the `company_id` each
`res.partner/search_read` request carries. Verification: middleware race tests
green, `companyContext.test.ts` 7/7, `scripts/test-backend.sh integration`
3593 pass / 0 fail / 11 skip, and an HTTP probe on the isolated `:8082`
server -- out-of-membership `company_id=337` returned only the default-company
partner and 30 concurrent CoC-scoped reads leaked no cross-company row; all
probe records removed. Playwright is not run in this environment (browser
specs are wired to the reviewer's `:8081`/`:4000`); the reviewer runs the
browser scenario.

## RESOLVED: shared test database polluted until the suite "hung" (2026-09-12)

The gate for OpenHands run 47 failed with `internal/modules` timing out
after 30 minutes (`TestInstaller_InstallCrashRollsBackAndRetrySucceeds`)
and `TestSaleOrderLineNameDefaultsFromProduct` failing. Both reproduced at
HEAD in a clean worktree, so neither came from run 47.

- **The "hang" was a scan, not a lock.** The goroutine dump showed the test
  runnable inside `view_inheritance.go` scanning `ir_ui_view`, which held
  1,800 rows and 866 MB of arch: `res.partner.chained_<ts>_4` views of about
  35 MB each, left by a chained-inheritance test run on 2026-09-10, plus 614
  `test.model` views. Every install loads all views, which under load
  exceeded the package timeout. The database also held 11,180 leaked users,
  216 `test_*` tables and 3,077 `ir_model` rows.
- **The sales failure was schema drift.** `product_product` had lost
  `description_sale`. Three tests create that table only if it is missing,
  and two of them drop it with `DROP TABLE ... CASCADE` on cleanup; the
  REST product test and the product create-defaults test recreated it
  without `description_sale`, so the line-name default's query failed and
  left the name null. The `CASCADE` drops also removed the test database's
  `stock_move`/`stock_quant` foreign keys to `product_product`.

Fixed: `scripts/reset-test-db.sh` was run (views down to 354 rows, 12 kB;
users 14; no `test_*` tables), `description_sale` restored with the product
migration's own statement, and both test-created `product_product` tables
now include `description_sale`. Both tests pass again (the installer test in
0.9 s). Still open: tests that `DROP TABLE ... CASCADE` shared core tables
should not; the missing test-database foreign keys are not rebuilt.

Load note: at the same time the machine ran at a load average of 40 to 177,
mostly macOS background daemons (mobileassetd, mediaanalysisd, triald) and
swap, and the gate's browser specs failed with "Target page ... has been
closed" and 60 s timeouts. Those were load failures, not logic failures.

## Check the instrument, especially when the answer is convenient

Four separate tools in this repo reported results that were better than the
truth. None reported results that were worse. That asymmetry is not luck:
a measurement bug that makes things look broken gets investigated within
minutes, so the ones that survive are the flattering ones.

| tool | what it hid |
|---|---|
| the suite summary, counting raw `"Action"` events | a package timeout that lost 168 tests, reported as `0 fail` |
| `field-coverage.sh`, asking `fields_get` | five models with no table scoring as fully migrated |
| the suite, on go's default per-package timeout | a suite that could never pass, failing as an apparent hang |
| the suite, with go's test cache enabled | greens for packages that never ran against the changed schema |

The last is the least obvious and the worst. Go's test cache keys on source
files, environment variables and files read. It cannot see a database. These
tests depend on one, so after a migration every package whose source did not
change serves a cached pass -- one run here reported 16 packages passing from
cache in 32 seconds, seconds after a schema change. With `-count=1` the same
16 packages took 4m22s to execute. That ratio is the measure of what was not
being tested.

All four are fixed. The habit that catches the next one: when a result is
surprisingly good, surprisingly fast, or arrives exactly when it is wanted,
verify the instrument before believing the number. A green that took a
suspiciously short time is a claim about the tool, not about the code.

Three related habits earned the same way:

- A tool reporting zero findings means zero findings **of the kind it can
  see**. A sweep of `searchRead` calls found one broken field and was reported
  as "zero mismatches"; sweeping writes immediately found two more, one of
  them a leftover from fixing the first.
- Timing measurements are worthless without checking machine load. `uptime`
  showed a load average of 47 while three hypotheses were built and discarded
  against code that was never the problem.
- Measure product state against the dev database, not the test one. The test
  harness builds its schema inline, never runs `BootstrapModels`, and carries
  whatever previous runs leaked. Three conclusions drawn from it here were
  wrong about the product.

## Rules worth keeping

- Never run two test suites against the shared test database at once; the
  deadlocks (SQLSTATE 40P01) look exactly like real failures.
- BSD sed on macOS has no `\b`, and returns exit 0 having done nothing.
  Verify a substitution took effect; do not trust the exit code.
- Check for collisions before any rename. `quantity` lives on
  `sale_order_line`, `stock_move` and `stock_quant` meaning different
  things; `parent_id` in the inventory module belongs to `ir.ui.menu` in
  six places and to `stock.location` in one.
- A rename on a godo-only model is not a rename. Neither is a type change.
- PL/pgSQL plans an entire `IF` expression as one query, so guards must be
  nested, not ANDed, or a migration fails the second time it runs.
- A column rename does not rewrite trigger function bodies.
