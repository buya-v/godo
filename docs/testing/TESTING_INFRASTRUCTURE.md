# Testing Infrastructure

## Overview

This document describes the automated testing infrastructure set up for the godo project.

## Issues Fixed

### 1. Model Bootstrap Error
**Problem**: `model.Description` was being used as a field, but it's actually a method `Description()`.

**Fix**: Changed `model.Description` to `model.Description()` in:
- `backend/internal/modules/installer.go`
- `backend/internal/models/bootstrap_models.go`

### 2. SQL Type Inference Error
**Problem**: PostgreSQL couldn't infer types when using `SELECT ... WHERE NOT EXISTS` pattern.

**Fix**: Changed to `INSERT ... ON CONFLICT DO NOTHING` with explicit type casting (`$1::VARCHAR`).

## Testing Infrastructure

### Makefile Targets

```bash
# Run all tests
make test

# Run tests with coverage
make test-cover

# Run tests for module installer specifically
make test-installer

# Run all module-related tests
make test-modules

# Build and test (runs tests after build)
make build-test

# Auto-test: format, lint, and test
make auto-test
```

### Test Scripts

#### `backend/scripts/auto-test.sh`
Automated test runner that:
1. Formats code
2. Runs tests with coverage
3. Reports pass/fail status

Usage:
```bash
./backend/scripts/auto-test.sh [package]
```

### GitHub Actions

A GitHub Actions workflow (`.github/workflows/test.yml`) automatically runs tests on:
- Push to `main` or `develop` branches
- Pull requests
- Manual trigger via `workflow_dispatch`

The workflow:
1. Sets up PostgreSQL service
2. Runs all tests
3. Generates coverage reports
4. Uploads coverage to Codecov

### Pre-commit Hook

A pre-commit hook (`backend/.git/hooks/pre-commit`) runs tests before commits:
- Only runs module tests (fast)
- Prevents committing broken code
- Can be bypassed with `--no-verify` if needed

## Test Files

### `backend/internal/modules/installer_test.go`
Comprehensive tests for module model bootstrapping:
- `TestBootstrapModuleModels`: Basic functionality
- `TestBootstrapModuleModelsWithEmptyRegistry`: Edge case handling
- `TestBootstrapModuleModelsFiltersByModule`: Module filtering

## Running Tests

### Local Development
```bash
cd backend
make test                    # All tests
make test-modules            # Module tests only
make test-installer          # Installer tests only
```

### Docker Environment
```bash
docker compose exec backend go test ./internal/modules -v
```

### CI/CD
Tests run automatically on:
- Every push to main/develop
- Every pull request
- Manual workflow dispatch

## Best Practices

1. **Run tests before committing**: Use `make auto-test` or the pre-commit hook
2. **Test specific packages**: Use `make test-package PKG=./internal/modules`
3. **Check coverage**: Use `make test-cover` to see coverage reports
4. **Fix linting issues**: Run `make lint` before committing

## Troubleshooting

### Tests fail with "operation not permitted"
- This is a sandbox restriction
- Run tests outside sandbox or in Docker container

### Tests fail with database errors
- Ensure PostgreSQL is running
- Check database connection settings
- Use test database: `DATABASE_URL=postgres://.../godo_test`

### Pre-commit hook not running
- Ensure `.git/hooks/pre-commit` is executable: `chmod +x .git/hooks/pre-commit`
- Git hooks directory may not exist in some setups

## Next Steps

1. Add more integration tests for module installation/uninstallation
2. Add E2E tests for the Apps management UI
3. Set up test coverage thresholds
4. Add performance benchmarks for module operations

