package operations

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
	OdooValueError  = "builtins.ValueError"
	OdooAccessError = "odoo.exceptions.AccessError"
)
