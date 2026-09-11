package operations

import "fmt"

// ClassifiedError is an ORM error that names the Odoo exception class the
// reference raises for the same failure (for example "builtins.ValueError" or
// "odoo.exceptions.AccessError"). The JSON-RPC layer reports the class in
// error.data.name so an Odoo client can branch on it; every other API sees an
// ordinary error whose text is Message.
type ClassifiedError struct {
	Class   string
	Message string
}

func (e *ClassifiedError) Error() string { return e.Message }

// Odoo exception classes godo reports.
const (
	OdooValueError      = "builtins.ValueError"
	OdooAccessError     = "odoo.exceptions.AccessError"
	OdooValidationError = "odoo.exceptions.ValidationError"
	OdooUserError       = "odoo.exceptions.UserError"
)

// constraintViolation reports a failed model constraint. The reference raises
// ValidationError; the "constraint validation failed: " prefix is what the REST
// layer maps to HTTP 400.
func constraintViolation(err error) error {
	return &ClassifiedError{Class: OdooValidationError, Message: "constraint validation failed: " + err.Error()}
}

// accessDenied is the ORM's refusal of an operation the caller may not
// perform: a model ACL, a field ACL, or a company outside their memberships.
// The reference raises AccessError for each. The message keeps the
// "access denied: " prefix the REST layer maps to HTTP 403.
func accessDenied(format string, args ...interface{}) error {
	return &ClassifiedError{Class: OdooAccessError, Message: "access denied: " + fmt.Sprintf(format, args...)}
}
