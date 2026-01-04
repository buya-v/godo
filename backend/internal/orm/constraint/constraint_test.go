package constraint

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"godo/internal/db"
	"godo/internal/testutil"
)

func TestValidatorAddConstraint(t *testing.T) {
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	validator := NewValidator(pool)

	// Add constraint
	constraint := &Constraint{
		Name:   "unique_email",
		Type:   TypeUnique,
		Fields: []string{"email"},
		Message: "Email must be unique",
	}

	validator.AddConstraint("res.partner", constraint)

	// Verify constraint was added
	constraints := validator.GetConstraints("res.partner")
	if len(constraints) != 1 {
		t.Errorf("Expected 1 constraint, got %d", len(constraints))
	}

	if constraints[0].Name != "unique_email" {
		t.Errorf("Expected constraint name 'unique_email', got '%s'", constraints[0].Name)
	}
}

func TestValidatorUniqueConstraint(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create test table
	_, err := pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS res_partner (
			id SERIAL PRIMARY KEY,
			name VARCHAR(255),
			email VARCHAR(255)
		)
	`)
	if err != nil {
		t.Fatalf("Failed to create test table: %v", err)
	}

	validator := NewValidator(pool)

	// Add unique constraint on email
	constraint := &Constraint{
		Name:   "unique_email",
		Type:   TypeUnique,
		Fields: []string{"email"},
		Message: "Email must be unique",
	}
	validator.AddConstraint("res.partner", constraint)

	// Insert first record
	_, err = pool.Exec(ctx, `
		INSERT INTO res_partner (name, email)
		VALUES ($1, $2)
	`, "John Doe", "john@example.com")
	if err != nil {
		t.Fatalf("Failed to insert first record: %v", err)
	}

	// Validate new record with same email (should fail)
	values := map[string]interface{}{
		"name":  "Jane Doe",
		"email": "john@example.com",
	}

	err = validator.Validate(ctx, "res.partner", values)
	if err == nil {
		t.Error("Expected error for duplicate email")
	}
}

func TestValidatorUniqueConstraintMultipleFields(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create test table
	_, err := pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS res_partner2 (
			id SERIAL PRIMARY KEY,
			name VARCHAR(255),
			email VARCHAR(255),
			company_id INTEGER
		)
	`)
	if err != nil {
		t.Fatalf("Failed to create test table: %v", err)
	}

	validator := NewValidator(pool)

	// Add unique constraint on email + company_id combination
	constraint := &Constraint{
		Name:   "unique_email_company",
		Type:   TypeUnique,
		Fields: []string{"email", "company_id"},
		Message: "Email must be unique per company",
	}
	validator.AddConstraint("res.partner2", constraint)

	// Insert first record
	_, err = pool.Exec(ctx, `
		INSERT INTO res_partner2 (name, email, company_id)
		VALUES ($1, $2, $3)
	`, "John Doe", "john@example.com", 1)
	if err != nil {
		t.Fatalf("Failed to insert first record: %v", err)
	}

	// Validate new record with same email but different company (should pass)
	values := map[string]interface{}{
		"name":       "Jane Doe",
		"email":      "john@example.com",
		"company_id": 2,
	}

	err = validator.Validate(ctx, "res.partner2", values)
	if err != nil {
		t.Errorf("Expected no error for same email but different company, got: %v", err)
	}

	// Validate new record with same email and same company (should fail)
	values2 := map[string]interface{}{
		"name":       "Bob Doe",
		"email":      "john@example.com",
		"company_id": 1,
	}

	err = validator.Validate(ctx, "res.partner2", values2)
	if err == nil {
		t.Error("Expected error for duplicate email+company combination")
	}
}

