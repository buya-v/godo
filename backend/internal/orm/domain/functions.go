package domain

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Context keys for domain function evaluation
type contextKey string

const (
	// ContextKeyUserID is the key for user ID in context
	ContextKeyUserID contextKey = "uid"
	// ContextKeyCompanyID is the key for company ID in context
	ContextKeyCompanyID contextKey = "company_id"
)

// FunctionContext holds context data for evaluating domain functions
type FunctionContext struct {
	UserID    int64
	CompanyID int64
	Now       time.Time
	Timezone  *time.Location
}

// NewFunctionContext creates a new function context from request context
func NewFunctionContext(ctx context.Context) *FunctionContext {
	fc := &FunctionContext{
		Now:      time.Now(),
		Timezone: time.Local,
	}

	// Get user ID from context (set by auth middleware)
	if userID, ok := ctx.Value(ContextKeyUserID).(int64); ok {
		fc.UserID = userID
	} else if userID, ok := ctx.Value("uid").(int64); ok {
		fc.UserID = userID
	}

	// Get company ID from context (if available)
	if companyID, ok := ctx.Value(ContextKeyCompanyID).(int64); ok {
		fc.CompanyID = companyID
	} else if companyID, ok := ctx.Value("company_id").(int64); ok {
		fc.CompanyID = companyID
	}

	return fc
}

// builtinFunctions maps function names to their implementations
var builtinFunctions = map[string]func(*FunctionContext) interface{}{
	"today": func(fc *FunctionContext) interface{} {
		return fc.Now.Format("2006-01-02")
	},
	"context_today": func(fc *FunctionContext) interface{} {
		return fc.Now.Format("2006-01-02")
	},
	"now": func(fc *FunctionContext) interface{} {
		return fc.Now.Format("2006-01-02 15:04:05")
	},
	"current_date": func(fc *FunctionContext) interface{} {
		return fc.Now.Format("2006-01-02")
	},
	"uid": func(fc *FunctionContext) interface{} {
		return fc.UserID
	},
	"user": func(fc *FunctionContext) interface{} {
		return fc.UserID
	},
	"company_id": func(fc *FunctionContext) interface{} {
		return fc.CompanyID
	},
	"company": func(fc *FunctionContext) interface{} {
		return fc.CompanyID
	},
	"active_id": func(fc *FunctionContext) interface{} {
		// Returns 0 if not in context - typically set when editing a record
		return int64(0)
	},
	"active_ids": func(fc *FunctionContext) interface{} {
		return []interface{}{}
	},
	"active_model": func(fc *FunctionContext) interface{} {
		return ""
	},
}

// functionPattern matches function calls like today(), now(), etc.
var functionPattern = regexp.MustCompile(`(?i)^(\w+)\(\)$`)

// contextPattern matches context expressions like user.company_id
var contextPattern = regexp.MustCompile(`(?i)^(user|context)\.(\w+)$`)

// EvaluateDomainValue evaluates a single domain value, replacing functions with actual values
func EvaluateDomainValue(ctx context.Context, value interface{}) interface{} {
	fc := NewFunctionContext(ctx)
	return evaluateValue(fc, value)
}

// evaluateValue evaluates a value with the given function context
func evaluateValue(fc *FunctionContext, value interface{}) interface{} {
	switch val := value.(type) {
	case string:
		// Check for function call pattern: function()
		if matches := functionPattern.FindStringSubmatch(val); len(matches) == 2 {
			funcName := strings.ToLower(matches[1])
			if fn, exists := builtinFunctions[funcName]; exists {
				return fn(fc)
			}
		}

		// Check for simple function name without parentheses (legacy support)
		lowerStr := strings.ToLower(val)
		if fn, exists := builtinFunctions[lowerStr]; exists {
			return fn(fc)
		}

		// Check for context expressions: user.field or context.field
		if matches := contextPattern.FindStringSubmatch(val); len(matches) == 3 {
			return evaluateContextExpression(fc, matches[1], matches[2])
		}

		// Check for date arithmetic expressions
		if strings.HasPrefix(lowerStr, "today()") || strings.HasPrefix(lowerStr, "now()") {
			return evaluateDateExpression(fc, val)
		}

		return val

	case []interface{}:
		evaluatedSlice := make([]interface{}, len(val))
		for i, item := range val {
			evaluatedSlice[i] = evaluateValue(fc, item)
		}
		return evaluatedSlice

	case []string:
		evaluatedSlice := make([]interface{}, len(val))
		for i, item := range val {
			evaluatedSlice[i] = evaluateValue(fc, item)
		}
		return evaluatedSlice

	default:
		return value
	}
}

