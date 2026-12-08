package security

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"

	"github.com/buya-v/godo/internal/db"
	dom "github.com/buya-v/godo/internal/orm/domain"
	"github.com/jackc/pgx/v5"

	"github.com/rs/zerolog/log"
)

// UserInfo contains cached user data to avoid multiple DB queries per request
type UserInfo struct {
	OrganisationID int64
	Lang           string
	Tz             string
	IsSuperuser    bool
}

// Service provides security checking functionality
type Service struct {
	dbPool             *db.Pool
	accessChecker      *AccessChecker
	fieldAccessChecker *FieldAccessChecker
	ruleChecker        *RuleChecker
	// checkersMu guards the three checker pointers and the state below. A
	// load builds a new checker and swaps it in only when the load succeeded,
	// so a failed reload keeps enforcing the previous set.
	checkersMu sync.RWMutex
	// *Loaded records that a set has been loaded successfully at least once;
	// *Unavailable that a load failed with no previous set to keep, in which
	// case every check against that set denies. A service that has never been
	// asked to load (NewService alone) is neither, and enforces its empty sets.
	accessLoaded, accessUnavailable           bool
	fieldAccessLoaded, fieldAccessUnavailable bool
	rulesLoaded, rulesUnavailable             bool
	// groupCache and userInfoCache are keyed by (user, security_version):
	// each entry records the version it was read at and is used only for a
	// request at that same version. Any process that bumps the version (see
	// BumpSecurityVersion) thereby invalidates every process's entry.
	groupCache      map[int64]groupCacheEntry    // userID -> groups at a version
	groupCacheMu    sync.RWMutex                 // Mutex for group cache
	userInfoCache   map[int64]userInfoCacheEntry // userID -> UserInfo at a version
	userInfoCacheMu sync.RWMutex                 // Mutex for user info cache
}

type groupCacheEntry struct {
	version int64
	groups  []string
}

type userInfoCacheEntry struct {
	version int64
	info    *UserInfo
}

// NewService creates a new security service
func NewService(dbPool *db.Pool) *Service {
	// The field-access default is the configured one (FieldAccessDefaultAllow);
	// development mode does not change it.
	fac := NewFieldAccessChecker()

	return &Service{
		dbPool:             dbPool,
		accessChecker:      NewAccessChecker(),
		fieldAccessChecker: fac,
		ruleChecker:        NewRuleChecker(),
		groupCache:         make(map[int64]groupCacheEntry),
		userInfoCache:      make(map[int64]userInfoCacheEntry),
	}
}

// errSecurityUnavailable is returned by a check whose rule set failed to load
// with no previous set to fall back on: the check denies.
var errSecurityUnavailable = fmt.Errorf("security rules are not loaded; access denied")

// LoadAccessRights loads access rights from database. The rights are read into
// a new checker that replaces the current one only if the whole load succeeds.
func (s *Service) LoadAccessRights(ctx context.Context) error {
	ac := NewAccessChecker()
	err := s.loadAccessRightsInto(ctx, ac)
	s.checkersMu.Lock()
	defer s.checkersMu.Unlock()
	if err != nil {
		s.accessUnavailable = !s.accessLoaded
		return err
	}
	s.accessChecker, s.accessLoaded, s.accessUnavailable = ac, true, false
	return nil
}

