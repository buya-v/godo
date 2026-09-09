package jsonrpc

import (
	"reflect"
	"testing"
)

// Odoo passes a field list as the first positional argument, so call.Args is
// [["name", "active"]] -- a list whose single element is the field list.
// Reading it with stringSlice(call.Args) inspected the outer list, found no
// strings, and returned nothing. default_get then answered {} and fields_get,
// which reads "no fields requested" as "return everything", answered with the
// entire model instead of the two fields asked for.
func TestStringSliceArgument(t *testing.T) {
	tests := []struct {
		name  string
		args  []interface{}
		index int
		want  []string
	}{
		{
			name:  "odoo field list at index 0",
			args:  []interface{}{[]interface{}{"name", "active", "is_company"}},
			index: 0,
			want:  []string{"name", "active", "is_company"},
		},
		{
			name:  "empty field list stays empty",
			args:  []interface{}{[]interface{}{}},
			index: 0,
			want:  []string{},
		},
		{
			name:  "index beyond the arguments",
			args:  []interface{}{},
			index: 0,
			want:  nil,
		},
		{
			name:  "non-string entries are dropped",
			args:  []interface{}{[]interface{}{"name", 42, "active"}},
			index: 0,
			want:  []string{"name", "active"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := stringSliceArgument(tt.args, tt.index)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("stringSliceArgument(%#v, %d) = %#v, want %#v", tt.args, tt.index, got, tt.want)
			}
		})
	}
}

// The regression itself: the old call shape reads the outer list and finds no
// field names at all.
func TestStringSliceOnOuterArgsFindsNothing(t *testing.T) {
	args := []interface{}{[]interface{}{"name", "active"}}
	if got := stringSlice(args); len(got) != 0 {
		t.Fatalf("expected the outer args list to yield no field names, got %#v", got)
	}
	if got := stringSliceArgument(args, 0); len(got) != 2 {
		t.Fatalf("expected the unwrapped argument to yield 2 field names, got %#v", got)
	}
}
