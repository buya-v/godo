# GODO Development Plan

**Created:** January 2026
**Last Updated:** January 11, 2026
**Status:** Active Development - Phase 3, 4, 5 & 6 (In Progress)

---

## Executive Summary

GODO is approximately **88% complete** as a core ERP platform. The foundation is solid with:
- ✅ Complete ORM with relational fields (One2many, Many2many)
- ✅ Security system (access rights, record rules, field access)
- ✅ Module system with discovery and installation
- ✅ REST + JSON-RPC API
- ✅ React frontend with Material-UI
- ✅ Multi-company and i18n support
- ✅ E2E test suite with Playwright
- ✅ Comprehensive UX features (favorites, inline edit, quick create, filter chips)
- ✅ View type switcher and multiple view types
- 🔄 Module scaffolds for CRM, Sales, Inventory, Accounting, Project

**Key gaps:** Test coverage (~60% vs 80% target), workflow engine implementation, module completion.

---

## Phase 1: Stabilization & Polish ✅ COMPLETE

Focus: Fix remaining bugs and polish existing features.

### 1.1 Module System Fixes
- [x] **Module uninstall data cleanup** - Removes menus, actions, access rights, field access, record rules, fields, models, views, server actions, translations
  - File: `backend/internal/modules/installer.go` (`removeModuleData` function)
- [x] **Dependency chain validation** - Prevents uninstall if dependents exist
  - File: `backend/internal/modules/installer.go` (`findDependents` function)
- [x] **Module upgrade workflow** - Detect version changes and run migrations
  - File: `backend/internal/modules/installer.go` (Upgrade, CheckForUpgrades, UpgradeAll)
  - File: `backend/internal/modules/state.go` (GetInstalledVersion, UpdateLatestVersion)
  - File: `backend/internal/modules/version.go` (CompareVersions, IsNewerVersion)
  - File: `backend/internal/modules/hooks.go` (PreUpgrade, PostUpgrade hooks)

### 1.2 Security Enforcement
- [x] **Field-level write protection** - Blocks writes to restricted fields
  - File: `backend/internal/orm/operations/write.go:52-74`
  - File: `backend/internal/orm/operations/create.go:50-54`
- [x] **Field filtering in API responses** - Filters restricted fields from read output
  - File: `backend/internal/orm/operations/read.go:94-125`
- [x] **Audit failed access attempts** - Logs user_id, model, permission, groups when access denied
  - File: `backend/internal/security/service.go` (CheckAccess, CheckFieldAccess)

### 1.3 Error Handling
- [x] **Include field names in validation errors** - All validation errors include field names
  - File: `backend/internal/api/rest/validation.go:59,70`
  - File: `backend/internal/orm/operations/create.go:309`
- [x] **User-friendly error responses** - Translate internal errors
  - File: `backend/internal/api/rest/errors.go`
  - Maps PostgreSQL errors, constraint violations, access denied to user-friendly messages
  - Includes error codes, field names, and actionable suggestions
- [x] **Remove panic usage in production code** - Only MustXxx functions panic (idiomatic Go)
  - `config.Get()` has `GetOrNil()` alternative
  - `registry.MustGet()` has `Get()` alternative

### 1.4 Frontend Polish
- [x] **Loading states** - Ensure all async operations show loading indicators
  - Already implemented in ListView with CircularProgress
- [x] **Error boundaries** - Catch and display React errors gracefully
  - File: `frontend/src/components/ErrorBoundary.tsx`
  - Wrapped in `frontend/src/App.tsx` at two levels
- [x] **Form validation** - Client-side validation before API calls
  - File: `frontend/src/components/FormView.tsx` (email, URL, number, phone validation)
- [x] **Mobile responsiveness** - Test and fix mobile layouts
  - Fixed DynamicNavigation with hamburger menu on mobile
  - File: `frontend/src/components/DynamicNavigation.tsx`

---

## Phase 2: Developer Experience ✅ COMPLETE

Focus: Make it easier to develop with and on GODO.

### 2.1 CLI Tool Enhancement
Current: `backend/cmd/godo/` has comprehensive CLI

