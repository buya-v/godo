package jsonrpc

import "testing"

// contextAllowedCompanyIDs is the wire-side half of SEC-004: it lifts the
// reference's context.allowed_company_ids out of a call's free-form context so
// the ORM can scope a read to every company in the list. JSON numbers arrive as
// float64, but the same helper is reused by tests that pass int64/int/string.
func TestContextAllowedCompanyIDs(t *testing.T) {
	cases := []struct {
		name   string
		kwargs map[string]interface{}
		want   []int64
	}{
		{"absent context", map[string]interface{}{"fields": []interface{}{"name"}}, nil},
		{"context without the key", map[string]interface{}{"context": map[string]interface{}{"lang": "en_US"}}, nil},
		{"json numbers", map[string]interface{}{"context": map[string]interface{}{
			"allowed_company_ids": []interface{}{float64(3), float64(4)},
		}}, []int64{3, 4}},
		{"int64 list", map[string]interface{}{"context": map[string]interface{}{
			"allowed_company_ids": []int64{8},
		}}, []int64{8}},
		{"int list", map[string]interface{}{"context": map[string]interface{}{
			"allowed_company_ids": []int{9, 10},
		}}, []int64{9, 10}},
		{"non-numeric entries are ignored", map[string]interface{}{"context": map[string]interface{}{
			"allowed_company_ids": []interface{}{float64(3), "oops", nil, true},
		}}, []int64{3}},
		{"numeric strings are accepted", map[string]interface{}{"context": map[string]interface{}{
			"allowed_company_ids": []interface{}{"11"},
		}}, []int64{11}},
		{"empty list", map[string]interface{}{"context": map[string]interface{}{
			"allowed_company_ids": []interface{}{},
		}}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := contextAllowedCompanyIDs(tc.kwargs)
			if len(got) != len(tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Fatalf("got %v, want %v", got, tc.want)
				}
			}
		})
	}
}

// A context carrying the key with a non-list value must not crash or silently
// authorise anything.
func TestContextAllowedCompanyIDsRejectsNonList(t *testing.T) {
	kwargs := map[string]interface{}{"context": map[string]interface{}{
		"allowed_company_ids": "3,4",
	}}
	if got := contextAllowedCompanyIDs(kwargs); got != nil {
		t.Fatalf("non-list allowed_company_ids = %v, want nil", got)
	}
}

func TestCompanyIDValue(t *testing.T) {
	if _, ok := companyIDValue(struct{}{}); ok {
		t.Error("a struct must not parse as a company id")
	}
	if id, ok := companyIDValue(float64(5)); !ok || id != 5 {
		t.Errorf("float64(5) = %d,%v", id, ok)
	}
	if id, ok := companyIDValue("7"); !ok || id != 7 {
		t.Errorf(`"7" = %d,%v`, id, ok)
	}
	if _, ok := companyIDValue("not-a-number"); ok {
		t.Error("a non-numeric string must not parse as a company id")
	}
}