// evaluateContextExpression evaluates expressions like user.company_id
func evaluateContextExpression(fc *FunctionContext, prefix, field string) interface{} {
	prefix = strings.ToLower(prefix)
	field = strings.ToLower(field)

	switch prefix {
	case "user":
		switch field {
		case "id", "uid":
			return fc.UserID
		case "company_id", "company":
			return fc.CompanyID
		case "partner_id":
			// Would require database lookup - return placeholder
			return fc.UserID // Simplified: user's partner is often same ID
		default:
			// Unknown user field - return nil
			return nil
		}
	case "context":
		switch field {
		case "uid", "user_id", "user":
			return fc.UserID
		case "company_id", "company":
			return fc.CompanyID
		case "lang":
			return "en_US" // Default language
		case "tz", "timezone":
			return fc.Timezone.String()
		default:
			return nil
		}
	}
	return nil
}

// evaluateDateExpression evaluates date arithmetic expressions
// Supports: today() + 7, today() - 30, now() + 1
func evaluateDateExpression(fc *FunctionContext, expr string) interface{} {
	trimmed := strings.TrimSpace(expr)
	lower := strings.ToLower(trimmed)

	// Remove function call part
	var baseTime time.Time
	var remaining string

	if strings.HasPrefix(lower, "today()") {
		baseTime = time.Date(fc.Now.Year(), fc.Now.Month(), fc.Now.Day(), 0, 0, 0, 0, fc.Timezone)
		remaining = strings.TrimPrefix(lower, "today()")
	} else if strings.HasPrefix(lower, "now()") {
		baseTime = fc.Now
		remaining = strings.TrimPrefix(lower, "now()")
	} else {
		return expr // Not a date expression
	}

	remaining = strings.TrimSpace(remaining)
	if remaining == "" {
		// Simple today() or now()
		if strings.HasPrefix(lower, "today") {
			return baseTime.Format("2006-01-02")
		}
		return baseTime.Format("2006-01-02 15:04:05")
	}

	// Parse arithmetic: + N or - N (days)
	var days int
	if strings.HasPrefix(remaining, "+") {
		remaining = strings.TrimPrefix(remaining, "+")
		remaining = strings.TrimSpace(remaining)
		if _, err := fmt.Sscanf(remaining, "%d", &days); err == nil {
			baseTime = baseTime.AddDate(0, 0, days)
		}
	} else if strings.HasPrefix(remaining, "-") {
		remaining = strings.TrimPrefix(remaining, "-")
		remaining = strings.TrimSpace(remaining)
		if _, err := fmt.Sscanf(remaining, "%d", &days); err == nil {
			baseTime = baseTime.AddDate(0, 0, -days)
		}
	}

	if strings.HasPrefix(lower, "today") {
		return baseTime.Format("2006-01-02")
	}
	return baseTime.Format("2006-01-02 15:04:05")
}

// EvaluateDomain evaluates all function calls in a domain expression
func EvaluateDomain(ctx context.Context, domain Domain) Domain {
	if len(domain) == 0 {
		return domain
	}

	fc := NewFunctionContext(ctx)
	return evaluateDomainRecursive(fc, domain)
}

// evaluateDomainRecursive recursively evaluates domain expressions
func evaluateDomainRecursive(fc *FunctionContext, domain Domain) Domain {
	result := make(Domain, len(domain))

	for i, item := range domain {
		switch v := item.(type) {
		case []interface{}:
			// Check if slice is a logical group like ["|", cond1, cond2]
			if len(v) > 0 {
				if op, isString := v[0].(string); isString && (op == "|" || op == "&" || op == "!") {
					nestedDomain := make(Domain, len(v))
					for j, nested := range v {
						nestedDomain[j] = nested
					}
					evaluated := evaluateDomainRecursive(fc, nestedDomain)
					result[i] = []interface{}(evaluated)
					continue
				}
			}

			if len(v) >= 3 {
				// Condition tuple: [field, operator, value]
				newCond := make([]interface{}, len(v))
				copy(newCond, v)
				// Evaluate the value (third element)
				newCond[2] = evaluateValue(fc, v[2])
				result[i] = newCond
			} else if len(v) > 0 {
				// Could be a nested domain or logical group
				nestedDomain := make(Domain, len(v))
				for j, nested := range v {
					nestedDomain[j] = nested
				}
				evaluated := evaluateDomainRecursive(fc, nestedDomain)
				result[i] = []interface{}(evaluated)
			} else {
				result[i] = v
			}
		default:
			result[i] = item
		}
	}

	return result
}

// ParseWithContext parses a domain expression with function evaluation
func ParseWithContext(ctx context.Context, domain Domain, tableAlias string) (string, []interface{}, error) {
	// First evaluate any domain functions
	evaluatedDomain := EvaluateDomain(ctx, domain)
	// Then parse the evaluated domain
	return Parse(evaluatedDomain, tableAlias)
}

// ParseSimpleWithContext parses a simple domain with function evaluation
func ParseSimpleWithContext(ctx context.Context, domain Domain, tableAlias string) (string, []interface{}, error) {
	// First evaluate any domain functions
	evaluatedDomain := EvaluateDomain(ctx, domain)
	// Then parse the evaluated domain
	return ParseSimple(evaluatedDomain, tableAlias)
}
