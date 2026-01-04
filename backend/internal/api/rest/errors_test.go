package rest

import (
	"errors"
	"net/http"
	"testing"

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
