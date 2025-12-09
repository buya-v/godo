# 🧪 Testing Guide

## Overview

This document describes the testing infrastructure and how to run tests for the godo platform.

## Test Structure

### Backend Tests

Backend tests are located in `backend/internal/` and follow Go's standard testing conventions:

- **Unit Tests**: `*_test.go` files alongside source files
- **Test Utilities**: `backend/internal/testutil/` package
- **Test Database**: Uses separate test database (`godo_test`)

### Frontend Tests

Frontend tests use Vitest and React Testing Library:

- **Component Tests**: `*.test.tsx` files
- **Test Setup**: `frontend/src/test/setup.ts`
- **Configuration**: `frontend/vitest.config.ts`

## Running Tests

### Backend Tests

```bash
# Run all tests
cd backend
go test ./...

# Run tests with verbose output
go test ./... -v

# Run tests for specific package
go test ./internal/orm/operations -v

# Run tests with coverage
go test ./... -coverprofile=coverage.out
go tool cover -html=coverage.out -o coverage.html

# Using Makefile
make test              # Run all tests
make test-unit         # Run unit tests only
make test-integration  # Run integration tests
make test-coverage     # Generate coverage report
```

### Frontend Tests

```bash
# Run all tests
cd frontend
npm test

# Run tests in watch mode
npm test -- --watch

# Run tests with UI
npm run test:ui

# Run tests with coverage
npm run test:coverage
```

## Test Database Setup

The test suite requires a PostgreSQL database. Set up the test database:

```bash
# Using Docker
docker run -d \
  --name godo_test_db \
  -e POSTGRES_USER=postgres \
  -e POSTGRES_PASSWORD=postgres \
  -e POSTGRES_DB=godo_test \
  -p 5433:5432 \
  postgres:15

# Or set environment variable
export TEST_DATABASE_URL="postgres://postgres:postgres@localhost:5433/godo_test?sslmode=disable"
```

## Test Coverage

### Backend Coverage

```bash
cd backend
go test ./... -coverprofile=coverage.out
go tool cover -func=coverage.out
go tool cover -html=coverage.out -o coverage.html
```

### Frontend Coverage

```bash
cd frontend
npm run test:coverage
```

Coverage reports are generated in:
- Backend: `backend/coverage.html`
- Frontend: `frontend/coverage/`

## Test Categories

### Unit Tests

- **ORM Operations**: Create, Read, Update, Delete
- **Computed Fields**: Dependency tracking, recomputation
- **Constraints**: Validation logic
- **Domain Parser**: Query building
- **Security**: Access rights, record rules

### Integration Tests

- **API Endpoints**: REST API routes
- **Authentication**: Login, logout, token validation
- **Database Operations**: Full CRUD workflows

### Component Tests

- **FormView**: Form rendering, validation, submission
- **ListView**: Data display, pagination, actions
- **Navigation**: Menu rendering, routing

## Writing Tests

### Backend Test Example

```go
func TestCreate(t *testing.T) {
    ctx := context.Background()
    pool := testutil.SetupTestDB(t)
    defer testutil.CleanupTestDB(t, pool)

    values := map[string]interface{}{
        "name":  "Test User",
        "login": "testuser",
    }

    id, err := operations.Create(ctx, pool, nil, "res.users", "res_users", values)
    if err != nil {
        t.Fatalf("Failed to create: %v", err)
    }

    if id <= 0 {
        t.Error("Expected positive ID")
    }
}
```

### Frontend Test Example

```typescript
describe('FormView', () => {
  it('should render form with fields', () => {
    render(<FormView {...props} />);
    expect(screen.getByLabelText('Name')).toBeInTheDocument();
  });

  it('should validate required fields', async () => {
    render(<FormView {...props} />);
    fireEvent.click(screen.getByRole('button', { name: /save/i }));
    await waitFor(() => {
      expect(screen.getByText(/required/i)).toBeInTheDocument();
    });
  });
});
```

## Continuous Integration

Tests run automatically on:
- Push to `main` or `develop` branches
- Pull requests

See `.github/workflows/tests.yml` for CI configuration.

## Best Practices

1. **Isolation**: Each test should be independent
2. **Cleanup**: Always clean up test data
3. **Naming**: Use descriptive test names
4. **Coverage**: Aim for 80%+ coverage
5. **Speed**: Keep tests fast (< 1 second per test)

## Troubleshooting

### Database Connection Issues

```bash
# Check database is running
docker ps | grep postgres

# Test connection
psql -h localhost -U postgres -d godo_test
```

### Test Failures

1. Check test database is set up correctly
2. Verify environment variables are set
3. Check for port conflicts
4. Review test logs for specific errors

## Next Steps

- [ ] Add E2E tests with Playwright
- [ ] Add performance tests
- [ ] Add load tests
- [ ] Set up test coverage badges
- [ ] Add mutation testing

