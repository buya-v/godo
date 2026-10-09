package security

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"sync"

	"github.com/buya-v/godo/internal/config"
	"github.com/buya-v/godo/internal/db"
	dom "github.com/buya-v/godo/internal/orm/domain"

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
	groupCache         map[int64][]string  // Cache user groups: userID -> groups
	groupCacheMu       sync.RWMutex        // Mutex for group cache
	userInfoCache      map[int64]*UserInfo // Cache user info: userID -> UserInfo
	userInfoCacheMu    sync.RWMutex        // Mutex for user info cache
}

// NewService creates a new security service
func NewService(dbPool *db.Pool) *Service {
	fac := NewFieldAccessChecker()
	if cfg := config.GetOrNil(); cfg != nil {
		// DefaultAllow is true in development mode, false in production (hardening)
		fac.DefaultAllow = cfg.Security.Development
	}

	return &Service{
		dbPool:             dbPool,
		accessChecker:      NewAccessChecker(),
		fieldAccessChecker: fac,
		ruleChecker:        NewRuleChecker(),
		groupCache:         make(map[int64][]string),
		userInfoCache:      make(map[int64]*UserInfo),
	}
}

// LoadAccessRights loads access rights from database
func (s *Service) LoadAccessRights(ctx context.Context) error {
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
			log.Error().Err(err).Msg("Failed to scan access right row")
			continue
		}

		right.Model = modelName
		right.Group = groupName
		s.accessChecker.AddRight(&right)
	}

	return rows.Err()
}

// LoadFieldAccessRights loads field-level access rights from database
func (s *Service) LoadFieldAccessRights(ctx context.Context) error {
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
			log.Error().Err(err).Msg("Failed to scan field access right row")
			continue
		}

		right.Model = modelName
		right.FieldName = fieldName
		right.Group = groupName
		s.fieldAccessChecker.AddRight(&right)
	}

	return rows.Err()
}

// LoadRecordRules loads record rules from database
func (s *Service) LoadRecordRules(ctx context.Context) error {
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
			log.Error().Err(err).Msg("Failed to scan record rule row")
			continue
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
		if err == nil {
			defer relRows.Close()
			for relRows.Next() {
				var ruleID, groupID int64
				if err := relRows.Scan(&ruleID, &groupID); err == nil {
					ruleGroupMap[ruleID] = append(ruleGroupMap[ruleID], groupID)
					allGroupIDs[groupID] = true
				}
			}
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
		if err == nil {
			defer modelRows.Close()
			for modelRows.Next() {
				var id int64
				var modelName string
				if err := modelRows.Scan(&id, &modelName); err == nil {
					modelMap[id] = modelName
				}
			}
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
		if err == nil {
			defer groupRows.Close()
			for groupRows.Next() {
				var id int64
				var groupName string
				if err := groupRows.Scan(&id, &groupName); err == nil {
					groupMap[id] = groupName
				}
			}
		}
	}

	// Process rules with batch-fetched data
	for _, rd := range rulesData {
		// Set model name from batch map
		if modelName, ok := modelMap[rd.modelID]; ok {
			rd.rule.Model = modelName
		} else {
			continue // Skip rule if model not found
		}

		// Parse domain
		if rd.domainStr.Valid && rd.domainStr.String != "" {
			parsedDomain, err := dom.ParseString(rd.domainStr.String)
			if err != nil {
				log.Error().Err(err).Str("rule_name", rd.rule.Name).Int64("rule_id", rd.rule.ID).Msg("Failed to parse domain for rule")
				continue
			}

			if err := dom.Validate(parsedDomain); err != nil {
				log.Error().Err(err).Str("rule_name", rd.rule.Name).Int64("rule_id", rd.rule.ID).Msg("Invalid domain syntax for rule")
				continue
			}

			rd.rule.Domain = parsedDomain
		} else {
			rd.rule.Domain = dom.Domain{}
		}

		// Set group names from batch map
		groupNames := make([]string, 0, len(rd.groupIDs))
		for _, gid := range rd.groupIDs {
			if groupName, ok := groupMap[gid]; ok {
				groupNames = append(groupNames, groupName)
			}
		}
		rd.rule.Groups = groupNames

		s.ruleChecker.AddRule(&rd.rule)
	}

	return nil
}

// GetUserGroups retrieves user groups from database (with caching)
func (s *Service) GetUserGroups(ctx context.Context, userID int64) ([]string, error) {
	// Check cache first
	s.groupCacheMu.RLock()
	if groups, ok := s.groupCache[userID]; ok {
		s.groupCacheMu.RUnlock()
		return groups, nil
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
	s.groupCache[userID] = groups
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
	s.groupCache = make(map[int64][]string)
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

	allowed, err := s.accessChecker.Check(ctx, model, permission, userID, groups)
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

	// Invalid user ID - return base domain (no filtering)
	if userID <= 0 {
		return baseDomain, nil
	}

	groups, err := s.GetUserGroups(ctx, userID)
	if err != nil {
		return baseDomain, err
	}

	return s.ruleChecker.ApplyRules(ctx, model, baseDomain, userID, groups)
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
	if !s.ruleChecker.HasRules(model) {
		return false
	}
	groups, err := s.GetUserGroups(ctx, userID)
	if err != nil {
		return true
	}
	return s.ruleChecker.HasApplicableRules(model, groups)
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

	allowed, err := s.fieldAccessChecker.Check(ctx, model, fieldName, permission, userID, groups)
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

	return s.fieldAccessChecker.GetAccessibleFields(ctx, model, permission, userID, groups, allFields)
}

// Reload reloads all security data from database
func (s *Service) Reload(ctx context.Context) error {
	s.accessChecker = NewAccessChecker()
	s.fieldAccessChecker = NewFieldAccessChecker()
	if cfg := config.GetOrNil(); cfg != nil {
		s.fieldAccessChecker.DefaultAllow = cfg.Security.Development
	}
	s.ruleChecker = NewRuleChecker()

	// Clear caches on reload
	s.ClearGroupsCache()

	if err := s.LoadAccessRights(ctx); err != nil {
		return err
	}

	if err := s.LoadFieldAccessRights(ctx); err != nil {
		return err
	}

	return s.LoadRecordRules(ctx)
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

	// Check cache first
	s.userInfoCacheMu.RLock()
	if info, ok := s.userInfoCache[userID]; ok {
		s.userInfoCacheMu.RUnlock()
		return info, nil
	}
	s.userInfoCacheMu.RUnlock()

	// Cache miss - query database (single query for all user info)
	var info UserInfo
	var companyID sql.NullInt64
	var lang sql.NullString
	var tz sql.NullString
	var isSuperuser sql.NullBool

	err := s.dbPool.QueryRow(ctx, `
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
	s.userInfoCache[userID] = &info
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
	if err := tx.Commit(); err != nil {
		return err
	}
	s.userInfoCacheMu.Lock()
	delete(s.userInfoCache, userID)
	s.userInfoCacheMu.Unlock()
	return nil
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
