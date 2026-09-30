package models

import "github.com/buya-v/godo/internal/orm/registry"

func init() {
	resPartnerFields := map[string]*registry.Field{
		"id":    registry.NewField("id", "integer", "ID", false, true, true, "", "", "", "", nil),
		"name":  registry.NewField("name", "char", "Name", true, false, true, "", "", "", "", nil),
		"email": registry.NewField("email", "char", "Email", false, false, true, "", "", "", "", nil),
		"phone": registry.NewField("phone", "char", "Phone", false, false, true, "", "", "", "", nil),
		// REF-001g: the reference declares `street` (char, "Street"), not an
		// `address` char. This is the same column renamed, keeping its char
		// type and its data. street2 and zip are reference surface godo does
		// not have yet and are deliberately left absent (coverage expansion,
		// not this cleanup).
		"street": registry.NewField("street", "char", "Street", false, false, true, "", "", "", "", nil),
		"city":   registry.NewField("city", "char", "City", false, false, true, "", "", "", "", nil),
		// REF-001d: the reference's real relation, a stored many2one to
		// res.country (string "Country", required=false) that reads back as an
		// [id, name] pair. REF-001g dropped the plain `country` char that used
		// to sit here: it was a duplicate of this relation and its measured
		// values were all empty.
		"country_id": registry.NewField("country_id", "many2one", "Country", false, false, true, "res.country", "", "", "", nil),
		// REF-001e: the reference's res.partner.state_id, a stored many2one to
		// res.country.state (string "State", required=false) that answers with
		// a domain on country_id. res.country.state and its table already
		// exist (core migration 000037); core migration 000064 seeds the 1780
		// states the reference holds.
		"state_id": registry.NewField("state_id", "many2one", "State", false, false, true, "res.country.state", "", "", "", nil),
		"website":  registry.NewField("website", "char", "Website", false, false, true, "", "", "", "", nil),
		// The reference's res.partner._rec_names_search columns. vat and
		// company_registry are commercial fields there (synced from the
		// commercial partner); godo models them as plain columns on the partner.
		"ref":              registry.NewField("ref", "char", "Reference", false, false, true, "", "", "", "", nil),
		"vat":              registry.NewField("vat", "char", "Tax ID", false, false, true, "", "", "", "", nil),
		"company_registry": registry.NewField("company_registry", "char", "Organisation Registry", false, false, true, "", "", "", "", nil),
		"industry_id":      registry.NewField("industry_id", "many2one", "Industry", false, false, true, "res.partner.industry", "", "", "", nil),
		"is_company":       registry.NewField("is_company", "boolean", "Is Company", false, false, true, "", "", "", "", nil),
		"company_id":       registry.NewField("company_id", "many2one", "Organisation", false, false, true, "res.company", "", "", "", nil),
		// The address type _get_complete_name reads: a nameless partner of a
		// displayed type (invoice/delivery/other) is named after the type. The
		// reference defaults it to 'contact'.
		"type": registry.NewField("type", "selection", "Address Type", false, false, true, "", "", "", "", nil).
			SetSelection("contact", "Contact", "invoice", "Invoice Address", "delivery", "Delivery Address", "other", "Other Address"),
		// company_name is a plain stored char in the reference; it joins
		// parent_id in _get_complete_name's prefix guard.
		"company_name": registry.NewField("company_name", "char", "Organisation Name", false, false, true, "", "", "", "", nil),
		// Partner hierarchy, as in Odoo: a many2one to res.partner. The domain
		// parser's child_of/parent_of CTEs resolve through this column.
		"parent_id":    registry.NewField("parent_id", "many2one", "Parent Organisation", false, false, true, "res.partner", "", "", "", nil),
		"active":       registry.NewField("active", "boolean", "Active", false, false, true, "", "", "", "", nil),
		"display_name": registry.NewField("display_name", "char", "Display Name", false, true, false, "", "", "", "_compute_display_name", []string{"name", "parent_id"}),
		// Odoo stores complete_name; display_name returns it without a DB
		// round trip. godo computes display_name and stores the same string here
		// so a display_name search can be a SQL match over _rec_names_search,
		// matching a two-level contact whose commercial company is a grandparent.
		// parent_id.name keeps a contact's stored prefix current when its company
		// is renamed, as the reference's complete_name depends on it.
		"complete_name": registry.NewField("complete_name", "char", "Complete Name", false, true, true, "", "", "", "_compute_complete_name", []string{"name", "parent_id", "parent_id.name", "is_company", "type", "company_name"}),
		"create_date":   registry.NewField("create_date", "datetime", "Created on", false, true, true, "", "", "", "", nil),
		"write_date":    registry.NewField("write_date", "datetime", "Last Updated on", false, true, true, "", "", "", "", nil),
		"create_uid":    registry.NewField("create_uid", "many2one", "Created by", false, true, true, "res.users", "", "", "", nil),
		"write_uid":     registry.NewField("write_uid", "many2one", "Last Updated by", false, true, true, "res.users", "", "", "", nil),
	}
	resPartner := registry.NewModel("res.partner", "res_partner", "Partners", "", resPartnerFields)
	// Odoo's res.partner overrides name_create to parse "Name <email@example.com>"
	// and populate both name and email; the generic write-only-name behaviour is
	// not enough for the many2one "Create" dialog.
	resPartner.SetNameCreate(resPartnerNameCreateValues)
	// The reference searches res.partner through its stored `_rec_names_search`
	// (complete_name, email, ref, vat, company_registry). godo now stores
	// complete_name, so a display_name substring search is translated to those
	// columns instead of the name/parent_id.name components.
	resPartner.SetNameSearchFields("complete_name", "email", "ref", "vat", "company_registry")
	if err := registry.GetRegistry().Register(resPartner); err != nil {
		panic(err)
	}
}
