package operations

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/db/query"
	"github.com/buya-v/godo/internal/orm/company"
	dom "github.com/buya-v/godo/internal/orm/domain"
	"github.com/buya-v/godo/internal/orm/env"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/security"
)

// These models are shared across companies and do not carry a company_id
// column in the current schema.
func isGlobalModel(model string) bool {
	switch model {
	case "res.company", "product.product", "product.category", "product.uom":
		return true
	default:
		return false
	}
}

// fieldTypeResolver exposes a model's registered field types to the domain
// parser so LIKE-style operators can cast non-text columns to text the way Odoo
// does. It returns nil for an unregistered model, leaving the parser's SQL
// uncast.
func fieldTypeResolver(model string) dom.FieldTypeFunc {
	registered, found := registry.GetRegistry().Get(model)
	if !found {
		return nil
	}
	fields := registered.Fields()
	return func(field string) (string, bool) {
		definition, ok := fields[field]
		if !ok {
			return "", false
		}
		return definition.Type(), true
	}
}

// Search searches for records matching a domain
func Search(ctx context.Context, dbPool *db.Pool, model string, table string, domain dom.Domain, limit int, offset int, orderBy string) ([]int64, error) {
	// Odoo hides archived records from searches unless the caller asks for them.
	// A domain may filter on a non-stored computed field (display_name is the one
	// the web client's quick search uses); rewrite it to the stored column it
	// derives from before anything tries to compile it as SQL.
	domain = rewriteComputedSearchFields(model, domain)

	// Resolve relational traversal (dotted paths) into a membership test on the
	// relation column, since the parser has no join facility.
	resolvedDomain, traversalErr := resolveTraversalDomain(ctx, dbPool, model, domain)
	if traversalErr != nil {
		return nil, traversalErr
	}
	domain = resolvedDomain
	nameResolvedDomain, nameErr := resolveComputedNameDomain(ctx, dbPool, model, table, domain)
	if nameErr != nil {
		return nil, nameErr
	}
	domain = nameResolvedDomain
	domain = applyActiveTest(ctx, model, domain)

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

	// Record rule domains, and a caller's own domain, may address a field whose
	// search is a function (mail.followers' message_partner_ids) or a dotted
	// path into one; rewrite them before the parser compiles the WHERE clause.
	ruleResolved, ruleErr := resolveRuleDomainFields(ctx, dbPool, model, domain)
	if ruleErr != nil {
		return nil, ruleErr
	}
	domain = ruleResolved

	// Apply company filtering. A JSON-RPC call sets an explicit read scope from
	// context.allowed_company_ids; every other caller falls back to the single
	// environment company. Only models with a company_id column are scoped.
	envObj, hasEnv := env.FromContext(ctx)
	if hasEnv && !isGlobalModel(model) && !parentScopeReplacesCompanyScope(model) {
		domain = company.AddOrganisationScopeDomainForModel(domain, envObj.ReadScope(), model)
	}

	builder := query.NewBuilder(table)

	// Parse domain to WHERE clause (with function evaluation)
	var where string
	var whereArgs []interface{}
	if len(domain) > 0 {
		// Qualify fields with the model table so hierarchical operators such as
		// child_of can generate a valid self-reference query.
		parsed, args, err := dom.ParseWithContextAndFields(ctx, domain, table, fieldTypeResolver(model))
		if err != nil {
			return nil, fmt.Errorf("failed to parse domain: %w", err)
		}
		if parsed != "" {
			where, whereArgs = parsed, args
			builder.Where(where, whereArgs...)
		}
	}
	// Rows of a parent-scoped model (mail.message, ir.attachment, ...) are
	// restricted to those whose parent document the caller may read, inside
	// the same WHERE clause so LIMIT/OFFSET and counts see only visible rows.
	if scope, scopeArgs, err := addParentScope(ctx, dbPool, model, table, where, whereArgs); err != nil {
		return nil, err
	} else if scope != "" {
		builder.Where(scope, scopeArgs...)
	}

	// Add ORDER BY
	if err := checkCredentialOrder(model, orderBy); err != nil {
		return nil, err
	}
	if orderBy != "" {
		// Parse orderBy: "field ASC" or "field DESC"
		parts := splitOrderBy(orderBy)
		for _, part := range parts {
			field, direction, err := parseOrderPart(part)
			if err != nil {
				return nil, err
			}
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
	// Counts must observe the same record rules, company scope and archive filter
	// as search; otherwise count/search pagination can leak restricted rows or
	// report a total that includes rows the matching search hides.
	// A domain may filter on a non-stored computed field (display_name is the one
	// the web client's quick search uses); rewrite it to the stored column it
	// derives from before anything tries to compile it as SQL.
	domain = rewriteComputedSearchFields(model, domain)

	// Resolve relational traversal (dotted paths) into a membership test on the
	// relation column, since the parser has no join facility.
	resolvedDomain, traversalErr := resolveTraversalDomain(ctx, dbPool, model, domain)
	if traversalErr != nil {
		return 0, traversalErr
	}
	domain = resolvedDomain
	nameResolvedDomain, nameErr := resolveComputedNameDomain(ctx, dbPool, model, table, domain)
	if nameErr != nil {
		return 0, nameErr
	}
	domain = nameResolvedDomain
	domain = applyActiveTest(ctx, model, domain)

	securityService, hasSecurity := security.FromContext(ctx)
	if hasSecurity && !security.IsSuperuser(ctx) {
		userID, _ := security.GetUserID(ctx)
		modifiedDomain, err := securityService.ApplyRecordRules(ctx, model, domain, userID)
		if err != nil {
			return 0, fmt.Errorf("failed to apply record rules: %w", err)
		}
		domain = modifiedDomain
	}
	ruleResolved, ruleErr := resolveRuleDomainFields(ctx, dbPool, model, domain)
	if ruleErr != nil {
		return 0, ruleErr
	}
	domain = ruleResolved
	if envObj, hasEnv := env.FromContext(ctx); hasEnv && !isGlobalModel(model) && !parentScopeReplacesCompanyScope(model) {
		domain = company.AddOrganisationScopeDomainForModel(domain, envObj.ReadScope(), model)
	}
	builder := query.NewBuilder(table)

	// Parse domain to WHERE clause (with function evaluation)
	var where string
	var whereArgs []interface{}
	if len(domain) > 0 {
		// Qualify fields with the model table so hierarchical operators such as
		// child_of can generate a valid self-reference query.
		parsed, args, err := dom.ParseWithContextAndFields(ctx, domain, table, fieldTypeResolver(model))
		if err != nil {
			return 0, fmt.Errorf("failed to parse domain: %w", err)
		}
		if parsed != "" {
			where, whereArgs = parsed, args
			builder.Where(where, whereArgs...)
		}
	}
	// Rows of a parent-scoped model (mail.message, ir.attachment, ...) are
	// restricted to those whose parent document the caller may read, inside
	// the same WHERE clause so LIMIT/OFFSET and counts see only visible rows.
	if scope, scopeArgs, err := addParentScope(ctx, dbPool, model, table, where, whereArgs); err != nil {
		return 0, err
	} else if scope != "" {
		builder.Where(scope, scopeArgs...)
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
	// Odoo hides archived records from searches unless the caller asks for them.
	// A domain may filter on a non-stored computed field (display_name is the one
	// the web client's quick search uses); rewrite it to the stored column it
	// derives from before anything tries to compile it as SQL.
	domain = rewriteComputedSearchFields(model, domain)

	// Resolve relational traversal (dotted paths) into a membership test on the
	// relation column, since the parser has no join facility.
	resolvedDomain, traversalErr := resolveTraversalDomain(ctx, dbPool, model, domain)
	if traversalErr != nil {
		return false, traversalErr
	}
	domain = resolvedDomain
	nameResolvedDomain, nameErr := resolveComputedNameDomain(ctx, dbPool, model, table, domain)
	if nameErr != nil {
		return false, nameErr
	}
	domain = nameResolvedDomain
	domain = applyActiveTest(ctx, model, domain)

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

	ruleResolved, ruleErr := resolveRuleDomainFields(ctx, dbPool, model, domain)
	if ruleErr != nil {
		return false, ruleErr
	}
	domain = ruleResolved

	// Apply company filtering. A JSON-RPC call sets an explicit read scope from
	// context.allowed_company_ids; every other caller falls back to the single
	// environment company. Only models with a company_id column are scoped.
	envObj, hasEnv := env.FromContext(ctx)
	if hasEnv && !isGlobalModel(model) && !parentScopeReplacesCompanyScope(model) {
		domain = company.AddOrganisationScopeDomainForModel(domain, envObj.ReadScope(), model)
	}

	builder := query.NewBuilder(table)

	// Parse domain to WHERE clause (with function evaluation)
	var where string
	var whereArgs []interface{}
	if len(domain) > 0 {
		// Qualify fields with the model table so hierarchical operators such as
		// child_of can generate a valid self-reference query.
		parsed, args, err := dom.ParseWithContextAndFields(ctx, domain, table, fieldTypeResolver(model))
		if err != nil {
			return false, fmt.Errorf("failed to parse domain: %w", err)
		}
		if parsed != "" {
			where, whereArgs = parsed, args
			builder.Where(where, whereArgs...)
		}
	}
	// Rows of a parent-scoped model (mail.message, ir.attachment, ...) are
	// restricted to those whose parent document the caller may read, inside
	// the same WHERE clause so LIMIT/OFFSET and counts see only visible rows.
	if scope, scopeArgs, err := addParentScope(ctx, dbPool, model, table, where, whereArgs); err != nil {
		return false, err
	} else if scope != "" {
		builder.Where(scope, scopeArgs...)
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

// orderFieldPattern admits only a bare column identifier. The order string
// arrives straight from the caller (the REST `order` field, the JSON-RPC
// `order` kwarg) and its field name is interpolated into the ORDER BY clause,
// so anything outside this pattern is rejected instead of reaching SQL.
var orderFieldPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// parseOrderPart splits one comma-separated order term into a validated column
// and a direction.
//
// The direction is matched case-insensitively: Odoo's own convention is
// lowercase ("name desc"), and silently falling back to ASC on an unrecognized
// direction returned ascending results for a descending request. An
// unrecognized direction is now an error rather than a silent reversal.
func parseOrderPart(part string) (string, string, error) {
	part = trimSpace(part)
	words := splitWords(part)

	if len(words) == 0 {
		return "", "", fmt.Errorf("invalid order term: empty")
	}

	field := words[0]
	if !orderFieldPattern.MatchString(field) {
		return "", "", fmt.Errorf("invalid order field %q", field)
	}

	direction := "ASC"
	if len(words) > 1 {
		if len(words) > 2 {
			return "", "", fmt.Errorf("invalid order term %q", part)
		}
		switch strings.ToUpper(words[1]) {
		case "ASC":
			direction = "ASC"
		case "DESC":
			direction = "DESC"
		default:
			return "", "", fmt.Errorf("invalid order direction %q", words[1])
		}
	}

	return field, direction, nil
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
