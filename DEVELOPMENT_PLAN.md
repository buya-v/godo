# GODO Development Plan

**Created:** January 2026
**Last Updated:** January 11, 2026 (Comprehensive Review)
**Status:** Active Development - Phase 3, 4, 5 & 6 (In Progress)

---

## Executive Summary

GODO is approximately **85% complete** as a core ERP platform. The foundation is solid with:
- ✅ Complete ORM with relational fields (One2many, Many2many, computed fields)
- ✅ Security system (access rights, record rules, field access)
- ✅ Module system with discovery, installation, and upgrade workflows
- ✅ REST + JSON-RPC API (38+ endpoints)
- ✅ React 18 frontend with Material-UI (50+ components, 7 view types)
- ✅ Multi-company and i18n support
- ✅ E2E test suite with Playwright
- ✅ Comprehensive UX features (favorites, inline edit, quick create, filter chips)
- 🔄 Module scaffolds for CRM, Sales, Inventory, Accounting, Project

**Key gaps identified in comprehensive review:**
1. **Security:** Development mode auth bypass needs production guard
2. **Error handling:** Silent error suppression in ORM relational operations
3. **Test coverage:** ~45% backend, ~15% frontend (target: 80%)
4. **Incomplete modules:** 4 modules have models but no manifests/migrations
5. **Workflow engine:** Stub only, not functional
6. **Frontend type safety:** 23 files use `any` type
7. **Duplicate code:** CRM has unused `models.go` at root level

---

## Critical Issues (Address Immediately)

### Security Issues 🔴

| Issue | Location | Risk | Fix |
|-------|----------|------|-----|
| Auth bypass in dev mode | `middleware/auth.go:26-30` | Unauthenticated access | Add environment check |
| Plaintext password support | `auth/login.go:77-79` | Password exposure | Remove dev fallback |
| Field access default-allow | `field_access.go:55-62` | Inconsistent with model access | Change to default-deny |

### Code Quality Issues 🟠

| Issue | Location | Impact | Fix |
|-------|----------|--------|-----|
| Error suppression `_ = err` | `create.go:128,137,151` | Silent data failures | Log or return errors |
| Error suppression | `write.go:161,183` | Silent update failures | Log or return errors |
| CallMethod not implemented | `router.go:990-997` | Returns 200 with error message | Return 501 or implement |
| Duplicate CRM models.go | `modules/crm/models.go` | Confusion, never called | Delete file |

---

## Phase 1: Stabilization & Polish ✅ COMPLETE

Focus: Fix remaining bugs and polish existing features.

### 1.1 Module System Fixes
- [x] **Module uninstall data cleanup** - Removes menus, actions, access rights, field access, record rules, fields, models, views, server actions, translations
  - File: `backend/internal/modules/installer.go` (`removeModuleData` function)
- [x] **Dependency chain validation** - Prevents uninstall if dependents exist
  - File: `backend/internal/modules/installer.go` (`findDependents` function)
- [x] **Module upgrade workflow** - Detect version changes and run migrations
  - Files: `installer.go`, `state.go`, `version.go`, `hooks.go`

### 1.2 Security Enforcement
- [x] **Field-level write protection** - Blocks writes to restricted fields
- [x] **Field filtering in API responses** - Filters restricted fields from read output
- [x] **Audit failed access attempts** - Logs user_id, model, permission, groups when access denied

### 1.3 Error Handling
- [x] **Include field names in validation errors**
- [x] **User-friendly error responses** - Maps PostgreSQL errors to user-friendly messages
- [x] **Remove panic usage in production code** - Only MustXxx functions panic

### 1.4 Frontend Polish
- [x] **Loading states** - CircularProgress in ListView
- [x] **Error boundaries** - Wrapped in App.tsx at two levels
- [x] **Form validation** - Email, URL, phone, number validation
- [x] **Mobile responsiveness** - Hamburger menu on mobile

---

## Phase 2: Developer Experience ✅ COMPLETE