- [x] `godo scaffold <name>` - Create new module structure
  - File: `backend/cmd/godo/scaffold.go`
- [x] `godo model add <module> <model>` - Add model to module
  - File: `backend/cmd/godo/model.go`
- [x] `godo field add <model> <field> <type>` - Add field to model
  - File: `backend/cmd/godo/field.go`
- [x] `godo migrate create <name>` - Create migration files
- [x] `godo migrate up` - Run pending migrations
- [x] `godo migrate down <migration>` - Rollback last migration
  - File: `backend/cmd/godo/migrate.go`
- [x] `godo shell` - Interactive REPL with database access
  - File: `backend/cmd/godo/shell.go`
- [x] `godo test [package]` - Run tests with coverage report
  - Supports: verbose, coverage, HTML report, watch mode, race detector, functional tests, UAT tests
  - File: `backend/cmd/godo/test.go`
- [x] `godo module upgrade [name]` - Upgrade modules (or all)
- [x] `godo module check-upgrades` - Check for available upgrades
  - File: `backend/cmd/godo/module.go`
- [x] `godo db reset` - Reset database
  - File: `backend/cmd/godo/db.go`
- [x] `godo user create` - Create users
  - File: `backend/cmd/godo/user.go`

### 2.2 Development Workflow
- [x] **Hot reload** - Restart backend on code changes
  - Uses `air` for automatic rebuilds on file changes
  - Run `make dev` or `make watch` from backend directory
  - Install tools with `make install-tools`
  - Config: `backend/.air.toml`
- [x] **SQL logging** - Debug mode with query logging
  - `DB_LOG_QUERIES=true` logs all SQL queries at debug level
  - `database.slow_query_threshold` (default 100ms) logs slow queries as warnings
  - File: `backend/internal/db/pool.go`
- [x] **Request inspector** - Log request/response bodies
  - `LOG_REQUEST_BODY=true` and `LOG_RESPONSE_BODY=true` to enable
  - Masks sensitive data (passwords, tokens, API keys)
  - File: `backend/internal/api/middleware/logging.go`
- [x] **Seed data command** - `godo seed` to populate test data
  - `godo seed demo` - small demo dataset
  - `godo seed users/partners/products [count]` - generate specific data
  - File: `backend/cmd/godo/seed.go`

### 2.3 Documentation
- [x] **Module development guide** - Step-by-step tutorial
  - File: `docs/development/MODULE_DEVELOPMENT.md` (comprehensive, 600+ lines)
  - Covers: module structure, models, views, security, hooks, testing
- [x] **API client examples** - Python, JavaScript, curl
  - File: `docs/api/CLIENT_EXAMPLES.md`
  - Covers: curl, Python (sync/async), TypeScript, React hooks, JSON-RPC
- [x] **Architecture overview** - System design document
  - File: `docs/architecture/` (contains comparison and analysis docs)
  - File: `docs/GETTING_STARTED.md` (onboarding guide)
- [x] **API reference** - REST and JSON-RPC endpoints
  - File: `docs/api/API_REFERENCE.md`
- [x] **CLI reference** - All godo commands documented
  - File: `docs/development/CLI_REFERENCE.md`
- [x] **Contribution guidelines** - Code style, PR process
  - File: `CONTRIBUTING.md`
  - Covers: setup, code style, git workflow, testing, module dev

---

## Phase 3: Testing & Quality 🔄 IN PROGRESS

Focus: Increase test coverage and reliability.

### 3.1 Backend Test Coverage
Current: ~45%, Target: 80%

**Completed (80%+ coverage):**
- [x] `internal/orm/registry/` - 100% coverage
- [x] `internal/orm/field/` - 100% coverage
- [x] `internal/orm/field/types/` - 100% coverage
- [x] `internal/config/` - 98.4% coverage
- [x] `internal/api/jsonrpc/` - 94.9% coverage
- [x] `internal/orm/computed/` - 81.9% coverage

**Good Progress (60-80% coverage):**
- [x] `internal/orm/translation/` - 76.3% coverage
- [x] `internal/security/` - 75.5% coverage

