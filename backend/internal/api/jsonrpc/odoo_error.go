package jsonrpc

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/buya-v/godo/internal/orm/env"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/security"
	"github.com/jackc/pgx/v5/pgconn"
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
// MissingError in the reference, whose text is built in fields.py when a
// stored field is fetched from a record the transaction cannot see:
//
//	Record does not exist or has been deleted.
//	(Record: res.partner(999999999,), User: 2)
//
// The record is a Python recordset repr -- the model, the missing ids as a
// tuple with the trailing comma Python uses for a one-element tuple -- and the
// user is env.uid, here the calling user id from the ORM environment (falling
// back to the request's authenticated id). Report that same class and text
// here so callers can branch on data.name and read data.message exactly as
// they do upstream. The message names only the ids that are actually missing,
// matching the reference's behaviour for a mixed [existing, missing] batch.
// data.debug carries a short godo-side description (the exception class and
// message, not a Go stack trace or SQL) so clients that read data.debug find
// the key the reference always sets.
//
// An operations.ClassifiedError reports the class it carries. A PostgreSQL
// integrity error (SQLSTATE 23502/23503/23505/23514) is reported as
// ValidationError with the reference's text, so a raw foreign-key, unique,
// check or NOT NULL violation no longer leaks the driver message to the
// client. Every other error keeps the generic server-error envelope.
func rpcErrorEnvelope(ctx context.Context, err error, reg *registry.Registry) (int, string, interface{}) {
	var missing *operations.MissingRecordsError
	if errors.As(err, &missing) {
		message := missingErrorMessage(missing, callingUserID(ctx))
		return 200, "Odoo Server Error", map[string]interface{}{
			"name":      "odoo.exceptions.MissingError",
			"message":   message,
			"arguments": []string{message},
			"context":   map[string]interface{}{},
			"debug":     missingErrorDebug(message),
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
	if message, ok := pgValidationMessage(err, reg); ok {
		return 200, "Odoo Server Error", map[string]interface{}{
			"name":      operations.OdooValidationError,
			"message":   message,
			"arguments": []string{message},
			"context":   map[string]interface{}{},
		}
	}
	return -32000, "Server error", err.Error()
}

// missingErrorMessage reproduces the MissingError text the reference builds in
// fields.py: the class sentence, then a parenthesised recordset repr and the
// calling user id. The recordset repr is the model name immediately followed
// by the ids as a Python tuple -- "(999999999,)" for one id, "(1, 2)" for
// several -- matching repr(recordset).
func missingErrorMessage(missing *operations.MissingRecordsError, uid int64) string {
	return fmt.Sprintf(
		"Record does not exist or has been deleted.\n(Record: %s%s, User: %d)",
		missing.Model, pythonIDTuple(missing.IDs), uid)
}

// pythonIDTuple renders ids as a Python tuple literal, including the trailing
// comma Python uses for a one-element tuple. An empty list renders as "()"
// even though MissingRecordsError always carries at least one id.
func pythonIDTuple(ids []int64) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = strconv.FormatInt(id, 10)
	}
	if len(parts) == 1 {
		return "(" + parts[0] + ",)"
	}
	return "(" + strings.Join(parts, ", ") + ")"
}

// missingErrorDebug is the short godo-side description for data.debug. The
// reference puts a formatted Python traceback here; godo exposes the exception
// class and message instead. It deliberately carries no Go stack trace and no
// SQL, so a client that displays data.debug sees what failed without leaking
// internal details.
func missingErrorDebug(message string) string {
	return "odoo.exceptions.MissingError: " + message
}

// callingUserID resolves the user the error is attributed to, preferring the
// ORM environment the request carried (env.uid, the reference's source of the
// User: field) and falling back to the authenticated request identity. A
// request with neither reports user 0.
func callingUserID(ctx context.Context) int64 {
	if envObj, ok := env.FromContext(ctx); ok && envObj != nil {
		return envObj.UID()
	}
	if uid, ok := security.GetUserID(ctx); ok {
		return uid
	}
	return 0
}

// pgValidationMessage translates a PostgreSQL integrity error into the
// ValidationError text Odoo's service layer builds in _as_validation_error
// (odoo/service/model.py). It returns false for any other error, so those keep
// the generic envelope.
//
// The reference keys its translation on the SQLSTATE: NOT NULL and foreign key
// violations have fixed templates, while a unique or check violation is looked
// up in registry._sql_constraints by constraint name and falls back to the
// driver's own message when the constraint is not registered.
func pgValidationMessage(err error, reg *registry.Registry) (string, bool) {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return "", false
	}

	modelDef := modelForTable(reg, pgErr.TableName)

	switch pgErr.Code {
	case "23502":
		if modelDef == nil {
			return "", false
		}
		return operations.RequiredFieldMessage(modelDef.Name(), modelDef, pgErr.ColumnName)
	case "23503":
		return fmt.Sprintf(
			"The operation cannot be completed: another model requires the record being deleted. If possible, archive it instead.\n\n"+
				"Model: %s (%s)\nConstraint: %s\n",
			modelLabel(modelDef), modelName(modelDef), pgErr.ConstraintName), true
	case "23505", "23514":
		if reg != nil {
			if message := reg.SQLConstraintMessage(pgErr.ConstraintName); message != "" {
				return fmt.Sprintf("The operation cannot be completed: %s", message), true
			}
		}
		return fmt.Sprintf("The operation cannot be completed: %s", pgErr.Message), true
	}
	return "", false
}

// modelForTable resolves the failing table to a concrete registry model, or nil
// when the table is not registered.
func modelForTable(reg *registry.Registry, table string) *registry.Model {
	if reg == nil || table == "" {
		return nil
	}
	if model, ok := reg.ModelByTable(table); ok {
		return model
	}
	return nil
}

// modelLabel is the reference's %(model_name)s: the model's description, or
// "Unknown" for an unregistered table (matching _as_validation_error).
func modelLabel(model *registry.Model) string {
	if model != nil {
		return model.Description()
	}
	return "Unknown"
}

// modelName is the reference's %(model_tech_name)s: the registry model name, or
// "unknown" for an unregistered table.
func modelName(model *registry.Model) string {
	if model != nil {
		return model.Name()
	}
	return "unknown"
}
