package rest

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestTranslateError_Nil(t *testing.T) {
	result := TranslateError(nil)
	if result != nil {
		t.Error("Expected nil for nil error")
	}
}

func TestTranslateError_NoRows(t *testing.T) {
	result := TranslateError(pgx.ErrNoRows)

	if result.Code != ErrCodeNotFound {
		t.Errorf("Expected code %s, got %s", ErrCodeNotFound, result.Code)
	}
	if result.HTTPStatus != http.StatusNotFound {
		t.Errorf("Expected status %d, got %d", http.StatusNotFound, result.HTTPStatus)
	}
	if result.Message != "The requested record was not found" {
		t.Errorf("Unexpected message: %s", result.Message)
	}
}

func TestTranslateError_AccessDenied(t *testing.T) {
	err := errors.New("access denied for model res.partner")
	result := TranslateError(err)

	if result.Code != ErrCodeAccessDenied {
		t.Errorf("Expected code %s, got %s", ErrCodeAccessDenied, result.Code)
	}
	if result.HTTPStatus != http.StatusForbidden {
		t.Errorf("Expected status %d, got %d", http.StatusForbidden, result.HTTPStatus)
	}
}

func TestTranslateError_ConstraintValidation(t *testing.T) {
	err := errors.New("constraint validation failed: email: Email format is invalid")
	result := TranslateError(err)

	if result.Code != ErrCodeConstraint {
		t.Errorf("Expected code %s, got %s", ErrCodeConstraint, result.Code)
	}
	if result.Field != "email" {
		t.Errorf("Expected field 'email', got '%s'", result.Field)
	}
	if result.Message != "Email format is invalid" {
		t.Errorf("Unexpected message: %s", result.Message)
	}
}

func TestTranslateError_BulkLimit(t *testing.T) {
	err := errors.New("bulk operation limit exceeded: attempted to modify 2000 records (maximum 1000 allowed)")
	result := TranslateError(err)

	if result.Code != ErrCodeBulkLimitError {
		t.Errorf("Expected code %s, got %s", ErrCodeBulkLimitError, result.Code)
	}
	if result.Suggestion == "" {
		t.Error("Expected a suggestion for bulk limit error")
	}
}

func TestTranslateError_Dependency(t *testing.T) {
	err := errors.New("cannot uninstall: module X depends on this module")
	result := TranslateError(err)

	if result.Code != ErrCodeDependencyError {
		t.Errorf("Expected code %s, got %s", ErrCodeDependencyError, result.Code)
	}
	if result.HTTPStatus != http.StatusConflict {
		t.Errorf("Expected status %d, got %d", http.StatusConflict, result.HTTPStatus)
	}
}

func TestTranslateError_UniqueViolation(t *testing.T) {
	pgErr := &pgconn.PgError{
		Code:    "23505",
		Message: `duplicate key value violates unique constraint "res_users_email_key"`,
	}
	result := TranslateError(pgErr)

	if result.Code != ErrCodeConflict {
		t.Errorf("Expected code %s, got %s", ErrCodeConflict, result.Code)
	}
	if result.HTTPStatus != http.StatusConflict {
		t.Errorf("Expected status %d, got %d", http.StatusConflict, result.HTTPStatus)
	}
	if result.Field != "email" {
		t.Errorf("Expected field 'email', got '%s'", result.Field)
	}
}

func TestTranslateError_UniqueViolationLogin(t *testing.T) {
	pgErr := &pgconn.PgError{
		Code:    "23505",
		Message: `duplicate key value violates unique constraint "res_users_login_key"`,
	}
	result := TranslateError(pgErr)

	if result.Field != "login" {
		t.Errorf("Expected field 'login', got '%s'", result.Field)
	}
	if result.Message != "This username is already taken" {
		t.Errorf("Unexpected message: %s", result.Message)
	}
}

func TestTranslateError_ForeignKeyViolation_Referenced(t *testing.T) {
	pgErr := &pgconn.PgError{
		Code:    "23503",
		Message: `violates foreign key constraint "res_users_company_id_fkey"`,
		Detail:  `Key (id)=(1) is still referenced from table "res_users".`,
	}
	result := TranslateError(pgErr)

	if result.Code != ErrCodeConstraint {
		t.Errorf("Expected code %s, got %s", ErrCodeConstraint, result.Code)
	}
	if result.Message != "Cannot delete this record because it is referenced by other records" {
		t.Errorf("Unexpected message: %s", result.Message)
	}
}

