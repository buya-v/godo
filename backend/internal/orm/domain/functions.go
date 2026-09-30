package domain

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/buya-v/godo/internal/orm/env"
)

// Context keys for domain function evaluation
type contextKey string

const (
	// ContextKeyUserID is the key for user ID in context
	ContextKeyUserID contextKey = "uid"
	// ContextKeyCompanyID is the key for company ID in context
	ContextKeyOrganisationID contextKey = "company_id"
)

// FunctionContext holds context data for evaluating domain functions
type FunctionContext struct {
	UserID         int64
	OrganisationID int64
	Now            time.Time
	Timezone       *time.Location
	Lang           string
	// Context is a snapshot of the ORM environment's arbitrary context keys
	// (for example active_id, active_ids, active_model). It backs the
	// `context.<key>` expression and the active_* builtin functions.
	Context map[string]interface{}
}

// NewFunctionContext creates a new function context from request context
func NewFunctionContext(ctx context.Context) *FunctionContext {
	fc := &FunctionContext{
		Now:      time.Now(),
		Timezone: time.Local,
		Lang:     "en_US",
	}

	// Get user ID from context (set by auth middleware)
	if userID, ok := ctx.Value(ContextKeyUserID).(int64); ok {
		fc.UserID = userID
	} else if userID, ok := ctx.Value("uid").(int64); ok {
		fc.UserID = userID
	}

	// Get company ID from context (if available)
	if companyID, ok := ctx.Value(ContextKeyOrganisationID).(int64); ok {
		fc.OrganisationID = companyID
	} else if companyID, ok := ctx.Value("company_id").(int64); ok {
		fc.OrganisationID = companyID
	}

	// Prefer the ORM environment's identity, language, and timezone when
	// present. The middleware seeds the environment as the single source of
	// truth for the caller's user/company/locale, so domain functions must
	// resolve those from the environment rather than only from the raw request
	// context keys (which the middleware does not set). The raw keys remain as
	// a fallback for callers that construct a FunctionContext without an env.
	if e, ok := env.FromContext(ctx); ok {
		fc.UserID = e.UID()
		fc.OrganisationID = e.Organisation()
		if lang := e.Lang(); lang != "" {
			fc.Lang = lang
		}
		if tz := e.Tz(); tz != "" {
			if loc, err := time.LoadLocation(tz); err == nil {
				fc.Timezone = loc
			}
		}
		fc.Context = e.Context()
	}

	return fc
}

// contextValue returns the value stored under an arbitrary context key. The
// built-in identity keys (uid, company, lang, tz) are resolved separately by
// evaluateContextExpression, so this only covers user-supplied context entries.
func (fc *FunctionContext) contextValue(key string) (interface{}, bool) {
	if fc.Context == nil {
		return nil, false
	}
	val, ok := fc.Context[key]
	return val, ok
}

// contextInt64 returns an integer context value, normalising the common JSON
// number encodings and defaulting to zero when the key is absent or non-numeric.
func (fc *FunctionContext) contextInt64(key string) int64 {
	val, ok := fc.contextValue(key)
	if !ok {
		return 0
	}
	switch n := val.(type) {
	case int64:
		return n
	case int:
		return int64(n)
	case float64:
		return int64(n)
	default:
		return 0
	}
}

// builtinFunctions maps function names to their implementations
var builtinFunctions = map[string]func(*FunctionContext) interface{}{
	"today": func(fc *FunctionContext) interface{} {
		return fc.Now.In(fc.Timezone).Format("2006-01-02")
	},
	"context_today": func(fc *FunctionContext) interface{} {
		return fc.Now.In(fc.Timezone).Format("2006-01-02")
	},
	// now compares against datetime columns, which hold naive UTC as in the
	// reference, so it is UTC; formatted in the server's zone it was eight
	// hours ahead on a +08:00 host. today/context_today stay the user's
	// calendar date.
	"now": func(fc *FunctionContext) interface{} {
		return fc.Now.UTC().Format("2006-01-02 15:04:05")
	},
	"current_date": func(fc *FunctionContext) interface{} {
		return fc.Now.In(fc.Timezone).Format("2006-01-02")
	},
	"uid": func(fc *FunctionContext) interface{} {
		return fc.UserID
	},
	"user": func(fc *FunctionContext) interface{} {
		return fc.UserID
	},
	"company_id": func(fc *FunctionContext) interface{} {
		return fc.OrganisationID
	},
	"company": func(fc *FunctionContext) interface{} {
		return fc.OrganisationID
	},
	"active_id": func(fc *FunctionContext) interface{} {
		return fc.contextInt64("active_id")
	},
	"active_ids": func(fc *FunctionContext) interface{} {
		if val, ok := fc.contextValue("active_ids"); ok {
			switch s := val.(type) {
			case []interface{}:
				return s
			case []int64:
				out := make([]interface{}, len(s))
				for i, n := range s {
					out[i] = n
				}
				return out
			case []int:
				out := make([]interface{}, len(s))
				for i, n := range s {
					out[i] = n
				}
				return out
			}
		}
		return []interface{}{}
	},
	"active_model": func(fc *FunctionContext) interface{} {
		if val, ok := fc.contextValue("active_model"); ok {
			if s, ok := val.(string); ok {
				return s
			}
		}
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
			return fc.OrganisationID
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
			return fc.OrganisationID
		case "lang":
			return fc.Lang
		case "tz", "timezone":
			return fc.Timezone.String()
		default:
			// Arbitrary context keys propagate from the ORM environment.
			if val, ok := fc.contextValue(field); ok {
				return val
			}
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
		localNow := fc.Now.In(fc.Timezone)
		baseTime = time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, fc.Timezone)
		remaining = strings.TrimPrefix(lower, "today()")
	} else if strings.HasPrefix(lower, "now()") {
		baseTime = fc.Now.UTC() // datetime columns hold UTC; see "now" above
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
	return ParseWithContextAndFields(ctx, domain, tableAlias, nil)
}

// ParseWithContextAndFields parses a domain with function evaluation and
// LIKE-style field-type awareness.
func ParseWithContextAndFields(ctx context.Context, domain Domain, tableAlias string, fieldType FieldTypeFunc) (string, []interface{}, error) {
	// First evaluate any domain functions
	evaluatedDomain := EvaluateDomain(ctx, domain)
	// Then parse the evaluated domain
	return ParseWithFields(evaluatedDomain, tableAlias, fieldType)
}

// ParseSimpleWithContext parses a simple domain with function evaluation
func ParseSimpleWithContext(ctx context.Context, domain Domain, tableAlias string) (string, []interface{}, error) {
	return ParseSimpleWithContextAndFields(ctx, domain, tableAlias, nil)
}

// ParseSimpleWithContextAndFields parses a simple domain with function
// evaluation and LIKE-style field-type awareness.
func ParseSimpleWithContextAndFields(ctx context.Context, domain Domain, tableAlias string, fieldType FieldTypeFunc) (string, []interface{}, error) {
	evaluatedDomain := EvaluateDomain(ctx, domain)
	return ParseSimpleWithFields(evaluatedDomain, tableAlias, fieldType)
}
