# Bootstrap Security Tests

## Overview

Comprehensive test suite for model bootstrapping and security setup functions. These tests verify that models are properly set up for access rights, field access rights, and record rules.

## Test Coverage

### 1. Access Rights Bootstrap Tests

**File**: `backend/internal/models/bootstrap_security_test.go`

#### `TestBootstrapDefaultAccessRights`
- Tests basic functionality of `BootstrapDefaultAccessRights`
- Verifies admin group creation
- Verifies access rights are created for all models
- Tests idempotency (can be called multiple times safely)

#### `TestBootstrapDefaultAccessRightsWithExistingGroup`
- Tests that function works when admin group already exists
- Verifies no duplicate groups are created

#### `TestBootstrapDefaultAccessRightsSkipsMissingModels`
- Tests that function gracefully skips models not in database
- Verifies no errors when model exists in registry but not in `ir_model` table

#### `TestBootstrapDefaultAccessRightsWithEmptyRegistry`
- Tests edge case with empty registry
- Verifies admin group is still created

#### `TestBootstrapDefaultAccessRightsFullPermissions`
- Verifies all permissions (read, write, create, unlink) are set to `true`
- Verifies `active` flag is set to `true`

### 2. Field Access Rights Tests

#### `TestModelsReadyForFieldAccessRights`
- Verifies models are properly bootstrapped for field access rights
- Tests that field access rights can be created for bootstrapped models
- Verifies model exists in `ir_model` table (required for field access rights)

### 3. Record Rules Tests

#### `TestModelsReadyForRecordRules`
- Verifies models are properly bootstrapped for record rules
- Tests that record rules can be created for bootstrapped models
- Verifies model exists in `ir_model` table (required for record rules)

### 4. Integration Tests

#### `TestCompleteBootstrapFlow`
- Tests the complete bootstrap flow:
  1. Bootstrap models (`BootstrapModels`)
  2. Bootstrap access rights (`BootstrapDefaultAccessRights`)
  3. Verify models are ready for field access rights
  4. Verify models are ready for record rules
- Tests multiple models at once
- Verifies all components work together

## How Models Are Used for Security

### 1. Access Rights (`ir_model_access`)
- **Bootstrap**: `BootstrapDefaultAccessRights()` creates access rights for all models
- **Requirement**: Model must exist in `ir_model` table (via `BootstrapModels()`)
- **Process**:
  1. Models are registered in registry via `init()` functions
  2. `BootstrapModels()` creates entries in `ir_model` table
  3. `BootstrapDefaultAccessRights()` creates access rights in `ir_model_access` table
  4. Access rights link models to user groups with permissions (read, write, create, unlink)

### 2. Field Access Rights (`ir_model_fields_access`)
- **Bootstrap**: No automatic bootstrap (must be created manually or via data files)
- **Requirement**: Model must exist in `ir_model` table
- **Process**:
  1. Models are bootstrapped via `BootstrapModels()`
  2. Field access rights are created manually or via data files
  3. Field access rights link models + fields to user groups with field-level permissions

### 3. Record Rules (`ir_rule`)
- **Bootstrap**: No automatic bootstrap (must be created manually or via data files)
- **Requirement**: Model must exist in `ir_model` table
- **Process**:
  1. Models are bootstrapped via `BootstrapModels()`
  2. Record rules are created manually or via data files
  3. Record rules apply domain filters to restrict record access based on user groups

## Running Tests

### All Bootstrap Security Tests
```bash
cd backend
go test ./internal/models -v -run TestBootstrap
```

### Specific Test
```bash
go test ./internal/models -v -run TestBootstrapDefaultAccessRights
go test ./internal/models -v -run TestModelsReadyForFieldAccessRights
go test ./internal/models -v -run TestModelsReadyForRecordRules
go test ./internal/models -v -run TestCompleteBootstrapFlow
```

### With Coverage
```bash
go test ./internal/models -v -cover -run TestBootstrap
```

## Test Database Setup

Tests use `testutil.SetupTestDB()` which:
- Creates a test database connection
- Sets up required tables via migrations
- Cleans up after tests complete

**Note**: Tests require a PostgreSQL database. Use Docker Compose or configure test database connection.

## Key Test Scenarios

1. **Happy Path**: Models → Bootstrap → Access Rights → Field Access → Record Rules
2. **Idempotency**: Multiple calls to bootstrap functions don't create duplicates
3. **Edge Cases**: Empty registry, missing models, existing groups
4. **Integration**: All components work together correctly

## Future Enhancements

1. Add bootstrap functions for field access rights (similar to access rights)
2. Add bootstrap functions for record rules (similar to access rights)
3. Add tests for module installation bootstrap flow
4. Add performance tests for bootstrap operations
5. Add tests for bootstrap with large number of models

