# Functional Tests with Log Capture

This document describes the functional testing framework that captures and reviews both console and server logs during test execution.

## Overview

The functional testing framework provides:
- **Log Capture**: Captures application logs, console logs, and server logs
- **Log Review**: Automatically reviews logs and reports errors/warnings
- **Functional Testing**: Tests complete workflows end-to-end
- **Test Reporting**: Generates detailed test reports with log analysis

## Backend Functional Tests

### Location
- Test utilities: `backend/internal/testutil/`
- Functional tests: `backend/internal/api/rest/functional_test.go`

### Features

#### Log Capture (`log_capture.go`)
- Captures application logs during test execution
- Filters logs by level (error, warning, info)
- Provides utilities to assert no errors/warnings
- Prints logs for review when tests fail

#### Functional Test Context (`functional_test.go`)
- Sets up complete test environment (database, registry, HTTP client)
- Creates test users and companies
- Makes authenticated HTTP requests
- Captures and reviews logs automatically

#### Example Usage

```go
func TestFunctionalProductManagement(t *testing.T) {
    testCtx := testutil.SetupFunctionalTest(t)
    defer testCtx.Cleanup(t)

    t.Run("CreateProduct", func(t *testing.T) {
        testutil.WithLogCapture(t, func(t *testing.T, capture *testutil.LogCapture) {
            // Test code here
            resp, err := testCtx.MakeRequest("POST", "/product.product", productData)
            
            // Review logs
            testCtx.ReviewLogs(t)
            testutil.AssertNoErrors(t, capture)
        })
    })
}
```

### Running Backend Tests

```bash
# Run all functional tests
cd backend
go test ./internal/api/rest -v -run TestFunctional

# Run specific test
go test ./internal/api/rest -v -run TestFunctionalProductManagement

# Run with log output
go test ./internal/api/rest -v -run TestFunctional 2>&1 | tee test-results.log
```

## Frontend Functional Tests

### Location
- E2E tests: `frontend/e2e/functional.spec.ts`

### Features

#### Console Log Capture
- Captures all console messages (log, error, warning, info)
- Captures network errors (failed HTTP requests)
- Captures page errors (JavaScript exceptions)

#### Log Review
- Automatically reviews logs after each test
- Reports errors and warnings
- Prints detailed log information

#### Example Usage

```typescript
test('Login Flow with Log Review', async ({ page }) => {
    const logs = await captureConsoleLogs(page);
    
    // Perform actions
    await page.fill('input[name="login"]', 'admin');
    await page.click('button[type="submit"]');
    
    // Review logs
    reviewLogs(test, logs);
    
    // Assertions
    expect(logs.errors.length).toBe(0);
});
```

### Running Frontend Tests

```bash
# Run all functional tests
cd frontend
npm run test:e2e -- functional.spec.ts

# Run with UI
npm run test:e2e:ui -- functional.spec.ts

# Run in headed mode (see browser)
npm run test:e2e:headed -- functional.spec.ts
```

## Test Runner Script

### Location
`backend/scripts/functional-test.sh`

### Usage

```bash
# Run all functional tests (backend + frontend)
./backend/scripts/functional-test.sh

# Run only backend tests
./backend/scripts/functional-test.sh backend

# Run only frontend tests
./backend/scripts/functional-test.sh frontend
```

### Features
- Captures server logs from Docker containers
- Runs both backend and frontend tests
- Generates test result summaries
- Saves logs to `test-results/` directory

## Test Results

Test results are saved to `test-results/` directory:
- `backend-functional-tests.log`: Backend test output
- `frontend-functional-tests.log`: Frontend test output
- `backend-server-logs-*.log`: Server logs captured during tests

## Log Review Features

### Backend
- **Error Detection**: Automatically detects errors in logs
- **Warning Detection**: Detects warnings that might indicate issues
- **Log Filtering**: Filter logs by level or search term
- **Print Utilities**: Print all logs or only errors/warnings

### Frontend
- **Console Error Capture**: Captures JavaScript errors
- **Network Error Capture**: Captures failed HTTP requests
- **Warning Detection**: Detects console warnings
- **Detailed Reporting**: Reports all console messages

## Best Practices

1. **Always Review Logs**: Use `ReviewLogs()` or `reviewLogs()` after test execution
2. **Assert No Errors**: Use `AssertNoErrors()` to ensure no errors occurred
3. **Check Warnings**: Review warnings even if tests pass
4. **Save Logs**: Save logs for debugging failed tests
5. **Isolate Tests**: Each test should be independent and clean up after itself

## Example Test Workflow

1. **Setup**: Create test context and capture logs
2. **Execute**: Run test actions
3. **Verify**: Assert expected results
4. **Review**: Review captured logs
5. **Assert**: Assert no errors/warnings
6. **Cleanup**: Clean up test data

## Troubleshooting

### Tests Failing with Log Errors
- Check `test-results/` directory for detailed logs
- Review server logs for backend errors
- Check console logs for frontend errors
- Verify test environment setup

### Logs Not Captured
- Ensure log capture is started before test execution
- Check that test context is properly initialized
- Verify Docker containers are running (for server logs)

### Server Logs Not Available
- Ensure Docker containers are running
- Check container names match expected names
- Verify Docker Compose is set up correctly

