# Included applications and end-to-end business flows — completeness review

Run 2026-12-08-completeness-review, task T5, fork base 0c3b509.

## Verdict
The six included application families exist as registered models, seeded views, actions, menus and ORM-level business methods (lead conversion, sale confirm, delivery creation, picking validate and return, invoice creation, post, payment register, partial reconcile). The back-end logic is deep, and much of it is shaped to match the pinned reference. The decisive weakness is that none of the four end-to-end scenarios can be driven by a user in godo's web client. No module view carries a `<button>`, the client's `callMethod` is a stub, and no workflow definition is seeded for `sale.order`, `stock.picking` or `account.move`. Confirm, validate, post and register-payment are therefore reachable only by API call. The second weakness is proof: every stateful flow (confirm to delivery, validate and return, post, pay and reconcile) is exercised only by differential tests that CI skips, plus pure-function unit tests, so no always-run test covers a full flow. Taxes are in scope but percent-only on the sale side, and a taxed sale invoice books its receivable line ex-tax, so the invoice's amount due and payment state disagree with its total. Scope items: 2 complete, 12 partial, 0 missing, 1 excluded/out of scope.

## Scope coverage
| Item | Source | Status | Evidence | Notes |
|---|---|---|---|---|
| Contacts (res.partner) | SCOPE application families | Complete | `backend/modules/base/models/res_partner_model.go:1`, `backend/modules/base/models/res_partner_commercial_sync_test.go:38`, `frontend/e2e/partners.spec.ts:27` | 25 field declarations; commercial-partner sync has a DB-backed test; list/create/search/edit e2e. Module is core to base, so it is not separately installable. |
| Product | SCOPE application families | Partial | `backend/modules/product/models/product_product_model.go:31`, `backend/modules/product/is_storable_test.go:1` | One flat `product.product` model. No `product.template`/variants, no pricelists, no `taxes_id` (grep `taxes_id` over `backend/modules` and `backend/internal` excluding compatdiff: 0 hits), so a product cannot default a line's tax. |
| CRM | SCOPE application families | Partial | `backend/internal/models/crm_methods.go:50`, `backend/modules/crm/data/views.xml:398`, `frontend/e2e/crm.spec.ts:30` | Lead model, stages, teams, tags, lost reasons, pipeline action. `convert_opportunity`, `action_set_won`, `action_set_lost`, `action_new_quotation` are registered, but no view button invokes them. e2e is list plus create only. |
| Sales | SCOPE application families | Partial | `backend/internal/models/methods.go:40`, `backend/modules/sales/data/views.xml:52`, `backend/modules/sales/sales_test.go:93` | confirm, cancel, lock, unlock and invoice wizard are registered. Order has no `invoice_status`/`invoice_ids`; no send-quotation step; order-line editor omits `tax_id`; local line test asserts tax is 0. |
| Inventory | SCOPE application families | Partial | `backend/internal/models/inventory_methods.go:53`, `backend/modules/inventory/data/views.xml:202`, `backend/modules/inventory/inventory_test.go:13` | confirm, assign, validate, cancel, backorder and return wizard are registered; reservation logic at `inventory_methods.go:241`. `stock.picking` has only kanban and calendar views in the module (no list or form arch). Local tests are registration and pure helpers. |
| Accounting/Invoicing | SCOPE application families | Partial | `backend/internal/models/account_move_methods.go:44`, `backend/internal/models/account_partial_reconcile.go:26`, `backend/modules/accounting/data/actions.xml:7` | Post, cancel, payment post/cancel/draft, register wizard and partial reconcile exist. Only four window actions (account, journal, move, move line): no menu for payments, taxes or terms. No credit note/reversal, no manual reconcile, no `button_draft` method. |
| Taxes (percent and fixed, tax_ids on lines, computed totals) | decision 2026-09-16 | Partial | `backend/modules/accounting/models.go:603`, `backend/modules/sales/logic.go:165`, `backend/internal/models/sale_invoice_methods.go:356` | Invoice-line compute handles percent, price-included percent and fixed (`models.go:621`). Sale-line and sale-invoice header read percent only (`logic.go:165`, `sale_invoice_methods.go:322`). Receivable debit equals untaxed sum (`sale_invoice_methods.go:356`). No tax UI, no seeded taxes. |
| Project | SCOPE application families | Partial | `backend/modules/project/models.go:79`, `backend/modules/project/data/actions.xml:1`, `frontend/e2e/project.spec.ts:60` | project, stage, task, dependencies, privacy rules, kanban/graph/pivot. `state` and `priority` declare no options. e2e is list plus create. |
| Project assignees (user_ids many2many) | decision 2026-09-19 | Complete | `backend/modules/project/models.go:60`, `backend/modules/project/project_test.go:142` | Test pins type, relation, label, junction and absence of `user_id`. Migration `000010_task_user_ids.up.sql` moves data. |
| Project timesheets | decision (timesheets OUT) | Excluded | `docs/compatibility/SCOPE.md:83` | Owner decision; no `account.analytic.line` or `hr_timesheet` model exists. |
| Scenario 6: lead to quotation to order | SCOPE scenario 6 | Partial | `backend/internal/models/crm_methods.go:291`, `backend/internal/models/methods.go:40`, `backend/internal/compatdiff/crm_differential_test.go:17` | Code path exists end to end. First missing step: a user cannot trigger `action_new_quotation` or `action_confirm` (no buttons). The only full-flow proof is a skipped differential. |
| Scenario 7: receipt, reservation, delivery, return | SCOPE scenario 7 | Partial | `backend/internal/models/inventory_methods.go:241`, `backend/internal/models/inventory_methods.go:1227`, `backend/internal/compatdiff/stock_receipt_differential_test.go:45` | Receipt create needs a form with move lines, which the module does not ship; validate and return are reachable by API only; proof is differential (skipped). |
| Scenario 8: invoice post, payment, reconciliation | SCOPE scenario 8 | Partial | `backend/internal/models/account_move_methods.go:44`, `backend/internal/models/account_payment_register_methods.go:33`, `backend/internal/compatdiff/account_lifecycle_end_to_end_differential_test.go:28` | Untaxed invoices flow to paid. First defect: a taxed invoice's receivable line is ex-tax. The payment differentials use empty `tax_id`. No bank-statement reconcile and no credit notes. |
| Scenario 9: project task/activity flow (timesheet part N/A) | SCOPE scenario 9 | Partial | `backend/internal/models/mail_methods.go:94`, `backend/modules/project/migrations/000009_project_followers_only_rules.up.sql:1`, `frontend/e2e/chatter-activity.spec.ts:51` | Tasks are mail threads (chatter and activities render on `project.task`). The activity e2e drives `res.partner`, not a task. Task state has no option list. Timesheet leg excluded. |
| MATRIX APP-CRM/SALE/STOCK/ACC/PROJ-001 | MATRIX APP-* | Partial | `backend/internal/compatdiff/sale_end_to_end_differential_test.go:35`, `backend/internal/models/crm_methods_test.go:12` | Five rows, all pointers to differential tests that cannot run on this host. See Ledger contradictions for what the code adds. |
| coop.* family (7 models, godo-only) | owner decision (deliberate extension) | Partial | `backend/cmd/server/main.go:39`, `backend/modules/cooperative/models/cooperative_models.go:30`, `backend/modules/cooperative/__manifest__.json:7` | Wired: blank-imported by the server and CLI, 7 models, 17 view, 14 action and 22 menu records. Reachable once installed. No behaviour methods (data model plus CRUD only), no module tests, no e2e. Not scored as a gap. |

