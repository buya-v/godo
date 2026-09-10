package operations

import (
	"context"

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
	if err := service.Reload(ctx); err != nil {
		// Not fatal: the write itself succeeded, and failing it here would
		// report the wrong thing. But a stale security cache is worth an error
		// in the log rather than silence, which is how this went unnoticed.
		log.Error().Err(err).Str("model", model).
			Msg("Failed to reload the security cache after a write; rules in memory are now stale")
		return
	}
	log.Info().Str("model", model).Msg("Security cache reloaded after write")
}
