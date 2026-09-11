package jsonrpc

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/orm/registry"
)

func wireTestRegistry(t *testing.T) *registry.Registry {
	t.Helper()
	reg := registry.NewRegistry()
	child := registry.NewModel("x.wire.child", "x_wire_child", "", "", map[string]*registry.Field{
		"collected_at": registry.NewField("collected_at", "datetime", "Collected", false, false, true, "", "", "", "", nil),
	})
	parent := registry.NewModel("x.wire.parent", "x_wire_parent", "", "", map[string]*registry.Field{
		"name":          registry.NewField("name", "char", "Name", false, false, true, "", "", "", "", nil),
		"validity_date": registry.NewField("validity_date", "date", "Validity", false, false, true, "", "", "", "", nil),
		"date_order":    registry.NewField("date_order", "datetime", "Order Date", false, false, true, "", "", "", "", nil),
		"line_ids":      registry.NewField("line_ids", "one2many", "Lines", false, false, false, "x.wire.child", "", "", "", nil),
	})
	if err := reg.Register(child); err != nil {
		t.Fatal(err)
	}
	if err := reg.Register(parent); err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestFormatWireValueRendersReferenceForms(t *testing.T) {
	date := time.Date(2026, 10, 11, 0, 0, 0, 0, time.UTC)
	datetime := time.Date(2026, 9, 10, 13, 26, 2, 102202000, time.UTC)

	cases := []struct {
		name      string
		fieldType string
		value     interface{}
		want      string
	}{
		{"date", "date", date, "2026-10-11"},
		{"datetime drops sub-second precision", "datetime", datetime, "2026-09-10 13:26:02"},
		{"date from RFC3339 string", "date", "2026-10-11T00:00:00Z", "2026-10-11"},
		{"datetime already in reference form", "datetime", "2026-09-10 13:26:02", "2026-09-10 13:26:02"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := formatWireValue(tc.fieldType, tc.value)
			if !ok || got != tc.want {
				t.Fatalf("formatWireValue(%q, %v) = %q, %v; want %q", tc.fieldType, tc.value, got, ok, tc.want)
			}
			encoded, err := json.Marshal(got)
			if err != nil {
				t.Fatal(err)
			}
			if want := `"` + tc.want + `"`; string(encoded) != want {
				t.Fatalf("marshalled %s, want %s", encoded, want)
			}
		})
	}
}

func TestFormatWireValueLeavesOtherFieldsAlone(t *testing.T) {
	if got, ok := formatWireValue("char", "2026-10-11"); ok {
		t.Fatalf("char field was formatted: %q", got)
	}
	if got, ok := formatWireValue("date", nil); ok {
		t.Fatalf("nil date was formatted: %q", got)
	}
	if got, ok := formatWireValue("date", 7); ok {
		t.Fatalf("non-time date was formatted: %q", got)
	}
}

func TestFormatWireFieldsFormatsRecordsAndOne2manyChildren(t *testing.T) {
	reg := wireTestRegistry(t)
	parent, _ := reg.Get("x.wire.parent")

	co := time.Date(2026, 9, 10, 13, 26, 2, 0, time.UTC)
	records := []map[string]interface{}{
		{
			"name":          "SO-1",
			"validity_date": time.Date(2026, 10, 11, 0, 0, 0, 0, time.UTC),
			"date_order":    time.Date(2026, 9, 11, 3, 49, 13, 0, time.UTC),
			"line_ids": []map[string]interface{}{
				{"collected_at": co},
			},
		},
	}
	formatWireFields(reg, parent, records)

	if records[0]["name"] != "SO-1" {
		t.Fatalf("char field changed: %v", records[0]["name"])
	}
	if records[0]["validity_date"] != "2026-10-11" {
		t.Fatalf("validity_date = %v, want 2026-10-11", records[0]["validity_date"])
	}
	if records[0]["date_order"] != "2026-09-11 03:49:13" {
		t.Fatalf("date_order = %v, want 2026-09-11 03:49:13", records[0]["date_order"])
	}
	children := records[0]["line_ids"].([]map[string]interface{})
	if children[0]["collected_at"] != "2026-09-10 13:26:02" {
		t.Fatalf("child datetime = %v, want 2026-09-10 13:26:02", children[0]["collected_at"])
	}
}

