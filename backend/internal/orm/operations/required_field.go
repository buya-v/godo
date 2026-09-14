package operations

import (
	"errors"
	"fmt"

	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/jackc/pgx/v5/pgconn"
)

// mandatoryFieldMessage is the text Odoo's ORM builds when a field declared
// required has no value on create or write (odoo/models.py, the
// _check_required_fields user error). It names the model and the field by
// their labels, exactly as the reference does.
const mandatoryFieldMessage = "The operation cannot be completed:\n" +
	"- Create/update: a mandatory field is not set.\n" +
	"- Delete: another model requires the record being deleted. If possible, archive it instead.\n" +
	"\nModel: %s (%s)\nField: %s (%s)\n"

// requiredFieldViolation maps a PostgreSQL NOT NULL violation (SQLSTATE 23502)
// to the ValidationError the reference raises for a missing required field. It
// returns nil when the error is not a NOT NULL violation or when the column
// cannot be matched to a registered field, so a database error outside a
// model's field set keeps its existing classification. The original error is
// kept as the cause, so the REST layer still reports its own NOT NULL 400.
func requiredFieldViolation(err error, model string, modelDef *registry.Model) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23502" {
		return nil
	}
	message, ok := RequiredFieldMessage(model, modelDef, pgErr.ColumnName)
	if !ok {
		return nil
	}
	return &ClassifiedError{
		Class:   OdooValidationError,
		Message: message,
		Cause:   err,
	}
}

// RequiredFieldMessage returns the reference's mandatory-field ValidationError
// text for a NOT NULL violation on column, or ok=false when the column does not
// map to a registered field. The ORM create/write path and the JSON-RPC error
// envelope share it so both answer with the same text.
func RequiredFieldMessage(model string, modelDef *registry.Model, column string) (string, bool) {
	fieldName, field := fieldForColumn(modelDef, column)
	if field == nil {
		return "", false
	}
	return fmt.Sprintf(mandatoryFieldMessage,
		modelDef.Description(), model, field.Description(), fieldName), true
}

// fieldForColumn resolves the registry field stored in a column, applying the
// many2one column-name rule. It returns nil when no field maps to the column.
func fieldForColumn(modelDef *registry.Model, column string) (string, *registry.Field) {
	if modelDef == nil || column == "" {
		return "", nil
	}
	for name, field := range modelDef.Fields() {
		col := name
		if field.Type() == "many2one" {
			col = many2oneColumnName(name)
		}
		if col == column {
			return name, field
		}
	}
	return "", nil
}