func TestTranslateError_NotNullViolation(t *testing.T) {
	pgErr := &pgconn.PgError{
		Code:       "23502",
		Message:    `null value in column "name" violates not-null constraint`,
		ColumnName: "name",
	}
	result := TranslateError(pgErr)

	if result.Code != ErrCodeValidation {
		t.Errorf("Expected code %s, got %s", ErrCodeValidation, result.Code)
	}
	if result.Field != "name" {
		t.Errorf("Expected field 'name', got '%s'", result.Field)
	}
	if result.Message != "name is required" {
		t.Errorf("Unexpected message: %s", result.Message)
	}
}

func TestTranslateError_StringTooLong(t *testing.T) {
	pgErr := &pgconn.PgError{
		Code:    "22001",
		Message: `value too long for type character varying(100)`,
	}
	result := TranslateError(pgErr)

	if result.Code != ErrCodeValidation {
		t.Errorf("Expected code %s, got %s", ErrCodeValidation, result.Code)
	}
	if result.Message != "Input value is too long" {
		t.Errorf("Unexpected message: %s", result.Message)
	}
}

func TestTranslateError_DefaultInternalError(t *testing.T) {
	err := errors.New("some random internal error")
	result := TranslateError(err)

	if result.Code != ErrCodeInternalError {
		t.Errorf("Expected code %s, got %s", ErrCodeInternalError, result.Code)
	}
	if result.HTTPStatus != http.StatusInternalServerError {
		t.Errorf("Expected status %d, got %d", http.StatusInternalServerError, result.HTTPStatus)
	}
	if result.Message != "An unexpected error occurred" {
		t.Errorf("Unexpected message: %s", result.Message)
	}
}

func TestHumanizeFieldName(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"login", "username"},
		{"email", "email address"},
		{"company_id", "company"},
		{"some_field_name", "Some Field Name"},
		{"name", "name"},
	}

	for _, tt := range tests {
		result := humanizeFieldName(tt.input)
		if result != tt.expected {
			t.Errorf("humanizeFieldName(%q) = %q, want %q", tt.input, result, tt.expected)
		}
	}
}

func TestNewValidationError(t *testing.T) {
	err := NewValidationError("email", "Email is required")

	if err.Code != ErrCodeValidation {
		t.Errorf("Expected code %s, got %s", ErrCodeValidation, err.Code)
	}
	if err.Field != "email" {
		t.Errorf("Expected field 'email', got '%s'", err.Field)
	}
	if err.HTTPStatus != http.StatusBadRequest {
		t.Errorf("Expected status %d, got %d", http.StatusBadRequest, err.HTTPStatus)
	}
}

func TestNewNotFoundError(t *testing.T) {
	err := NewNotFoundError("User")

	if err.Code != ErrCodeNotFound {
		t.Errorf("Expected code %s, got %s", ErrCodeNotFound, err.Code)
	}
	if err.Message != "User not found" {
		t.Errorf("Unexpected message: %s", err.Message)
	}
	if err.HTTPStatus != http.StatusNotFound {
		t.Errorf("Expected status %d, got %d", http.StatusNotFound, err.HTTPStatus)
	}
}

func TestNewAccessDeniedError(t *testing.T) {
	err := NewAccessDeniedError("delete this record")

	if err.Code != ErrCodeAccessDenied {
		t.Errorf("Expected code %s, got %s", ErrCodeAccessDenied, err.Code)
	}
	if err.Message != "You don't have permission to delete this record" {
		t.Errorf("Unexpected message: %s", err.Message)
	}
	if err.HTTPStatus != http.StatusForbidden {
		t.Errorf("Expected status %d, got %d", http.StatusForbidden, err.HTTPStatus)
	}
}

func TestAPIError_Error(t *testing.T) {
	apiErr := &APIError{
		Code:    ErrCodeValidation,
		Message: "Test error message",
	}
	if apiErr.Error() != "Test error message" {
		t.Errorf("APIError.Error() = %q, want %q", apiErr.Error(), "Test error message")
	}
}

func TestTranslateError_AlreadyAPIError(t *testing.T) {
	original := &APIError{
		Code:       ErrCodeValidation,
		Message:    "Original error",
		HTTPStatus: http.StatusBadRequest,
	}
	result := TranslateError(original)
	if result != original {
		t.Error("Expected same APIError instance to be returned")
	}
}

