package models

import (
	"reflect"
	"testing"
)

// TestCRMNewQuotationContextRecordsOrigin checks that opening a quotation from
// an opportunity carries the reference's default_opportunity_id and
// default_origin, so sale.order can record where the quotation came from, and
// default_user_id, so the opportunity's salesperson reaches the quotation.
func TestCRMNewQuotationContextRecordsOrigin(t *testing.T) {
	lead := crmLeadConversion{id: 42, name: "Big deal", partnerID: 7, userID: 9}
	got := newQuotationContext(lead, 3)
	want := map[string]interface{}{
		"default_partner_id":     int64(7),
		"default_company_id":     int64(3),
		"default_opportunity_id": int64(42),
		"default_origin":         "Big deal",
		"default_user_id":        int64(9),
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("newQuotationContext = %v, want %v", got, want)
	}
}

// TestCRMNewQuotationContextOmitsUnsetSalesperson pins that a lead with no
// salesperson does not send default_user_id 0: 0 is not a res.users id and
// applying it to the new sale.order violates its user_id foreign key. The
// reference never hits this because its crm.lead defaults user_id to the
// current user on create.
func TestCRMNewQuotationContextOmitsUnsetSalesperson(t *testing.T) {
	got := newQuotationContext(crmLeadConversion{id: 42, name: "Big deal", partnerID: 7}, 3)
	if _, present := got["default_user_id"]; present {
		t.Fatalf("newQuotationContext sent default_user_id %v for a lead with no salesperson", got["default_user_id"])
	}
}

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
