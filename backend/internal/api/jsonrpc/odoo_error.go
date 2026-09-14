package jsonrpc

import (
	"errors"
	"fmt"

	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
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
// MissingError in the reference. Report that same class here so callers can
// branch on data.name exactly as they do upstream. The message names only the
// ids that are actually missing, matching the reference's behaviour for a
// mixed [existing, missing] batch. An operations.ClassifiedError reports the
// class it carries. A PostgreSQL integrity error (SQLSTATE 23502/23503/23505/
// 23514) is reported as ValidationError with the reference's text, so a raw
// foreign-key, unique, check or NOT NULL violation no longer leaks the driver
// message to the client. Every other error keeps the generic server-error
// envelope.
func rpcErrorEnvelope(err error, reg *registry.Registry) (int, string, interface{}) {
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