func (s *Service) loadAccessRightsInto(ctx context.Context, ac *AccessChecker) error {
	query := `
		SELECT 
			ima.id,
			im.model,
			COALESCE(rg.name, '') as group_name,
			ima.perm_read,
			ima.perm_write,
			ima.perm_create,
			ima.perm_unlink,
			ima.active
		FROM ir_model_access ima
		JOIN ir_model im ON ima.model_id = im.id
		LEFT JOIN res_groups rg ON ima.group_id = rg.id
		WHERE ima.active = true
	`

	rows, err := s.dbPool.Query(ctx, query)
	if err != nil {
		return fmt.Errorf("failed to load access rights: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var right AccessRight
		var modelName string
		var groupName string

		err := rows.Scan(
			&right.ID,
			&modelName,
			&groupName,
			&right.Read,
			&right.Write,
			&right.Create,
			&right.Unlink,
			&right.Active,
		)
		if err != nil {
			return fmt.Errorf("failed to scan access right row: %w", err)
		}

		right.Model = modelName
		right.Group = groupName
		ac.AddRight(&right)
	}

	return rows.Err()
}

// LoadFieldAccessRights loads field-level access rights from database, into a
// new checker that replaces the current one only if the whole load succeeds.
func (s *Service) LoadFieldAccessRights(ctx context.Context) error {
	fac := NewFieldAccessChecker() // configured default, as in NewService and Reload
	err := s.loadFieldAccessRightsInto(ctx, fac)
	s.checkersMu.Lock()
	defer s.checkersMu.Unlock()
	if err != nil {
		s.fieldAccessUnavailable = !s.fieldAccessLoaded
		return err
	}
	s.fieldAccessChecker, s.fieldAccessLoaded, s.fieldAccessUnavailable = fac, true, false
	return nil
}

func (s *Service) loadFieldAccessRightsInto(ctx context.Context, fac *FieldAccessChecker) error {
	query := `
		SELECT 
			imfa.id,
			im.model,
			imfa.field_name,
			COALESCE(rg.name, '') as group_name,
			imfa.perm_read,
			imfa.perm_write,
			imfa.perm_create,
			imfa.active
		FROM ir_model_fields_access imfa
		JOIN ir_model im ON imfa.model_id = im.id
		LEFT JOIN res_groups rg ON imfa.group_id = rg.id
		WHERE imfa.active = true
	`

	rows, err := s.dbPool.Query(ctx, query)
	if err != nil {
		return fmt.Errorf("failed to load field access rights: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var right FieldAccessRight
		var modelName string
		var fieldName string
		var groupName string

		err := rows.Scan(
			&right.ID,
			&modelName,
			&fieldName,
			&groupName,
			&right.Read,
			&right.Write,
			&right.Create,
			&right.Active,
		)
		if err != nil {
			// Field access restricts, so a dropped row would lift a restriction.
			return fmt.Errorf("failed to scan field access right row: %w", err)
		}

		right.Model = modelName
		right.FieldName = fieldName
		right.Group = groupName
		fac.AddRight(&right)
	}

	return rows.Err()
}

// ruleFieldPath is the shape of a field reference in a record rule leaf: a
// column name, or a dotted path through many2one fields.
var ruleFieldPath = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(\.[A-Za-z_][A-Za-z0-9_]*)*$`)

// ruleOperators are the leaf operators the domain compiler understands.
var ruleOperators = map[string]bool{
	string(dom.OpEqual): true, string(dom.OpUnsetEqual): true, string(dom.OpNotEqual): true,
	string(dom.OpGreater): true, string(dom.OpLess): true,
	string(dom.OpGreaterEqual): true, string(dom.OpLessEqual): true,
	string(dom.OpLike): true, string(dom.OpILike): true,
	string(dom.OpNotLike): true, string(dom.OpNotILike): true,
	string(dom.OpEqualLike): true, string(dom.OpEqualILike): true,
	string(dom.OpIn): true, string(dom.OpNotIn): true,
	string(dom.OpChildOf): true, string(dom.OpParentOf): true,
}

// DenyAllDomain is the domain a record rule is given when its own domain
// cannot be read: `id IN ()`, which compiles to FALSE and matches no row.
func DenyAllDomain() dom.Domain {
	return dom.Domain{[]interface{}{"id", "in", []interface{}{}}}
}

// ParseRuleDomain parses and validates an ir.rule domain_force. It is the one
// definition of "a valid rule domain", shared by LoadRecordRules (which denies
// on error) and the ORM's ir.rule create/write guard (which refuses on error),
// so the two cannot drift apart.
//
// It is deliberately stricter than domain.ParseString: a rule domain must be
// a JSON list (what the Record Rules page and every module migration write).
// ParseString's Python-tuple fallback is lossy -- `[["owner", "=", "a"]`, a
// typo, comes back as a leaf whose field is `["owner"` -- and the domain
// compiler quietly drops a missing operand, so `["|", leaf]` would compile.
// Here every leaf must be [field, operator, value] with a plain field path and
// a known operator, and "&" / "|" / "!" must have all their operands.
//
// The empty string and "[]" mean "no restriction", as before.
func ParseRuleDomain(domainStr string) (dom.Domain, error) {
	if domainStr == "" {
		return dom.Domain{}, nil
	}
	var tokens []interface{}
	if err := json.Unmarshal([]byte(domainStr), &tokens); err != nil {
		return nil, fmt.Errorf("record rule domain is not a JSON list: %w", err)
	}
	if tokens == nil {
		return nil, fmt.Errorf("record rule domain is not a JSON list")
	}
	if err := validateRuleTokens(tokens); err != nil {
		return nil, fmt.Errorf("invalid record rule domain: %w", err)
	}
	return dom.Domain(tokens), nil
}

// validateRuleTokens checks a flat sequence of prefix expressions (implicitly
// ANDed), the shape the domain compiler reads.
func validateRuleTokens(tokens []interface{}) error {
	for i := 0; i < len(tokens); {
		next, err := validateRuleExpression(tokens, i)
		if err != nil {
			return err
		}
		i = next
	}
	return nil
}

// validateRuleExpression checks the expression starting at tokens[i] and
// returns the index just past it.
func validateRuleExpression(tokens []interface{}, i int) (int, error) {
	if i >= len(tokens) {
		return 0, fmt.Errorf("operator is missing an operand")
	}
	switch t := tokens[i].(type) {
	case string:
		operands := 0
		switch t {
		case "!":
			operands = 1
		case "&", "|":
			operands = 2
		default:
			return 0, fmt.Errorf("unexpected token %q at position %d", t, i)
		}
		next := i + 1
		for n := 0; n < operands; n++ {
			after, err := validateRuleExpression(tokens, next)
			if err != nil {
				return 0, fmt.Errorf("%q at position %d: %w", t, i, err)
			}
			next = after
		}
		return next, nil
	case []interface{}:
		if len(t) == 0 {
			return 0, fmt.Errorf("empty list at position %d", i)
		}
		// A nested list whose first element is an operator or a list is a
		// sub-domain, compiled as one operand.
		if _, isList := t[0].([]interface{}); isList {
			return i + 1, validateRuleTokens(t)
		}
		if op, isStr := t[0].(string); isStr && (op == "&" || op == "|" || op == "!") {
			return i + 1, validateRuleTokens(t)
		}
		if len(t) != 3 {
			return 0, fmt.Errorf("condition at position %d has %d elements, want [field, operator, value]", i, len(t))
		}
		field, ok := t[0].(string)
		if !ok || !ruleFieldPath.MatchString(field) {
			return 0, fmt.Errorf("condition at position %d has an invalid field %v", i, t[0])
		}
		operator, ok := t[1].(string)
		if !ok || !ruleOperators[operator] {
			return 0, fmt.Errorf("condition at position %d has an unknown operator %v", i, t[1])
		}
		// "in" / "not in" need a list. A scalar ("not in", "b") compiles to an
		// always-true condition, so a one-character typo would let the rule's
		// groups see every row: refuse it like any other unparseable rule.
		if operator == "in" || operator == "not in" {
			if _, isList := t[2].([]interface{}); !isList {
				return 0, fmt.Errorf("condition at position %d: operator %q needs a list value, got %T", i, operator, t[2])
			}
		}
		return i + 1, nil
	default:
		return 0, fmt.Errorf("unexpected %T at position %d", t, i)
	}
}

// LoadRecordRules loads record rules from database, into a new rule set that
// replaces the current one only if the whole load succeeds.
func (s *Service) LoadRecordRules(ctx context.Context) error {
	rc := NewRuleChecker()
	err := s.loadRecordRulesInto(ctx, rc)
	s.checkersMu.Lock()
	defer s.checkersMu.Unlock()
	if err != nil {
		s.rulesUnavailable = !s.rulesLoaded
		return err
	}
	s.ruleChecker, s.rulesLoaded, s.rulesUnavailable = rc, true, false
	return nil
}

func (s *Service) loadRecordRulesInto(ctx context.Context, rc *RuleChecker) error {
	query := `
		SELECT
			id,
			name,
			model_id,
			domain_force,
			groups::text,
			active,
			global
		FROM ir_rule
		WHERE active = true
	`

	rows, err := s.dbPool.Query(ctx, query)
	if err != nil {
		return fmt.Errorf("failed to load record rules: %w", err)
	}
	defer rows.Close()

	// Collect all rules and IDs for batch queries
	type ruleData struct {
		rule      RecordRule
		modelID   int64
		domainStr sql.NullString
		groupsIDs sql.NullString
		groupIDs  []int64 // Parsed group IDs
	}

	var rulesData []ruleData
	var modelIDs []int64
	var ruleIDs []int64                 // Collect rule IDs for rule_group_rel lookup
	allGroupIDs := make(map[int64]bool) // Use map to deduplicate

	for rows.Next() {
		var rd ruleData
		var domainStr sql.NullString
		var groupsIDsStr sql.NullString

		err := rows.Scan(
			&rd.rule.ID,
			&rd.rule.Name,
			&rd.modelID,
			&domainStr,
			&groupsIDsStr,
			&rd.rule.Active,
			&rd.rule.Global,
		)
		if err != nil {
			// A row that cannot be read is a rule that would be dropped, which
			// lifts its restriction: fail the load instead.
			return fmt.Errorf("failed to scan record rule row: %w", err)
		}

		rd.domainStr = domainStr
		rd.groupsIDs = groupsIDsStr
		modelIDs = append(modelIDs, rd.modelID)
		ruleIDs = append(ruleIDs, rd.rule.ID)

		// Parse group IDs from the PostgreSQL array column (ir_rule.groups)
		if groupsIDsStr.Valid && groupsIDsStr.String != "" {
			idsStr := groupsIDsStr.String
			if len(idsStr) > 2 && idsStr[0] == '{' && idsStr[len(idsStr)-1] == '}' {
				idsStr = idsStr[1 : len(idsStr)-1]
				if idsStr != "" {
					parts := strings.Split(idsStr, ",")
					for _, part := range parts {
						part = strings.TrimSpace(part)
						if part != "" {
							var gid int64
							if _, err := fmt.Sscanf(part, "%d", &gid); err == nil {
								rd.groupIDs = append(rd.groupIDs, gid)
								allGroupIDs[gid] = true
							}
						}
					}
				}
			}
		}

		rulesData = append(rulesData, rd)
	}

	if err := rows.Err(); err != nil {
		return err
	}

	// Also fetch group IDs from rule_group_rel table
	ruleGroupMap := make(map[int64][]int64) // ruleID -> groupIDs
	if len(ruleIDs) > 0 {
		relQuery := `
			SELECT rule_id, group_id
			FROM rule_group_rel
			WHERE rule_id = ANY($1)
		`
		relRows, err := s.dbPool.Query(ctx, relQuery, ruleIDs)
		if err != nil {
			return fmt.Errorf("failed to load record rule groups: %w", err)
		}
		defer relRows.Close()
		for relRows.Next() {
			var ruleID, groupID int64
			if err := relRows.Scan(&ruleID, &groupID); err != nil {
				return fmt.Errorf("failed to scan record rule group: %w", err)
			}
			ruleGroupMap[ruleID] = append(ruleGroupMap[ruleID], groupID)
			allGroupIDs[groupID] = true
		}
		if err := relRows.Err(); err != nil {
			return fmt.Errorf("failed to load record rule groups: %w", err)
		}
	}

	// Merge rule_group_rel groups into rulesData
	for i := range rulesData {
		if relGroups, ok := ruleGroupMap[rulesData[i].rule.ID]; ok {
			// Add groups from rule_group_rel if not already present
			existingGroups := make(map[int64]bool)
			for _, gid := range rulesData[i].groupIDs {
				existingGroups[gid] = true
			}
			for _, gid := range relGroups {
				if !existingGroups[gid] {
					rulesData[i].groupIDs = append(rulesData[i].groupIDs, gid)
				}
			}
		}
	}

	// Batch fetch model names
	modelMap := make(map[int64]string)
	if len(modelIDs) > 0 {
		// Use DISTINCT to avoid duplicates
		modelQuery := `
			SELECT DISTINCT id, model
			FROM ir_model
			WHERE id = ANY($1)
		`
		modelRows, err := s.dbPool.Query(ctx, modelQuery, modelIDs)
		if err != nil {
			return fmt.Errorf("failed to load record rule models: %w", err)
		}
		defer modelRows.Close()
		for modelRows.Next() {
			var id int64
			var modelName string
			if err := modelRows.Scan(&id, &modelName); err != nil {
				return fmt.Errorf("failed to scan record rule model: %w", err)
			}
			modelMap[id] = modelName
		}
		if err := modelRows.Err(); err != nil {
			return fmt.Errorf("failed to load record rule models: %w", err)
		}
	}

	// Batch fetch group names
	groupMap := make(map[int64]string)
	if len(allGroupIDs) > 0 {
		groupIDsList := make([]int64, 0, len(allGroupIDs))
		for gid := range allGroupIDs {
			groupIDsList = append(groupIDsList, gid)
		}

		groupQuery := `
			SELECT id, name
			FROM res_groups
			WHERE id = ANY($1)
		`
		groupRows, err := s.dbPool.Query(ctx, groupQuery, groupIDsList)
		if err != nil {
			return fmt.Errorf("failed to load record rule group names: %w", err)
		}
		defer groupRows.Close()
		for groupRows.Next() {
			var id int64
			var groupName string
			if err := groupRows.Scan(&id, &groupName); err != nil {
				return fmt.Errorf("failed to scan record rule group name: %w", err)
			}
			groupMap[id] = groupName
		}
		if err := groupRows.Err(); err != nil {
			return fmt.Errorf("failed to load record rule group names: %w", err)
		}
	}

	// Process rules with batch-fetched data
	for _, rd := range rulesData {
		// Set model name from batch map
		if modelName, ok := modelMap[rd.modelID]; ok {
			rd.rule.Model = modelName
		} else {
			// No ir_model row means no model name to attach the rule to, so
			// there is nothing it could restrict; say so rather than hide it.
			log.Error().Int64("rule_id", rd.rule.ID).Int64("model_id", rd.modelID).
				Msg("Record rule references an unknown model; it cannot apply to anything")
			continue
		}

		// Parse domain. A rule godo cannot read fails CLOSED: it is kept with
		// a domain that matches no row, so the groups it names (everyone but
		// the superuser, for a global rule) see nothing on the model until the
		// rule is fixed. Skipping it -- the old behaviour -- silently lifted
		// the restriction it was written to impose.
		domainStr := ""
		if rd.domainStr.Valid {
			domainStr = rd.domainStr.String
		}
		parsedDomain, err := ParseRuleDomain(domainStr)
		if err != nil {
			log.Error().Err(err).
				Int64("rule_id", rd.rule.ID).
				Str("rule_name", rd.rule.Name).
				Str("model", rd.rule.Model).
				Bool("global", rd.rule.Global).
				Msg("Record rule domain is invalid; denying every row of the model to the rule's groups until it is fixed")
			parsedDomain = DenyAllDomain()
		}
		rd.rule.Domain = parsedDomain

		// Set group names from batch map
		groupNames := make([]string, 0, len(rd.groupIDs))
		for _, gid := range rd.groupIDs {
			if groupName, ok := groupMap[gid]; ok {
				groupNames = append(groupNames, groupName)
			}
		}
		rd.rule.Groups = groupNames

		rc.AddRule(&rd.rule)
	}

	return nil
}

// GetUserGroups retrieves user groups from database, cached per
// (user, security_version).
func (s *Service) GetUserGroups(ctx context.Context, userID int64) ([]string, error) {
	version, err := s.securityVersionFor(ctx, userID)
	if err != nil {
		return nil, err
	}
	s.groupCacheMu.RLock()
	if entry, ok := s.groupCache[userID]; ok && entry.version == version {
		s.groupCacheMu.RUnlock()
		return entry.groups, nil
	}
	s.groupCacheMu.RUnlock()

	// Cache miss - query database
	query := `
		SELECT rg.name
		FROM res_groups rg
		JOIN res_groups_users_rel rgu ON rg.id = rgu.gid
		WHERE rgu.uid = $1
		ORDER BY rg.name
	`

	rows, err := s.dbPool.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get user groups: %w", err)
	}
	defer rows.Close()

	var groups []string
	for rows.Next() {
		var groupName string
		if err := rows.Scan(&groupName); err != nil {
			continue
		}
		groups = append(groups, groupName)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Store in cache
	s.groupCacheMu.Lock()
	s.groupCache[userID] = groupCacheEntry{version: version, groups: groups}
	s.groupCacheMu.Unlock()

	return groups, nil
}

// InvalidateUserGroupsCache invalidates the groups cache for a user
func (s *Service) InvalidateUserGroupsCache(userID int64) {
	s.groupCacheMu.Lock()
	delete(s.groupCache, userID)
	s.groupCacheMu.Unlock()
}

// ClearGroupsCache clears all cached user groups
func (s *Service) ClearGroupsCache() {
	s.groupCacheMu.Lock()
	s.groupCache = make(map[int64]groupCacheEntry)
	s.groupCacheMu.Unlock()
}

// CheckAccess checks if a user has permission on a model
func (s *Service) CheckAccess(ctx context.Context, model string, permission Permission, userID int64) (bool, error) {
	// Superuser bypass (from context)
	if IsSuperuser(ctx) {
		return true, nil
	}

	// Invalid user ID - deny access
	if userID <= 0 {
		log.Warn().
			Int64("user_id", userID).
			Str("model", model).
			Str("permission", string(permission)).
			Msg("Access denied: invalid user ID")
		return false, nil
	}

	// Check if user is superuser in database
	isSuperuser, err := s.IsUserSuperuser(ctx, userID)
	if err != nil {
		// Log but continue - don't fail access check just because superuser check failed
		log.Warn().Err(err).Int64("user_id", userID).Msg("Failed to check superuser status")
	} else if isSuperuser {
		return true, nil
	}

	groups, err := s.GetUserGroups(ctx, userID)
	if err != nil {
		return false, err
	}

	s.checkersMu.RLock()
	ac, unavailable := s.accessChecker, s.accessUnavailable
	s.checkersMu.RUnlock()
	if unavailable {
		log.Error().Str("model", model).Int64("user_id", userID).Msg("Access denied: access rights failed to load")
		return false, nil
	}

	allowed, err := ac.Check(ctx, model, permission, userID, groups)
	if err != nil {
		return false, err
	}

	// Log access denial
	if !allowed {
		log.Warn().
			Int64("user_id", userID).
			Str("model", model).
			Str("permission", string(permission)).
			Strs("groups", groups).
			Msg("Access denied: insufficient model permissions")
	}

	return allowed, nil
}

// ApplyRecordRules applies record rules to a domain
func (s *Service) ApplyRecordRules(ctx context.Context, model string, baseDomain dom.Domain, userID int64) (dom.Domain, error) {
	// Superuser bypass (from context)
	if IsSuperuser(ctx) {
		return baseDomain, nil
	}

	s.checkersMu.RLock()
	rc, unavailable := s.ruleChecker, s.rulesUnavailable
	s.checkersMu.RUnlock()
	if unavailable {
		log.Error().Str("model", model).Int64("user_id", userID).Msg("Record rules failed to load; refusing the search")
		return baseDomain, errSecurityUnavailable
	}

	// Invalid user ID - return base domain (no filtering)
	if userID <= 0 {
		return baseDomain, nil
	}

	groups, err := s.GetUserGroups(ctx, userID)
	if err != nil {
		return baseDomain, err
	}

	return rc.ApplyRules(ctx, model, baseDomain, userID, groups)
}

// HasApplicableRecordRules reports whether the caller's groups grant any record
// rule for the model, so a caller can skip the by-id rule check without a
// query. It tests the rules LoadRecordRules stored in memory: a model with no
// ir.rule at all returns false before the caller's groups are resolved, and an
// unknown or superuser caller returns false like ApplyRecordRules. A failed
// group lookup errs on the side of checking (returns true), so it can never
// silently skip a rule.
func (s *Service) HasApplicableRecordRules(ctx context.Context, model string, userID int64) bool {
	if s == nil || IsSuperuser(ctx) || userID <= 0 {
		return false
	}
	s.checkersMu.RLock()
	rc, unavailable := s.ruleChecker, s.rulesUnavailable
	s.checkersMu.RUnlock()
	if unavailable {
		// Force the check; ApplyRecordRules then refuses it.
		return true
	}
	if !rc.HasRules(model) {
		return false
	}
	groups, err := s.GetUserGroups(ctx, userID)
	if err != nil {
		return true
	}
	return rc.HasApplicableRules(model, groups)
}

// CheckFieldAccess checks if a user has permission on a specific field
func (s *Service) CheckFieldAccess(ctx context.Context, model string, fieldName string, permission Permission, userID int64) (bool, error) {
	// Superuser bypass (from context)
	if IsSuperuser(ctx) {
		return true, nil
	}

	// Invalid user ID - deny access
	if userID <= 0 {
		log.Warn().
			Int64("user_id", userID).
			Str("model", model).
			Str("field", fieldName).
			Str("permission", string(permission)).
			Msg("Field access denied: invalid user ID")
		return false, nil
	}

	groups, err := s.GetUserGroups(ctx, userID)
	if err != nil {
		return false, err
	}

	s.checkersMu.RLock()
	fac, unavailable := s.fieldAccessChecker, s.fieldAccessUnavailable
	s.checkersMu.RUnlock()
	if unavailable {
		log.Error().Str("model", model).Str("field", fieldName).Msg("Field access denied: field access rights failed to load")
		return false, nil
	}

	allowed, err := fac.Check(ctx, model, fieldName, permission, userID, groups)
	if err != nil {
		return false, err
	}

	// Log field access denial
	if !allowed {
		log.Warn().
			Int64("user_id", userID).
			Str("model", model).
			Str("field", fieldName).
			Str("permission", string(permission)).
			Strs("groups", groups).
			Msg("Field access denied: insufficient field permissions")
	}

	return allowed, nil
}

// GetAccessibleFields returns a list of fields that the user can access with the given permission
func (s *Service) GetAccessibleFields(ctx context.Context, model string, permission Permission, userID int64, allFields []string) ([]string, error) {
	// Superuser bypass (from context)
	if IsSuperuser(ctx) {
		return allFields, nil
	}

	// Invalid user ID - return empty list
	if userID <= 0 {
		return []string{}, nil
	}

	groups, err := s.GetUserGroups(ctx, userID)
	if err != nil {
		return nil, err
	}

	s.checkersMu.RLock()
	fac, unavailable := s.fieldAccessChecker, s.fieldAccessUnavailable
	s.checkersMu.RUnlock()
	if unavailable {
		log.Error().Str("model", model).Msg("Field access denied: field access rights failed to load")
		return []string{}, nil
	}

	return fac.GetAccessibleFields(ctx, model, permission, userID, groups, allFields)
}

// Reload reloads all security data from database.
//
// All three sets are read into new checkers first and swapped in together
// only if every load succeeded. A failed reload -- Reload runs after every
// ACL or rule edit, so a transient DB error is enough -- leaves the previous
// sets in force and returns the error. Swapping in empty checkers first, as
// this used to, made a failed reload enforce no record rules at all. If a set
// has never loaded, a failure marks it unavailable and its checks deny.
func (s *Service) Reload(ctx context.Context) error {
	// Group membership may have changed with the edit that triggered this.
	s.ClearGroupsCache()

	ac := NewAccessChecker()
	fac := NewFieldAccessChecker() // configured default, as in NewService
	rc := NewRuleChecker()
	err := s.loadAccessRightsInto(ctx, ac)
	if err == nil {
		err = s.loadFieldAccessRightsInto(ctx, fac)
	}
	if err == nil {
		err = s.loadRecordRulesInto(ctx, rc)
	}

	s.checkersMu.Lock()
	defer s.checkersMu.Unlock()
	if err != nil {
		s.accessUnavailable = !s.accessLoaded
		s.fieldAccessUnavailable = !s.fieldAccessLoaded
		s.rulesUnavailable = !s.rulesLoaded
		log.Error().Err(err).Msg("Security reload failed; the previously loaded rules stay in force")
		return err
	}
	s.accessChecker, s.fieldAccessChecker, s.ruleChecker = ac, fac, rc
	s.accessLoaded, s.fieldAccessLoaded, s.rulesLoaded = true, true, true
	s.accessUnavailable, s.fieldAccessUnavailable, s.rulesUnavailable = false, false, false
	return nil
}

// IsUserSuperuser checks if a user is a superuser by querying the database
func (s *Service) IsUserSuperuser(ctx context.Context, userID int64) (bool, error) {
	if userID <= 0 {
		return false, nil
	}

	var isSuperuser bool
	err := s.dbPool.QueryRow(ctx, `
		SELECT COALESCE(is_superuser, false)
		FROM res_users
		WHERE id = $1 AND active = true
	`, userID).Scan(&isSuperuser)

	if err != nil {
		return false, fmt.Errorf("failed to check superuser status: %w", err)
	}

	return isSuperuser, nil
}

// GetUserInfo returns cached user info (company, lang, tz, superuser) in a single query.
// This consolidates 3 separate DB queries into 1 for better performance.
func (s *Service) GetUserInfo(ctx context.Context, userID int64) (*UserInfo, error) {
	if userID <= 0 {
		return &UserInfo{Lang: "en_US", Tz: "UTC"}, nil
	}

	version, err := s.securityVersionFor(ctx, userID)
	if err != nil {
		return nil, err
	}
	s.userInfoCacheMu.RLock()
	if entry, ok := s.userInfoCache[userID]; ok && entry.version == version {
		s.userInfoCacheMu.RUnlock()
		return entry.info, nil
	}
	s.userInfoCacheMu.RUnlock()

	// Cache miss - query database (single query for all user info)
	var info UserInfo
	var companyID sql.NullInt64
	var lang sql.NullString
	var tz sql.NullString
	var isSuperuser sql.NullBool

	err = s.dbPool.QueryRow(ctx, `
		SELECT company_id, lang, tz, COALESCE(is_superuser, false)
		FROM res_users
		WHERE id = $1 AND active = true
	`, userID).Scan(&companyID, &lang, &tz, &isSuperuser)

	if err != nil {
		if err == sql.ErrNoRows {
			return &UserInfo{Lang: "en_US", Tz: "UTC"}, nil
		}
		return nil, fmt.Errorf("failed to get user info: %w", err)
	}

	if companyID.Valid {
		info.OrganisationID = companyID.Int64
	}
	if lang.Valid && lang.String != "" {
		info.Lang = lang.String
	} else {
		info.Lang = "en_US"
	}
	if tz.Valid && tz.String != "" {
		info.Tz = tz.String
	} else {
		info.Tz = "UTC"
	}
	if isSuperuser.Valid {
		info.IsSuperuser = isSuperuser.Bool
	}

	// Store in cache
	s.userInfoCacheMu.Lock()
	s.userInfoCache[userID] = userInfoCacheEntry{version: version, info: &info}
	s.userInfoCacheMu.Unlock()

	return &info, nil
}

// CanAccessCompany reports whether a user may operate in a company context.
// Superusers bypass the membership relation; regular users must have an
// explicit membership (the migration seeds each user's default company).
func (s *Service) CanAccessOrganisation(ctx context.Context, userID, companyID int64) (bool, error) {
	if userID <= 0 || companyID <= 0 {
		return false, nil
	}
	info, err := s.GetUserInfo(ctx, userID)
	if err != nil {
		return false, err
	}
	if info.IsSuperuser {
		return true, nil
	}
	var allowed bool
	err = s.dbPool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM res_users_company_rel
			WHERE user_id = $1 AND company_id = $2
		)
	`, userID, companyID).Scan(&allowed)
	if err != nil {
		return false, fmt.Errorf("failed to check company membership: %w", err)
	}
	return allowed, nil
}

// ListUserCompanies returns the companies explicitly allowed for a user.
func (s *Service) ListUserOrganisations(ctx context.Context, userID int64) ([]int64, error) {
	rows, err := s.dbPool.Query(ctx, `SELECT company_id FROM res_users_company_rel WHERE user_id = $1 ORDER BY company_id`, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to list company memberships: %w", err)
	}
	defer rows.Close()
	companies := make([]int64, 0)
	for rows.Next() {
		var companyID int64
		if err := rows.Scan(&companyID); err != nil {
			return nil, fmt.Errorf("failed to scan company membership: %w", err)
		}
		companies = append(companies, companyID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to iterate company memberships: %w", err)
	}
	return companies, nil
}

// SetUserCompanies atomically replaces a user's allowed-company set. The
// default company is kept inside the set; if it is absent, the first supplied
// company becomes the user's default. An empty set is rejected.
func (s *Service) SetUserOrganisations(ctx context.Context, userID int64, companyIDs []int64) error {
	if userID <= 0 || len(companyIDs) == 0 {
		return fmt.Errorf("user and at least one company are required")
	}
	tx, err := s.dbPool.BeginTx(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, companyID := range companyIDs {
		var exists bool
		if err := tx.QueryRow("SELECT EXISTS (SELECT 1 FROM res_company WHERE id = $1 AND active = TRUE)", companyID).Scan(&exists); err != nil {
			return fmt.Errorf("failed to validate company %d: %w", companyID, err)
		}
		if !exists {
			return fmt.Errorf("company %d does not exist or is inactive", companyID)
		}
	}
	// The state before the change, to tell a real change from a save that
	// sends the same set back.
	beforeSet, beforeDefault, err := userOrganisationState(tx, userID)
	if err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM res_users_company_rel WHERE user_id = $1", userID); err != nil {
		return fmt.Errorf("failed to clear company memberships: %w", err)
	}
	for _, companyID := range companyIDs {
		if _, err := tx.Exec("INSERT INTO res_users_company_rel (user_id, company_id) VALUES ($1, $2) ON CONFLICT DO NOTHING", userID, companyID); err != nil {
			return fmt.Errorf("failed to add company membership: %w", err)
		}
	}
	if _, err := tx.Exec("UPDATE res_users SET company_id = $1 WHERE id = $2", companyIDs[0], userID); err != nil {
		return fmt.Errorf("failed to update default company: %w", err)
	}
	// The company set is part of the user's rights: if it changed, revoke
	// tokens and cached entries in the same transaction.
	afterSet, afterDefault, err := userOrganisationState(tx, userID)
	if err != nil {
		return err
	}
	changed := beforeDefault != afterDefault || len(beforeSet) != len(afterSet)
	for id := range beforeSet {
		if !afterSet[id] {
			changed = true
		}
	}
	if changed {
		if _, err := tx.Exec(bumpSecurityVersionSQL, []int64{userID}); err != nil {
			return fmt.Errorf("failed to bump security version: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.userInfoCacheMu.Lock()
	delete(s.userInfoCache, userID)
	s.userInfoCacheMu.Unlock()
	return nil
}

// userOrganisationState reads a user's company memberships and default
// company inside tx.
func userOrganisationState(tx *db.Transaction, userID int64) (map[int64]bool, int64, error) {
	var defaultCompany sql.NullInt64
	if err := tx.QueryRow("SELECT company_id FROM res_users WHERE id = $1", userID).Scan(&defaultCompany); err != nil {
		return nil, 0, fmt.Errorf("failed to read default company: %w", err)
	}
	rows, err := tx.Query("SELECT company_id FROM res_users_company_rel WHERE user_id = $1", userID)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to read company memberships: %w", err)
	}
	defer rows.Close()
	set := map[int64]bool{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, 0, fmt.Errorf("failed to read company memberships: %w", err)
		}
		set[id] = true
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("failed to read company memberships: %w", err)
	}
	return set, defaultCompany.Int64, nil
}

// InvalidateUserInfoCache removes a user from the info cache (call after user update)
func (s *Service) InvalidateUserInfoCache(userID int64) {
	s.userInfoCacheMu.Lock()
	delete(s.userInfoCache, userID)
	s.userInfoCacheMu.Unlock()
}

// GetAuditLogger returns the audit logger (if available)
// This is a placeholder - audit logger should be passed via context or service
func (s *Service) GetAuditLogger() *AuditLogger {
	// For now, return nil - audit logger should be initialized separately
	return nil
}

// bumpSecurityVersionSQL increments the revocation counter of the users in $1.
const bumpSecurityVersionSQL = `UPDATE res_users SET security_version = security_version + 1 WHERE id = ANY($1)`

// ErrUserNotFound is returned by LookupUserSecurityState for an id with no
// res_users row (a deleted user, or a token for another database).
var ErrUserNotFound = errors.New("user not found")

// UserSecurityState is the per-request revocation state of a user.
type UserSecurityState struct {
	Active  bool
	Version int64
}

// TokenSecurityVersionKey is the gin context key under which the auth
// middlewares store the "sv" claim of the request's bearer token.
const TokenSecurityVersionKey = "token_security_version"

// ErrSessionRevoked is returned by VerifySession when the user no longer
// exists, is archived, or the token predates the user's last revocation.
var ErrSessionRevoked = errors.New("session is no longer valid")

// LookupUserSecurityState reads (active, security_version) for one user: the
// single primary-key query the request middleware makes per authenticated
// request. It is never cached; that is the point of it.
func (s *Service) LookupUserSecurityState(ctx context.Context, userID int64) (UserSecurityState, error) {
	return LookupUserSecurityState(ctx, s.dbPool, userID)
}

// LookupUserSecurityState is the pool-level form, for code without a Service
// (the bus stream).
func LookupUserSecurityState(ctx context.Context, pool *db.Pool, userID int64) (UserSecurityState, error) {
	var st UserSecurityState
	var active sql.NullBool
	err := pool.QueryRow(ctx, `SELECT active, security_version FROM res_users WHERE id = $1`, userID).Scan(&active, &st.Version)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
			return st, ErrUserNotFound
		}
		return st, fmt.Errorf("failed to read user security state: %w", err)
	}
	st.Active = active.Valid && active.Bool
	return st, nil
}

// VerifySession is the revocation check, one primary-key query. It returns
// ErrSessionRevoked when the user is missing or archived, or when fromToken
// and tokenVersion (the token's sv claim) is lower than the current
// security_version; any other error is a failed lookup, which callers must
// also refuse on.
func VerifySession(ctx context.Context, pool *db.Pool, userID int64, fromToken bool, tokenVersion int64) (UserSecurityState, error) {
	st, err := LookupUserSecurityState(ctx, pool, userID)
	if errors.Is(err, ErrUserNotFound) {
		return st, ErrSessionRevoked
	}
	if err != nil {
		return st, err
	}
	if !st.Active || (fromToken && tokenVersion < st.Version) {
		return st, ErrSessionRevoked
	}
	return st, nil
}

// VerifySession is the Service form of the package function.
func (s *Service) VerifySession(ctx context.Context, userID int64, fromToken bool, tokenVersion int64) (UserSecurityState, error) {
	return VerifySession(ctx, s.dbPool, userID, fromToken, tokenVersion)
}

// BumpSecurityVersion increments the security_version of userIDs on q, which
// should be the caller's transaction so the bump commits or rolls back with
// the change that caused it. Every token issued before the bump is then
// rejected, and every process's cached groups and user info for those users
// stop matching.
func BumpSecurityVersion(ctx context.Context, q *db.Pool, userIDs []int64) error {
	if len(userIDs) == 0 {
		return nil
	}
	if _, err := q.Exec(ctx, bumpSecurityVersionSQL, userIDs); err != nil {
		return fmt.Errorf("failed to bump security version: %w", err)
	}
	return nil
}

// RevokeUserSessions bumps the user's security_version, invalidating every
// token issued to that user so far. Logout uses it.
func (s *Service) RevokeUserSessions(ctx context.Context, userID int64) error {
	if userID <= 0 {
		return nil
	}
	return BumpSecurityVersion(ctx, s.dbPool, []int64{userID})
}

type securityVersionKey struct{}

type securityVersionValue struct {
	userID  int64
	version int64
}

// WithSecurityVersion records the security_version the request middleware
// read for userID, so the group and user-info caches can be checked against
// it without another query.
func WithSecurityVersion(ctx context.Context, userID, version int64) context.Context {
	return context.WithValue(ctx, securityVersionKey{}, securityVersionValue{userID: userID, version: version})
}

// securityVersionFor returns the version to key userID's cache entries by:
// the one the request middleware read for this user, or, for any other caller
// (another user's id, background work, tests), a fresh primary-key read. A
// user with no row has no groups to cache; it gets version 0.
func (s *Service) securityVersionFor(ctx context.Context, userID int64) (int64, error) {
	if v, ok := ctx.Value(securityVersionKey{}).(securityVersionValue); ok && v.userID == userID {
		return v.version, nil
	}
	if userID <= 0 {
		return 0, nil
	}
	st, err := s.LookupUserSecurityState(ctx, userID)
	if errors.Is(err, ErrUserNotFound) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return st.Version, nil
}
