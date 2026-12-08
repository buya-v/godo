# Views, menus and the web client — completeness review

Run 2026-12-08-completeness-review, task T4, fork base c3d68da.

## Verdict
The web client is a working generic ERP front end: menus resolve to window actions, the list/kanban/calendar/graph/pivot toggles are reachable from `ModelView`, forms render arch-driven groups and notebooks, view inheritance is merged at read time, and the relational widgets, import, export, error boundary and i18n all exist with Playwright specs. The weak spot is arch fidelity. Search views are stored but never read by the client, `readonly`/`required` modifiers are honoured only as static literals (only `invisible` is evaluated as an expression), Graph and Pivot ignore their arch, and server/client/report actions from a menu are not executed (a server action only logs "not yet implemented"). A Gantt view and a parallel `src/views/View.tsx` router (with its own FormView/ListView) are dead code: nothing imports them. Most important gap: conditional `readonly`/`required` (and arch-driven search and buttons) are absent, so Odoo-style forms with state-dependent editability behave wrongly. Scope items: 12 complete, 13 partial, 0 missing, 1 excluded/out of scope.

## Scope coverage
| Item | Source | Status | Evidence | Notes |
|---|---|---|---|---|
| Menus | SCOPE §framework 4 | Complete | `frontend/src/components/DynamicNavigation.tsx:225` resolves a menu to its action; `backend/internal/api/rest/menus.go:1`; `frontend/e2e/menu-nav.spec.ts:1` | Menu tree, action binding and navigation read end to end; menu admin pages at `frontend/src/App.tsx:99`. |
| List view | SCOPE §framework 4 | Complete | `frontend/src/pages/ModelView.tsx:856` renders list/grouped list from arch columns (`ModelView.tsx:278`); `frontend/src/components/ListView.test.tsx:1`; `frontend/e2e/view-arch.spec.ts:1` | `column_invisible` served raw (`backend/internal/api/rest/views.go:37`). |
| Form view | SCOPE §framework 4 | Partial | `backend/internal/api/rest/views.go:533` parses groups/notebook/header; `frontend/src/components/FormView.tsx:644`; `frontend/src/components/FormView.test.tsx:1` | No `<button>` arch element is parsed (grep `<button` in `backend/modules/*/data/views.xml` = 0); action buttons come only from `WorkflowButtons` (`frontend/src/pages/ModelForm.tsx:1`). Arch `<button type="object">` and smart buttons absent. |
| Kanban view | SCOPE §framework 4 | Complete | `frontend/src/pages/ModelView.tsx:903`; `frontend/src/views/kanban/KanbanView.test.tsx:1`; `frontend/e2e/view-003-partner-product-kanban.spec.ts:1` | 7 kanban arches in module data. Reachable via toggle. |
| Calendar view | SCOPE §framework 4 | Complete | `frontend/src/pages/ModelView.tsx:933`; `backend/internal/api/rest/views.go:321` (`date_start` from arch); `frontend/src/views/calendar/CalendarView.test.tsx:1`; `frontend/e2e/view-003-calendar-graph-pivot.spec.ts:1` | 5 calendar arches. |
| Graph view | SCOPE §framework 4 | Partial | `frontend/src/views/graph/GraphView.tsx:70` loads rows by `searchRead`; `frontend/src/views/graph/GraphView.test.tsx:1`; `frontend/e2e/view-003-calendar-graph-pivot.spec.ts:20` | Does not read its arch (the spec's own header records it); user picks fields. Reachable via toggle. |
| Pivot view | SCOPE §framework 4 | Partial | `frontend/src/views/pivot/PivotView.tsx:83` uses `read_group`; `frontend/src/pages/ModelView.tsx:923`; `frontend/e2e/view-003-calendar-graph-pivot.spec.ts:20` | No arch use, no unit test file for PivotView (`ls frontend/src/views/pivot` = one file). Only an e2e "opens" check. |
| Search views | SCOPE §framework 4 | Partial | 4 `type=search` arches in `backend/modules/accounting/data/views.xml:69`; client calls `getViewDefinition` only for list/form/calendar (`frontend/src/pages/ModelView.tsx:278`, `:315`, `frontend/src/pages/ModelForm.tsx:71`) | Search arch is never fetched; filters/group-by/search come from the client's own SearchBar, AdvancedSearchDialog, saved filters (`frontend/src/components/SearchBar.test.tsx:1`). No arch `filter_domain`, named filters or `group_by` filters. |
| View inheritance | SCOPE §framework 4 | Complete | `backend/internal/api/rest/views.go:261` calls `modules.CombinedArch` at read time; `backend/internal/modules/view_inheritance.go:328` xpath/position parsing; `backend/internal/modules/view_inheritance_test.go:1`, `view_inheritance_coverage_test.go:1` | Simple XPath subset only (`SimpleXPathParser`, `view_inheritance.go:17`); fallback manual parser at `:390`. |
| Modifiers (invisible/readonly/required) | SCOPE §framework 4 | Partial | `frontend/src/utils/evalModifier.ts:346` evaluates `invisible` expressions; `backend/internal/api/rest/views.go:446` sets `Readonly: f.Readonly == "1" \|\| f.Readonly == "true"` and likewise `Required` | `invisible` is an expression (fail-closed marker `FormView.tsx:644`); `readonly`/`required` expressions such as `state != 'draft'` evaluate to false. `attrs`/`states` not handled. |
| Navigation | SCOPE §framework 10 | Complete | `frontend/src/App.tsx:110` catch-all `DynamicModelRoute`; `frontend/src/pages/DynamicModelRoute.tsx:47`; `frontend/e2e/menu-nav.spec.ts:1`, `frontend/e2e/action-stack.spec.ts:1` | Deep links, view toggles in URL (`ModelView.tsx:554`), list state persistence, command palette. |
| Actions in the client | SCOPE §framework 10 | Partial | `frontend/src/components/DynamicNavigation.tsx:263` window action; `:276` url action; `:284` server action = `console.warn('Server actions not yet implemented')`; `backend/internal/api/rest/actions.go:35` only window/server/url | Window and URL work; menu-bound server action is a no-op; no client action (no `tag` handling) or report-action execution from a menu (reports have their own page `frontend/src/pages/Reports.tsx:101`); window-action `context`/`res_id` not forwarded (`DynamicNavigation.tsx:266` state has only id/domain/viewMode/limit/name). |
| Dialogs | SCOPE §framework 10 | Complete | `frontend/src/components/QuickCreateDialog.test.tsx:1`; `AdvancedSearchDialog.test.tsx:1`; `BulkUpdateDialog.test.tsx:1`; `frontend/src/components/ImportDialog.tsx:1`; `frontend/e2e/bulk-operations.spec.ts:1` | Quick-create, import, bulk update, advanced search, shortcuts. Action `target=new` for window actions not honoured (see Actions row). |
| Error handling | SCOPE §framework 10 | Complete | `frontend/src/components/ErrorBoundary.tsx:16`; `frontend/src/utils/errorHandler.ts:31`; `frontend/src/components/ErrorAlert.test.tsx:1`; `frontend/e2e/console-errors.spec.ts:1` | Boundary at `App.tsx:77`; loud unparsed-modifier marker. |
| Relational widgets: many2one | SCOPE §framework 10 | Complete | `frontend/src/components/Many2oneSelect.tsx:1` (quick create); `Many2oneSelect.test.tsx:1`; `frontend/e2e/relational-widgets.spec.ts:1` | Used at `FormView.tsx:433`. |
| Relational widgets: one2many | SCOPE §framework 10 | Partial | `frontend/src/components/One2manyField.tsx:1`; used at `frontend/src/components/FormView.tsx:509`; `frontend/e2e/relational-widgets.spec.ts:1` | No unit test file for the component; inline sub-views are not arch-driven (nested arch fields parsed at `views.go:441` but no nested form dialog verified). [UNVERIFIED] depth of inline editing. |
| Relational widgets: many2many | SCOPE §framework 10 | Partial | `frontend/src/components/Many2manyField.tsx:1`; `frontend/src/components/FormView.tsx:522`; `frontend/e2e/relational-widgets.spec.ts:1` | No unit test file; tags widget only exercised through e2e. |
| Import | SCOPE §framework 10 | Partial | `frontend/src/services/api.ts:432` `importCSV`; `frontend/src/components/ImportDialog.tsx:1`; `frontend/e2e/import.spec.ts:1` | CSV only; non-CSV rejected client-side. No xlsx, no column mapping preview beyond the dialog [UNVERIFIED depth]. |
| Export | SCOPE §framework 10 | Complete | `frontend/src/services/api.ts:561` `export`; `backend/internal/api/rest/router_export_test.go:1`; `frontend/e2e/export.spec.ts:1` | Export wired and tested at both layers. |
| Localization | SCOPE §framework 10 | Complete | `frontend/src/i18n/index.ts:23` fallback chain; `frontend/src/theme/theme.ts:30` RTL direction; `frontend/src/i18n/locale.test.ts:1`; `frontend/e2e/i18n.spec.ts:1`; `backend/internal/api/rest/router_i18n_format_test.go:1` | Language switcher, locale formats, RTL. UI string coverage per language [UNVERIFIED]. |
| View inheritance and action resolution | SCOPE scenario 4 | Partial | `backend/internal/modules/view_inheritance.go:328`; `backend/internal/api/rest/actions.go:35`; `backend/internal/compatdiff/action_window_differential_test.go:1` | Inheritance half complete and tested; action resolution is window/url/server on the backend only, and the client ignores server actions. Reference differentials cannot run here. |
| MATRIX VIEW-001/002/003 | MATRIX VIEW-* | Partial | `backend/internal/api/rest/views_test.go:1`; `frontend/e2e/view-arch.spec.ts:1`; `frontend/src/views/gantt/GanttView.tsx:1` | Ledger describes list/form/search arch; search arch unused by client. VIEW-003 lists Gantt, which is unreachable (G4). |
| MATRIX WEB-001/002 | MATRIX WEB-* | Partial | `frontend/e2e/relational-widgets.spec.ts:1`; `frontend/src/components/FormView.tsx:197` (onchange call) | Works for generic CRUD and onchange; gaps G1-G3. |
| MATRIX PROD-UI-001 | MATRIX PROD-UI-001 | Complete | `frontend/package.json:1` build script `tsc && vite build`; lazy chunks `frontend/src/pages/ModelView.tsx:50` | Not re-run (no builds in this audit); [UNVERIFIED] by execution. |
| MATRIX E2E-* | MATRIX E2E-* | Partial | `frontend/e2e/login.spec.ts:1`; `frontend/e2e/permissions.spec.ts:1` | 38 spec files, 177 `test(` lines, 5 `skip` mentions (`grep -c 'test.skip\|test.fixme\|.skip(' e2e/*.spec.ts` total). Specs need a live stack; none run here. |
| Gantt view | SCOPE §framework 4 (not listed; code exists) | Excluded | `frontend/src/views/gantt/GanttView.tsx:1` | SCOPE lists no Gantt; the code is unreachable (G4). Counted as out of scope, not scored. |

## Gaps

### G1. Conditional readonly/required modifiers are ignored — P1
- **What is missing:** `readonly`/`required` arch attributes are reduced to a static bool; an expression like `state != 'draft'` becomes false. Only `invisible` is evaluated as an expression. `attrs=` and `states=` are not parsed.
- **Evidence:** `backend/internal/api/rest/views.go:460` (readonly/required reduced to `== "1" || == "true"`), `backend/internal/api/rest/views.go:628`; evaluator exists only for invisible at `frontend/src/utils/evalModifier.ts:346` and `frontend/src/components/FormView.tsx:644`.
- **Why it matters:** forms for posted invoices, confirmed orders and done pickings stay editable, and required-when-state fields are never enforced client-side (scope item "modifiers").
- **Size:** M — the evaluator exists; needs pass-through of expressions, evaluation per field and server-side enforcement parity.

### G2. Search view arch is stored but never consumed — P1
- **What is missing:** the client never fetches `type=search` views; named filters, `filter_domain`, group-by filters and default search values from arch have no effect.
- **Evidence:** `getViewDefinition` callers are only list/form/calendar (`frontend/src/pages/ModelView.tsx:278`, `frontend/src/pages/ModelView.tsx:315`, `frontend/src/pages/ModelForm.tsx:71`); search arches at `backend/modules/accounting/data/views.xml:69` and `backend/modules/inventory/data/views.xml:91`. Searched: `grep -rn "'search'" frontend/src` hits only `services/api.ts`.
- **Why it matters:** SCOPE lists search views as a framework item; users get generic filters instead of module-defined ones.
- **Size:** M — parser for search arch plus a filter/group-by UI bound to it.

### G3. Menu-bound server, client and report actions are not executed — P1
- **What is missing:** from a menu, a server action only logs a warning; there is no client-action (`tag`) support; window-action `context`, `res_id` and `target=new` are not carried to the view.
- **Evidence:** `frontend/src/components/DynamicNavigation.tsx:284`, `frontend/src/components/DynamicNavigation.tsx:266`; backend only handles window/server/url at `backend/internal/api/rest/actions.go:35`.
- **Why it matters:** SCOPE "window, URL, client, server and report actions" and scenario 4's action resolution.
- **Size:** M.

### G4. Dead and unreachable view code (Gantt, `views/View.tsx`) — P2
- **What is missing:** `GanttView` (731 lines) is routed only inside `src/views/View.tsx`, which nothing imports, and `ModelView` has no gantt toggle; `src/views/form` and `src/views/list` are also reachable only through that file. The project action lists `gantt` in `view_mode`, but no gantt arch exists in any module data.
- **Evidence:** `frontend/src/views/View.tsx:13`; `frontend/src/pages/ModelView.tsx:66` (toggles exclude gantt); `backend/modules/project/data/actions.xml:23`. Reachability method: `grep -rnE "views/View|/View'" frontend/src` → 0 importers; `grep -rn "GanttView\|gantt" frontend/src` outside `views/gantt` → only `views/View.tsx`; `grep -rn "views/form\|views/list" frontend/src` outside `src/views` → 0 non-test hits.
- **Why it matters:** about 1,400 lines of untested code (no Gantt test file) that can be mistaken for supported behaviour, and two divergent FormView/ListView implementations.
- **Size:** S to delete; M to wire Gantt if wanted (not in SCOPE).

### G5. Graph and Pivot ignore their arch — P2
- **What is missing:** both load data independently of the arch (field choice is left to the user), so arch-defined measures, groupings and default settings from module data are not honoured.
- **Evidence:** `frontend/src/views/graph/GraphView.tsx:70`, `frontend/src/views/pivot/PivotView.tsx:83`; recorded in `frontend/e2e/view-003-calendar-graph-pivot.spec.ts:20`. PivotView has no unit test.
- **Why it matters:** reporting views differ from the arch the modules ship (3 graph and 3 pivot arches).
- **Size:** M.

### G6. Form arch buttons and smart buttons are not parsed — P2
- **What is missing:** no `<button>` handling in the arch parser; none are shipped in module views; workflow actions are supplied by `WorkflowButtons` instead.
- **Evidence:** `backend/internal/api/rest/views.go:533` (form layout structs have fields/groups/notebook/header only); `grep -c "<button" backend/modules/*/data/views.xml` = 0 for all 8 modules; `frontend/src/pages/ModelForm.tsx:1` imports WorkflowButtons.
- **Why it matters:** `type="object"` buttons (confirm, post, validate) are not expressible in arch; module authors cannot add them.
- **Size:** M.

### G7. Relational widgets and Pivot lack unit tests — P2
- **What is missing:** `One2manyField`, `Many2manyField`, `PivotView`, `ImportDialog` have no unit test files; proof is Playwright only.
- **Evidence:** `ls frontend/src/components | grep -i "one2many\|many2many\|import"` → only the `.tsx` files; `ls frontend/src/views/pivot` → `PivotView.tsx`.
- **Why it matters:** regressions are caught only with a live stack, which does not exist on this host.
- **Size:** S per component.

## Strengths worth keeping
- Read-time `CombinedArch` inheritance: parent arch is never overwritten (`backend/internal/api/rest/views.go:261`), with cycle-guarded tests in `backend/internal/modules/view_inheritance_test.go:1`.
- Fail-closed, visible modifier parse error instead of silent hiding (`frontend/src/components/FormView.tsx:644`).
- Lazy-loaded heavy views and URL-persisted view switching (`frontend/src/pages/ModelView.tsx:50`, `:554`).
- Broad Playwright coverage: 38 spec files with 177 `test(` lines across CRUD, views, chatter, i18n, import/export, permissions.
- 20 backend tests on the view endpoint (`backend/internal/api/rest/views_test.go:1`).

## Ledger contradictions
- VIEW-001 ("list/form/search arch semantics"): search arch is parsed nowhere on the client path (G2); the row's evidence is about list/form fields and relations, so the wording overstates "search".
- VIEW-003 lists "gantt" among verified view types; the code is present but unreachable and no arch exists (G4).
- WEB-001 "Generic client CRUD/navigation | Live-stack Playwright suite" gives no spec, and cannot be re-verified on this host.

## Unverified
- Playwright and vitest results: no suites were run (read-only audit). Verify with `scripts/verify-run.sh` on a live stack.
- Anything needing the pinned Odoo reference (the compatdiff view and action tests) is UNVERIFIED — needs reference.
- Depth of one2many inline editing, import column mapping and per-language UI string coverage: read at file level only.
- `PROD-UI-001`: build not run; verify with `cd frontend && npm run build`.
- Skipped e2e count (5) is from a grep count, not from reading each skip.
