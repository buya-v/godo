package models

import "testing"

func TestCRMCustomerNameFollowsTheReferenceOrder(t *testing.T) {
	tests := []struct{ contact, email, lead, want string }{
		{"Jane Roe", "jane@example.com", "Big deal", "Jane Roe"},
		{"", "jane@example.com", "Big deal", "jane"},
		{"  ", "", "Big deal", "Big deal"},
	}
	for _, tt := range tests {
		if got := crmCustomerName(tt.contact, tt.email, tt.lead); got != tt.want {
			t.Errorf("crmCustomerName(%q, %q, %q) = %q, want %q", tt.contact, tt.email, tt.lead, got, tt.want)
		}
	}
}

func TestCRMPartnerArgument(t *testing.T) {
	tests := []struct {
		name     string
		args     []interface{}
		kwargs   map[string]interface{}
		id       int64
		provided bool
	}{
		{"no partner argument", nil, nil, 0, false},
		{"false clears the customer", []interface{}{false}, nil, 0, true},
		{"a positional id", []interface{}{float64(9)}, nil, 9, true},
		{"a partner_id kwarg", nil, map[string]interface{}{"partner_id": float64(4)}, 4, true},
	}
	for _, tt := range tests {
		id, provided := crmPartnerArgument(tt.args, tt.kwargs)
		if id != tt.id || provided != tt.provided {
			t.Errorf("%s: got (%d, %v), want (%d, %v)", tt.name, id, provided, tt.id, tt.provided)
		}
	}
}
