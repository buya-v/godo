# GODO Project Handoff Document

## Project Overview

GODO is a Go-based ERP/business application platform inspired by Odoo. It provides a modular architecture for building business applications with features like ORM, security, i18n, and a React-based frontend.

**Tech Stack:**
- Backend: Go 1.21+ with Gin web framework
- Frontend: React 18 + TypeScript + Material-UI + Vite
- Database: PostgreSQL 15+
- Cache: Redis 7+
- Testing: Go testing, Vitest (unit), Playwright (E2E)

---

## Recent Work Summary

### Latest Commit: `cb3b639`
**feat: Add UX enhancements - filter chips, quick create, and Many2one select**

#### New Components Created:

1. **ActiveFilterChips** (`frontend/src/components/ActiveFilterChips.tsx`)
   - Displays active search filters as removable chips
   - Shows field name, operator (is, contains, >, etc.), and value
   - Supports removing individual filters or clearing all
   - Formats boolean values (Yes/No), arrays, and long strings
   - 14 unit tests in `ActiveFilterChips.test.tsx`

2. **QuickCreateDialog** (`frontend/src/components/QuickCreateDialog.tsx`)
   - Modal for creating related records inline without navigation
   - Default field configs for common models (res.partner, res.users, product.product, res.company, res.groups)
   - Supports field types: char, text, integer, float, boolean, selection, email, date
   - 18 unit tests in `QuickCreateDialog.test.tsx`

3. **Many2oneSelect** (`frontend/src/components/Many2oneSelect.tsx`)
   - Enhanced Many2one field using MUI Autocomplete
   - Quick Create button (+) - opens QuickCreateDialog
   - Open Record button - navigates to related record
   - Refresh button - reloads options
   - Accepts ReactNode labels for computed field indicators
   - 10 unit tests in `Many2oneSelect.test.tsx`

#### Updated Components:

- **FormView.tsx** - Uses Many2oneSelect for many2one fields with `relation` specified
- **ListView.tsx** - Integrates ActiveFilterChips with domain display
- **Partners.tsx** - Added filter chip callbacks (handleRemoveFilter, handleClearFilters)

---

## Uncommitted Changes

There are additional uncommitted changes in the working directory that should be reviewed:

### Backend Changes:
- `backend/internal/orm/operations/read.go` - N+1 query optimization (batch loading)
- `backend/internal/api/rest/router.go` - Router updates
- `backend/internal/api/rest/views.go` - View handling
- `backend/internal/orm/domain/parser.go` - Domain parser improvements

### New Backend Files (untracked):
- `router_favorites.go` - Favorites API endpoints
- `router_models.go` - Model metadata endpoints
- `router_reorder.go` - Record reordering endpoints
- Migrations 000016 (default views) and 000017 (favorites)

### Frontend Changes:
- Advanced view types (Graph, Kanban, Pivot) enhancements
- DynamicNavigation, DynamicModelRoute updates
- New components: FavoriteButton, FavoritesList, ImportDialog, InlineEditCell, etc.

---

## Test Coverage

### Frontend Unit Tests (42 new tests):
```
src/components/ActiveFilterChips.test.tsx  - 14 tests ✓
src/components/QuickCreateDialog.test.tsx  - 18 tests ✓
src/components/Many2oneSelect.test.tsx     - 10 tests ✓
```

Run tests with:
```bash
cd frontend
npx vitest run src/components/ActiveFilterChips.test.tsx src/components/QuickCreateDialog.test.tsx src/components/Many2oneSelect.test.tsx
```

---

## Architecture Notes

### Domain Filter Format
Domains are arrays of tuples: `[field, operator, value]`
- Example: `[['name', 'ilike', '%test%'], ['active', '=', true]]`
- Logical operators: `'|'` (OR), `'&'` (AND), `'!'` (NOT)

### Many2one Field Integration
The FormView now detects many2one fields with a `relation` property and renders Many2oneSelect:
```tsx
case 'many2one':
  if (field.relation) {
    return <Many2oneSelect model={field.relation} ... />;
  }
  // Fallback to simple select
```

### Quick Create Default Fields
Located in `QuickCreateDialog.tsx`:
```typescript
const DEFAULT_FIELDS: Record<string, QuickCreateField[]> = {
  'res.partner': [...],
  'res.company': [...],
  'res.users': [...],
  'product.product': [...],
  'res.groups': [...],
};
```

---

## Known Issues / TODOs

1. **N+1 Query Optimization** - The batch loading in `read.go` is implemented but needs thorough testing with large datasets

2. **Many2oneSelect async tests** - Some async tests were simplified due to timing issues with vitest/jsdom. E2E tests should cover these scenarios.

3. **Uncommitted features** - Favorites, reorder, and other features are in working directory but not committed

---

## Commands Reference

### Development
```bash
# Start all services
docker compose up -d

# Rebuild backend
docker compose build backend && docker compose restart backend

# View logs
docker compose logs -f backend
```

### Testing
```bash
# Backend tests
cd backend && go test ./...

# Frontend unit tests
cd frontend && npx vitest run

# Frontend E2E tests
cd frontend && npx playwright test
```

### Build
```bash
# Backend
cd backend && go build ./...

# Frontend
cd frontend && npm run build
```

---

## File Locations

| Feature | Location |
|---------|----------|
| ActiveFilterChips | `frontend/src/components/ActiveFilterChips.tsx` |
| QuickCreateDialog | `frontend/src/components/QuickCreateDialog.tsx` |
| Many2oneSelect | `frontend/src/components/Many2oneSelect.tsx` |
| FormView (updated) | `frontend/src/components/FormView.tsx` |
| ListView (updated) | `frontend/src/components/ListView.tsx` |
| Partners (updated) | `frontend/src/pages/Partners.tsx` |
| N+1 optimization | `backend/internal/orm/operations/read.go` |

---

## Next Steps Suggestions

1. Commit remaining uncommitted changes after review
2. Add E2E tests for the new UX features
3. Integrate ActiveFilterChips into Products page (similar to Partners)
4. Add filter chips to dynamic model routes (ModelView)
5. Test N+1 optimization with performance benchmarks
