package rest

import (
	"errors"
	"net/http"
	"regexp"
	"strings"

	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// ErrorCode represents a standardized error code
type ErrorCode string

const (
	ErrCodeValidation      ErrorCode = "VALIDATION_ERROR"
	ErrCodeNotFound        ErrorCode = "NOT_FOUND"
	ErrCodeAccessDenied    ErrorCode = "ACCESS_DENIED"
	ErrCodeConflict        ErrorCode = "CONFLICT"
	ErrCodeConstraint      ErrorCode = "CONSTRAINT_VIOLATION"
	ErrCodeInvalidInput    ErrorCode = "INVALID_INPUT"
	ErrCodeDatabaseError   ErrorCode = "DATABASE_ERROR"
	ErrCodeInternalError   ErrorCode = "INTERNAL_ERROR"
	ErrCodeAuthRequired    ErrorCode = "AUTH_REQUIRED"
	ErrCodeBulkLimitError  ErrorCode = "BULK_LIMIT_EXCEEDED"
	ErrCodeDependencyError ErrorCode = "DEPENDENCY_ERROR"
)

// APIError represents a user-friendly error response
type APIError struct {
	Code        ErrorCode `json:"code"`
	Message     string    `json:"message"`
	Details     string    `json:"details,omitempty"`
	Model       string    `json:"model,omitempty"`
	Field       string    `json:"field,omitempty"`
	Suggestion  string    `json:"suggestion,omitempty"`
	HTTPStatus  int       `json:"-"`
	OriginalErr error     `json:"-"`
}

func (e *APIError) Error() string {
	return e.Message
}

// PostgreSQL error code patterns
var (
	uniqueViolationRegex = regexp.MustCompile(`duplicate key value violates unique constraint "([^"]+)"`)
	fkViolationRegex     = regexp.MustCompile(`violates foreign key constraint "([^"]+)"`)
	checkViolationRegex  = regexp.MustCompile(`violates check constraint "([^"]+)"`)
	notNullRegex         = regexp.MustCompile(`null value in column "([^"]+)"`)
	modelInfoRegex       = regexp.MustCompile(`on model ([a-z0-9.]+)`)
)

// Common field name mappings for user-friendly display
var fieldNameMap = map[string]string{
	"login":      "username",
	"email":      "email address",
	"name":       "name",
	"password":   "password",
	"company_id": "company",
	"partner_id": "partner",
	"user_id":    "user",
	"group_id":   "group",
	"model_id":   "model",
	"active":     "active status",
}

// humanizeFieldName converts a database field name to a human-readable format
func humanizeFieldName(field string) string {
	if friendly, ok := fieldNameMap[field]; ok {
		return friendly
	}
	// Convert snake_case to Title Case
	words := strings.Split(field, "_")
	for i, word := range words {
		if len(word) > 0 {
			words[i] = strings.ToUpper(string(word[0])) + word[1:]
		}
	}
	return strings.Join(words, " ")
}

// TranslateError converts internal errors to user-friendly APIError
func TranslateError(err error) *APIError {
	if err == nil {
		return nil
	}

	// Check if already an APIError
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		return apiErr
	}

	// Handle PostgreSQL errors
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return translatePgError(pgErr)
	}

	// A write or unlink aimed at ids that no longer exist. Odoo's MissingError:
	// the caller's record is gone, which is a 404 and not a server fault.
	var missing *operations.MissingRecordsError
	if errors.As(err, &missing) {
		return &APIError{
			Code:       ErrCodeNotFound,
			Message:    missing.Error(),
			HTTPStatus: http.StatusNotFound,
		}
	}

	// Handle no rows error
	if errors.Is(err, pgx.ErrNoRows) {
		return &APIError{
			Code:       ErrCodeNotFound,
			Message:    "The requested record was not found",
			HTTPStatus: http.StatusNotFound,
		}
	}

	// Handle common error patterns by message content
	errMsg := err.Error()

	// Access denied errors
	if strings.Contains(errMsg, "access denied") || strings.Contains(errMsg, "permission denied") {
		model := ""
		if matches := modelInfoRegex.FindStringSubmatch(errMsg); len(matches) > 1 {
			model = matches[1]
		}
		return &APIError{
			Code:       ErrCodeAccessDenied,
			Message:    "You don't have permission to perform this action",
			Details:    extractAccessDeniedDetails(errMsg),
			Model:      model,
			HTTPStatus: http.StatusForbidden,
		}
	}

	// Constraint validation errors
	if strings.Contains(errMsg, "constraint validation failed") {
		apiErr := parseConstraintError(errMsg)
		if apiErr.Model == "" {
			if matches := modelInfoRegex.FindStringSubmatch(errMsg); len(matches) > 1 {
				apiErr.Model = matches[1]
			}
		}
		return apiErr
	}

	// Bulk operation limit errors
	if strings.Contains(errMsg, "bulk operation limit exceeded") {
		return &APIError{
			Code:       ErrCodeBulkLimitError,
			Message:    "Too many records in a single operation",
			Details:    errMsg,
			Suggestion: "Try processing records in smaller batches",
			HTTPStatus: http.StatusBadRequest,
		}
	}

	// Validation errors from the validation package
	if strings.Contains(errMsg, "required") || strings.Contains(errMsg, "invalid") {
		return &APIError{
			Code:       ErrCodeValidation,
			Message:    errMsg,
			HTTPStatus: http.StatusBadRequest,
		}
	}

	// Module dependency errors
	if strings.Contains(errMsg, "depends on") || strings.Contains(errMsg, "dependency") {
		return &APIError{
			Code:       ErrCodeDependencyError,
			Message:    "Cannot complete operation due to dependencies",
			Details:    errMsg,
			Suggestion: "Remove dependent modules first",
			HTTPStatus: http.StatusConflict,
		}
	}

	// Default to internal error
	return &APIError{
		Code:        ErrCodeInternalError,
		Message:     "An unexpected error occurred",
		Details:     errMsg,
		HTTPStatus:  http.StatusInternalServerError,
		OriginalErr: err,
	}
}

