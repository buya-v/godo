package operations

import (
	"reflect"
	"testing"
)

// The order string reaches parseOrderPart straight from the caller (the REST
// `order` field, the JSON-RPC `order` kwarg) and its field name is interpolated
// into the ORDER BY clause. Before validation existed, `order = "name)) --"`
// reached PostgreSQL and returned its syntax error to the caller.
func TestParseOrderPartRejectsInjection(t *testing.T) {
	for _, part := range []string{
		"name)) ZZINJECT --",
		"name; DROP TABLE res_partner",
		"name/**/ASC",
		"(SELECT 1)",
		"name ASC, id",
		"1",
		"",
	} {
		t.Run(part, func(t *testing.T) {
			if _, _, err := parseOrderPart(part); err == nil {
				t.Errorf("parseOrderPart(%q) must be rejected, got no error", part)
			}
		})
	}
}

// Odoo's own convention is lowercase ("name desc"). Silently falling back to
// ASC returned ascending rows for a descending request.
func TestParseOrderPartDirectionIsCaseInsensitive(t *testing.T) {
	tests := []struct {
		part      string
		field     string
		direction string
	}{
		{"name", "name", "ASC"},
		{"name asc", "name", "ASC"},
		{"name ASC", "name", "ASC"},
		{"name desc", "name", "DESC"},
		{"name DESC", "name", "DESC"},
		{"name DeSc", "name", "DESC"},
		{"  create_date   desc  ", "create_date", "DESC"},
	}

	for _, tt := range tests {
		t.Run(tt.part, func(t *testing.T) {
			field, direction, err := parseOrderPart(tt.part)
			if err != nil {
				t.Fatalf("parseOrderPart(%q) returned error: %v", tt.part, err)
			}
			if field != tt.field || direction != tt.direction {
				t.Errorf("parseOrderPart(%q) = (%q, %q), want (%q, %q)",
					tt.part, field, direction, tt.field, tt.direction)
			}
		})
	}
}

func TestParseOrderPartRejectsUnknownDirection(t *testing.T) {
	if _, _, err := parseOrderPart("name sideways"); err == nil {
		t.Error("an unrecognized direction must be rejected, not silently treated as ASC")
	}
}

// Read fetches rows with `id IN (...)`, which carries no ordering, so the
// caller's order has to be restored afterwards. This is the step that makes
// search_read honor its `order` argument at all.
func TestSortRecordsByIDOrder(t *testing.T) {
	rec := func(id int64, name string) map[string]interface{} {
		return map[string]interface{}{"id": id, "name": name}
	}
	names := func(records []map[string]interface{}) []string {
		out := make([]string, len(records))
		for i, r := range records {
			out[i], _ = r["name"].(string)
		}
		return out
	}

	t.Run("restores requested order", func(t *testing.T) {
		// Rows arrive in id order; the caller asked for name order.
		records := []map[string]interface{}{
			rec(1, "Alpha"), rec(2, "Beta"), rec(3, "Gamma"), rec(4, "Delta"), rec(5, "Epsilon"),
		}
		sortRecordsByIDOrder(records, []int64{1, 2, 4, 5, 3})
		want := []string{"Alpha", "Beta", "Delta", "Epsilon", "Gamma"}
		if got := names(records); !reflect.DeepEqual(got, want) {
			t.Errorf("got %v, want %v", got, want)
		}
	})

	// Regression: ranking each record by its slice index and reading that index
	// inside the comparator breaks as soon as the sort swaps two elements,
	// because the index no longer refers to the record whose rank was recorded.
	// The symptom was transposed pairs -- neither the requested order nor the
	// original one.
	t.Run("rank travels with the record", func(t *testing.T) {
		records := []map[string]interface{}{
			rec(86, "Attachment"), rec(89, "API"), rec(107, "Attachment2"),
			rec(111, "Attachment3"), rec(120, "Acme"),
		}
		sortRecordsByIDOrder(records, []int64{89, 120, 86, 107, 111})
		want := []string{"API", "Acme", "Attachment", "Attachment2", "Attachment3"}
		if got := names(records); !reflect.DeepEqual(got, want) {
			t.Errorf("got %v, want %v", got, want)
		}
	})

	t.Run("unknown ids keep their relative position at the end", func(t *testing.T) {
		records := []map[string]interface{}{rec(9, "Ghost"), rec(2, "Beta"), rec(1, "Alpha")}
		sortRecordsByIDOrder(records, []int64{1, 2})
		want := []string{"Alpha", "Beta", "Ghost"}
		if got := names(records); !reflect.DeepEqual(got, want) {
			t.Errorf("got %v, want %v", got, want)
		}
	})

	t.Run("tolerates driver integer types", func(t *testing.T) {
		records := []map[string]interface{}{
			{"id": int32(2), "name": "Beta"},
			{"id": float64(1), "name": "Alpha"},
		}
		sortRecordsByIDOrder(records, []int64{1, 2})
		if got := names(records); !reflect.DeepEqual(got, []string{"Alpha", "Beta"}) {
			t.Errorf("got %v, want [Alpha Beta]", got)
		}
	})
}