func TestTranslateError_ValidationErrors(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  ErrorCode
	}{
		{"required error", "field name is required", ErrCodeValidation},
		{"invalid error", "invalid email format", ErrCodeValidation},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := TranslateError(errors.New(tt.input))
			if result.Code != tt.want {
				t.Errorf("Expected code %s, got %s", tt.want, result.Code)
			}
		})
	}
}

func TestTranslateError_CheckViolation(t *testing.T) {
	tests := []struct {
		name          string
		pgErr         *pgconn.PgError
		wantMessage   string
	}{
		{
			"positive constraint",
			&pgconn.PgError{
				Code:    "23514",
				Message: `violates check constraint "res_partner_age_positive"`,
			},
			"Value must be positive",
		},
		{
			"email constraint",
			&pgconn.PgError{
				Code:    "23514",
				Message: `violates check constraint "res_partner_email_check"`,
			},
			"Please enter a valid email address",
		},
		{
			"phone constraint",
			&pgconn.PgError{
				Code:    "23514",
				Message: `violates check constraint "res_partner_phone_check"`,
			},
			"Please enter a valid phone number",
		},
		{
			"generic constraint",
			&pgconn.PgError{
				Code:    "23514",
				Message: `violates check constraint "some_other_constraint"`,
			},
			"Value does not meet requirements",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := TranslateError(tt.pgErr)
			if result.Message != tt.wantMessage {
				t.Errorf("Expected message %q, got %q", tt.wantMessage, result.Message)
			}
		})
	}
}

func TestTranslateError_InvalidTextRepresentation(t *testing.T) {
	pgErr := &pgconn.PgError{
		Code:    "22P02",
		Message: `invalid input syntax for type integer: "abc"`,
	}
	result := TranslateError(pgErr)

	if result.Code != ErrCodeInvalidInput {
		t.Errorf("Expected code %s, got %s", ErrCodeInvalidInput, result.Code)
	}
	if result.Message != "Invalid input format" {
		t.Errorf("Unexpected message: %s", result.Message)
	}
}

func TestTranslateError_UndefinedTable(t *testing.T) {
	pgErr := &pgconn.PgError{
		Code:    "42P01",
		Message: `relation "non_existent_table" does not exist`,
	}
	result := TranslateError(pgErr)

	if result.Code != ErrCodeInternalError {
		t.Errorf("Expected code %s, got %s", ErrCodeInternalError, result.Code)
	}
	if result.HTTPStatus != http.StatusNotFound {
		t.Errorf("Expected status %d, got %d", http.StatusNotFound, result.HTTPStatus)
	}
}

func TestTranslateError_UndefinedColumn(t *testing.T) {
	pgErr := &pgconn.PgError{
		Code:    "42703",
		Message: `column "non_existent" does not exist`,
	}
	result := TranslateError(pgErr)

	if result.Code != ErrCodeInvalidInput {
		t.Errorf("Expected code %s, got %s", ErrCodeInvalidInput, result.Code)
	}
	if result.Message != "Invalid field specified" {
		t.Errorf("Unexpected message: %s", result.Message)
	}
}

func TestTranslateError_UnknownPgError(t *testing.T) {
	pgErr := &pgconn.PgError{
		Code:    "12345",
		Message: `some unknown error`,
	}
	result := TranslateError(pgErr)

	if result.Code != ErrCodeDatabaseError {
		t.Errorf("Expected code %s, got %s", ErrCodeDatabaseError, result.Code)
	}
	if result.HTTPStatus != http.StatusInternalServerError {
		t.Errorf("Expected status %d, got %d", http.StatusInternalServerError, result.HTTPStatus)
	}
}

func TestTranslateError_UniqueViolationName(t *testing.T) {
	pgErr := &pgconn.PgError{
		Code:    "23505",
		Message: `duplicate key value violates unique constraint "res_partner_name_key"`,
	}
	result := TranslateError(pgErr)

	if result.Field != "name" {
		t.Errorf("Expected field 'name', got '%s'", result.Field)
	}
	if result.Message != "A record with this name already exists" {
		t.Errorf("Unexpected message: %s", result.Message)
	}
}

