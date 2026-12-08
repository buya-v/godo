package operations

import (
	"context"
	"fmt"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/security"

	"github.com/rs/zerolog/log"
)

// securityCachedModels are the models whose rows the security service loads
// into memory once and then serves from there.
var securityCachedModels = map[string]bool{
	"ir.rule":                true,
	"ir.model.access":        true,
	"ir.model.fields.access": true,
}

// invalidateSecurityCache reloads the security service after a write to one of
// the models it caches.
//
// Record rules and access rights are read into memory by LoadRecordRules /
// LoadAccessRights at startup and never re-read. Without this, a rule created
// through the Record Rules page did nothing until someone restarted the
// server, and a rule deleted there went on being enforced -- both silently,
// and both on the control that decides who can see which rows. An E2E test
// caught it: with the rule deleted from the database, the scoped user was
// still restricted by it.
//
// A reload is cheap (these tables hold tens of rows) and only runs on writes to
// three models, so the ordinary write path is untouched.
//
// This covers writes that go through the ORM, which is what the admin UI and
// the JSON-RPC API use. It does NOT cover rows inserted by raw SQL -- a
// migration, or psql -- since nothing tells the process those happened. That
// remains a real gap and is recorded rather than papered over.
func invalidateSecurityCache(ctx context.Context, model string) {
	if !securityCachedModels[model] {
		return
	}
	service, ok := security.FromContext(ctx)
	if !ok || service == nil {
		return
	}
	// The write has committed; a client that disconnects now must not cancel
	// the reload and leave the pre-edit rules in force.
	if err := service.Reload(context.WithoutCancel(ctx)); err != nil {
		// Not fatal: the write itself succeeded, and failing it here would
		// report the wrong thing. But a stale security cache is worth an error
		// in the log rather than silence, which is how this went unnoticed.
		log.Error().Err(err).Str("model", model).
			Msg("Failed to reload the security cache after a write; rules in memory are now stale")
		return
	}
	log.Info().Str("model", model).Msg("Security cache reloaded after write")
}

// The ir.rule domain guard is registered here, in the ORM package itself, so
// it is in force in every binary that writes through the ORM -- it does not
// depend on some module's init() having run.
func init() {
	RegisterCreateDefaults("ir.rule", func(_ context.Context, _ *db.Pool, _ *registry.Registry, values map[string]interface{}) error {
		return validateRecordRuleValues(values)
	})
	RegisterWriteGuard("ir.rule", func(_ context.Context, _ *db.Pool, _ *registry.Registry, _ []int64, values map[string]interface{}) error {
		return validateRecordRuleValues(values)
	})
}

// validateRecordRuleValues refuses an ir.rule create or write whose
// domain_force godo cannot read. Such a rule would be enforced as deny-all by
// LoadRecordRules; refusing it here tells the admin at save time instead of
// letting them believe the model is restricted as written. The superuser is
// not exempt: the check is about the value, not about who writes it.
//
// It covers ORM writes (REST, JSON-RPC, the Record Rules page, server
// actions). Raw SQL (migrations, module data files, psql) bypasses it, and is
// covered by LoadRecordRules failing closed.
func validateRecordRuleValues(values map[string]interface{}) error {
	raw, present := values["domain_force"]
	if !present {
		return nil
	}
	domainStr, ok := raw.(string)
	if !ok {
		return constraintViolation(fmt.Errorf("record rule domain must be a JSON list in a string, got %T", raw))
	}
	if _, err := security.ParseRuleDomain(domainStr); err != nil {
		return constraintViolation(err)
	}
	return nil
}