Focus: Make it easier to develop with and on GODO.

### 2.1 CLI Tool Enhancement
All commands implemented in `backend/cmd/godo/`:
- [x] `godo scaffold <name>` - Create new module structure
- [x] `godo model add <module> <model>` - Add model to module
- [x] `godo field add <model> <field> <type>` - Add field to model
- [x] `godo migrate create/up/down` - Migration management
- [x] `godo shell` - Interactive REPL with database access
- [x] `godo test [package]` - Run tests with coverage report
- [x] `godo module upgrade/check-upgrades` - Module management
- [x] `godo db reset` - Reset database
- [x] `godo user create` - Create users

### 2.2 Development Workflow
- [x] **Hot reload** - Uses `air` for automatic rebuilds
- [x] **SQL logging** - `DB_LOG_QUERIES=true`
- [x] **Request inspector** - `LOG_REQUEST_BODY=true`, masks sensitive data
- [x] **Seed data command** - `godo seed demo/users/partners/products`

### 2.3 Documentation
- [x] Module development guide (`docs/development/MODULE_DEVELOPMENT.md`)
- [x] API client examples (`docs/api/CLIENT_EXAMPLES.md`)
- [x] Architecture overview (`docs/architecture/`)
- [x] API reference (`docs/api/API_REFERENCE.md`)
- [x] CLI reference (`docs/development/CLI_REFERENCE.md`)
- [x] Contribution guidelines (`CONTRIBUTING.md`)

---

## Phase 3: Testing & Quality 🔄 IN PROGRESS

Focus: Increase test coverage and reliability.

### 3.1 Backend Test Coverage
**Current:** ~45%, **Target:** 80%

**Excellent Coverage (80%+):**
- [x] `internal/orm/registry/` - 100%
- [x] `internal/orm/field/` - 100%
- [x] `internal/orm/field/types/` - 100%
- [x] `internal/config/` - 98.4%
- [x] `internal/api/jsonrpc/` - 94.9%
- [x] `internal/orm/computed/` - 81.9%

**Good Coverage (60-80%):**
- [x] `internal/orm/translation/` - 76.3%
- [x] `internal/security/` - 75.5%

**Needs Improvement:**
- [ ] `internal/auth/` - 55.0% (target: 80%)
- [ ] `internal/orm/domain/` - 46.1% (target: 80%)
- [ ] `internal/modules/` - 44.9% (target: 60%)
- [ ] `internal/orm/operations/` - 36.1% (target: 80%)
- [ ] `internal/api/rest/` - 26.7% (target: 60%)
- [ ] `internal/workflow/` - **0% (NO TESTS)** - Critical gap

**Test Infrastructure:**
- [x] Test database setup (Docker postgres_test on port 5433)
- [x] Environment variable configuration
- [x] Table-driven tests pattern used consistently

### 3.2 Frontend Test Coverage
**Current:** ~15% (16/103 files), **Target:** 50%

**Has Tests:**
- [x] `ActiveFilterChips.test.tsx`
- [x] `AdvancedSearchDialog.test.tsx`
- [x] `BulkUpdateDialog.test.tsx`
- [x] `ErrorAlert.test.tsx`
- [x] `FormView.test.tsx`
- [x] `ListView.test.tsx`
- [x] `Many2oneSelect.test.tsx`
- [x] `Navigation.test.tsx`
- [x] `QuickCreateDialog.test.tsx`
- [x] `SearchBar.test.tsx`
- [x] `SuccessAlert.test.tsx`
- [x] `i18n/index.test.ts`
- [x] `i18n/locale.test.ts`
- [x] `utils/apiDebug.test.ts`
- [x] `utils/errorHandler.test.ts`

**Missing Critical Tests:**
- [ ] KanbanView - Complex drag-drop logic
- [ ] CalendarView - Date manipulation
- [ ] GraphView - Chart rendering
- [ ] PivotView - Aggregation logic
- [ ] GanttView - Complex positioning
- [ ] usePermissions hook
- [ ] useKeyboardShortcuts hook
- [ ] Redux slices (recordSlice, viewSlice, uiSlice)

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
- [x] **Missing translation handling** - Fallback with logging