## Gaps

### G1. No UI path to run any business transition — P0
- **What is missing:** the module views contain no `<button>` elements, the view parser does not read them, and the client's `callMethod` is an unimplemented stub. The only transition UI is `WorkflowButtons`, which needs an `ir.workflow` row. None is seeded for `sale.order`, `stock.picking`, `account.move`, `account.payment` or `crm.lead`. So confirm, validate, post, register payment, convert and set-won exist as API methods but a web user cannot invoke them.
- **Evidence:** `grep -rn "<button" backend/modules` returned 0 hits. `frontend/src/services/model/modelService.ts:57` (callMethod logs "not implemented"). `frontend/src/pages/ModelForm.tsx:286` (the only transition surface). `grep -rln ir_workflow backend/modules` shows only `base` model and migration files, no seed rows.
- **Why it matters:** blocks scenarios 6, 7, 8 for a UI user, and so every transactional flow of the included applications. T4 recorded the same cause as a P2 arch-parser gap (`docs/completeness/views-and-web-client.md`); at application level it is a P0.
- **Size:** M. Add a button element to the arch parser and form renderer that calls `call_kw`, then add buttons to about 8 forms (or seed workflows).

### G2. Taxed sale invoices book the receivable ex-tax — P0
- **What is missing:** the invoice header carries `amount_tax` and `amount_total` with tax (`sale_invoice_methods.go:241`), but the receivable (payment term) line debits `credited`, the sum of untaxed line credits. godo posts no tax line. Residual and payment state are computed from receivable lines, so the amount due excludes tax and the invoice reads `paid` once the untaxed part is settled. The code's own comment records this as a divergence.
- **Evidence:** `backend/internal/models/sale_invoice_methods.go:211` (comment: no tax display line), `:289`, `:291` (`credited += credit` where `credit := subtotal`), `:356` (`"debit": roundCurrency(credited)`); `backend/internal/models/account_partial_reconcile.go:174` (residual summed over receivable lines).
- **Why it matters:** taxes are an in-scope owner decision and scenario 8 (post, pay, reconcile) gives a wrong amount due for any taxed order. The payment lifecycle and register differentials pass an empty `tax_id` (`backend/internal/compatdiff/account_lifecycle_end_to_end_differential_test.go:342`, `backend/internal/compatdiff/account_payment_register_differential_test.go:348`). A taxed sale line exists in `backend/internal/compatdiff/account_tax_differential_test.go:605`; I did not read whether it pays the invoice and checks the residual.
- **Size:** M. Create tax and receivable-total lines at invoice creation and let the ledger carry the tax account.