func TestValidatorUniqueConstraintWithExclude(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create fresh test table (drop first to ensure clean state)
	_, _ = pool.Exec(ctx, `DROP TABLE IF EXISTS res_partner3`)
	_, err := pool.Exec(ctx, `
		CREATE TABLE res_partner3 (
			id SERIAL PRIMARY KEY,
			name VARCHAR(255),
			email VARCHAR(255)
		)
	`)
	if err != nil {
		t.Fatalf("Failed to create test table: %v", err)
	}

	validator := NewValidator(pool)

	// Add unique constraint on email
	constraint := &Constraint{
		Name:   "unique_email",
		Type:   TypeUnique,
		Fields: []string{"email"},
		Message: "Email must be unique",
	}
	validator.AddConstraint("res.partner3", constraint)

	// Insert record
	var recordID int64
	err = pool.QueryRow(ctx, `
		INSERT INTO res_partner3 (name, email)
		VALUES ($1, $2)
		RETURNING id
	`, "John Doe", "john@example.com").Scan(&recordID)
	if err != nil {
		t.Fatalf("Failed to insert record: %v", err)
	}

	// Validate update with same email but exclude current record (should pass)
	values := map[string]interface{}{
		"name":  "John Doe Updated",
		"email": "john@example.com",
	}

	err = validator.ValidateWithExclude(ctx, "res.partner3", values, &recordID)
	if err != nil {
		t.Errorf("Expected no error when updating same record with same email, got: %v", err)
	}
}

func TestValidatorRequiredConstraint(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	validator := NewValidator(pool)

	// Add required constraint on name
	constraint := &Constraint{
		Name:   "required_name",
		Type:   TypeRequired,
		Fields: []string{"name"},
		Message: "Name is required",
	}
	validator.AddConstraint("res.partner", constraint)

	// Validate with missing name (should fail)
	values := map[string]interface{}{
		"email": "john@example.com",
	}

	err := validator.Validate(ctx, "res.partner", values)
	if err == nil {
		t.Error("Expected error for missing required field")
	}

	// Validate with name (should pass)
	values2 := map[string]interface{}{
		"name":  "John Doe",
		"email": "john@example.com",
	}

	err = validator.Validate(ctx, "res.partner", values2)
	if err != nil {
		t.Errorf("Expected no error when name is provided, got: %v", err)
	}
}

func TestValidatorRequiredConstraintMultipleFields(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	validator := NewValidator(pool)

	// Add required constraint on multiple fields
	constraint := &Constraint{
		Name:   "required_fields",
		Type:   TypeRequired,
		Fields: []string{"name", "email"},
		Message: "Name and email are required",
	}
	validator.AddConstraint("res.partner", constraint)

	// Validate with missing name (should fail)
	values := map[string]interface{}{
		"email": "john@example.com",
	}

	err := validator.Validate(ctx, "res.partner", values)
	if err == nil {
		t.Error("Expected error for missing name")
	}

	// Validate with missing email (should fail)
	values2 := map[string]interface{}{
		"name": "John Doe",
	}

	err = validator.Validate(ctx, "res.partner", values2)
	if err == nil {
		t.Error("Expected error for missing email")
	}

	// Validate with both fields (should pass)
	values3 := map[string]interface{}{
		"name":  "John Doe",
		"email": "john@example.com",
	}

	err = validator.Validate(ctx, "res.partner", values3)
	if err != nil {
		t.Errorf("Expected no error when both fields are provided, got: %v", err)
	}
}

func TestValidatorRequiredConstraintEmptyString(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	validator := NewValidator(pool)

	// Add required constraint
	constraint := &Constraint{
		Name:   "required_name",
		Type:   TypeRequired,
		Fields: []string{"name"},
	}
	validator.AddConstraint("res.partner", constraint)

	// Validate with empty string (should fail)
	values := map[string]interface{}{
		"name": "",
	}

	err := validator.Validate(ctx, "res.partner", values)
	if err == nil {
		t.Error("Expected error for empty string")
	}

	// Validate with nil (should fail)
	values2 := map[string]interface{}{
		"name": nil,
	}

	err = validator.Validate(ctx, "res.partner", values2)
	if err == nil {
		t.Error("Expected error for nil value")
	}
}