### 4.2 API Completeness
**Implemented Endpoints:**
```
✓ GET/POST/PUT/DELETE /api/v1/:model - CRUD operations
✓ POST /api/v1/:model/search_read - Search with filtering
✓ POST /api/v1/:model/read_group - Grouping/aggregation
✓ POST /api/v1/:model/reorder - Drag-drop reordering
✓ GET /api/v1/:model/export - CSV export
✓ POST /api/v1/:model/import - CSV import
✓ /views/:model/:viewType/* - View definitions
✓ /filters/* - Saved filters
✓ /search/* - Global search
✓ /recent/* - Recent records
✓ /favorites/* - Favorites management
✓ /api/v1/menus - Menu navigation
✓ /api/v1/actions/:type/:id - Action execution
✓ /i18n/* - Translation endpoints
```

**Not Implemented:**
- [ ] `POST /api/v1/:model/call_kw/:method` - Returns 200 with "not implemented"

### 4.3 Advanced Views
Current views: List, Form, Calendar, Graph, Pivot, Kanban, Gantt (7 total)

**Completed:**
- [x] **ListView** - Pagination, sorting, filtering, inline edit, bulk ops (636 lines)
- [x] **FormView** - Validation, computed fields, relations (490 lines)
- [x] **KanbanView** - Drag-drop cards, actions menu (407 lines)
- [x] **CalendarView** - Month/week/day views, drag-drop (600 lines)
- [x] **GraphView** - 6 chart types (line, bar, pie, donut, area, radar) (402 lines)
- [x] **GanttView** - 3 zoom levels, progress tracking (557 lines)
- [x] **PivotView** - Basic aggregation, export (412 lines)

**Issues Found:**
- [ ] **Calendar event save** - Dialog doesn't actually save changes
- [ ] **Pivot aggregation** - Client-side only, won't scale to 1K+ rows
- [ ] **Kanban drag-drop** - Manual implementation, could be fragile
- [ ] **Gantt dependencies** - No task linking/dependencies
- [ ] **List virtual scrolling** - Not implemented for 100+ rows

### 4.4 Search & Filtering
- [x] **Saved filters** - User can save and reuse search criteria
- [x] **Global search** - Search across multiple models
- [ ] **Full-text search** - PostgreSQL FTS integration
- [x] **Recent records** - Quick access to recently viewed
- [x] **Favorites** - Star/unstar records for quick access
- [x] **Active Filter Chips** - Visual display of active filters

### 4.5 UX Enhancements
- [x] **Quick Create Dialog** - Create records without leaving current view
- [x] **Many2one Select** - Enhanced relation picker with search
- [x] **Import Dialog** - CSV/data import UI
- [x] **Keyboard Shortcuts** - Global keyboard navigation
- [x] **Draggable Table Rows** - Reorder via drag-and-drop
- [x] **View Type Switcher** - Switch between list/form/kanban/etc.
- [x] **Grouped List View** - Group records by field values
- [x] **Inline Editing** - Edit cells directly in list view

---

## Phase 5: CRM Module 🔄 IN PROGRESS (55%)

### 5.1 Module Structure
| Component | Status | Notes |
|-----------|--------|-------|
| `__manifest__.json` | ✅ | Properly configured, depends on "base" |
| `crm.go` | ✅ | Package initialization |
| `models/` | ✅ | 5 model files with `init()` pattern |
| `migrations/` | ✅ | 256 lines, 7 tables, seed data |
| `data/views.xml` | ✅ | 19.7KB of view definitions |
| Root `models.go` | ⚠️ **DELETE** | Unused, never called, conflicts with models/ |

