---
paths: "**/*_test.go,**/e2e/*.spec.ts"
---

# Test File Rules

## Go Tests

### Structure
```go
func TestFunctionName(t *testing.T) {
    // Arrange
    input := "test"
    expected := "result"

    // Act
    result, err := FunctionName(input)

    // Assert
    if err != nil {
        t.Fatalf("unexpected error: %v", err)
    }
    if result != expected {
        t.Errorf("got %v, want %v", result, expected)
    }
}
```

### Table-Driven Tests
```go
func TestFunction(t *testing.T) {
    tests := []struct {
        name    string
        input   string
        want    string
        wantErr bool
    }{
        {"valid input", "good", "result", false},
        {"empty input", "", "", true},
        {"special chars", "a&b", "a&b", false},
    }

    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            got, err := Function(tt.input)
            if (err != nil) != tt.wantErr {
                t.Errorf("error = %v, wantErr %v", err, tt.wantErr)
                return
            }
            if got != tt.want {
                t.Errorf("got = %v, want %v", got, tt.want)
            }
        })
    }
}
```

### Using testutil
```go
func TestWithDatabase(t *testing.T) {
    // Setup test database
    ctx, dbPool, cleanup := testutil.SetupTestDB(t)
    defer cleanup()

    // Use testutil helpers
    registry := testutil.SetupTestRegistry(t)

    // Your test...
}
```

### Test Helpers
- Use `t.Helper()` in helper functions
- Use `t.Cleanup()` for cleanup
- Use `t.Parallel()` for independent tests

## Playwright E2E Tests

### Structure
```typescript
import { test, expect } from '@playwright/test';

test.describe('Feature Name', () => {
  test.beforeEach(async ({ page }) => {
    // Login or setup
    await page.goto('/');
    await page.fill('[name="login"]', 'admin');
    await page.fill('[name="password"]', 'admin');
    await page.click('button[type="submit"]');
    await page.waitForURL('/');
  });

  test('should do something', async ({ page }) => {
    // Navigate
    await page.click('text=Partners');
    await page.waitForSelector('table');

    // Assert
    await expect(page.locator('h1')).toContainText('Partners');
  });
});
```

### Best Practices
- Use semantic selectors (text, role, label)
- Wait for elements before interacting
- Use `expect` for assertions
- Take screenshots on failure

### Common Patterns
```typescript
// Wait for navigation
await page.waitForURL('**/partners');

// Wait for API response
await page.waitForResponse(resp =>
  resp.url().includes('/api/v1/res.partner/search_read')
);

// Fill form
await page.fill('input[name="name"]', 'Test Partner');
await page.selectOption('select[name="type"]', 'company');

// Check table row
const row = page.locator('tr', { hasText: 'Test Partner' });
await expect(row).toBeVisible();
```

## Test Data
- Use meaningful test data names (not "test1", "test2")
- Clean up test data after tests
- Don't rely on production data
- Use fixtures for complex data setup
