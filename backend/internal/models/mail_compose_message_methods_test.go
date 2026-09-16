package models

import (
	"context"
	"reflect"
	"strings"
	"testing"
)

// TestMailComposeMessageResIDsNormalization pins the stored res_ids form and
// its parse-back. The reference stores the Python repr of the id list the
// client sends with default_res_ids ("[24729]") and parses it with
// literal_eval, so godo has to write and read the same text.
func TestMailComposeMessageResIDsNormalization(t *testing.T) {
	cases := []struct {
		name  string
		value interface{}
		text  string
		ids   []int64
	}{
		{name: "client list", value: []interface{}{float64(24729)}, text: "[24729]", ids: []int64{24729}},
		{name: "two ids", value: []interface{}{float64(1), float64(2)}, text: "[1, 2]", ids: []int64{1, 2}},
		{name: "empty list", value: []interface{}{}, text: "[]", ids: nil},
		{name: "stored repr", value: "[24729]", text: "[24729]", ids: []int64{24729}},
		{name: "bare id", value: "24729", text: "[24729]", ids: []int64{24729}},
		{name: "unset", value: nil, text: "[]", ids: nil},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			ids := mailComposeMessageResIDs(testCase.value)
			if !reflect.DeepEqual(ids, testCase.ids) {
				t.Errorf("mailComposeMessageResIDs(%#v) = %v, want %v", testCase.value, ids, testCase.ids)
			}
			if text := mailComposeMessageResIDsText(ids); text != testCase.text {
				t.Errorf("mailComposeMessageResIDsText(%v) = %q, want %q", ids, text, testCase.text)
			}
			// The stored text parses back to the same ids, which is what
			// action_send_mail depends on.
			if roundTrip := mailComposeMessageResIDs(testCase.text); !reflect.DeepEqual(roundTrip, testCase.ids) {
				t.Errorf("mailComposeMessageResIDs(%q) = %v, want %v", testCase.text, roundTrip, testCase.ids)
			}
		})
	}
}

// TestMailComposeMessageValueSet pins which caller values count as supplied:
// the reference's create fills a field only when the caller left it false, and
// the wire sends an empty value as false/0/[].
func TestMailComposeMessageValueSet(t *testing.T) {
	set := map[string]interface{}{
		"subject":       "<p>x</p>",
		"template_id":   float64(262),
		"body":          "",
		"partner_ids":   []interface{}{},
		"attachment_id": float64(0),
		"subtype_id":    false,
		"author_id":     nil,
	}
	cases := []struct {
		field string
		want  bool
	}{
		{field: "subject", want: true},
		{field: "template_id", want: true},
		{field: "body", want: false},
		{field: "partner_ids", want: false},
		{field: "attachment_id", want: false},
		{field: "subtype_id", want: false},
		{field: "author_id", want: false},
		{field: "absent", want: false},
	}
	for _, testCase := range cases {
		if got := mailComposeMessageValueSet(set, testCase.field); got != testCase.want {
			t.Errorf("mailComposeMessageValueSet(%s) = %v, want %v", testCase.field, got, testCase.want)
		}
	}
}

// TestMailComposeMessageModeGate pins the recorded gate: only comment mode is
// implemented, and every other composition mode fails loudly instead of being
// created without the fields the send path needs. The gate is reached before
// the database, so a nil pool is safe here.
func TestMailComposeMessageModeGate(t *testing.T) {
	cases := []struct {
		name string
		mode interface{}
	}{
		{name: "mass mail", mode: mailComposeMessageMassMailMode},
		{name: "email", mode: "email"},
		{name: "missing", mode: nil},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			err := mailComposeMessageCreateDefaults(context.Background(), nil, nil, map[string]interface{}{
				"composition_mode": testCase.mode,
				"model":            "res.partner",
				"res_ids":          []interface{}{float64(1)},
			})
			if err == nil {
				t.Fatalf("mailComposeMessageCreateDefaults with mode %#v succeeded, want the recorded gate", testCase.mode)
			}
			if !strings.Contains(err.Error(), "gated") && !strings.Contains(err.Error(), "composition_mode") {
				t.Errorf("gate error = %q, want it to name the composition_mode gate", err.Error())
			}
		})
	}
}
