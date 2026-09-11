package models

import (
	"net/mail"
	"strings"
)

// resPartnerNameCreateValues mirrors Odoo's res.partner.name_create override
// (odoo/addons/base/models/res_partner.py). Odoo parses the argument with
// tools.parse_contact_from_email and creates the partner with both the parsed
// name and email, falling back to the email as the name when no display name
// can be extracted.
//
// Not replicated here: Odoo's optional `force_email` context and the
// `default_type` default both depend on request context that godo's name_create
// does not carry; only the documented "Name <email@example.com>" parsing is
// covered.
func resPartnerNameCreateValues(name string) map[string]interface{} {
	// Exactly the reference's `{rec_name: name or email_normalized}`: when
	// nothing parses (a blank argument) that is the empty string, not the raw
	// input -- the reference creates "   " as a partner named "".
	parsedName, email := parseContactFromEmail(name)
	values := map[string]interface{}{"name": parsedName}
	if parsedName == "" {
		values["name"] = email
	}
	if email != "" {
		values["email"] = email
	}
	return values
}

// parseContactFromEmail mirrors tools.parse_contact_from_email
// (odoo/tools/mail.py). It returns the display name and normalized email found
// in a single contact string. When the string carries no address the whole
// input is the name and the email is empty, matching the reference's
// branch that sets the name to the text and the email to an empty string.
func parseContactFromEmail(text string) (name, email string) {
	if strings.TrimSpace(text) == "" {
		return "", ""
	}
	name, email = splitContact(text)
	if email == "" {
		return text, ""
	}
	return name, normalizeEmail(email)
}

// splitContact returns the display name and raw address from a contact string.
// It first tries the RFC 5322 parser, then falls back to the space-splitting
// heuristic Odoo uses for unquoted "Name email@example.com" input, which the
// strict parser rejects.
func splitContact(text string) (string, string) {
	if addresses, err := mail.ParseAddressList(text); err == nil {
		for _, address := range addresses {
			if address.Address == "" || !strings.Contains(address.Address, "@") {
				continue
			}
			if address.Name != "" {
				return address.Name, address.Address
			}
			// The parser accepted the address but found no display name; the
			// input may still be "Name email@example.com", which the heuristic
			// recovers.
			if fallbackName, fallbackEmail := splitContactBySpaces(text); fallbackEmail != "" {
				return fallbackName, fallbackEmail
			}
			return "", address.Address
		}
	}
	return splitContactBySpaces(text)
}

// splitContactBySpaces splits "Name [Name ...] email@example.com" on spaces,
// treating every token containing "@" as an address and the rest as name parts.
// This is the Go equivalent of Odoo's `_parse_based_on_spaces`.
func splitContactBySpaces(text string) (string, string) {
	var nameParts []string
	email := ""
	for _, token := range strings.Fields(text) {
		if strings.Contains(token, "@") {
			email = token
			continue
		}
		nameParts = append(nameParts, token)
	}
	if email == "" {
		return "", ""
	}
	return strings.Join(nameParts, " "), email
}

// normalizeEmail lowercases the domain and, when it is ASCII, the local part.
// It is the subset of Odoo's email_normalize that applies to a concrete address
// with an "@" separator.
func normalizeEmail(email string) string {
	at := strings.LastIndex(email, "@")
	if at < 0 {
		return strings.ToLower(email)
	}
	local, domain := email[:at], email[at+1:]
	if isASCII(local) {
		local = strings.ToLower(local)
	}
	return local + "@" + strings.ToLower(domain)
}

func isASCII(value string) bool {
	for i := 0; i < len(value); i++ {
		if value[i] >= 0x80 {
			return false
		}
	}
	return true
}
