package operations

import "testing"

// The security service reads record rules and access rights into memory once,
// at startup. Nothing re-read them, so a rule created through the Record Rules
// page did nothing until someone restarted the server, and a rule deleted there
// went on being enforced -- silently, on the control that decides who sees which
// rows. An E2E test caught it: with the rule deleted from the database, the
// scoped user was still restricted by it.
//
// These pin the model list rather than the behaviour, which is covered end to
// end by the security package's own tests: the point is that the set of models
// triggering a reload cannot be narrowed by accident.
func TestSecurityCachedModels(t *testing.T) {
	t.Parallel()
	for _, model := range []string{"ir.rule", "ir.model.access", "ir.model.fields.access"} {
		if !securityCachedModels[model] {
			t.Errorf("%s is cached by the security service but no longer triggers a reload on write", model)
		}
	}
	for _, model := range []string{"res.partner", "res.users", "product.product", ""} {
		if securityCachedModels[model] {
			t.Errorf("%q should not trigger a security reload; that runs on every write to it", model)
		}
	}
}