### G3. Fixed taxes ignored on sale lines and sale invoices — P1
- **What is missing:** `account.move.line` computes percent, price-included and fixed taxes. The sale order line compute and the sale-to-invoice header read only `amount_type = 'percent'`. A fixed tax on a sale line adds 0 to `price_tax`/`amount_tax`, and on the invoice the line total (computed by the move-line rule) and header disagree. The code says fixed and group taxes are "carried but contribute 0". Price-included taxes are also ignored on the sale side.
- **Evidence:** `backend/modules/sales/logic.go:165`, `backend/internal/models/sale_invoice_methods.go:322` and `:426`, versus `backend/modules/accounting/models.go:621`.
- **Why it matters:** decision 2026-09-16 puts percent and fixed taxes in scope.
- **Size:** S to M. Reuse `accountLineBaseAndTax` from the sale side.

### G4. Taxes cannot be created or applied from the UI — P1
- **What is missing:** accounting ships four window actions (account, journal, move, move line); there is no action or menu for `account.tax`, `account.payment` or payment terms. `account.tax` access is read-only for Internal User; create/write/unlink were left for groups godo "does not model yet". The sale order-line editor lacks `tax_id`, `product.product` lacks `taxes_id`, and no tax rows are seeded.
- **Evidence:** `backend/modules/accounting/data/actions.xml:7`, `:16`, `:25`, `:34`; `backend/modules/sales/data/views.xml:52` through `:61` (no `tax_id`); `backend/modules/accounting/migrations/000011_account_tax.up.sql:49` (comment on read-only access).
- **Why it matters:** the in-scope tax feature is reachable only through the API.
- **Size:** M.

### G5. No always-run test covers a full stateful flow — P1
- **What is missing:** the confirm-to-delivery, validate, return, post, register-payment and reconcile paths are tested only by differential files that skip without the reference, plus pure helpers (balance message, line sides, return locations). No local DB test calls `button_validate`, `action_post`, `action_confirm` or `create_invoices`. The one DB-backed sale line test asserts tax is 0 with the comment "godo has no tax model", which is stale.
- **Evidence:** `grep -rln "button_validate|validatePicking|action_post|action_confirm|create_invoices" --include=*_test.go backend` outside compatdiff returned only helper tests. `backend/internal/models/inventory_methods_test.go:20`, `backend/modules/sales/sales_test.go:123` and `:157`, skip at `backend/internal/compatdiff/stock_receipt_differential_test.go:51`.
- **Why it matters:** with the reference gone, a regression in any scenario would pass CI.
- **Size:** M. Add DB-backed Go tests that drive the registered methods directly.

### G6. stock.picking has no list or form view — P1
- **What is missing:** the inventory module defines kanban and calendar for `stock.picking` and nothing else, although the action asks for `list,kanban,form,calendar`. The picking form with its move lines (`move_ids`) is not shipped. Whether the generic fallback renders an editable one2many for moves is not shown by e2e.
- **Evidence:** `backend/modules/inventory/data/views.xml:202` and `:237` are the only `stock.picking` views; `backend/modules/inventory/migrations/000009_stock_picking_kanban_calendar.up.sql:10` sets the view mode.
- **Why it matters:** receipt creation (first step of scenario 7) has no designed form.
- **Size:** S to M.

### G7. Invoicing ignores the line discount and supports only one invoice method — P1
- **What is missing:** invoice lines use `quantity * price_unit` with no discount (0 hits for "discount" in `sale_invoice_methods.go`), though the order line carries `discount`. The wizard rejects any `advance_payment_method` other than "delivered" (no percentage or fixed down payments), and "delivered" invoices ordered minus invoiced quantity, not delivered quantity.
- **Evidence:** `backend/internal/models/sale_invoice_methods.go:289`, `:93`, `:420`.
- **Why it matters:** a discounted order is over-invoiced.
- **Size:** S.