// translatePgError converts PostgreSQL errors to user-friendly messages
func translatePgError(pgErr *pgconn.PgError) *APIError {
	switch pgErr.Code {
	case "23505": // unique_violation
		return handleUniqueViolation(pgErr)
	case "23503": // foreign_key_violation
		return handleForeignKeyViolation(pgErr)
	case "23502": // not_null_violation
		return handleNotNullViolation(pgErr)
	case "23514": // check_violation
		return handleCheckViolation(pgErr)
	case "22001": // string_data_right_truncation
		return &APIError{
			Code:       ErrCodeValidation,
			Message:    "Input value is too long",
			Details:    pgErr.Message,
			Suggestion: "Please shorten your input",
			HTTPStatus: http.StatusBadRequest,
		}
	case "22P02": // invalid_text_representation
		return &APIError{
			Code:       ErrCodeInvalidInput,
			Message:    "Invalid input format",
			Details:    pgErr.Message,
			HTTPStatus: http.StatusBadRequest,
		}
	case "42P01": // undefined_table
		return &APIError{
			Code:       ErrCodeInternalError,
			Message:    "The requested resource type does not exist",
			HTTPStatus: http.StatusNotFound,
		}
	case "42703": // undefined_column
		return &APIError{
			Code:       ErrCodeInvalidInput,
			Message:    "Invalid field specified",
			Details:    pgErr.Message,
			HTTPStatus: http.StatusBadRequest,
		}
	default:
		return &APIError{
			Code:       ErrCodeDatabaseError,
			Message:    "A database error occurred",
			Details:    pgErr.Message,
			HTTPStatus: http.StatusInternalServerError,
		}
	}
}

func handleUniqueViolation(pgErr *pgconn.PgError) *APIError {
	apiErr := &APIError{
		Code:       ErrCodeConflict,
		HTTPStatus: http.StatusConflict,
	}

	// Extract constraint name to provide better message
	matches := uniqueViolationRegex.FindStringSubmatch(pgErr.Message)
	if len(matches) > 1 {
		constraintName := matches[1]
		// Common constraint patterns
		switch {
		case strings.Contains(constraintName, "email"):
			apiErr.Message = "This email address is already in use"
			apiErr.Field = "email"
			apiErr.Suggestion = "Please use a different email address or log in with your existing account"
		case strings.Contains(constraintName, "login"):
			apiErr.Message = "This username is already taken"
			apiErr.Field = "login"
			apiErr.Suggestion = "Please choose a different username"
		case strings.Contains(constraintName, "name"):
			apiErr.Message = "A record with this name already exists"
			apiErr.Field = "name"
			apiErr.Suggestion = "Please use a different name"
		default:
			apiErr.Message = "A record with these values already exists"
			apiErr.Details = "Duplicate value for: " + constraintName
		}
	} else {
		apiErr.Message = "This record already exists"
	}

	return apiErr
}

func handleForeignKeyViolation(pgErr *pgconn.PgError) *APIError {
	apiErr := &APIError{
		Code:       ErrCodeConstraint,
		HTTPStatus: http.StatusBadRequest,
	}

	matches := fkViolationRegex.FindStringSubmatch(pgErr.Message)
	if len(matches) > 1 {
		constraintName := matches[1]
		// Determine if it's a delete or insert/update issue
		if strings.Contains(pgErr.Detail, "still referenced") {
			apiErr.Message = "Cannot delete this record because it is referenced by other records"
			apiErr.Suggestion = "Remove the dependent records first"
		} else {
			// Extract the referenced table/field for better message
			apiErr.Message = "The referenced record does not exist"
			apiErr.Details = constraintName
			apiErr.Suggestion = "Please select a valid reference"
		}
	} else {
		apiErr.Message = "Invalid reference to another record"
	}

	return apiErr
}

