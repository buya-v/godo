package jsonrpc

import "testing"

// The driver's Go type follows the column type: an INTEGER primary key arrives
// as int32, a BIGINT one as int64. name_get and name_search asserted int64 (and
// int) only, so every row with an INTEGER id yielded 0 -- Odoo's contract is
// [(id, display_name)] and clients resolve many2one references from that id, so
// a 0 makes the whole result unusable.
func TestRowID(t *testing.T) {
	tests := []struct {
		name string
		row  map[string]interface{}
		want int64
	}{
		{"int32 from an INTEGER column", map[string]interface{}{"id": int32(86)}, 86},
		{"int64 from a BIGINT column", map[string]interface{}{"id": int64(86)}, 86},
		{"plain int", map[string]interface{}{"id": 86}, 86},
		{"float64 from a JSON round trip", map[string]interface{}{"id": float64(86)}, 86},
		{"missing id", map[string]interface{}{"name": "Acme"}, 0},
		{"unusable type", map[string]interface{}{"id": "86"}, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := rowID(tt.row); got != tt.want {
				t.Errorf("rowID(%#v) = %d, want %d", tt.row, got, tt.want)
			}
		})
	}
}
