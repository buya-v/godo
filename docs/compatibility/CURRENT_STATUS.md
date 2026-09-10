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
| models with zero godo-only fields (goal state) | 25 |
| models still carrying godo-only fields | 14 |
| models registered but NOT READABLE | 5 |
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

## OPEN DEFECT: five models are registered but have no table

`res.country`, `res.country.state`, `utm.campaign`, `utm.medium` and
`utm.source` are registered in the base module by
`backend/modules/base/models/res_country_model.go`, and **no migration
anywhere creates their tables**. Reading any of them fails with "The requested
resource type does not exist".

This was invisible to the field-coverage measurement until now: `fields_get`
answers from the registry, so a model with no table reports a full field list
and scores as fully migrated. The script now probes readability and reports
`NOT READABLE`, excluding such models from the comparison. Before that fix
these five were being counted as being at goal state.

It matters beyond the score: `res.partner.country` cannot become the
reference's `country_id` many2one while its target model cannot be read, so
one of the type changes above is blocked on this.

## Features delivered alongside the migration

- **TECH-004, PDF reports.** The PDF branch used to generate HTML, stamp
  `application/pdf` on it and hand back a file that no reader could open. It
  now renders a real paginated PDF (`github.com/go-pdf/fpdf`, pure Go, no
  external binary). Verified by `file(1)` and by macOS Quick Look rendering
  it. Known limitation, asserted in a test: a custom HTML template is honoured
  for html/text output but NOT for PDF, which lays the record data out
  directly.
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

`./scripts/test-backend.sh integration` as of 2026-09-10:

```
pass=3349 fail=0 skip=21 package_failures=0
```

Summarise a run with `python3 scripts/test-summary.py <event log>`. Use that
rather than counting test-level events by hand: a package that panics or hits
the test binary's 10-minute timeout emits a package-level failure with no Test
field, and a summary that counts only test events reports "0 fail" for a run
that lost every test in that package. That happened here once, hiding 168
tests, which is why the script exists and exits non-zero on package failures.

## Known flake

`TestLifecycle_RegistryRebuildAfterInstallUpgradeUninstall`
(`internal/modules`) installs base, crm and product for real, upgrades and
uninstalls them. Measured runtimes on an unchanged tree: 93s, 101s, 148s,
192s. That variance occasionally pushes the whole `internal/modules` package
past its 600s timeout, which fails the package and takes its other tests with
it. Re-running usually passes. Not fixed, and the timeout has deliberately not
been raised to hide it.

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