**In Progress:**
- [ ] `internal/auth/` - 55.0% coverage (target: 80%)
- [ ] `internal/orm/domain/` - 46.1% coverage (target: 80%)
- [ ] `internal/modules/` - 44.9% coverage (target: 60%)
- [ ] `internal/orm/operations/` - 36.1% coverage (target: 80%)
  - New: `create_coverage_test.go` added for One2many, Many2many, company assignment tests
- [ ] `internal/api/rest/` - 26.7% coverage (target: 60%)

**Completed:**
- [x] **N+1 Query Optimization** - Batch loading for relation fields implemented
  - File: `backend/internal/orm/operations/read.go`
- [x] **Many2many field handling fix** - Extract many2many before INSERT, process after
  - File: `backend/internal/orm/operations/create.go`

**Test Infrastructure:**
- [x] Test database setup (Docker postgres_test on port 5433)
- [x] Environment variable configuration in test scripts
- [x] Sequential test execution to avoid isolation issues

Add tests for:
- [ ] Edge cases (empty inputs, nulls, special characters)
- [ ] Concurrent access (race conditions)
- [ ] Large datasets (pagination, performance)
- [ ] Error conditions (network failures, invalid data)

### 3.2 Frontend Tests
- [x] **Component tests** - Tests added for key components
  - `ActiveFilterChips.test.tsx` - 276 lines of tests
  - `Many2oneSelect.test.tsx` - 94 lines of tests
  - `QuickCreateDialog.test.tsx` - 261 lines of tests
- [ ] **Unit tests** - Add more Vitest tests for utilities and hooks
- [ ] **More E2E scenarios** - Current: 12, Target: 30
  - User management flow
  - Module install/uninstall
  - Access rights management
  - Multi-company switching
  - i18n language switching

### 3.3 Performance Testing
- [ ] **Benchmark suite** - Measure API response times
- [ ] **Load testing** - Simulate concurrent users
- [ ] **Memory profiling** - Check for leaks
- [x] **Query analysis** - N+1 fixed with batch loading

---

## Phase 4: Feature Completion 🔄 IN PROGRESS

Focus: Complete partially implemented features.

### 4.1 i18n Enhancements
- [ ] **Date formatting** - Per-locale date display
- [ ] **Number formatting** - Decimal/thousand separators
- [ ] **Currency formatting** - Symbol, position, precision
- [ ] **Translation UI** - Manage translations in frontend
- [x] **Missing translation handling** - Fallback implemented with logging hook
  - File: `backend/internal/i18n/translator.go`

### 4.2 Static Asset System
- [x] **Default views migration** - Added migration 000016 for default views
- [ ] **Module assets** - Load CSS/JS from `module/static/`
- [ ] **Asset bundling** - Combine for production
- [ ] **Cache busting** - Version hashes in filenames
- [ ] **Image handling** - Module icons, user avatars

### 4.3 Advanced Views
Current views: List, Form, Calendar, Graph, Pivot, Kanban, Gantt

**Completed:**
- [x] **Record Reordering** - Drag-drop reordering with custom sequence support
  - File: `frontend/src/components/SortableListView.tsx`
  - File: `backend/internal/api/rest/router_reorder.go`
- [x] **Grouped List View** - Group records by field values
  - File: `frontend/src/components/GroupedListView.tsx`
- [x] **Inline Editing** - Edit cells directly in list view
  - File: `frontend/src/components/InlineEditCell.tsx`
- [x] **View Type Switcher** - Switch between list/form/kanban/etc.
  - File: `frontend/src/pages/DynamicModelRoute.tsx`

**In Progress:**
- [ ] **Calendar** - Drag-drop event moving
- [ ] **Graph** - More chart types (pie, donut, area)
- [ ] **Pivot** - Export to Excel
- [ ] **Kanban** - Drag-drop between stages (partial - needs polish)

### 4.4 Search & Filtering
- [x] **Saved filters** - User can save and reuse search criteria
  - File: `backend/internal/api/rest/router.go` (SetupFilterRoutes)
- [x] **Global search** - Search across multiple models
  - File: `backend/internal/api/rest/router.go` (SetupSearchRoutes)
  - File: `frontend/src/components/GlobalSearch.tsx`
