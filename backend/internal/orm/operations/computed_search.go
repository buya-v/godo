package operations

import (
	dom "github.com/buya-v/godo/internal/orm/domain"
	"github.com/buya-v/godo/internal/orm/registry"
)

// rewriteComputedSearchFields makes non-stored computed fields searchable by
// substituting the stored column they derive from.
//
// Odoo lets a domain filter on display_name -- it is the field the web client's
// quick search uses. In godo display_name is computed and not stored, so the
// leaf reached SQL as a column reference and the query failed with
// `column res_partner.display_name does not exist`, collapsing the list view
// into an error pane.
//
// The rewrite is deliberately narrow: it applies only to a non-stored computed
// field that depends on exactly one field, and only when that dependency is
// itself stored. Anything wider would need real join support, which the parser
// does not have.
func rewriteComputedSearchFields(model string, domain dom.Domain) dom.Domain {
	domain = neutralizeCredentialLeaves(model, domain)
	if len(domain) == 0 {
		return domain
	}
	reg := registry.GetRegistry()
	if reg == nil {
		return domain
	}
	modelDef, found := reg.Get(model)
	if !found {
		return domain
	}

	// display_name is a multi-column compute on res.partner and
	// product.product. Translate a bare substring leaf to the stored columns
	// it is composed from before the generic single-dependency substitution,
	// so the search stays SQL-side instead of sweeping the table.
	domain = rewriteDisplayNameSearchFields(modelDef, domain)

	substitutes := map[string]string{}
	for name, field := range modelDef.Fields() {
		if field.Compute() == "" || field.Store() {
			continue
		}
		depends := field.Depends()
		if len(depends) != 1 {
			continue
		}
		// Only substitute a plain stored column; chaining through another
		// computed field would just move the problem.
		target, known := modelDef.Fields()[depends[0]]
		if !known || target.Compute() != "" {
			continue
		}
		substitutes[name] = depends[0]
	}
	if len(substitutes) == 0 {
		return domain
	}

	rewritten := rewriteItems([]interface{}(domain), substitutes)
	return dom.Domain(rewritten)
}

func rewriteItems(items []interface{}, substitutes map[string]string) []interface{} {
	out := make([]interface{}, 0, len(items))
	for _, item := range items {
		switch value := item.(type) {
		case dom.Domain:
			out = append(out, rewriteItems([]interface{}(value), substitutes))
		case []interface{}:
			if len(value) >= 3 {
				if field, ok := value[0].(string); ok {
					if replacement, found := substitutes[field]; found {
						leaf := make([]interface{}, len(value))
						copy(leaf, value)
						leaf[0] = replacement
						out = append(out, leaf)
						continue
					}
				}
			}
			out = append(out, rewriteItems(value, substitutes))
		default:
			out = append(out, item)
		}
	}
	return out
}
