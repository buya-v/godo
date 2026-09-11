package models

import (
	"testing"

	"github.com/buya-v/godo/internal/orm/registry"
)

func TestParseContactFromEmail(t *testing.T) {
	cases := []struct {
		input string
		name  string
		email string
	}{
		// The documented Odoo formats.
		{"Raoul <raoul@grosbedon.fr>", "Raoul", "raoul@grosbedon.fr"},
		{`"Raoul le Grand" <raoul@grosbedon.fr>`, "Raoul le Grand", "raoul@grosbedon.fr"},
		{"Raoul raoul@grosbedon.fr", "Raoul", "raoul@grosbedon.fr"},
		// A bare address has no display name, so name_create falls back to it.
		{"raoul@grosbedon.fr", "", "raoul@grosbedon.fr"},
		// No address: the whole input is the name, as the reference returns.
		{"Raoul le Grand", "Raoul le Grand", ""},
		{"", "", ""},
		{"   ", "", ""},
		// The local part and domain are lowercased when ASCII.
		{"Raoul <Raoul@Grosbedon.FR>", "Raoul", "raoul@grosbedon.fr"},
	}
	for _, tc := range cases {
		name, email := parseContactFromEmail(tc.input)
		if name != tc.name || email != tc.email {
			t.Errorf("parseContactFromEmail(%q) = (%q, %q), want (%q, %q)", tc.input, name, email, tc.name, tc.email)
		}
	}
}

func TestResPartnerNameCreateValues(t *testing.T) {
	values := resPartnerNameCreateValues("Raoul <raoul@grosbedon.fr>")
	if values["name"] != "Raoul" || values["email"] != "raoul@grosbedon.fr" {
		t.Fatalf("parsed values = %#v, want name/email from the contact string", values)
	}

	// A bare address becomes the name as well, matching Odoo's
	// `name or email_normalized` fallback.
	values = resPartnerNameCreateValues("raoul@grosbedon.fr")
	if values["name"] != "raoul@grosbedon.fr" || values["email"] != "raoul@grosbedon.fr" {
		t.Fatalf("bare-address values = %#v, want name and email both set to the address", values)
	}

	// A plain name writes only name; email must stay absent so model defaults
	// are untouched.
	values = resPartnerNameCreateValues("Raoul le Grand")
	if values["name"] != "Raoul le Grand" {
		t.Fatalf("plain-name values = %#v, want the name preserved", values)
	}
	if _, present := values["email"]; present {
		t.Fatalf("plain-name values = %#v, want no email key", values)
	}

	// A blank argument parses to nothing, so the name is the empty string --
	// not the raw whitespace. Checked live: the pinned reference creates
	// name_create("   ") as a partner named "".
	values = resPartnerNameCreateValues("   ")
	if values["name"] != "" {
		t.Fatalf("blank values = %#v, want an empty name like the reference", values)
	}
	if _, present := values["email"]; present {
		t.Fatalf("blank values = %#v, want no email key", values)
	}
}

func TestResPartnerNameCreateOverrideRegistered(t *testing.T) {
	model, ok := registry.GetRegistry().Get("res.partner")
	if !ok {
		t.Fatal("res.partner is not registered")
	}
	if model.NameCreate() == nil {
		t.Fatal("res.partner name_create override is not registered")
	}
}