### G8. Project task state and priority carry no options — P1
- **What is missing:** `state` and `priority` are declared as selections with no values, so nothing validates writes and the field list cannot present Done, Cancelled or the priority options. A test pins them as deliberately unannotated until stored values are migrated.
- **Evidence:** `backend/modules/project/models.go:70` and `:72`; `backend/modules/base/models/base_models_test.go:96` and `:122`; `backend/internal/orm/operations/selection_validation.go:26` (empty selection skips validation).
- **Why it matters:** the task lifecycle's final states are not selectable from options. How the client renders an option-less selection is `[UNVERIFIED]`.
- **Size:** S to M, because it needs a data migration.

### G9. No credit notes, manual reconcile or bank-statement reconcile — P2
- **What is missing:** `account.move` has `action_post` and `button_cancel` only. There is no `button_draft` method, reversal (`account.move.reversal`), or manual reconcile. `in_payment` is never emitted.
- **Evidence:** `backend/internal/models/account_move_methods.go:44` and `:227`; `grep -rn "action_reverse|account.move.reversal|button_draft" --include=*.go backend/modules backend/internal` outside tests and compatdiff: only comments at `account_move_methods.go:218` and `:265`; `backend/internal/models/account_partial_reconcile.go:150`.
- **Why it matters:** a posted invoice cannot be credited or the receivable matched by hand.
- **Size:** M.

### G10. CRM to quotation hand-off is a context-only action — P2
- **What is missing:** `action_new_quotation` returns a window action with `default_*` values. `team_id`, campaign, medium, source and tags are not carried (no matching sale columns), the reference's search default is omitted, and `crm` does not depend on `sales`.
- **Evidence:** `backend/internal/models/crm_methods.go:285` through `:289`, `:319`; `backend/modules/crm/__manifest__.json:7`; `backend/modules/sales/models.go:19`.
- **Why it matters:** scenario 6 loses attribution data on conversion.
- **Size:** S.

### G11. Chatter and the thread mixin cover five models only — P2
- **What is missing:** `mailThreadModels` lists partner, lead, order, project and task. `stock.picking`, `account.move` and `account.payment` are threads in the reference but not here, and the UI list in `ModelForm.tsx` omits `project.project`.
- **Evidence:** `backend/internal/models/mail_methods.go:94`; `frontend/src/pages/ModelForm.tsx:11`.
- **Why it matters:** no follower/notification trail on delivery or invoice documents.
- **Size:** S.

### G12. coop.* has no tests of its own — P2
- **What is missing:** the family is wired and reachable but has no module, backend or e2e tests (only the registry differentials import it).
- **Evidence:** `backend/cmd/server/main.go:39`; `find backend/modules/cooperative -name "*_test.go"` returned 0 files.
- **Why it matters:** deliberate extension, so this is hygiene rather than a scope gap.
- **Size:** S.

## Strengths worth keeping
- Business logic is substantial and carefully documented against the reference: reservation, backorder and return logic (`backend/internal/models/inventory_methods.go:241`, `:1227`), partial reconcile with payment-state recompute (`account_partial_reconcile.go:26`, `:157`), sale-to-delivery creation (`sale_stock_methods.go:76`).
- Selection validation is annotated for the shared inventory and accounting fields and tested (`backend/modules/inventory/inventory_test.go:81`).
- Project access rules (followers-only) and assignees are modelled and tested (`backend/modules/project/migrations/000009_project_followers_only_rules.up.sql:1`, `project_test.go:142`).
- Strong differential coverage exists for every scenario; it would regain value if the reference returned (98 files in `backend/internal/compatdiff`).
- Moves and invoices have unlink and cancel guards (`backend/modules/inventory/unlink_guards.go:17`).
- Install-time seeding gives usable picking types and a minimal chart (`backend/modules/inventory/migrations/000002_stock_picking.up.sql:68`).

## Ledger contradictions
- APP-PROJ-001 evidence describes `project.task.user_id`, `date_start` and `progress` as present and "deliberately left". The code now declares `user_ids` and no `date_start`/`progress` (`backend/modules/project/models.go:60`, comment at `:62`). The row is stale history, consistent with its append-only column, not a status error.
- APP-SALE-001 and APP-ACC-001 are "Differentially verified", yet that proof cannot run on this host, and the payment-side differentials use untaxed lines (G2, G5).
- `backend/modules/sales/sales_test.go:123` says "godo has no tax model", which contradicts `backend/modules/accounting/models.go:107`.

## Unverified
- Whether the generic client renders a usable `stock.picking` form with editable move lines, and how it renders the option-less `project.task.state`. Verify with a browser session on a running stack.
- Whether the taxed differential at `backend/internal/compatdiff/account_tax_differential_test.go:605` covers payment and residual (not read past its setup).
- Whether the differentials still pass: they need the pinned reference, which is absent. Verify by restoring the reference and running `backend/internal/compatdiff`.
- Whether `WorkflowButtons` could carry confirm and post if workflows were seeded by hand (engine code at `backend/internal/workflow/engine.go` was not read end to end).
- The coop views' rendering and its security groups (read counts only).
