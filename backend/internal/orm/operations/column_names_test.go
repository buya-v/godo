package operations

import "testing"

// The audit authorship fields are many2one but their column name is the field
// name itself. Before this was special-cased the generic rule turned create_uid
// into create_uid_id, which no table has, so every INSERT on a model declaring
// authorship failed with SQLSTATE 42703.
func TestMany2oneColumnName(t *testing.T) {
	t.Parallel()
	tests := []struct {
		field    string
		expected string
	}{
		{"partner_id", "partner_id"},
		{"partner", "partner_id"},
		{"company", "company_id"},
		{"create_uid", "create_uid"},
		{"write_uid", "write_uid"},
	}
	for _, tt := range tests {
		t.Run(tt.field, func(t *testing.T) {
			if got := many2oneColumnName(tt.field); got != tt.expected {
				t.Errorf("many2oneColumnName(%q) = %q, want %q", tt.field, got, tt.expected)
			}
		})
	}
}

func TestFieldNameForColumn(t *testing.T) {
	t.Parallel()
	tests := []struct {
		column   string
		expected string
	}{
		{"partner_id", "partner"},
		{"create_uid", "create_uid"},
		{"write_uid", "write_uid"},
	}
	for _, tt := range tests {
		t.Run(tt.column, func(t *testing.T) {
			if got := fieldNameForColumn(tt.column); got != tt.expected {
				t.Errorf("fieldNameForColumn(%q) = %q, want %q", tt.column, got, tt.expected)
			}
		})
	}
}

// isAuditField gates both the fields a client may not set and the changes that
// must not trigger recomputation.
func TestIsAuditField(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"id", "create_date", "write_date", "create_uid", "write_uid"} {
		if !isAuditField(name) {
			t.Errorf("isAuditField(%q) = false, want true", name)
		}
	}
	for _, name := range []string{"name", "partner_id", "create_datex", "uid"} {
		if isAuditField(name) {
			t.Errorf("isAuditField(%q) = true, want false", name)
		}
	}
}
