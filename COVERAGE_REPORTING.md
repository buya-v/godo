# 📊 Test Coverage Reporting

## Overview

This document describes how to generate and view test coverage reports for the backend.

## Quick Start

### Generate Coverage Report

```bash
cd backend
./scripts/test-coverage.sh
```

This will:
- Run all tests with coverage
- Generate text and HTML reports
- Display coverage summary
- Check if coverage meets threshold (80%)

### View HTML Report

```bash
cd backend
./scripts/test-coverage-html.sh
```

This will generate and open the HTML coverage report in your browser.

### Coverage by Package

```bash
cd backend
./scripts/test-coverage-by-package.sh
```

Shows coverage breakdown by package.

## Using Makefile

```bash
# Run tests with coverage
make test-cover

# Generate and open HTML report
make test-cover-html

# Show coverage by package
make test-cover-package

# Clean coverage files
make clean-coverage
```

## Manual Coverage Commands

### Generate Coverage File

```bash
cd backend
go test ./... -coverprofile=coverage/coverage.out -covermode=atomic
```

### View Text Report

```bash
go tool cover -func=coverage/coverage.out
```

### Generate HTML Report

```bash
go tool cover -html=coverage/coverage.out -o coverage/coverage.html
```

### View Coverage for Specific Package

```bash
go test ./internal/orm/operations -coverprofile=coverage/operations.out
go tool cover -func=coverage/operations.out
```

## Coverage Thresholds

- **Target**: 80% overall coverage
- **Critical Packages**: 90%+ (ORM, Security, Auth)
- **Acceptable**: 70%+ for utility packages

## Coverage Reports Location

All coverage reports are generated in:
```
backend/coverage/
├── coverage.out      # Raw coverage data
├── coverage.html     # HTML report (open in browser)
└── coverage.txt      # Text summary
```

## CI/CD Integration

Coverage is automatically generated in CI/CD pipelines:
- GitHub Actions: `.github/workflows/test-coverage.yml`
- Coverage threshold check: 80%
- Codecov integration: Automatic upload

## Coverage by Package

### High Coverage Packages (>90%)
- ✅ ORM Operations
- ✅ Domain Parser
- ✅ Security (Access Rights, Record Rules)
- ✅ Authentication (JWT, Login, Password)

### Medium Coverage Packages (70-90%)
- ⏳ Computed Fields
- ⏳ Constraints
- ⏳ API Endpoints

### Low Coverage Packages (<70%)
- ⏳ Utility packages
- ⏳ Helper functions

## Improving Coverage

1. **Identify Low Coverage Areas**:
   ```bash
   make test-cover-package
   ```

2. **View HTML Report**:
   ```bash
   make test-cover-html
   ```
   Red lines = untested code

3. **Add Tests**:
   - Focus on critical paths first
   - Add edge case tests
   - Test error conditions

4. **Re-run Coverage**:
   ```bash
   make test-cover
   ```

## Coverage Best Practices

1. **Aim for 80%+ overall coverage**
2. **Focus on critical paths** (ORM, Security, Auth)
3. **Test error conditions** (not just happy paths)
4. **Keep tests maintainable** (don't sacrifice quality for coverage)
5. **Review coverage reports regularly** (before PRs)

## Troubleshooting

### Coverage file not found
```bash
# Generate coverage first
make test-cover
```

### Coverage seems low
- Check if tests are actually running
- Verify test database is set up
- Check for skipped tests

### HTML report won't open
```bash
# Manually open
open backend/coverage/coverage.html  # macOS
xdg-open backend/coverage/coverage.html  # Linux
```

## Example Output

```
📊 Coverage Summary:
github.com/odoo-core/platform/internal/orm/operations    85.2%
github.com/odoo-core/platform/internal/orm/domain        92.1%
github.com/odoo-core/platform/internal/security          88.5%
github.com/odoo-core/platform/internal/auth              91.3%
...
total:                                                     87.3%

✅ Total Coverage: 87.3%
✅ Coverage (87.3%) meets threshold (80%)
```