### 5.2 Database Schema ✅ COMPLETE
Tables created:
- `crm_lead` - 27 fields with computed day_open, day_close
- `crm_stage` - Pipeline stages with is_won flag
- `crm_team` - Sales team management
- `crm_tag` - Activity/lead tags
- `crm_activity` - Activities with types and deadlines
- `crm_lost_reason` - Why deals are lost
- `crm_activity_type` - Activity type definitions

Default data seeded: stages, activity types, lost reasons, tags

### 5.3 Go Models ✅ COMPLETE (in models/ subdirectory)
- `crm_lead_model.go` - 44 fields, computed fields, many2many tags
- `crm_team_model.go` - Sales teams with company/user references
- `crm_stage_model.go` - Pipeline stages
- `crm_tag_model.go` - Tags for leads
- `crm_activity_model.go` - Activities/tasks (40+ fields)

### 5.4 Remaining Work
- [ ] **Delete root models.go** - Conflicts with working models
- [ ] **Lead Pipeline UI** - Stage progression interface
- [ ] **Activity Timeline** - Visual history
- [ ] **Pipeline Reports** - Value by stage, win/loss analysis

---

## Phase 6: Enterprise Features 🔄 STARTED (10%)

### 6.1 Workflow Engine 🔄 SCAFFOLDED (Not Functional)
- [x] **Engine scaffold** - Basic structure in place
  - File: `backend/internal/workflow/engine.go` (79 lines)
  - Defines: State, Transition, Workflow structs
- [ ] **ExecuteTransition** - NOT IMPLEMENTED (lines 42-66 are stubs)
- [ ] **Domain evaluation** - Condition checking not implemented
- [ ] **Action execution** - Auto-actions not implemented
- [ ] **Test coverage** - **0 tests**

### 6.2 Reporting System
- [ ] **Report builder** - Not started
- [ ] **PDF generation** - Not started
- [ ] **Scheduled reports** - Not started
- [ ] **Email delivery** - Not started

### 6.3 Integration APIs
- [ ] **Webhooks (outgoing)** - Not started
- [ ] **Webhooks (incoming)** - Not started
- [ ] **OAuth2 provider** - Not started
- [ ] **API versioning** - Not started

### 6.4 Data Import/Export
- [x] **CSV import** - Backend ready, limited type support
- [x] **Import UI** - Frontend dialog
- [ ] **Excel import/export** - xlsx support
- [ ] **Duplicate detection** - Find and merge duplicates
- [ ] **Batch processing** - Handle large imports async

---

## Phase 7: Additional Modules 🔄 SCAFFOLDED

### Module Status Summary

| Module | Manifest | Init File | Models | Migrations | Views | Status |
|--------|:--------:|:---------:|:------:|:----------:|:-----:|--------|
| base | ✅ | ✅ | ✅ 11 files | N/A | ✅ | **COMPLETE** |
| product | ✅ | ✅ | ✅ 4 files | ✅ | ✅ | **COMPLETE** |
| crm | ✅ | ✅ | ⚠️ 5+1 dup | ✅ | ✅ | **95%** - delete dup |
| accounting | ❌ | ❌ | ⚠️ orphaned | ❌ | ❌ | **SKELETON** |
| inventory | ❌ | ❌ | ⚠️ orphaned | ❌ | ❌ | **SKELETON** |
| project | ❌ | ❌ | ⚠️ orphaned | ❌ | ❌ | **SKELETON** |
| sales | ❌ | ❌ | ⚠️ orphaned | ❌ | ❌ | **SKELETON** |

### Skeleton Module Issues
All 4 skeleton modules have the same problem:
1. `models.go` defines `RegisterModels()` function
2. Function is **never called** - models don't register
3. Missing `__manifest__.json` - module won't be discovered
4. Missing package initialization file
5. Missing migrations and data files

### To Make Each Module Functional:
1. Create `__manifest__.json` with dependencies
2. Create package init file (e.g., `accounting.go`)
3. Convert `RegisterModels()` to `init()` pattern OR
4. Call `RegisterModels()` from module hooks
5. Create `migrations/` with SQL schema
6. Create `data/` with views and access control

