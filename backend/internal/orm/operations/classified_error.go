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
	// OdooMessage, when set, is the text the JSON-RPC layer reports in
	// error.data.message. It lets an ORM error keep Message -- which the REST
	// layer matches on a prefix -- while presenting the reference's exception
	// text over JSON-RPC. When empty, Message is used on both transports.
	OdooMessage string
	// Cause is the underlying error, kept so transport layers can still
	// classify by the original database or domain error. Unwrap exposes it.
	Cause error
}

func (e *ClassifiedError) Error() string { return e.Message }

func (e *ClassifiedError) Unwrap() error { return e.Cause }

// Odoo exception classes godo reports.
const (
	OdooValueError      = "builtins.ValueError"
	OdooAccessError     = "odoo.exceptions.AccessError"
	OdooValidationError = "odoo.exceptions.ValidationError"
	OdooUserError       = "odoo.exceptions.UserError"
)

// constraintViolation reports a failed model constraint. The reference raises
// ValidationError; the "constraint validation failed: " prefix is what the REST
// layer maps to HTTP 400. Over JSON-RPC the reference wraps the constraint's
// own text in "The operation cannot be completed: ", so OdooMessage carries
// that shape instead.
func constraintViolation(err error) error {
	return &ClassifiedError{
		Class:       OdooValidationError,
		Message:     "constraint validation failed: " + err.Error(),
		OdooMessage: "The operation cannot be completed: " + err.Error(),
	}
}

// accessDenied is the ORM's refusal of an operation the caller may not
// perform: a model ACL, a field ACL, or a company outside their memberships.
// The reference raises AccessError for each. The message keeps the
// "access denied: " prefix the REST layer maps to HTTP 403.
func accessDenied(format string, args ...interface{}) error {
	return &ClassifiedError{Class: OdooAccessError, Message: "access denied: " + fmt.Sprintf(format, args...)}
}
