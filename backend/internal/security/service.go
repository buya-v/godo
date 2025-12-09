package security

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"sync"

	"github.com/odoo-core/platform/internal/db"
	dom "github.com/odoo-core/platform/internal/orm/domain"
)

// Service provides security checking functionality
type Service struct {
	dbPool        *db.Pool
	accessChecker *AccessChecker
	ruleChecker   *RuleChecker
	groupCache    map[int64][]string // Cache user groups: userID -> groups
	groupCacheMu  sync.RWMutex       // Mutex for group cache
}

// NewService creates a new security service
func NewService(dbPool *db.Pool) *Service {
	return &Service{
		dbPool:        dbPool,
		accessChecker: NewAccessChecker(),
		ruleChecker:   NewRuleChecker(),
		groupCache:    make(map[int64][]string),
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
			continue
		}
		
		right.Model = modelName
		right.Group = groupName
		s.accessChecker.AddRight(&right)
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
			domain,
			groups_ids,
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
		rule       RecordRule
		modelID    int64
		domainStr  sql.NullString
		groupsIDs  sql.NullString
		groupIDs   []int64 // Parsed group IDs
	}
	
	var rulesData []ruleData
	var modelIDs []int64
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
			continue
		}
		
		rd.domainStr = domainStr
		rd.groupsIDs = groupsIDsStr
		modelIDs = append(modelIDs, rd.modelID)
		
		// Parse group IDs from PostgreSQL array string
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
				return fmt.Errorf("failed to parse domain for rule %s (ID: %d): %w", rd.rule.Name, rd.rule.ID, err)
			}
			
			if err := dom.Validate(parsedDomain); err != nil {
				return fmt.Errorf("invalid domain syntax for rule %s (ID: %d): %w", rd.rule.Name, rd.rule.ID, err)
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
	// Invalid user ID - deny access
	if userID <= 0 {
		return false, nil
	}
	
	// Check if user is superuser (from database)
	isSuperuser, err := s.IsUserSuperuser(ctx, userID)
	if err != nil {
		// On error, deny access (fail secure)
		return false, err
	}
	if isSuperuser {
		return true, nil
	}
	
	groups, err := s.GetUserGroups(ctx, userID)
	if err != nil {
		return false, err
	}
	
	return s.accessChecker.Check(ctx, model, permission, userID, groups)
}

// ApplyRecordRules applies record rules to a domain
func (s *Service) ApplyRecordRules(ctx context.Context, model string, baseDomain dom.Domain, userID int64) (dom.Domain, error) {
	// Invalid user ID - return base domain (no filtering)
	if userID <= 0 {
		return baseDomain, nil
	}
	
	// Check if user is superuser (from database)
	isSuperuser, err := s.IsUserSuperuser(ctx, userID)
	if err != nil {
		// On error, return base domain (fail secure - no filtering)
		return baseDomain, err
	}
	if isSuperuser {
		return baseDomain, nil
	}
	
	groups, err := s.GetUserGroups(ctx, userID)
	if err != nil {
		return baseDomain, err
	}
	
	return s.ruleChecker.ApplyRules(ctx, model, baseDomain, userID, groups)
}

// IsUserSuperuser checks if a user is a superuser from the database
func (s *Service) IsUserSuperuser(ctx context.Context, userID int64) (bool, error) {
	var isSuperuser bool
	err := s.dbPool.QueryRow(ctx, `
		SELECT COALESCE(is_superuser, false) FROM res_users WHERE id = $1
	`, userID).Scan(&isSuperuser)
	
	if err != nil {
		return false, fmt.Errorf("failed to check superuser status: %w", err)
	}
	
	return isSuperuser, nil
}

// Reload reloads all security data from database
func (s *Service) Reload(ctx context.Context) error {
	s.accessChecker = NewAccessChecker()
	s.ruleChecker = NewRuleChecker()
	
	// Clear caches on reload
	s.ClearGroupsCache()
	
	if err := s.LoadAccessRights(ctx); err != nil {
		return err
	}
	
	return s.LoadRecordRules(ctx)
}

// GetAuditLogger returns the audit logger (if available)
// This is a placeholder - audit logger should be passed via context or service
func (s *Service) GetAuditLogger() *AuditLogger {
	// For now, return nil - audit logger should be initialized separately
	return nil
}