---

## Technical Debt Tracker

### High Priority 🔴

| Issue | Location | Impact | Status |
|-------|----------|--------|--------|
| Auth bypass in dev mode | `middleware/auth.go:26-30` | Security risk | **OPEN** |
| Error suppression on relations | `create.go:128,137,151` | Silent data failures | **OPEN** |
| Workflow engine not functional | `workflow/engine.go` | Feature broken | **OPEN** |
| 4 modules missing manifests | `modules/*/` | Modules don't load | **OPEN** |
| Duplicate CRM models.go | `modules/crm/models.go` | Confusion | **DELETE** |
| Workflow has 0 tests | `internal/workflow/` | No coverage | **OPEN** |

### Medium Priority 🟠

| Issue | Location | Impact | Status |
|-------|----------|--------|--------|
| Frontend `any` types | 23 files | Type safety | **OPEN** |
| Calendar event save broken | `CalendarView.tsx` | Feature broken | **OPEN** |
| Pivot client-side only | `PivotView.tsx` | Won't scale | **OPEN** |
| CallMethod returns 200 | `router.go:990-997` | Confusing API | **OPEN** |
| No request caching | `api.ts` | Performance | **OPEN** |
| Field access default-allow | `field_access.go` | Inconsistent security | **OPEN** |

### Low Priority 🟡

| Issue | Location | Impact | Status |
|-------|----------|--------|--------|
| Hardcoded strings in frontend | various | i18n incomplete | **OPEN** |
| No connection pool metrics | `db/pool.go` | Observability | **OPEN** |
| CSV import limited types | `router.go:956-962` | Import issues | **OPEN** |
| No virtual scrolling | `ListView.tsx` | Large list perf | **OPEN** |
| Duplicate ListView/FormView | components vs views | Confusion | **OPEN** |

---

## Code Quality Metrics

### Backend (Go)
- **Total Go files:** 150+
- **Test files:** 94 (good ratio)
- **Packages with 80%+ coverage:** 6
- **Packages with <50% coverage:** 5
- **Packages with 0% coverage:** 1 (workflow)

### Frontend (TypeScript/React)
- **Total TS files:** 103
- **Total LOC:** ~23,000
- **Test files:** 16 (15% of codebase)
- **Component files:** 50 (48%)
- **Files with `any` type:** 23

### Bundle Size
- **Main bundle:** 1,209 KB (minified)
- **Gzipped:** 354 KB
- **Warning:** Exceeds 500KB limit, needs code splitting

---

## Performance Targets

| Metric | Current | Target | Method | Status |
|--------|---------|--------|--------|--------|
| API p95 latency | ~150ms | <100ms | Query optimization, caching | 🟡 Improved |
| Search (1000 records) | ~100ms | <50ms | Batch loading, indexes | 🟡 Improved |
| Frontend bundle | 1.2MB | <500KB | Code splitting | 🔴 Needs work |
| Build time | ~45s | <30s | Parallel compilation | 🔴 Open |
| Docker image size | ~150MB | <100MB | Multi-stage build | 🔴 Open |
| Test suite time | ~2m | <1m | Parallel tests | 🔴 Open |

---

## Milestones

### M1: Stable Release (Phase 1-2) ✅ COMPLETE
- All high-priority bugs fixed
- CLI tool functional
- Documentation complete

### M2: Feature Complete (Phase 3-4) 🔄 IN PROGRESS (70%)
- 80% test coverage - **45% achieved**
- i18n mostly working
- All views implemented - **7/7 done, some bugs**
- Performance targets - **Batch loading done**

### M3: CRM Release (Phase 5) 🔄 IN PROGRESS (55%)
- Database schema - **Complete**
- Go models - **Complete (delete duplicate)**
- Lead pipeline UI - **Needed**
- Activity tracking UI - **Needed**