func TestTranslateError_UniqueViolationGeneric(t *testing.T) {
	pgErr := &pgconn.PgError{
		Code:    "23505",
		Message: `duplicate key value violates unique constraint "res_partner_unique_code"`,
	}
	result := TranslateError(pgErr)

	if result.Field != "" {
		t.Errorf("Expected empty field, got '%s'", result.Field)
	}
	if result.Message != "A record with these values already exists" {
		t.Errorf("Unexpected message: %s", result.Message)
	}
}

func TestTranslateError_ForeignKeyViolation_Insert(t *testing.T) {
	pgErr := &pgconn.PgError{
		Code:    "23503",
		Message: `violates foreign key constraint "res_users_company_id_fkey"`,
		Detail:  `Key (company_id)=(999) is not present in table "res_company".`,
	}
	result := TranslateError(pgErr)

	if result.Code != ErrCodeConstraint {
		t.Errorf("Expected code %s, got %s", ErrCodeConstraint, result.Code)
	}
	if result.Message != "The referenced record does not exist" {
		t.Errorf("Unexpected message: %s", result.Message)
	}
}

func TestExtractAccessDeniedDetails(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{"with model", "access denied for model res.partner", "You may need additional permissions to access this resource"},
		{"without model", "access denied", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := extractAccessDeniedDetails(tt.input)
			if result != tt.expected {
				t.Errorf("extractAccessDeniedDetails(%q) = %q, want %q", tt.input, result, tt.expected)
			}
		})
	}
}

func TestParseConstraintError_ShortFormat(t *testing.T) {
	result := parseConstraintError("constraint validation failed")
	if result.Code != ErrCodeConstraint {
		t.Errorf("Expected code %s, got %s", ErrCodeConstraint, result.Code)
	}
	if result.Message != "constraint validation failed" {
		t.Errorf("Unexpected message: %s", result.Message)
	}
}

func TestHumanizeFieldName_EdgeCases(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"", ""},
		{"a", "A"},
		{"partner_id", "partner"},
		{"user_id", "user"},
		{"model_id", "model"},
		{"group_id", "group"},
		{"active", "active status"},
		{"password", "password"},
		{"unknown_field", "Unknown Field"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := humanizeFieldName(tt.input)
			if result != tt.expected {
				t.Errorf("humanizeFieldName(%q) = %q, want %q", tt.input, result, tt.expected)
			}
		})
	}
}

func TestRespondWithError(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tests := []struct {
		name           string
		err            error
		expectedStatus int
		expectedCode   string
	}{
		{
			name:           "not found error",
			err:            pgx.ErrNoRows,
			expectedStatus: http.StatusNotFound,
			expectedCode:   string(ErrCodeNotFound),
		},
		{
			name:           "access denied error",
			err:            errors.New("access denied for model res.partner"),
			expectedStatus: http.StatusForbidden,
			expectedCode:   string(ErrCodeAccessDenied),
		},
		{
			name:           "internal error",
			err:            errors.New("some internal error"),
			expectedStatus: http.StatusInternalServerError,
			expectedCode:   string(ErrCodeInternalError),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)

			RespondWithError(c, tt.err)

			if w.Code != tt.expectedStatus {
				t.Errorf("Expected status %d, got %d", tt.expectedStatus, w.Code)
			}

			var response map[string]interface{}
			if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
				t.Fatalf("Failed to parse response: %v", err)
			}

			if response["code"] != tt.expectedCode {
				t.Errorf("Expected code %s, got %v", tt.expectedCode, response["code"])
			}
		})
	}
}

func TestRespondWithErrorStatus(t *testing.T) {
	gin.SetMode(gin.TestMode)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)

	// Use a custom status that overrides the default
	RespondWithErrorStatus(c, http.StatusServiceUnavailable, errors.New("service temporarily unavailable"))

	if w.Code != http.StatusServiceUnavailable {
		t.Errorf("Expected status %d, got %d", http.StatusServiceUnavailable, w.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	// Should have error field
	if _, ok := response["error"]; !ok {
		t.Error("Expected 'error' field in response")
	}

	// Should have code field
	if _, ok := response["code"]; !ok {
		t.Error("Expected 'code' field in response")
	}
}

func TestRespondWithErrorStatus_OverridesTranslatedStatus(t *testing.T) {
	gin.SetMode(gin.TestMode)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)

	// pgx.ErrNoRows normally returns 404, but we override to 400
	RespondWithErrorStatus(c, http.StatusBadRequest, pgx.ErrNoRows)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected status %d, got %d", http.StatusBadRequest, w.Code)
	}
}
