package operations

import (
	"context"
	"fmt"
	"strings"

	"github.com/buya-v/godo/internal/db"
	dom "github.com/buya-v/godo/internal/orm/domain"
)

// FunctionSearchFunc computes the ids of a model's records whose registered
// function field satisfies one domain leaf. It receives the leaf's operator
// and right-hand value as written in the domain, so a field whose search needs
// a token the generic evaluator cannot resolve (mail.followers resolves
// user.partner_id from the database) can still implement it.
type FunctionSearchFunc func(ctx context.Context, dbPool *db.Pool, model, operator string, value interface{}) ([]int64, error)

// functionSearchFields maps a model to the fields whose search is a function.
// Odoo lets a field define a search method that translates a domain leaf into
// an arbitrary query; godo's parser compiles every leaf to a column reference,
// so without this the leaf fails as an unknown column. A registration rewrites
// the leaf into an id membership test before the domain reaches the parser.
var functionSearchFields = map[string]map[string]FunctionSearchFunc{}

// RegisterFunctionSearch declares fn as the search implementation of field on
// model. Registering the same model/field again replaces the function, which
// keeps repeated module registration (rebuilds, tests) idempotent.
func RegisterFunctionSearch(model, field string, fn FunctionSearchFunc) {
	if model == "" || field == "" || fn == nil {
		return
	}
	if functionSearchFields[model] == nil {
		functionSearchFields[model] = map[string]FunctionSearchFunc{}
	}
	functionSearchFields[model][field] = fn
}

// resolveRuleDomainFields makes a record rule's domain compilable by the same
// rewrites that run on the caller's domain: a dotted path is resolved into an
// id membership test (Search on the target model applies that model's own
// function-search rewrites), then a function-search field is replaced by the
// ids its registration computes. The parser reads the reference's flat prefix
// shape correctly on its own, so the domain is returned as-is.
func resolveRuleDomainFields(ctx context.Context, dbPool *db.Pool, model string, domain dom.Domain) (dom.Domain, error) {
	resolved, err := resolveTraversalDomain(ctx, dbPool, model, domain)
	if err != nil {
		return nil, err
	}
	return rewriteFunctionSearchFields(ctx, dbPool, model, resolved)
}

// rewriteFunctionSearchFields replaces every leaf on a registered function
// field with the id membership test its registration computes. It runs after
// record rules are applied, so it covers both the caller's domain and the rule
// domains, and it runs after traversal resolution, which resolves a dotted
// path into such an id test through the target model's own rewrite.
func rewriteFunctionSearchFields(ctx context.Context, dbPool *db.Pool, model string, domain dom.Domain) (dom.Domain, error) {
	fields := functionSearchFields[model]
	if len(fields) == 0 || len(domain) == 0 {
		return domain, nil
	}
	rewritten, err := rewriteFunctionSearchItems(ctx, dbPool, model, fields, []interface{}(domain))
	if err != nil {
		return nil, err
	}
	return dom.Domain(rewritten), nil
}

func rewriteFunctionSearchItems(ctx context.Context, dbPool *db.Pool, model string, fields map[string]FunctionSearchFunc, items []interface{}) ([]interface{}, error) {
	out := make([]interface{}, 0, len(items))
	for _, item := range items {
		switch value := item.(type) {
		case dom.Domain:
			nested, err := rewriteFunctionSearchItems(ctx, dbPool, model, fields, []interface{}(value))
			if err != nil {
				return nil, err
			}
			out = append(out, nested)
		case []interface{}:
			if len(value) >= 3 {
				if name, ok := value[0].(string); ok {
					if fn, found := fields[name]; found {
						leaf, err := rewriteFunctionSearchLeaf(ctx, dbPool, model, name, fn, value)
						if err != nil {
							return nil, err
						}
						out = append(out, leaf)
						continue
					}
				}
			}
			nested, err := rewriteFunctionSearchItems(ctx, dbPool, model, fields, value)
			if err != nil {
				return nil, err
			}
			out = append(out, nested)
		default:
			out = append(out, item)
		}
	}
	return out, nil
}

// rewriteFunctionSearchLeaf turns one leaf on a function field into ["id", "in",
// ids] (or an always-false test when nothing matches). Only membership
// operators are supported: equality is the one-element case, and anything else
// (child_of, any, ...) is refused rather than silently mistranslated.
func rewriteFunctionSearchLeaf(ctx context.Context, dbPool *db.Pool, model, field string, fn FunctionSearchFunc, leaf []interface{}) ([]interface{}, error) {
	operator, _ := leaf[1].(string)
	normalized := strings.ToLower(strings.TrimSpace(operator))
	switch normalized {
	case "in", "=":
	default:
		return nil, fmt.Errorf("function field %s.%s cannot be searched with operator %q", model, field, operator)
	}
	matched, err := fn(ctx, dbPool, model, normalized, leaf[2])
	if err != nil {
		return nil, err
	}
	if len(matched) == 0 {
		// No record can satisfy the leaf; id is a positive serial column, so
		// id = 0 is the portable always-false test.
		return []interface{}{"id", "=", int64(0)}, nil
	}
	values := make([]interface{}, len(matched))
	for i, id := range matched {
		values[i] = id
	}
	return []interface{}{"id", "in", values}, nil
}
