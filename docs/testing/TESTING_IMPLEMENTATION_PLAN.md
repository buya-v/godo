# 🧪 Testing Implementation Plan - Phase 6

## Current Status

### ✅ Existing Tests
- **Backend ORM Operations**: Create, Read, Write, Unlink, Search tests
- **Backend Security**: Access rights, record rules, superuser scenarios
- **Backend API**: REST router, export endpoint tests
- **Integration**: API workflows, DB integration tests
- **Performance**: Benchmarks and response time tests
- **Frontend Components**: FormView, ListView, SearchBar, ErrorAlert, SuccessAlert
- **E2E**: Playwright setup with login and partners flows

### ⚠️ Open Gaps
1. Test database setup still required to run backend tests (documented below).
2. Additional edge-case coverage (ORM, security, API middleware/rate limiting).
3. Additional frontend dialog/navigation tests.
4. Additional E2E coverage (companies, bulk ops, export, advanced search).

## Implementation Tasks

### Task 1: Fix Existing Tests ✅
- [x] Fix ListView test column structure
- [x] Document test database setup requirements
- [ ] Add optional test database setup script

### Task 2: Add More ORM Operation Tests
- [ ] Test Create with computed fields
- [ ] Test Create with validation errors
- [ ] Test Read with field filtering
- [ ] Test Write with computed field recomputation
- [ ] Test Search with complex domains
- [ ] Test Search with ordering and pagination

### Task 3: Add Security Test Scenarios
- [ ] Test access rights with different user groups
- [ ] Test record rules with domain filtering
- [ ] Test permission denied scenarios
- [ ] Test multi-company record rules

### Task 4: Add API Endpoint Tests
- [x] Test REST endpoints (List, Create, Read, Update, Delete, SearchRead, Export)
- [ ] Test authentication middleware
- [ ] Test rate limiting
- [ ] Test error handling
- [ ] Test bulk operations endpoints

### Task 5: Add Frontend Component Tests
- [x] Fix ListView test
- [x] Add SearchBar component tests
- [x] Add ErrorAlert component tests
- [x] Add SuccessAlert component tests
- [ ] Add Navigation component tests
- [ ] Add BulkUpdateDialog tests
- [ ] Add AdvancedSearchDialog tests

### Task 6: Add E2E Tests (Playwright)
- [x] Set up Playwright
- [x] Test login flow
- [x] Test partner CRUD operations
- [ ] Test company CRUD operations
- [ ] Test bulk operations
- [ ] Test export functionality
- [ ] Test advanced search

### Task 7: Add Integration Tests
- [x] Test end-to-end API workflows
- [x] Test database transactions
- [ ] Test authentication flow
- [ ] Test permission enforcement

### Task 8: Add Performance Tests
- [x] Test batch operations performance
- [x] Test concurrent requests
- [x] Test database query performance
- [ ] Test search performance with large datasets

## Test Database Setup

### Requirements
- PostgreSQL 15+
- Database: `godo_test`
- User: `postgres` (or set via `TEST_DB_USER`)
- Password: `postgres` (or set via `TEST_DB_PASSWORD`)

### Environment Variables
```bash
export TEST_DB_HOST=localhost
export TEST_DB_PORT=5432
export TEST_DB_USER=postgres
export TEST_DB_PASSWORD=postgres
export TEST_DB_NAME=godo_test
```

### Docker Setup
```bash
docker run -d \
  --name godo_test_db \
  -e POSTGRES_USER=postgres \
  -e POSTGRES_PASSWORD=postgres \
  -e POSTGRES_DB=godo_test \
  -p 5433:5432 \
  postgres:15
```

## Running Tests

### Backend Tests
```bash
cd backend
go test ./... -v
go test ./... -coverprofile=coverage.out
go tool cover -html=coverage.out
```

### Frontend Tests
```bash
cd frontend
npm test
npm run test:coverage
```

### E2E Tests (after setup)
```bash
cd frontend
npm run test:e2e
```

## Progress Tracking

- [x] Task 1: Fix Existing Tests
- [ ] Task 2: Add More ORM Operation Tests
- [ ] Task 3: Add Security Test Scenarios
- [ ] Task 4: Add API Endpoint Tests (middleware/rate-limit/error still pending)
- [ ] Task 5: Add Frontend Component Tests (dialogs/navigation pending)
- [ ] Task 6: Add E2E Tests (companies/bulk/export/search pending)
- [ ] Task 7: Add Integration Tests (auth/permission enforcement pending)
- [ ] Task 8: Add Performance Tests (large-dataset search pending)

## Next Additions (Priority Backlog)
- ORM edge cases: computed fields, validation failures, complex domains/pagination.
- Security: varied user groups, record rule filtering, denied/multi-company scenarios.
- API: auth middleware, rate limiting, error handling, bulk endpoints.
- Frontend: Navigation, BulkUpdateDialog, AdvancedSearchDialog tests.
- E2E: companies CRUD, bulk ops, export flow, advanced search flow.
- Performance: large dataset search benchmark.