func handleNotNullViolation(pgErr *pgconn.PgError) *APIError {
	field := pgErr.ColumnName
	if field == "" {
		matches := notNullRegex.FindStringSubmatch(pgErr.Message)
		if len(matches) > 1 {
			field = matches[1]
		}
	}

	friendlyField := humanizeFieldName(field)

	return &APIError{
		Code:       ErrCodeValidation,
		Message:    friendlyField + " is required",
		Field:      field,
		HTTPStatus: http.StatusBadRequest,
	}
}

func handleCheckViolation(pgErr *pgconn.PgError) *APIError {
	apiErr := &APIError{
		Code:       ErrCodeConstraint,
		HTTPStatus: http.StatusBadRequest,
	}

	matches := checkViolationRegex.FindStringSubmatch(pgErr.Message)
	if len(matches) > 1 {
		constraintName := matches[1]
		// Common check constraint patterns
		switch {
		case strings.Contains(constraintName, "positive"):
			apiErr.Message = "Value must be positive"
		case strings.Contains(constraintName, "email"):
			apiErr.Message = "Please enter a valid email address"
		case strings.Contains(constraintName, "phone"):
			apiErr.Message = "Please enter a valid phone number"
		default:
			apiErr.Message = "Value does not meet requirements"
			apiErr.Details = constraintName
		}
	} else {
		apiErr.Message = "Value does not meet requirements"
	}

	return apiErr
}

// parseConstraintError extracts field and message from constraint validation errors
func parseConstraintError(errMsg string) *APIError {
	// Format: "constraint validation failed: field_name: error message"
	parts := strings.SplitN(errMsg, ": ", 3)
	if len(parts) >= 3 {
		model := ""
		if matches := modelInfoRegex.FindStringSubmatch(errMsg); len(matches) > 1 {
			model = matches[1]
		}
		return &APIError{
			Code:       ErrCodeConstraint,
			Message:    parts[2],
			Field:      parts[1],
			Model:      model,
			HTTPStatus: http.StatusBadRequest,
		}
	}
	return &APIError{
		Code:       ErrCodeConstraint,
		Message:    errMsg,
		HTTPStatus: http.StatusBadRequest,
	}
}

// extractAccessDeniedDetails extracts useful info from access denied messages
func extractAccessDeniedDetails(errMsg string) string {
	if matches := modelInfoRegex.FindStringSubmatch(errMsg); len(matches) > 1 {
		return "You may need additional permissions to access " + matches[1]
	}
	if strings.Contains(errMsg, "model") {
		return "You may need additional permissions to access this resource"
	}
	return ""
}

// RespondWithError sends a user-friendly error response
func RespondWithError(c *gin.Context, err error) {
	apiErr := TranslateError(err)

	// Try to get model from context if not set in error
	if apiErr.Model == "" {
		if m, exists := c.Get("model"); exists {
			if modelStr, ok := m.(string); ok {
				apiErr.Model = modelStr
			}
		}
	}

	c.JSON(apiErr.HTTPStatus, gin.H{
		"error":      apiErr.Message,
		"code":       apiErr.Code,
		"model":      apiErr.Model,
		"field":      apiErr.Field,
		"details":    apiErr.Details,
		"suggestion": apiErr.Suggestion,
	})
}

// RespondWithErrorStatus sends a user-friendly error response with a specific status
func RespondWithErrorStatus(c *gin.Context, status int, err error) {
	apiErr := TranslateError(err)
	apiErr.HTTPStatus = status

	// Try to get model from context if not set in error
	if apiErr.Model == "" {
		if m, exists := c.Get("model"); exists {
			if modelStr, ok := m.(string); ok {
				apiErr.Model = modelStr
			}
		}
	}

	c.JSON(status, gin.H{
		"error":      apiErr.Message,
		"code":       apiErr.Code,
		"model":      apiErr.Model,
		"field":      apiErr.Field,
		"details":    apiErr.Details,
		"suggestion": apiErr.Suggestion,
	})
}

// NewValidationError creates a validation error for a specific field
func NewValidationError(field, message string) *APIError {
	return &APIError{
		Code:       ErrCodeValidation,
		Message:    message,
		Field:      field,
		HTTPStatus: http.StatusBadRequest,
	}
}

// NewNotFoundError creates a not found error
func NewNotFoundError(resource string) *APIError {
	return &APIError{
		Code:       ErrCodeNotFound,
		Message:    resource + " not found",
		HTTPStatus: http.StatusNotFound,
	}
}

// NewAccessDeniedError creates an access denied error
func NewAccessDeniedError(action string) *APIError {
	return &APIError{
		Code:       ErrCodeAccessDenied,
		Message:    "You don't have permission to " + action,
		HTTPStatus: http.StatusForbidden,
	}
}
