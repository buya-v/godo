package jsonrpc

import "testing"

// Odoo's contract is copy(id) with a bare integer -- execute_kw(..., "copy",
// [42]) -- and JSON numbers decode as float64. godo required a list and
// rejected the reference's own call shape with "record IDs must be an array".
func TestSingleIDArgument(t *testing.T) {
	tests := []struct {
		name    string
		args    []interface{}
		want    int64
		wantErr bool
	}{
		{"bare float64 as JSON decodes it", []interface{}{float64(42)}, 42, false},
		{"bare int64", []interface{}{int64(42)}, 42, false},
		{"bare int", []interface{}{42}, 42, false},
		{"single-element list still accepted", []interface{}{[]interface{}{float64(42)}}, 42, false},
		{"no argument", []interface{}{}, 0, true},
		{"two ids are ambiguous", []interface{}{[]interface{}{float64(1), float64(2)}}, 0, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := singleIDArgument(tt.args, 0)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("singleIDArgument(%#v) = %d, want an error", tt.args, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("singleIDArgument(%#v) returned error: %v", tt.args, err)
			}
			if got != tt.want {
				t.Errorf("singleIDArgument(%#v) = %d, want %d", tt.args, got, tt.want)
			}
		})
	}
}