- [ ] **Full-text search** - PostgreSQL FTS integration
- [x] **Recent records** - Quick access to recently viewed
  - File: `backend/internal/api/rest/router.go` (SetupRecentRoutes)
- [x] **Favorites** - Star/unstar records for quick access
  - File: `backend/internal/api/rest/router_favorites.go`
  - File: `frontend/src/components/FavoriteButton.tsx`
  - File: `frontend/src/components/FavoritesList.tsx`
  - Database: Migration 000017 for favorites table
- [x] **Active Filter Chips** - Visual display of active filters
  - File: `frontend/src/components/ActiveFilterChips.tsx`

### 4.5 UX Enhancements ✅ NEW SECTION
- [x] **Quick Create Dialog** - Create records without leaving current view
  - File: `frontend/src/components/QuickCreateDialog.tsx`
- [x] **Many2one Select** - Enhanced relation picker with search
  - File: `frontend/src/components/Many2oneSelect.tsx`
- [x] **Import Dialog** - CSV/data import UI
  - File: `frontend/src/components/ImportDialog.tsx`
- [x] **Keyboard Shortcuts** - Global keyboard navigation
  - File: `frontend/src/hooks/useKeyboardShortcuts.ts`
  - File: `frontend/src/components/KeyboardShortcutsDialog.tsx`
- [x] **Draggable Table Rows** - Reorder via drag-and-drop
  - File: `frontend/src/components/DraggableTableRow.tsx`

---

## Phase 5: CRM Module 🔄 IN PROGRESS

Current: Database schema complete, Go models started, needs views and UI.

### 5.1 Database Schema ✅ COMPLETE
- [x] **CRM migrations** - Comprehensive schema in place
  - File: `backend/modules/crm/migrations/000001_create_tables.up.sql`
  - Tables: crm_lead, crm_stage, crm_activity, crm_team, crm_tag, crm_lost_reason, crm_activity_type
  - Includes: indexes, triggers, default data (stages, activity types, lost reasons, tags)

### 5.2 Go Models 🔄 PARTIAL
- [x] **Basic models registered** - Lead, Stage, Activity
  - File: `backend/modules/crm/models.go`
- [ ] **Complete model registration** - Add Team, Tag, LostReason, ActivityType models to match migrations
- [ ] **Add `__manifest__.json`** - Module metadata and dependencies

### 5.3 Contact Management
- [ ] **Contact types** - Individual, company, mixed
- [ ] **Contact hierarchy** - Parent company relationships
- [x] **Tags/categories** - Database schema ready (crm_tag, crm_lead_tag_rel)
- [ ] **Contact merge** - Deduplicate contacts

### 5.4 Lead Pipeline
- [x] **Lead model** - Name, source, expected revenue, probability (in DB)
- [x] **Pipeline stages** - New, Qualified, Proposition, Negotiation, Won, Lost (seeded)
- [ ] **Stage progression** - Move leads through pipeline (UI needed)
- [ ] **Conversion** - Lead to opportunity to customer

### 5.5 Activity Tracking
- [x] **Activity types** - Email, Call, Meeting, To-Do, Upload (seeded)
- [ ] **Activity scheduling** - Due dates, reminders (schema ready)
- [ ] **Activity logging** - Track completed activities
- [ ] **Activity on timeline** - Visual history

### 5.6 Analytics
- [ ] **Pipeline report** - Value by stage
- [ ] **Win/loss analysis** - Conversion rates
- [ ] **Sales funnel** - Lead to close visualization
- [ ] **Forecasting** - Expected revenue by period

---

## Phase 6: Enterprise Features 🔄 STARTED

### 6.1 Workflow Engine 🔄 SCAFFOLDED
- [x] **Engine scaffold** - Basic structure in place
  - File: `backend/internal/workflow/engine.go`
  - Defines: State, Transition, Workflow structs
  - Implements: ExecuteTransition, GetAvailableTransitions (stub)
- [ ] **State machine** - Define states and transitions (needs domain evaluation)
- [ ] **Approval flows** - Multi-level approvals
- [ ] **Conditions** - Transition guards (domain-based) - stub exists
- [ ] **Actions** - Auto-actions on state change - stub exists
- [ ] **Notifications** - Email/in-app on transitions

