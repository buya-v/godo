# 🧪 Testing Implementation Plan - Phase 6

## Current Status

### ✅ Existing Tests
- **Backend ORM Operations**: Create, Read, Write, Unlink, Search tests exist
- **Backend Security**: Access rights and record rules tests exist
- **Backend API**: REST router tests exist
- **Frontend Components**: FormView and ListView tests exist (need fixes)

### ⚠️ Issues to Fix
1. Frontend ListView test column structure mismatch
2. Backend tests require test database setup
3. Missing E2E tests
4. Missing integration tests
5. Missing performance tests

## Implementation Tasks

### Task 1: Fix Existing Tests ✅
- [x] Fix ListView test column structure
- [ ] Document test database setup requirements
- [ ] Add test database setup script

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
- [ ] Test superuser bypass
- [ ] Test permission denied scenarios
- [ ] Test multi-company record rules

### Task 4: Add API Endpoint Tests
- [ ] Test all REST endpoints (List, Create, Read, Update, Delete, SearchRead, Export)
- [ ] Test authentication middleware
- [ ] Test rate limiting
- [ ] Test error handling
- [ ] Test bulk operations endpoints

### Task 5: Add Frontend Component Tests
- [ ] Fix ListView test
- [ ] Add Navigation component tests
- [ ] Add SearchBar component tests
- [ ] Add ErrorAlert component tests
- [ ] Add SuccessAlert component tests
- [ ] Add BulkUpdateDialog tests
- [ ] Add AdvancedSearchDialog tests

### Task 6: Add E2E Tests (Playwright)
- [ ] Set up Playwright
- [ ] Test login flow
- [ ] Test partner CRUD operations
- [ ] Test company CRUD operations
- [ ] Test bulk operations
- [ ] Test export functionality
- [ ] Test advanced search

### Task 7: Add Integration Tests
- [ ] Test end-to-end API workflows
- [ ] Test database transactions
- [ ] Test authentication flow
- [ ] Test permission enforcement

### Task 8: Add Performance Tests
- [ ] Test batch operations performance
- [ ] Test search performance with large datasets
- [ ] Test concurrent requests
- [ ] Test database query performance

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

- [ ] Task 1: Fix Existing Tests
- [ ] Task 2: Add More ORM Operation Tests
- [ ] Task 3: Add Security Test Scenarios
- [ ] Task 4: Add API Endpoint Tests
- [ ] Task 5: Add Frontend Component Tests
- [ ] Task 6: Add E2E Tests (Playwright)
- [ ] Task 7: Add Integration Tests
- [ ] Task 8: Add Performance Tests