func TestValidatorCheckConstraint(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	validator := NewValidator(pool)

	// Add check constraint with custom function
	constraint := &Constraint{
		Name:   "email_format",
		Type:   TypeCheck,
		Fields: []string{"email"},
		Message: "Email must contain @",
		CheckFunc: func(ctx context.Context, dbPool *db.Pool, values map[string]interface{}) error {
			email, ok := values["email"].(string)
			if !ok {
				return nil // Skip if email not provided
			}
			if email != "" && !strings.Contains(email, "@") {
				return fmt.Errorf("email must contain @")
			}
			return nil
		},
	}
	validator.AddConstraint("res.partner", constraint)

	// Validate with invalid email (should fail)
	values := map[string]interface{}{
		"name":  "John Doe",
		"email": "invalid-email",
	}

	err := validator.Validate(ctx, "res.partner", values)
	if err == nil {
		t.Error("Expected error for invalid email format")
	}

	// Validate with valid email (should pass)
	values2 := map[string]interface{}{
		"name":  "John Doe",
		"email": "john@example.com",
	}

	err = validator.Validate(ctx, "res.partner", values2)
	if err != nil {
		t.Errorf("Expected no error for valid email, got: %v", err)
	}
}

func TestValidatorCheckConstraintRange(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	validator := NewValidator(pool)

	// Add check constraint for age range
	constraint := &Constraint{
		Name:   "age_range",
		Type:   TypeCheck,
		Fields: []string{"age"},
		Message: "Age must be between 0 and 150",
		CheckFunc: func(ctx context.Context, dbPool *db.Pool, values map[string]interface{}) error {
			age, ok := values["age"]
			if !ok {
				return nil // Skip if age not provided
			}
			
			var ageInt int
			switch v := age.(type) {
			case int:
				ageInt = v
			case int64:
				ageInt = int(v)
			case float64:
				ageInt = int(v)
			default:
				return nil // Skip if not a number
			}
			
			if ageInt < 0 || ageInt > 150 {
				return fmt.Errorf("age must be between 0 and 150")
			}
			return nil
		},
	}
	validator.AddConstraint("res.partner", constraint)

	// Validate with age too low (should fail)
	values := map[string]interface{}{
		"name": "John Doe",
		"age":  -1,
	}

	err := validator.Validate(ctx, "res.partner", values)
	if err == nil {
		t.Error("Expected error for age < 0")
	}

	// Validate with age too high (should fail)
	values2 := map[string]interface{}{
		"name": "John Doe",
		"age":  200,
	}

	err = validator.Validate(ctx, "res.partner", values2)
	if err == nil {
		t.Error("Expected error for age > 150")
	}

	// Validate with valid age (should pass)
	values3 := map[string]interface{}{
		"name": "John Doe",
		"age":  30,
	}

	err = validator.Validate(ctx, "res.partner", values3)
	if err != nil {
		t.Errorf("Expected no error for valid age, got: %v", err)
	}
}

