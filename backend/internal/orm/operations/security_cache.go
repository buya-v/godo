package operations

import (
	"context"
	"encoding/json"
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

	// Revocation (security-and-base G2). These run in the write's own
	// transaction (REST and JSON-RPC both wrap every call in one), so the
	// version bump commits or rolls back with the change it revokes for.
	//
	// res.users uses the write guard, not RegisterWritePost: Write strips
	// many2many and one2many keys (groups_id) out of the values it hands the
	// post-write hook, so that hook never sees a group change. The guard runs
	// after the access, record-rule and existence checks, so a refused write
	// does not bump.
	RegisterWriteGuard("res.users", bumpUsersOnRightsWrite)
	RegisterUnlinkPostDelete("res.groups", groupMembersBeforeDelete, bumpGroupMembersAfterDelete)
}

// userRightsFields are the res.users fields whose change revokes the user's
// tokens and cached rights: group membership, the active and superuser flags,
// and the Organisation scope. A non-empty password write always revokes.
var userRightsFields = []string{"groups_id", "active", "is_superuser", "company_id", "company_ids"}

// bumpUsersOnRightsWrite bumps security_version for every user whose rights
// an ORM write (REST, JSON-RPC, server actions, the many2many path for
// groups_id) is about to change. A field that is sent with the value already
// stored is not a change: the user form sends active on every save, and that
// must not log anyone out. When the change cannot be decided (an unreadable
// value, an unknown many2many command) the user is bumped: fail closed.
func bumpUsersOnRightsWrite(ctx context.Context, dbPool *db.Pool, _ *registry.Registry, ids []int64, values map[string]interface{}) error {
	if len(ids) == 0 {
		return nil
	}
	// An empty password was already dropped from values by the credential
	// hashing step; anything left is a new credential.
	if _, written := values["password"]; written {
		return security.BumpSecurityVersion(ctx, dbPool, ids)
	}
	touched := false
	for _, field := range userRightsFields {
		if _, written := values[field]; written {
			touched = true
			break
		}
	}
	if !touched {
		return nil
	}
	changed, err := usersWithChangedRights(ctx, dbPool, ids, values)
	if err != nil {
		return fmt.Errorf("compare rights before write: %w", err)
	}
	return security.BumpSecurityVersion(ctx, dbPool, changed)
}

// storedUserRights is what userRightsFields hold for one user before a write.
type storedUserRights struct {
	active, superuser bool
	companyID         int64
	groups            map[int64]bool
	companies         map[int64]bool
}

