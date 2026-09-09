package operations

import (
	"context"

	dom "github.com/buya-v/godo/internal/orm/domain"
	"github.com/buya-v/godo/internal/orm/env"
	"github.com/buya-v/godo/internal/orm/registry"
)

// activeField is the column Odoo uses to archive a record rather than delete it.
const activeField = "active"

// activeTestContextKey disables the implicit filter when set to false, matching
// Odoo's `with_context(active_test=False)`.
const activeTestContextKey = "active_test"

// applyActiveTest reproduces Odoo's implicit archive filter: a search over a
// model that has an `active` field only returns active records unless the
// caller says otherwise. Odoo applies this while building the search domain, so
// it affects search/count/exists but never a direct read of a known id.
//
// The filter is skipped when the caller's domain already mentions `active` --
// an explicit term always wins, including `["active", "in", [true, false]]`,
// which is how Odoo asks for both.
func applyActiveTest(ctx context.Context, model string, domain dom.Domain) dom.Domain {
	if !modelHasActiveField(model) {
		return domain
	}
	if !activeTestEnabled(ctx) {
		return domain
	}
	if domainMentionsActive(domain) {
		return domain
	}

	activeOnly := []interface{}{activeField, "=", true}
	if len(domain) == 0 {
		return dom.Domain{activeOnly}
	}

	// Compose through dom.Operand: the parser inspects operands with
	// .([]interface{}) assertions, so a named dom.Domain operand would be
	// silently dropped along with everything in it.
	return dom.Domain{[]interface{}{"&", activeOnly, dom.Operand(domain)}}
}

func activeTestEnabled(ctx context.Context) bool {
	envObj, hasEnv := env.FromContext(ctx)
	if !hasEnv {
		return true
	}
	value, present := envObj.GetContext(activeTestContextKey)
	if !present {
		return true
	}
	enabled, isBool := value.(bool)
	if !isBool {
		return true
	}
	return enabled
}

func modelHasActiveField(model string) bool {
	reg := registry.GetRegistry()
	if reg == nil {
		return false
	}
	modelDef, found := reg.Get(model)
	if !found {
		return false
	}
	_, hasActive := modelDef.Fields()[activeField]
	return hasActive
}

// domainMentionsActive reports whether any leaf in the domain constrains the
// active field, at any nesting depth.
func domainMentionsActive(domain dom.Domain) bool {
	return itemsMentionActive([]interface{}(domain))
}

func itemsMentionActive(items []interface{}) bool {
	for _, item := range items {
		switch value := item.(type) {
		case string:
			continue
		case dom.Domain:
			if itemsMentionActive([]interface{}(value)) {
				return true
			}
		case []interface{}:
			if len(value) >= 3 {
				if field, ok := value[0].(string); ok && field == activeField {
					return true
				}
			}
			if itemsMentionActive(value) {
				return true
			}
		}
	}
	return false
}