func TestFormatReadGroupWireFieldsFormatsKeyAndDomain(t *testing.T) {
	reg := wireTestRegistry(t)
	parent, _ := reg.Get("x.wire.parent")

	rows := []map[string]interface{}{
		{
			"validity_date":       time.Date(2026, 10, 11, 0, 0, 0, 0, time.UTC),
			"validity_date_count": float64(2),
			"__domain": []interface{}{
				[]interface{}{"validity_date", "=", time.Date(2026, 10, 11, 0, 0, 0, 0, time.UTC)},
			},
		},
	}
	formatReadGroupWireFields(reg, parent, rows)

	if rows[0]["validity_date"] != "2026-10-11" {
		t.Fatalf("group key = %v, want 2026-10-11", rows[0]["validity_date"])
	}
	leaf := rows[0]["__domain"].([]interface{})[0].([]interface{})
	if leaf[2] != "2026-10-11" {
		t.Fatalf("__domain value = %v, want 2026-10-11", leaf[2])
	}
	if rows[0]["validity_date_count"] != float64(2) {
		t.Fatalf("count changed: %v", rows[0]["validity_date_count"])
	}
}

func TestFormatOnchangeWireFieldsFormatsDates(t *testing.T) {
	reg := wireTestRegistry(t)
	parent, _ := reg.Get("x.wire.parent")

	values := map[string]interface{}{
		"name":          "SO-1",
		"validity_date": time.Date(2026, 10, 11, 0, 0, 0, 0, time.UTC),
	}
	formatOnchangeWireFields(reg, parent, values)
	if values["validity_date"] != "2026-10-11" {
		t.Fatalf("validity_date = %v, want 2026-10-11", values["validity_date"])
	}
	if values["name"] != "SO-1" {
		t.Fatalf("name changed: %v", values["name"])
	}
}

func TestNormalizeWireWriteValuesAcceptsReferenceForms(t *testing.T) {
	reg := wireTestRegistry(t)
	parent, _ := reg.Get("x.wire.parent")

	values := map[string]interface{}{
		"name":          "SO-1",
		"validity_date": "2031-01-15",
		"date_order":    "2026-09-10 13:26:02",
	}
	normalizeWireWriteValues(parent, values)

	date, ok := values["validity_date"].(time.Time)
	if !ok || !date.Equal(time.Date(2031, 1, 15, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("validity_date = %#v, want 2031-01-15 UTC", values["validity_date"])
	}
	datetime, ok := values["date_order"].(time.Time)
	if !ok || !datetime.Equal(time.Date(2026, 9, 10, 13, 26, 2, 0, time.UTC)) {
		t.Fatalf("date_order = %#v, want 2026-09-10 13:26:02 UTC", values["date_order"])
	}
	if values["name"] != "SO-1" {
		t.Fatalf("name changed: %v", values["name"])
	}
}

func TestNormalizeWireWriteValuesAcceptsRFC3339AndLeavesOtherTypes(t *testing.T) {
	reg := wireTestRegistry(t)
	parent, _ := reg.Get("x.wire.parent")

	values := map[string]interface{}{
		"validity_date": "2031-02-20T00:00:00Z",
		"date_order":    12345,
	}
	normalizeWireWriteValues(parent, values)

	date, ok := values["validity_date"].(time.Time)
	if !ok || !date.Equal(time.Date(2031, 2, 20, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("validity_date = %#v, want 2031-02-20 UTC", values["validity_date"])
	}
	if values["date_order"] != 12345 {
		t.Fatalf("non-string value changed: %#v", values["date_order"])
	}
}

// create_date and write_date are datetimes on every reference model, but not
// every godo model registers them, so they are formatted by name.
func TestFormatWireFieldsFormatsUnregisteredAuditDates(t *testing.T) {
	model := registry.NewModel("x.audit", "x_audit", "", "", map[string]*registry.Field{
		"name": registry.NewField("name", "char", "Name", false, false, true, "", "", "", "", nil),
	})
	stamp := time.Date(2026, 9, 10, 13, 26, 2, 99175000, time.UTC)
	records := []map[string]interface{}{{"name": "a", "create_date": stamp, "write_date": stamp}}
	formatWireFields(nil, model, records)
	for _, field := range []string{"create_date", "write_date"} {
		if got := records[0][field]; got != "2026-09-10 13:26:02" {
			t.Errorf("%s = %#v, want %q", field, got, "2026-09-10 13:26:02")
		}
	}
}
