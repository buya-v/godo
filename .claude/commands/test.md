# Run Tests

Run tests for: $ARGUMENTS

## Backend Tests

```bash
cd backend

# Run all tests
go test ./...

# Run tests for specific package
go test -v ./internal/api/rest/...

# Run specific test
go test -v ./internal/api/rest/... -run TestName

# Run with coverage
go test -cover ./...

# Run with race detection
go test -race ./...
```

## Frontend E2E Tests

```bash
cd frontend

# Run all E2E tests
npx playwright test

# Run specific test file
npx playwright test e2e/partners.spec.ts

# Run with UI
npx playwright test --ui

# Run headed (see browser)
npx playwright test --headed
```

## Test Database

Tests use a separate database (port 5433):
- Host: localhost
- Port: 5433
- User: godo
- Password: godo
- Database: godo_test

## Common Test Patterns

### Go Table-Driven Tests
```go
func TestExample(t *testing.T) {
    tests := []struct {
        name    string
        input   string
        want    string
        wantErr bool
    }{
        {"valid", "input", "expected", false},
        {"invalid", "bad", "", true},
    }
    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            got, err := Function(tt.input)
            if (err != nil) != tt.wantErr {
                t.Errorf("error = %v, wantErr %v", err, tt.wantErr)
            }
            if got != tt.want {
                t.Errorf("got = %v, want %v", got, tt.want)
            }
        })
    }
}
```