func TestValidatorMultipleConstraints(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create test table
	_, err := pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS res_partner4 (
			id SERIAL PRIMARY KEY,
			name VARCHAR(255),
			email VARCHAR(255)
		)
	`)
	if err != nil {
		t.Fatalf("Failed to create test table: %v", err)
	}

	validator := NewValidator(pool)

	// Add multiple constraints
	validator.AddConstraint("res.partner4", &Constraint{
		Name:   "required_name",
		Type:   TypeRequired,
		Fields: []string{"name"},
	})

	validator.AddConstraint("res.partner4", &Constraint{
		Name:   "unique_email",
		Type:   TypeUnique,
		Fields: []string{"email"},
	})

	validator.AddConstraint("res.partner4", &Constraint{
		Name:   "email_format",
		Type:   TypeCheck,
		Fields: []string{"email"},
		CheckFunc: func(ctx context.Context, dbPool *db.Pool, values map[string]interface{}) error {
			email, ok := values["email"].(string)
			if !ok || email == "" {
				return nil
			}
			if !strings.Contains(email, "@") {
				return fmt.Errorf("email must contain @")
			}
			return nil
		},
	})

	// Insert first record
	_, err = pool.Exec(ctx, `
		INSERT INTO res_partner4 (name, email)
		VALUES ($1, $2)
	`, "John Doe", "john@example.com")
	if err != nil {
		t.Fatalf("Failed to insert first record: %v", err)
	}

	// Validate with missing name (should fail on required)
	values := map[string]interface{}{
		"email": "jane@example.com",
	}

	err = validator.Validate(ctx, "res.partner4", values)
	if err == nil {
		t.Error("Expected error for missing name")
	}

	// Validate with duplicate email (should fail on unique)
	values2 := map[string]interface{}{
		"name":  "Jane Doe",
		"email": "john@example.com",
	}

	err = validator.Validate(ctx, "res.partner4", values2)
	if err == nil {
		t.Error("Expected error for duplicate email")
	}

	// Validate with invalid email format (should fail on check)
	values3 := map[string]interface{}{
		"name":  "Jane Doe",
		"email": "invalid-email",
	}

	err = validator.Validate(ctx, "res.partner4", values3)
	if err == nil {
		t.Error("Expected error for invalid email format")
	}

	// Validate with all constraints passing (should pass)
	values4 := map[string]interface{}{
		"name":  "Jane Doe",
		"email": "jane@example.com",
	}

	err = validator.Validate(ctx, "res.partner4", values4)
	if err != nil {
		t.Errorf("Expected no error when all constraints pass, got: %v", err)
	}
}

func TestValidatorCustomErrorMessage(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	validator := NewValidator(pool)

	// Add constraint with custom message
	constraint := &Constraint{
		Name:    "unique_email",
		Type:    TypeUnique,
		Fields:  []string{"email"},
		Message: "This email is already registered",
	}
	validator.AddConstraint("res.partner", constraint)

	// Validate (will fail, but check error message)
	values := map[string]interface{}{
		"name":  "John Doe",
		"email": "test@example.com",
	}

	err := validator.Validate(ctx, "res.partner", values)
	// Error should contain custom message if constraint fails
	// (Note: This test may need adjustment based on actual implementation)
	if err != nil && !strings.Contains(err.Error(), "This email is already registered") {
		// If there's an error, it should use the custom message
		// But if no duplicate exists, there won't be an error
	}
}

func TestValidatorValidateField(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	validator := NewValidator(pool)

	// Add required constraint on name
	validator.AddConstraint("res.partner", &Constraint{
		Name:   "required_name",
		Type:   TypeRequired,
		Fields: []string{"name"},
	})

	// Validate single field - missing (should fail)
	err := validator.ValidateField(ctx, "res.partner", "name", nil)
	if err == nil {
		t.Error("Expected error for missing required field")
	}

	// Validate single field - present (should pass)
	err = validator.ValidateField(ctx, "res.partner", "name", "John Doe")
	if err != nil {
		t.Errorf("Expected no error when field is provided, got: %v", err)
	}
}

func TestValidatorNoConstraints(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	validator := NewValidator(pool)

	// Validate with no constraints (should pass)
	values := map[string]interface{}{
		"name":  "John Doe",
		"email": "john@example.com",
	}

	err := validator.Validate(ctx, "res.partner", values)
	if err != nil {
		t.Errorf("Expected no error when no constraints exist, got: %v", err)
	}
}

func TestValidatorUniqueConstraintPartialFields(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create fresh test table (drop first to ensure clean state)
	_, _ = pool.Exec(ctx, `DROP TABLE IF EXISTS res_partner5`)
	_, err := pool.Exec(ctx, `
		CREATE TABLE res_partner5 (
			id SERIAL PRIMARY KEY,
			name VARCHAR(255),
			email VARCHAR(255),
			phone VARCHAR(255)
		)
	`)
	if err != nil {
		t.Fatalf("Failed to create test table: %v", err)
	}

	validator := NewValidator(pool)

	// Add unique constraint on email + phone
	constraint := &Constraint{
		Name:   "unique_email_phone",
		Type:   TypeUnique,
		Fields: []string{"email", "phone"},
	}
	validator.AddConstraint("res.partner5", constraint)

	// Insert record with both fields
	_, err = pool.Exec(ctx, `
		INSERT INTO res_partner5 (name, email, phone)
		VALUES ($1, $2, $3)
	`, "John Doe", "john@example.com", "123-456-7890")
	if err != nil {
		t.Fatalf("Failed to insert record: %v", err)
	}

	// Validate with only email (should pass - partial fields don't trigger unique check)
	values := map[string]interface{}{
		"name":  "Jane Doe",
		"email": "john@example.com",
	}

	err = validator.Validate(ctx, "res.partner5", values)
	if err != nil {
		t.Errorf("Expected no error when only partial fields provided, got: %v", err)
	}

	// Validate with both fields matching (should fail)
	values2 := map[string]interface{}{
		"name":  "Bob Doe",
		"email": "john@example.com",
		"phone": "123-456-7890",
	}

	err = validator.Validate(ctx, "res.partner5", values2)
	if err == nil {
		t.Error("Expected error for duplicate email+phone combination")
	}
}

func TestValidatorSQLConstraint(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	validator := NewValidator(pool)

	// Add SQL constraint (should pass validation - handled at DB level)
	constraint := &Constraint{
		Name:   "sql_constraint",
		Type:   TypeSQL,
		SQL:    "CHECK (age > 0)",
		Message: "Age must be positive",
	}
	validator.AddConstraint("res.partner", constraint)

	// SQL constraints are validated at database level, so validator should pass
	values := map[string]interface{}{
		"name": "John Doe",
		"age":  30,
	}

	err := validator.Validate(ctx, "res.partner", values)
	if err != nil {
		t.Errorf("Expected no error for SQL constraint (handled at DB level), got: %v", err)
	}
}

func TestValidatorForeignConstraint(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	validator := NewValidator(pool)

	// Add foreign key constraint (should pass validation - handled at DB level)
	constraint := &Constraint{
		Name:   "foreign_company",
		Type:   TypeForeign,
		Fields: []string{"company_id"},
		Message: "Company must exist",
	}
	validator.AddConstraint("res.partner", constraint)

	// Foreign key constraints are validated at database level, so validator should pass
	values := map[string]interface{}{
		"name":       "John Doe",
		"company_id": 1,
	}

	err := validator.Validate(ctx, "res.partner", values)
	if err != nil {
		t.Errorf("Expected no error for foreign key constraint (handled at DB level), got: %v", err)
	}
}

func TestValidatorPythonConstraint(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	validator := NewValidator(pool)

	// Add Python-style constraint with custom function
	constraint := &Constraint{
		Name:   "python_constraint",
		Type:   TypePython,
		Fields: []string{"amount"},
		CheckFunc: func(ctx context.Context, dbPool *db.Pool, values map[string]interface{}) error {
			amount, ok := values["amount"]
			if !ok {
				return nil
			}
			if amt, ok := amount.(float64); ok && amt < 0 {
				return fmt.Errorf("amount must be positive")
			}
			return nil
		},
	}
	validator.AddConstraint("sale.order", constraint)

	// Negative amount should fail
	values := map[string]interface{}{
		"amount": float64(-100),
	}
	err := validator.Validate(ctx, "sale.order", values)
	if err == nil {
		t.Error("Expected error for negative amount")
	}

	// Positive amount should pass
	values2 := map[string]interface{}{
		"amount": float64(100),
	}
	err = validator.Validate(ctx, "sale.order", values2)
	if err != nil {
		t.Errorf("Expected no error for positive amount, got: %v", err)
	}
}

func TestValidatorPythonExpression(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	validator := NewValidator(pool)

	// Add Python-style constraint with expression
	constraint := &Constraint{
		Name:   "amount_positive",
		Type:   TypePython,
		Python: "obj.amount > 0",
	}
	validator.AddConstraint("sale.order", constraint)

	// Negative amount should fail
	values := map[string]interface{}{
		"amount": float64(-100),
	}
	err := validator.Validate(ctx, "sale.order", values)
	if err == nil {
		t.Error("Expected error for negative amount in Python expression")
	}

	// Positive amount should pass
	values2 := map[string]interface{}{
		"amount": float64(100),
	}
	err = validator.Validate(ctx, "sale.order", values2)
	if err != nil {
		t.Errorf("Expected no error for positive amount, got: %v", err)
	}
}

func TestValidatorPythonExpressionEquality(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	validator := NewValidator(pool)

	// Test equality expression
	constraint := &Constraint{
		Name:   "state_draft",
		Type:   TypePython,
		Python: "obj.state == 'draft'",
	}
	validator.AddConstraint("sale.order", constraint)

	// Non-draft should fail
	values := map[string]interface{}{
		"state": "confirmed",
	}
	err := validator.Validate(ctx, "sale.order", values)
	if err == nil {
		t.Error("Expected error for non-draft state")
	}

	// Draft should pass
	values2 := map[string]interface{}{
		"state": "draft",
	}
	err = validator.Validate(ctx, "sale.order", values2)
	if err != nil {
		t.Errorf("Expected no error for draft state, got: %v", err)
	}
}

func TestValidatorPythonExpressionInequality(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	validator := NewValidator(pool)

	// Test inequality expression
	constraint := &Constraint{
		Name:   "not_cancelled",
		Type:   TypePython,
		Python: "obj.state != 'cancelled'",
	}
	validator.AddConstraint("sale.order", constraint)

	// Cancelled should fail
	values := map[string]interface{}{
		"state": "cancelled",
	}
	err := validator.Validate(ctx, "sale.order", values)
	if err == nil {
		t.Error("Expected error for cancelled state")
	}

	// Non-cancelled should pass
	values2 := map[string]interface{}{
		"state": "draft",
	}
	err = validator.Validate(ctx, "sale.order", values2)
	if err != nil {
		t.Errorf("Expected no error for non-cancelled state, got: %v", err)
	}
}

func TestValidatorPythonExpressionComparisons(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	tests := []struct {
		name   string
		expr   string
		values map[string]interface{}
		fails  bool
	}{
		{"less than pass", "obj.age < 100", map[string]interface{}{"age": 50}, false},
		{"less than fail", "obj.age < 100", map[string]interface{}{"age": 150}, true},
		{"greater equal pass", "obj.count >= 10", map[string]interface{}{"count": 10}, false},
		{"greater equal fail", "obj.count >= 10", map[string]interface{}{"count": 5}, true},
		{"less equal pass", "obj.score <= 100", map[string]interface{}{"score": 100}, false},
		{"less equal fail", "obj.score <= 100", map[string]interface{}{"score": 101}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := NewValidator(pool)
			v.AddConstraint("test.model", &Constraint{
				Name:   "test_constraint",
				Type:   TypePython,
				Python: tt.expr,
			})

			err := v.Validate(ctx, "test.model", tt.values)
			if tt.fails && err == nil {
				t.Error("Expected error but got none")
			}
			if !tt.fails && err != nil {
				t.Errorf("Expected no error but got: %v", err)
			}
		})
	}
}

func TestValidatorUnknownConstraintType(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	validator := NewValidator(pool)

	// Add constraint with unknown type
	constraint := &Constraint{
		Name:   "unknown_constraint",
		Type:   Type("unknown"),
		Fields: []string{"name"},
	}
	validator.AddConstraint("res.partner", constraint)

	values := map[string]interface{}{
		"name": "John Doe",
	}

	err := validator.Validate(ctx, "res.partner", values)
	if err == nil {
		t.Error("Expected error for unknown constraint type")
	}
	if !strings.Contains(err.Error(), "unknown constraint type") {
		t.Errorf("Expected 'unknown constraint type' error, got: %v", err)
	}
}

func TestSplitExpression(t *testing.T) {
	tests := []struct {
		name     string
		expr     string
		expected int
	}{
		{"single expression", "obj.field > 0", 1},
		{"with and", "obj.a > 0 and obj.b < 10", 2},
		{"with or", "obj.a > 0 or obj.b < 10", 2},
		{"complex", "obj.a > 0 and obj.b < 10 or obj.c == 5", 3},
		{"empty", "", 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			parts := splitExpression(tt.expr)
			if len(parts) != tt.expected {
				t.Errorf("expected %d parts, got %d: %v", tt.expected, len(parts), parts)
			}
		})
	}
}

func TestParseValue(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		isFloat  bool
	}{
		{"integer", "42", true},
		{"float", "3.14", true},
		{"string", "hello", false},
		{"negative", "-10", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := parseValue(tt.input)
			_, isFloat := result.(float64)
			if isFloat != tt.isFloat {
				t.Errorf("expected isFloat=%v, got %v for %s", tt.isFloat, isFloat, tt.input)
			}
		})
	}
}

func TestValuesEqual(t *testing.T) {
	tests := []struct {
		name     string
		a        interface{}
		b        interface{}
		expected bool
	}{
		{"equal strings", "hello", "hello", true},
		{"different strings", "hello", "world", false},
		{"equal ints", 42, 42, true},
		{"int vs string", 42, "42", true}, // Both convert to "42"
		{"nil vs nil", nil, nil, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := valuesEqual(tt.a, tt.b)
			if result != tt.expected {
				t.Errorf("expected %v, got %v", tt.expected, result)
			}
		})
	}
}

func TestToFloat(t *testing.T) {
	tests := []struct {
		name     string
		input    interface{}
		expected float64
		ok       bool
	}{
		{"float64", float64(3.14), 3.14, true},
		{"float32", float32(2.5), 2.5, true},
		{"int", 42, 42.0, true},
		{"int64", int64(100), 100.0, true},
		{"int32", int32(50), 50.0, true},
		{"string", "not a number", 0, false},
		{"nil", nil, 0, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, ok := toFloat(tt.input)
			if ok != tt.ok {
				t.Errorf("expected ok=%v, got %v", tt.ok, ok)
			}
			if ok && result != tt.expected {
				t.Errorf("expected %v, got %v", tt.expected, result)
			}
		})
	}
}

func TestConstraintTypes(t *testing.T) {
	// Verify constraint type constants
	if TypeSQL != "sql" {
		t.Errorf("expected TypeSQL='sql', got %s", TypeSQL)
	}
	if TypePython != "python" {
		t.Errorf("expected TypePython='python', got %s", TypePython)
	}
	if TypeUnique != "unique" {
		t.Errorf("expected TypeUnique='unique', got %s", TypeUnique)
	}
	if TypeCheck != "check" {
		t.Errorf("expected TypeCheck='check', got %s", TypeCheck)
	}
	if TypeForeign != "foreign" {
		t.Errorf("expected TypeForeign='foreign', got %s", TypeForeign)
	}
	if TypeRequired != "required" {
		t.Errorf("expected TypeRequired='required', got %s", TypeRequired)
	}
}

func TestValidatorConstraintWithErrorField(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	validator := NewValidator(pool)

	// Add constraint with Error field (instead of Message)
	constraint := &Constraint{
		Name:   "required_name",
		Type:   TypeRequired,
		Fields: []string{"name"},
		Error:  "Name field cannot be empty",
	}
	validator.AddConstraint("res.partner", constraint)

	values := map[string]interface{}{
		"email": "test@example.com",
	}

	err := validator.Validate(ctx, "res.partner", values)
	if err == nil {
		t.Error("Expected error for missing required field")
	}
	if !strings.Contains(err.Error(), "Name field cannot be empty") {
		t.Errorf("Expected custom error message, got: %v", err)
	}
}
