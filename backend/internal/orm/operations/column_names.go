package operations

import "strings"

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