### 6.2 Reporting System
- [ ] **Report builder** - Drag-drop report design
- [ ] **PDF generation** - wkhtmltopdf or similar
- [ ] **Scheduled reports** - Cron-based delivery
- [ ] **Email delivery** - Send reports to users

### 6.3 Integration APIs
- [ ] **Webhooks (outgoing)** - Trigger on record changes
- [ ] **Webhooks (incoming)** - Receive external events
- [ ] **OAuth2 provider** - Let external apps authenticate
- [ ] **API versioning** - /api/v2 with breaking changes

### 6.4 Data Import/Export
- [x] **CSV import** - Upload and map fields (backend ready)
  - File: `backend/internal/api/rest/router.go` (Import handler)
- [x] **Import UI** - Frontend dialog
  - File: `frontend/src/components/ImportDialog.tsx`
- [ ] **Excel import/export** - xlsx support
- [ ] **Duplicate detection** - Find and merge duplicates
- [ ] **Batch processing** - Handle large imports async

---

## Phase 7: Additional Modules 🔄 SCAFFOLDED

### Sales Module 🔄 MODELS STARTED
**Depends on:** base, product, crm
- [x] **Model definitions** - SaleOrder, SaleOrderLine
  - File: `backend/modules/sales/models.go`
- [ ] **`__manifest__.json`** - Module metadata
- [ ] **Migrations** - Database schema
- [ ] **Views** - List, form, kanban views
- [ ] **Pricing rules and discounts**
- [ ] **Order confirmation workflow**
- [ ] **Invoice generation**

### Inventory Module 🔄 MODELS STARTED
**Depends on:** base, product
- [x] **Model definitions** - StockLocation, StockMove, StockQuant
  - File: `backend/modules/inventory/models.go`
- [ ] **`__manifest__.json`** - Module metadata
- [ ] **Migrations** - Database schema
- [ ] **Views** - Warehouse, location, move views
- [ ] **Inventory adjustments**
- [ ] **Reorder rules**

### Accounting Module 🔄 MODELS STARTED
**Depends on:** base
- [x] **Model definitions** - Account, AccountMove, AccountMoveLine
  - File: `backend/modules/accounting/models.go`
- [ ] **`__manifest__.json`** - Module metadata
- [ ] **Migrations** - Database schema
- [ ] **Views** - Chart of accounts, journal entries
- [ ] **Customer/vendor invoices**
- [ ] **Payment tracking**

### Project Module 🔄 MODELS STARTED
**Depends on:** base
- [x] **Model definitions** - Project, Task, Timesheet
  - File: `backend/modules/project/models.go`
- [ ] **`__manifest__.json`** - Module metadata
- [ ] **Migrations** - Database schema
- [ ] **Views** - Project kanban, task list, Gantt
- [ ] **Time tracking**
- [ ] **Resource allocation**

---

## Technical Debt Tracker

### High Priority
| Issue | Location | Impact | Status |
|-------|----------|--------|--------|
| ~~Module uninstall doesn't clean data~~ | `installer.go` | ~~Data pollution~~ | ✅ Fixed |
| ~~Panic in MustGet~~ | `registry.go` | ~~Crash risk~~ | ✅ Fixed (Get alternative) |
| Computed field errors silently logged | `create.go` | Data inconsistency | Open |
| New modules missing `__manifest__.json` | `modules/*/` | Module won't load | Open |

### Medium Priority
| Issue | Location | Impact | Status |
|-------|----------|--------|--------|
| ~~Generic validation error messages~~ | `validation.go` | ~~Poor UX~~ | ✅ Fixed |
| ~~Missing field names in errors~~ | `router.go` | ~~Debugging difficulty~~ | ✅ Fixed |
| ~~No query caching~~ | `operations/*.go` | ~~Performance~~ | ✅ Fixed (Batch loading) |
| CRM models don't match migrations | `crm/models.go` | Missing models | Open |
| Workflow engine is stub only | `workflow/engine.go` | Not functional | Open |

