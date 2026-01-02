# Test Environment Setup

## Database Credentials

The test database credentials have been configured to match `docker-compose.yml`:

```bash
export TEST_DB_HOST=localhost
export TEST_DB_PORT=5433
export TEST_DB_USER=godo
export TEST_DB_PASSWORD=godo
export TEST_DB_NAME=godo_test
```

These credentials match the `postgres_test` service in `docker-compose.yml`.

## Test Runner Script

A test runner script is available at `backend/scripts/run-tests.sh` that automatically sets these environment variables.

Usage:
```bash
# Run all tests
./backend/scripts/run-tests.sh all

# Run functional tests
./backend/scripts/run-tests.sh functional

# Run specific test package
./backend/scripts/run-tests.sh ./internal/api/rest
```

## Running Tests Manually

To run tests manually with correct credentials:

```bash
cd backend
export TEST_DB_HOST=localhost
export TEST_DB_PORT=5433
export TEST_DB_USER=godo
export TEST_DB_PASSWORD=godo
export TEST_DB_NAME=godo_test

go test ./internal/api/rest -v -run TestList
```

## Test Results

✅ **Database connection working** - Tests can now connect to the test database
✅ **Credentials configured** - All environment variables are set correctly
⚠️ **Test isolation needed** - Some tests fail due to model registration conflicts and leftover data

## Notes

1. The test database is available at `localhost:5433`
2. Credentials: `godo`/`godo` for database `godo_test`
3. The `testutil` package defaults match these values if environment variables are not set
4. Some tests may need cleanup between runs to avoid conflicts

