package jsonrpc

import (
	"reflect"
	"testing"
)

// Four handlers each resolved the caller's field list differently, which
// produced four defects that looked unrelated: default_get answered {},
// fields_get returned the whole model, read returned every column, and
// search_read ignored a positional list. This pins the single resolver that
// replaced them.
func TestRequestedFields(t *testing.T) {
	tests := []struct {
		name  string
		call  modelCall
		index int
		want  []string
	}{
		{
			name:  "positional list at index 0 (default_get, fields_get)",
			call:  modelCall{Args: []interface{}{[]interface{}{"name", "active"}}},
			index: 0,
			want:  []string{"name", "active"},
		},
		{
			name: "positional list at index 1 (read, search_read)",
			call: modelCall{Args: []interface{}{
				[]interface{}{float64(1)}, []interface{}{"login", "groups_ids"},
			}},
			index: 1,
			want:  []string{"login", "groups_ids"},
		},
		{
			name: "fields kwarg wins over the positional list",
			call: modelCall{
				Args:   []interface{}{[]interface{}{}, []interface{}{"ignored"}},
				Kwargs: map[string]interface{}{"fields": []interface{}{"name"}},
			},
			index: 1,
			want:  []string{"name"},
		},
		{
			name: "web_read spec object at the positional index",
			call: modelCall{Args: []interface{}{
				[]interface{}{float64(1)},
				map[string]interface{}{"fields": []interface{}{"display_name"}},
			}},
			index: 1,
			want:  []string{"display_name"},
		},
		{
			name:  "no field list at all means no filter",
			call:  modelCall{Args: []interface{}{[]interface{}{float64(1)}}},
			index: 1,
			want:  nil,
		},
		{
			name:  "empty positional list stays empty",
			call:  modelCall{Args: []interface{}{[]interface{}{}}},
			index: 0,
			want:  []string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := requestedFields(tt.call, tt.index)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("requestedFields(index %d) = %#v, want %#v", tt.index, got, tt.want)
			}
		})
	}
}

// The regression that started the whole family: passing the outer args list to
// stringSlice finds no field names, because its single element is the list.
func TestRequestedFieldsUnwrapsThePositionalArgument(t *testing.T) {
	call := modelCall{Args: []interface{}{[]interface{}{"name", "active"}}}
	if got := stringSlice(call.Args); len(got) != 0 {
		t.Fatalf("the outer args list must yield no field names, got %#v", got)
	}
	if got := requestedFields(call, 0); len(got) != 2 {
		t.Fatalf("the resolver must unwrap the positional argument, got %#v", got)
	}
}
