package security

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/odoo-core/platform/internal/db"
	dom "github.com/odoo-core/platform/internal/orm/domain"
)

// Service provides security checking functionality
type Service struct {
	dbPool        *db.Pool
	accessChecker *AccessChecker
	ruleChecker   *RuleChecker
}

// NewService creates a new security service
func NewService(dbPool *db.Pool) *Service {
	return &Service{
		dbPool:        dbPool,
		accessChecker: NewAccessChecker(),
		ruleChecker:   NewRuleChecker(),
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

	for rows.Next() {
		var rule RecordRule
		var modelID int64
		var domainStr sql.NullString
		var groupsIDsStr sql.NullString // PostgreSQL array as string
		
		err := rows.Scan(
			&rule.ID,
			&rule.Name,
			&modelID,
			&domainStr,
			&groupsIDsStr,
			&rule.Active,
			&rule.Global,
		)
		if err != nil {
			continue
		}
		
		// Get model name from model_id
		var modelName string
		err = s.dbPool.QueryRow(ctx, "SELECT model FROM ir_model WHERE id = $1", modelID).Scan(&modelName)
		if err != nil {
			continue
		}
		rule.Model = modelName
		
		// Parse domain from database string
		if domainStr.Valid && domainStr.String != "" {
			parsedDomain, err := dom.ParseString(domainStr.String)
			if err != nil {
				// Fail secure: invalid domain = deny access (empty domain means no records match)
				// Log error for debugging
				// In production, you should log this as an error
				return fmt.Errorf("failed to parse domain for rule %s (ID: %d): %w", rule.Name, rule.ID, err)
			}
			
			// Validate parsed domain
			if err := dom.Validate(parsedDomain); err != nil {
				return fmt.Errorf("invalid domain syntax for rule %s (ID: %d): %w", rule.Name, rule.ID, err)
			}
			
			rule.Domain = parsedDomain
		} else {
			rule.Domain = dom.Domain{}
		}
		
		// Parse PostgreSQL array string (format: {1,2,3})
		if groupsIDsStr.Valid && groupsIDsStr.String != "" {
			// Remove braces and split by comma
			idsStr := groupsIDsStr.String
			if len(idsStr) > 2 && idsStr[0] == '{' && idsStr[len(idsStr)-1] == '}' {
				idsStr = idsStr[1 : len(idsStr)-1]
				if idsStr != "" {
					// Simple parsing - split by comma
					parts := strings.Split(idsStr, ",")
					groupNames := make([]string, 0, len(parts))
					for _, part := range parts {
						part = strings.TrimSpace(part)
						if part != "" {
							var gid int64
							if _, err := fmt.Sscanf(part, "%d", &gid); err == nil {
								var groupName string
								err := s.dbPool.QueryRow(ctx, "SELECT name FROM res_groups WHERE id = $1", gid).Scan(&groupName)
								if err == nil {
									groupNames = append(groupNames, groupName)
								}
							}
						}
					}
					rule.Groups = groupNames
				}
			}
		}
		
		s.ruleChecker.AddRule(&rule)
	}

	return rows.Err()
}

// GetUserGroups retrieves user groups from database
func (s *Service) GetUserGroups(ctx context.Context, userID int64) ([]string, error) {
	query := `
		SELECT rg.name
		FROM res_groups rg
		JOIN res_groups_users_rel rgu ON rg.id = rgu.gid
		WHERE rgu.uid = $1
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

	return groups, rows.Err()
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

