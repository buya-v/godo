package jsonrpc

import (
	"errors"

	"github.com/buya-v/godo/internal/orm/operations"
)

// rpcErrorEnvelope classifies an application error into the JSON-RPC error
// fields Odoo uses.
//
// Odoo reports domain failures inside an HTTP-200 JSON-RPC envelope whose
// error.code is 200, error.message is the fixed string "Odoo Server Error",
// and error.data is a serialized Python exception with its class in data.name.
// godo previously collapsed every failure to code -32000 / "Server error" with
// a bare string data, so an Odoo client could not tell a deleted record apart
// from a server fault.
//
// A write or unlink aimed at a record that no longer exists raises
// MissingError in the reference. Report that same class here so callers can
// branch on data.name exactly as they do upstream. The message names only the
// ids that are actually missing, matching the reference's behaviour for a
// mixed [existing, missing] batch. An operations.ClassifiedError reports the
// class it carries. Every other error keeps the generic server-error envelope.
func rpcErrorEnvelope(err error) (int, string, interface{}) {
	var missing *operations.MissingRecordsError
	if errors.As(err, &missing) {
		message := missing.Error()
		return 200, "Odoo Server Error", map[string]interface{}{
			"name":      "odoo.exceptions.MissingError",
			"message":   message,
			"arguments": []string{message},
			"context":   map[string]interface{}{},
		}
	}
	var classified *operations.ClassifiedError
	if errors.As(err, &classified) {
		// OdooMessage is the reference-shaped text when the ORM error carries
		// one; Message is the fallback for classes whose REST-facing text is
		// already the reference's (MissingError, AccessError, ValueError).
		message := classified.Message
		if classified.OdooMessage != "" {
			message = classified.OdooMessage
		}
		return 200, "Odoo Server Error", map[string]interface{}{
			"name":      classified.Class,
			"message":   message,
			"arguments": []string{message},
			"context":   map[string]interface{}{},
		}
	}
	return -32000, "Server error", err.Error()
}