### Low Priority
| Issue | Location | Impact | Status |
|-------|----------|--------|--------|
| Hardcoded strings in frontend | various | i18n incomplete | Open |
| No connection pool metrics | `db/pool.go` | Observability | Open |
| Missing index on some FKs | migrations | Query performance | Open |

---

## Performance Targets

| Metric | Current | Target | Method | Status |
|--------|---------|--------|--------|--------|
| API p95 latency | ~150ms | <100ms | Query optimization, caching | Improved |
| Search (1000 records) | ~100ms | <50ms | Pagination, indexes, batch loading | Improved |
| Build time | ~45s | <30s | Parallel compilation | Open |
| Docker image size | ~150MB | <100MB | Multi-stage build | Open |
| Test suite time | ~2m | <1m | Parallel tests | Open |

---

## Milestones

### M1: Stable Release (Phase 1-2) ✅ COMPLETE
- All high-priority bugs fixed
- CLI tool functional
- 70% test coverage (partial - some packages)
- Getting started docs complete

### M2: Feature Complete (Phase 3-4) 🔄 IN PROGRESS (75%)
- 80% test coverage - IN PROGRESS
- i18n mostly working - translation fallback added
- All views polished - Inline edit, grouping, reordering done
- Performance targets met - Batch loading implemented

### M3: CRM Release (Phase 5) 🔄 IN PROGRESS (40%)
- Database schema complete
- Go models partial
- Lead pipeline - needs UI
- Activity tracking - needs UI

### M4: Enterprise (Phase 6) 🔄 STARTED (15%)
- Workflow engine scaffolded
- Reporting system - not started
- Integration APIs - not started
- Import/export - CSV import ready

### M5: Module Ecosystem (Phase 7) 🔄 STARTED (20%)
- Sales, Inventory, Accounting, Project models defined
- All need manifests, migrations, and views

---

## Quick Wins (Do Anytime)

1. ~~**Add request correlation ID**~~ ✅ In `middleware/request_id.go`
2. ~~**Compress API responses**~~ ✅ Gzip enabled in `middleware/compression.go`
3. **Add ETag support** - Cache validation for unchanged data
4. ~~**Bulk operation limits**~~ ✅ MaxBulkOperationSize=1000 in `operations/limits.go`
5. ~~**Health check details**~~ ✅ DB pool stats, GC metrics in `/health` endpoint
6. ~~**API response timing**~~ ✅ X-Response-Time header + slow request logging
7. **Add `__manifest__.json` to new modules** - Quick task, high impact

---

## Recent Changes (January 2026)

### ce6f458 - Comprehensive Platform Features
- Favorites system (button, list, API routes)
- Inline editing in list views
- Grouped list view
- Sortable/draggable rows
- Import dialog
- Keyboard shortcuts enhancement
- Default views migration
- Favorites migration

### cb3b639 - UX Enhancements
- Active filter chips component
- Quick create dialog
- Many2one select with search

### c287b14, 8b52517 - View Type Switcher
- Dynamic model routes support view switching
- Partners and Products pages enhanced

---

## Decision Log

| Date | Decision | Rationale |
|------|----------|-----------|
| Jan 2026 | No GraphQL | REST+JSON-RPC sufficient, reduces complexity |
| Jan 2026 | PostgreSQL only | Focus on one DB, leverage PG features |
| Jan 2026 | Custom ORM | Full control, Odoo compatibility |
| Jan 2026 | JWT auth | Stateless, scalable |
| Jan 2026 | React+MUI | Modern, well-supported |
| Jan 2026 | Scaffold modules early | Define models first, add infra later |

---

## Next Steps (Recommended Priority)

1. **Add `__manifest__.json`** to sales, inventory, accounting, project modules
2. **Complete CRM Go models** to match database schema
3. **Implement workflow engine** domain evaluation and actions
4. **Add CRM views** - Lead pipeline, activity scheduling
5. **Increase test coverage** for auth, domain, operations packages
6. **Add module migrations** for sales, inventory, accounting, project

---

## Resources

- **Odoo reference:** https://www.odoo.com/documentation
- **Go patterns:** https://go.dev/doc/effective_go
- **React patterns:** https://react.dev/learn
- **PostgreSQL docs:** https://www.postgresql.org/docs/current/
