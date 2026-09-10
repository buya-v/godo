package operations

import (
	"strings"

	"github.com/buya-v/godo/internal/orm/registry"
)

// auditUIDFields are the audit authorship columns. They are many2one fields to
// res.users, but unlike every other many2one their column name is the field
// name itself: Odoo calls them create_uid and write_uid, not create_id/write_id
// or create_uid_id. They are listed here so the generic "many2one lives in
// <field>_id" rule does not rewrite them.
var auditUIDFields = map[string]bool{
	"create_uid": true,
	"write_uid":  true,
}

// many2oneColumnName returns the column that stores a many2one field. Odoo
// stores a many2one in "<field>_id" unless the field name already carries the
// suffix, with the audit authorship fields as the standing exception.
func many2oneColumnName(fieldName string) string {
	if auditUIDFields[fieldName] || strings.HasSuffix(fieldName, "_id") {
		return fieldName
	}
	return fieldName + "_id"
}

// fieldNameForColumn is the inverse of many2oneColumnName for a column that is
// known to store a many2one: it strips the "_id" suffix unless the column is an
// audit authorship column, whose field name and column name are the same.
func fieldNameForColumn(colName string) string {
	if auditUIDFields[colName] {
		return colName
	}
	return strings.TrimSuffix(colName, "_id")
}

// isAuditField reports whether a name is the identity column or one of the four
// audit columns Odoo maintains itself (create_date, create_uid, write_date,
// write_uid). Callers use it to skip the fields no client may set and whose
// change should not trigger recomputation.
func isAuditField(name string) bool {
	switch name {
	case "id", "create_date", "write_date", "create_uid", "write_uid":
		return true
	}
	return false
}

// inverseFieldNameFor resolves the many2one on the related model that points
// back at the parent of a one2many.
//
// An explicit declaration wins. Guessing from the field name -- order_line ->
// order_line_id -- only holds when the child column happens to be named after
// the parent's field, and it often does not: ir_workflow_state stores
// workflow_id, so ir.workflow.state_ids resolved to a column that does not
// exist and silently read as absent, and sale_order_line stores order_id,
// which is why sale.order could not carry a lines field at all.
func inverseFieldNameFor(field *registry.Field, fieldName string, infer func(string) string) string {
	if field != nil {
		if explicit := field.RelationField(); explicit != "" {
			return explicit
		}
	}
	return infer(fieldName)
}
