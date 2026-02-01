package operations

import (
	"context"
	"fmt"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/db/query"
	"github.com/buya-v/godo/internal/orm/company"
	dom "github.com/buya-v/godo/internal/orm/domain"
	"github.com/buya-v/godo/internal/orm/env"
	"github.com/buya-v/godo/internal/security"
)

// Search searches for records matching a domain
func Search(ctx context.Context, dbPool *db.Pool, model string, table string, domain dom.Domain, limit int, offset int, orderBy string) ([]int64, error) {
	// Apply record rules to domain
	securityService, hasSecurity := security.FromContext(ctx)
	if hasSecurity {
		userID, _ := security.GetUserID(ctx)
		// Only apply rules if not superuser
		if !security.IsSuperuser(ctx) {
			modifiedDomain, err := securityService.ApplyRecordRules(ctx, model, domain, userID)
			if err != nil {
				return nil, fmt.Errorf("failed to apply record rules: %w", err)
			}
			domain = modifiedDomain
		}
	}

	// Apply company filtering if company is set in environment
	// Check if model is company-aware (has company_id field)
	envObj, hasEnv := env.FromContext(ctx)
	if hasEnv && envObj.Company() > 0 {
		// Add company filter to domain
		domain = company.AddCompanyDomain(domain, envObj.Company(), "company_id")
	}

	builder := query.NewBuilder(table)

	// Parse domain to WHERE clause (with function evaluation)
	if len(domain) > 0 {
		where, args, err := dom.ParseWithContext(ctx, domain, "")
		if err != nil {
			return nil, fmt.Errorf("failed to parse domain: %w", err)
		}
		if where != "" {
			builder.Where(where, args...)
		}
	}

	// Add ORDER BY
	if orderBy != "" {
		// Parse orderBy: "field ASC" or "field DESC"
		parts := splitOrderBy(orderBy)
		for _, part := range parts {
			field, direction := parseOrderPart(part)
			builder.OrderBy(field, direction)
		}
	}

	// Add LIMIT and OFFSET
	if limit > 0 {
		builder.Limit(limit)
	}
	if offset > 0 {
		builder.Offset(offset)
	}

	// Build query
	sql, args := builder.Select("id").BuildSelect()

	// Execute query using read pool for better performance
	rows, err := dbPool.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to execute search query: %w", err)
	}
	defer rows.Close()

	// Collect IDs
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("failed to scan ID: %w", err)
		}
		ids = append(ids, id)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating rows: %w", err)
	}

	return ids, nil
}

// Count counts records matching a domain
func Count(ctx context.Context, dbPool *db.Pool, model string, table string, domain dom.Domain) (int, error) {
	builder := query.NewBuilder(table)

	// Parse domain to WHERE clause (with function evaluation)
	if len(domain) > 0 {
		where, args, err := dom.ParseWithContext(ctx, domain, "")
		if err != nil {
			return 0, fmt.Errorf("failed to parse domain: %w", err)
		}
		if where != "" {
			builder.Where(where, args...)
		}
	}

	// Build COUNT query
	sql, args := builder.Select("COUNT(*)").BuildSelect()

	// Execute query using read pool
	var count int
	err := dbPool.QueryRow(ctx, sql, args...).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("failed to execute count query: %w", err)
	}

	return count, nil
}

// Exists checks if any records match a domain
// Uses SELECT EXISTS for optimal performance
func Exists(ctx context.Context, dbPool *db.Pool, model string, table string, domain dom.Domain) (bool, error) {
	// Apply record rules to domain
	securityService, hasSecurity := security.FromContext(ctx)
	if hasSecurity {
		userID, _ := security.GetUserID(ctx)
		// Only apply rules if not superuser
		if !security.IsSuperuser(ctx) {
			modifiedDomain, err := securityService.ApplyRecordRules(ctx, model, domain, userID)
			if err != nil {
				return false, fmt.Errorf("failed to apply record rules: %w", err)
			}
			domain = modifiedDomain
		}
	}

	// Apply company filtering if company is set in environment
	envObj, hasEnv := env.FromContext(ctx)
	if hasEnv && envObj.Company() > 0 {
		domain = company.AddCompanyDomain(domain, envObj.Company(), "company_id")
	}

	builder := query.NewBuilder(table)

	// Parse domain to WHERE clause (with function evaluation)
	if len(domain) > 0 {
		where, args, err := dom.ParseWithContext(ctx, domain, "")
		if err != nil {
			return false, fmt.Errorf("failed to parse domain: %w", err)
		}
		if where != "" {
			builder.Where(where, args...)
		}
	}

	// Build EXISTS query by building SELECT 1 query and wrapping in EXISTS
	innerSQL, args := builder.Select("1").BuildSelect()
	
	// Wrap in EXISTS: SELECT EXISTS(innerSQL)
	sql := fmt.Sprintf("SELECT EXISTS(%s)", innerSQL)

	// Execute query using read pool
	var exists bool
	err := dbPool.QueryRow(ctx, sql, args...).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("failed to execute exists query: %w", err)
	}

	return exists, nil
}

// Helper functions for order by parsing

func splitOrderBy(orderBy string) []string {
	// Simple split by comma
	parts := []string{}
	current := ""
	for _, char := range orderBy {
		if char == ',' {
			if current != "" {
				parts = append(parts, current)
				current = ""
			}
		} else {
			current += string(char)
		}
	}
	if current != "" {
		parts = append(parts, current)
	}
	return parts
}

func parseOrderPart(part string) (string, string) {
	part = trimSpace(part)
	words := splitWords(part)

	if len(words) == 0 {
		return "", "ASC"
	}

	field := words[0]
	direction := "ASC"

	if len(words) > 1 {
		dir := words[len(words)-1]
		if dir == "ASC" || dir == "DESC" {
			direction = dir
		}
	}

	return field, direction
}

func trimSpace(s string) string {
	start := 0
	end := len(s)

	for start < end && (s[start] == ' ' || s[start] == '\t') {
		start++
	}
	for end > start && (s[end-1] == ' ' || s[end-1] == '\t') {
		end--
	}

	return s[start:end]
}

func splitWords(s string) []string {
	words := []string{}
	current := ""

	for _, char := range s {
		if char == ' ' || char == '\t' {
			if current != "" {
				words = append(words, current)
				current = ""
			}
		} else {
			current += string(char)
		}
	}

	if current != "" {
		words = append(words, current)
	}

	return words
}
