package operations

import (
	"fmt"
	"strings"

	"github.com/buya-v/godo/internal/auth"
	dom "github.com/buya-v/godo/internal/orm/domain"
)

// credentialFields are fields a caller may set but never read back, search,
// sort or group on. res.users.password holds a login credential. In Odoo it is
// a non-stored computed field: it always reads as "", its inverse stores a
// hash of whatever is written, a search leaf on it is ignored (the reference
// logs "cannot be searched" and treats the leaf as TRUE), and ordering or
// grouping by it raises ValueError.
//
// godo stores the value in a plain res_users.password column, so without these
// rules every read path -- REST GET, search_read with or without a field list,
// JSON-RPC read -- returned the stored hash, a user created through the ORM
// (JSON-RPC create) had the password stored unhashed, and a domain leaf on the
// column was a lookup oracle over it.
//
// ir.attachment.access_token is the share-link secret: whoever holds it
// downloads the file with no login and no access check. Once field access
// became allow-unless-restricted, every caller with read on ir.attachment read
// every token through the ORM. It gets the same treatment as the password: it
// reads as "" on every ORM path, for the superuser too, and a domain leaf, sort
// or group on it is neutralised or refused. The share link itself compares the
// token by a direct SQL lookup (internal/attachment GetByID), and
// generate_access_token returns it to the caller who asks for one; neither
// goes through this masking.
var credentialFields = map[string]map[string]bool{
	"res.users":     {"password": true},
	"ir.attachment": {"access_token": true},
}

// credentialColumns is the same set keyed by table, for the one2many loaders,
// which read related rows with SELECT * and know only the table name.
var credentialColumns = map[string]map[string]bool{
	"res_users":     {"password": true},
	"ir_attachment": {"access_token": true},
}

// passwordHashPrefix marks a value that is already an argon2id hash. The REST
// handlers hash before calling Create/Write, so a value carrying the prefix is
// stored as given rather than hashed twice.
const passwordHashPrefix = "$argon2id$"

func isCredentialField(model, field string) bool {
	return credentialFields[model][field]
}

// errCredentialNotStored matches the reference's ValueError text for a sort
// or group on res.users.password.
func errCredentialNotStored(model, field string) error {
	return &ClassifiedError{Class: OdooValueError, Message: fmt.Sprintf("Cannot convert %s.%s to SQL because it is not stored", model, field)}
}

// maskCredentialFields replaces a credential's value with "" in records read
// from model, which is what the reference answers for res.users.password.
func maskCredentialFields(model string, records []map[string]interface{}) {
	fields := credentialFields[model]
	if len(fields) == 0 {
		return
	}
	for _, record := range records {
		for field := range fields {
			if _, present := record[field]; present {
				record[field] = ""
			}
		}
	}
}

// maskCredentialColumns is maskCredentialFields for a row read from table.
func maskCredentialColumns(table string, record map[string]interface{}) {
	for column := range credentialColumns[table] {
		if _, present := record[column]; present {
			record[column] = ""
		}
	}
}

// hashCredentialValues hashes a plaintext password in values before it is
// stored. An empty value is dropped on write so a form that leaves the field
// blank keeps the existing credential instead of erasing it; on create it is
// left alone, and login rejects an empty password.
func hashCredentialValues(model string, values map[string]interface{}, isWrite bool) error {
	if !isCredentialField(model, "password") {
		return nil
	}
	raw, present := values["password"]
	if !present {
		return nil
	}
	plain, isString := raw.(string)
	if raw == nil || raw == false || (isString && plain == "") {
		if isWrite {
			delete(values, "password")
		}
		return nil
	}
	if !isString {
		return fmt.Errorf("password must be a string")
	}
	if strings.HasPrefix(plain, passwordHashPrefix) {
		return nil
	}
	hashed, err := auth.HashPassword(plain)
	if err != nil {
		return fmt.Errorf("failed to hash password: %w", err)
	}
	values["password"] = hashed
	return nil
}

// credentialSearchLeafTrue is the leaf a credential leaf becomes: always true,
// like the reference's TRUE for a non-stored field it cannot search. A negated
// credential leaf therefore matches nothing, as it does there.
var credentialSearchLeafTrue = []interface{}{"id", "!=", 0}

// neutralizeCredentialLeaves replaces every leaf on a credential field with an
// always-true leaf, so a domain can never filter on the stored value.
func neutralizeCredentialLeaves(model string, domain dom.Domain) dom.Domain {
	if len(credentialFields[model]) == 0 || len(domain) == 0 {
		return domain
	}
	return dom.Domain(neutralizeCredentialItems(model, []interface{}(domain)))
}

func neutralizeCredentialItems(model string, items []interface{}) []interface{} {
	out := make([]interface{}, 0, len(items))
	for _, item := range items {
		switch value := item.(type) {
		case dom.Domain:
			out = append(out, neutralizeCredentialItems(model, []interface{}(value)))
		case []interface{}:
			// A leaf is [field, operator, value]; its value (an "in" list, say)
			// is data and is never rewritten. Anything else is a nested group.
			if field, isLeaf := leafField(value); isLeaf {
				if isCredentialField(model, credentialLeafRoot(field)) {
					out = append(out, append([]interface{}{}, credentialSearchLeafTrue...))
				} else {
					out = append(out, value)
				}
				continue
			}
			out = append(out, neutralizeCredentialItems(model, value))
		default:
			out = append(out, item)
		}
	}
	return out
}

// leafField returns the field of a [field, operator, value] leaf.
func leafField(item []interface{}) (string, bool) {
	if len(item) != 3 {
		return "", false
	}
	field, fieldOK := item[0].(string)
	_, operatorOK := item[1].(string)
	return field, fieldOK && operatorOK
}

// credentialLeafRoot reduces a dotted field path to its first segment, so a
// traversal such as "password.x" is still recognised as a leaf on password.
func credentialLeafRoot(field string) string {
	if i := strings.IndexByte(field, '.'); i >= 0 {
		return field[:i]
	}
	return field
}

// checkCredentialOrder rejects an ORDER BY on a credential field.
func checkCredentialOrder(model, orderBy string) error {
	if len(credentialFields[model]) == 0 || orderBy == "" {
		return nil
	}
	for _, part := range splitOrderBy(orderBy) {
		fields := strings.Fields(part)
		if len(fields) > 0 && isCredentialField(model, strings.Trim(fields[0], `"`)) {
			return errCredentialNotStored(model, strings.Trim(fields[0], `"`))
		}
	}
	return nil
}

// checkCredentialGrouping rejects a read_group that groups or aggregates on a
// credential field; max(password) would otherwise return a stored hash.
func checkCredentialGrouping(model string, groupBy []string, aggregates map[string]string) error {
	if len(credentialFields[model]) == 0 {
		return nil
	}
	for _, g := range groupBy {
		name := g
		if i := strings.IndexByte(name, ':'); i >= 0 {
			name = name[:i]
		}
		if isCredentialField(model, name) {
			return errCredentialNotStored(model, name)
		}
	}
	for field := range aggregates {
		if isCredentialField(model, field) {
			return errCredentialNotStored(model, field)
		}
	}
	return nil
}