### M4: Enterprise (Phase 6) 🔄 STARTED (10%)
- Workflow engine - **Scaffolded only**
- Reporting system - **Not started**
- Integration APIs - **Not started**
- Import/export - **CSV ready**

### M5: Module Ecosystem (Phase 7) 🔄 STARTED (15%)
- Sales, Inventory, Accounting, Project models defined
- All need manifests, migrations, and views

---

## Next Steps (Prioritized)

### Immediate (This Week) 🔴
1. **Fix security bypass** - Add production environment check to auth middleware
2. **Delete duplicate CRM models.go** - Remove `modules/crm/models.go`
3. **Fix error suppression** - Log errors in create.go and write.go
4. **Add workflow tests** - 0% coverage is unacceptable

### Short Term (Next 2 Weeks) 🟠
1. **Add manifests** to accounting, inventory, project, sales modules
2. **Fix Calendar event save** - Make dialog actually save
3. **Implement CallMethod** or return 501
4. **Add frontend type safety** - Replace `any` with proper types
5. **Add view component tests** - KanbanView, CalendarView, etc.

### Medium Term (Next Month) 🟡
1. **Implement workflow engine** - Domain evaluation, actions
2. **Add code splitting** - Reduce bundle from 1.2MB to <500KB
3. **Pivot server-side aggregation** - Use readGroup API
4. **Add virtual scrolling** - For large lists
5. **Create module migrations** - For accounting, inventory, project, sales

---

## Quick Wins (Do Anytime)

1. ~~**Add request correlation ID**~~ ✅
2. ~~**Compress API responses**~~ ✅
3. **Add ETag support** - Cache validation
4. ~~**Bulk operation limits**~~ ✅
5. ~~**Health check details**~~ ✅
6. ~~**API response timing**~~ ✅
7. **Delete unused CRM models.go** - 5 minutes
8. **Fix CallMethod status code** - Return 501

---

## Recent Changes (January 2026)

### 21c218f - Refactored by Antigravity
- Codebase cleanup and refactoring

### ce6f458 - Comprehensive Platform Features
- Favorites system
- Inline editing in list views
- Grouped list view
- Sortable/draggable rows
- Import dialog
- Keyboard shortcuts
- Default views migration
- Favorites migration

### cb3b639 - UX Enhancements
- Active filter chips
- Quick create dialog
- Many2one select with search

### c287b14, 8b52517 - View Type Switcher
- Dynamic model routes support view switching
- Partners and Products pages enhanced

---

## Decision Log

| Date | Decision | Rationale |
|------|----------|-----------|
| Jan 2026 | No GraphQL | REST+JSON-RPC sufficient |
| Jan 2026 | PostgreSQL only | Leverage PG features (FTS, JSON) |
| Jan 2026 | Custom ORM | Full control, Odoo compatibility |
| Jan 2026 | JWT auth | Stateless, scalable |
| Jan 2026 | React+MUI | Modern, well-supported |
| Jan 2026 | init() registration | Auto-registration on import |
| Jan 2026 | models/ subdirectory | Cleaner than single file |

---

## Architecture Quality Assessment

### Strengths ✅
- Clear separation of concerns (API, ORM, Security, Modules)
- Context passing as first parameter throughout
- Error wrapping with context (`fmt.Errorf("context: %w", err)`)
- Structured logging with zerolog
- Registry pattern for model management
- Table-driven tests
- Dependency injection

### Areas for Improvement ⚠️
- Error suppression with `_ = err` in several places
- Inconsistent security defaults (model vs field access)
- Development mode bypasses without environment checks
- Some N+1 query patterns in read.go (multiple attempts)
- Column name validation needed in query builder

---

## Resources

- **Odoo reference:** https://www.odoo.com/documentation
- **Go patterns:** https://go.dev/doc/effective_go
- **React patterns:** https://react.dev/learn
- **PostgreSQL docs:** https://www.postgresql.org/docs/current/
- **Material-UI:** https://mui.com/material-ui/
- **Recharts:** https://recharts.org/
