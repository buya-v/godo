# Testing Guide

## Quick Start

Use the test runner script to run tests with proper environment variables:

```bash
# Run functional tests
./backend/scripts/run-tests.sh functional

# Run all tests
./backend/scripts/run-tests.sh all

# Run tests in a specific package
./backend/scripts/run-tests.sh ./internal/api/rest

# Run specific tests with additional flags
./backend/scripts/run-tests.sh ./internal/api/rest -run TestList -count=1
```

## Test Database Configuration

The test runner automatically sets the following environment variables to match `docker-compose.yml`:

- `TEST_DB_HOST=localhost`
- `TEST_DB_PORT=5433`
- `TEST_DB_USER=godo`
- `TEST_DB_PASSWORD=godo`
- `TEST_DB_NAME=godo_test`

## Prerequisites

1. **Test Database Running**: Ensure the test database container is running:
   ```bash
   docker compose up -d postgres_test
   ```

2. **Test Database Ready**: Wait for the database to be healthy:
   ```bash
   docker compose ps postgres_test
   ```

## Running Specific Tests

### Backend Tests

```bash
# All functional tests
./backend/scripts/run-tests.sh functional

# Integration tests
./backend/scripts/run-tests.sh ./internal/api/rest -run TestIntegration

# Product tests
./backend/scripts/run-tests.sh ./internal/api/rest -run TestProduct

# List tests only
./backend/scripts/run-tests.sh ./internal/api/rest -run TestList
```

### Frontend Tests

```bash
cd frontend

# Unit tests
npm test

# E2E tests
npm run test:e2e

# E2E tests with UI
npm run test:e2e:ui
```

## Functional Tests with Log Capture

Functional tests automatically capture and review logs:

- **Backend**: Application logs, errors, warnings
- **Frontend**: Console logs, network errors, page errors

See `README_FUNCTIONAL_TESTS.md` for detailed information.

## Test Coverage

```bash
# Backend coverage
cd backend
go test ./... -coverprofile=coverage.out
go tool cover -html=coverage.out

# Frontend coverage
cd frontend
npm run test:coverage
```

## Troubleshooting

### Database Connection Errors

If you see connection errors, verify:
1. Test database container is running: `docker compose ps postgres_test`
2. Correct port: Should be `5433` (mapped from container port `5432`)
3. Credentials match `docker-compose.yml`

### Test Isolation Issues

Some tests may fail if data persists between runs. The test runner uses a separate test database, but if issues persist:
1. Clean test database: `docker compose down postgres_test && docker compose up -d postgres_test`
2. Use `-count=1` flag to disable test caching

### Model Registration Conflicts

If you see "model already registered" errors, tests may be running in parallel or the registry isn't being reset. This is usually harmless but can cause some tests to be skipped.