// usersWithChangedRights returns the ids whose stored rights differ from what
// values would write.
func usersWithChangedRights(ctx context.Context, dbPool *db.Pool, ids []int64, values map[string]interface{}) ([]int64, error) {
	stored := make(map[int64]*storedUserRights, len(ids))
	rows, err := dbPool.Query(ctx,
		`SELECT id, COALESCE(active, false), COALESCE(is_superuser, false), COALESCE(company_id, 0)
		   FROM res_users WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		r := &storedUserRights{groups: map[int64]bool{}, companies: map[int64]bool{}}
		var id int64
		if err := rows.Scan(&id, &r.active, &r.superuser, &r.companyID); err != nil {
			rows.Close()
			return nil, err
		}
		stored[id] = r
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	loadSet := func(query string, pick func(*storedUserRights) map[int64]bool) error {
		rows, err := dbPool.Query(ctx, query, ids)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var uid, target int64
			if err := rows.Scan(&uid, &target); err != nil {
				return err
			}
			if r, ok := stored[uid]; ok {
				pick(r)[target] = true
			}
		}
		return rows.Err()
	}
	if _, ok := values["groups_id"]; ok {
		if err := loadSet(`SELECT uid, gid FROM res_groups_users_rel WHERE uid = ANY($1)`,
			func(r *storedUserRights) map[int64]bool { return r.groups }); err != nil {
			return nil, err
		}
	}
	if _, ok := values["company_ids"]; ok {
		if err := loadSet(`SELECT user_id, company_id FROM res_users_company_rel WHERE user_id = ANY($1)`,
			func(r *storedUserRights) map[int64]bool { return r.companies }); err != nil {
			return nil, err
		}
	}

	var changed []int64
	for _, id := range ids {
		r, ok := stored[id]
		if !ok || rightsDiffer(r, values) {
			changed = append(changed, id)
		}
	}
	return changed, nil
}

// rightsDiffer reports whether values would change r. Undecidable counts as
// a change.
func rightsDiffer(r *storedUserRights, values map[string]interface{}) bool {
	if v, ok := values["active"]; ok {
		if b, known := rightsBool(v); !known || b != r.active {
			return true
		}
	}
	if v, ok := values["is_superuser"]; ok {
		if b, known := rightsBool(v); !known || b != r.superuser {
			return true
		}
	}
	if v, ok := values["company_id"]; ok {
		if id, known := rightsMany2one(v); !known || id != r.companyID {
			return true
		}
	}
	if v, ok := values["groups_id"]; ok {
		if next, known := applyMany2manyValue(r.groups, v); !known || !sameIDSet(next, r.groups) {
			return true
		}
	}
	if v, ok := values["company_ids"]; ok {
		if next, known := applyMany2manyValue(r.companies, v); !known || !sameIDSet(next, r.companies) {
			return true
		}
	}
	return false
}

func rightsInt(v interface{}) (int64, bool) {
	switch n := v.(type) {
	case int:
		return int64(n), true
	case int32:
		return int64(n), true
	case int64:
		return n, true
	case float64:
		if n != float64(int64(n)) {
			return 0, false
		}
		return int64(n), true
	case json.Number:
		i, err := n.Int64()
		return i, err == nil
	}
	return 0, false
}

func rightsBool(v interface{}) (bool, bool) {
	if b, ok := v.(bool); ok {
		return b, true
	}
	if n, ok := rightsInt(v); ok && (n == 0 || n == 1) {
		return n == 1, true
	}
	return false, false
}

// rightsMany2one reads a many2one value: an id, nil/false for none, or an
// [id, name] pair.
func rightsMany2one(v interface{}) (int64, bool) {
	if v == nil || v == false {
		return 0, true
	}
	if n, ok := rightsInt(v); ok {
		return n, true
	}
	if pair, ok := v.([]interface{}); ok && len(pair) > 0 {
		return rightsInt(pair[0])
	}
	return 0, false
}

// applyMany2manyValue returns the id set a many2many write would leave,
// starting from current: a plain id list replaces it; otherwise the value is
// a list of commands (1 update, 2 delete, 3 unlink, 4 link, 5 clear,
// 6 replace). Command 0 (create and link) and anything unrecognised are
// reported as unknown.
func applyMany2manyValue(current map[int64]bool, v interface{}) (map[int64]bool, bool) {
	if v == nil || v == false {
		return map[int64]bool{}, true
	}
	if ids, ok := v.([]int64); ok {
		next := map[int64]bool{}
		for _, id := range ids {
			next[id] = true
		}
		return next, true
	}
	list, ok := v.([]interface{})
	if !ok {
		return nil, false
	}
	if plain, ok := rightsIDList(list); ok {
		return plain, true
	}
	next := map[int64]bool{}
	for id := range current {
		next[id] = true
	}
	for _, raw := range list {
		cmd, ok := raw.([]interface{})
		if !ok || len(cmd) == 0 {
			return nil, false
		}
		code, ok := rightsInt(cmd[0])
		if !ok {
			return nil, false
		}
		switch code {
		case 1:
			// Updates the linked record; membership is unchanged.
		case 2, 3, 4:
			if len(cmd) < 2 {
				return nil, false
			}
			id, ok := rightsInt(cmd[1])
			if !ok {
				return nil, false
			}
			if code == 4 {
				next[id] = true
			} else {
				delete(next, id)
			}
		case 5:
			next = map[int64]bool{}
		case 6:
			if len(cmd) < 3 {
				return nil, false
			}
			inner, ok := cmd[2].([]interface{})
			var set map[int64]bool
			if ok {
				set, ok = rightsIDList(inner)
			} else if ids, isIDs := cmd[2].([]int64); isIDs {
				set, ok = map[int64]bool{}, true
				for _, id := range ids {
					set[id] = true
				}
			}
			if !ok {
				return nil, false
			}
			next = set
		default:
			return nil, false
		}
	}
	return next, true
}

// rightsIDList reads a list made only of ids.
func rightsIDList(list []interface{}) (map[int64]bool, bool) {
	set := map[int64]bool{}
	for _, raw := range list {
		id, ok := rightsInt(raw)
		if !ok {
			return nil, false
		}
		set[id] = true
	}
	return set, true
}

func sameIDSet(a, b map[int64]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for id := range a {
		if !b[id] {
			return false
		}
	}
	return true
}

// groupMembersBeforeDelete captures the members of groups about to be
// deleted: ON DELETE CASCADE removes their res_groups_users_rel rows, which
// is a change of those users' groups.
func groupMembersBeforeDelete(ctx context.Context, dbPool *db.Pool, _ *registry.Registry, ids []int64) (interface{}, error) {
	rows, err := dbPool.Query(ctx, `SELECT DISTINCT uid FROM res_groups_users_rel WHERE gid = ANY($1)`, ids)
	if err != nil {
		return nil, fmt.Errorf("read members of groups being deleted: %w", err)
	}
	defer rows.Close()
	var members []int64
	for rows.Next() {
		var uid int64
		if err := rows.Scan(&uid); err != nil {
			return nil, fmt.Errorf("scan group member: %w", err)
		}
		members = append(members, uid)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read members of groups being deleted: %w", err)
	}
	return members, nil
}

func bumpGroupMembersAfterDelete(ctx context.Context, dbPool *db.Pool, _ *registry.Registry, _ []int64, preDelete interface{}) error {
	members, _ := preDelete.([]int64)
	return security.BumpSecurityVersion(ctx, dbPool, members)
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
