package operations

import (
	"context"
	"strings"

	"github.com/buya-v/godo/internal/db"
	dom "github.com/buya-v/godo/internal/orm/domain"
	"github.com/buya-v/godo/internal/orm/registry"
)

// resolveTraversalDomain rewrites relational traversal leaves -- Odoo's dotted
// paths such as ["company_id.name", "=", "My Company"] -- into a plain
// membership test on the relation column.
//
// The parser has no join facility, so a dotted field reached SQL as a column
// reference and the query failed where the pinned reference returns the
// matching record. Odoo's own semantics for a traversal are "the related record
// matches", which is expressible without a join: resolve the sub-domain against
// the target model and test the relation column against the resulting ids.
//
// Resolving through Search means the target search still observes record rules,
// company scope and the archive filter, so a traversal cannot be used to reach
// records the caller could not select directly.
func resolveTraversalDomain(ctx context.Context, dbPool *db.Pool, model string, domain dom.Domain) (dom.Domain, error) {
	if len(domain) == 0 {
		return domain, nil
	}
	reg := registry.GetRegistry()
	if reg == nil {
		return domain, nil
	}
	modelDef, found := reg.Get(model)
	if !found {
		return domain, nil
	}

	rewritten, err := resolveTraversalItems(ctx, dbPool, reg, modelDef, []interface{}(domain))
	if err != nil {
		return nil, err
	}
	return dom.Domain(rewritten), nil
}

func resolveTraversalItems(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, modelDef *registry.Model, items []interface{}) ([]interface{}, error) {
	out := make([]interface{}, 0, len(items))
	for _, item := range items {
		switch value := item.(type) {
		case dom.Domain:
			nested, err := resolveTraversalItems(ctx, dbPool, reg, modelDef, []interface{}(value))
			if err != nil {
				return nil, err
			}
			out = append(out, nested)
		case []interface{}:
			if leaf, handled, err := resolveTraversalLeaf(ctx, dbPool, reg, modelDef, value); err != nil {
				return nil, err
			} else if handled {
				out = append(out, leaf)
				continue
			}
			nested, err := resolveTraversalItems(ctx, dbPool, reg, modelDef, value)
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

// resolveTraversalLeaf turns one dotted leaf into [relation, "in", ids].
func resolveTraversalLeaf(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, modelDef *registry.Model, leaf []interface{}) ([]interface{}, bool, error) {
	if len(leaf) < 3 {
		return nil, false, nil
	}
	path, ok := leaf[0].(string)
	if !ok || !strings.Contains(path, ".") {
		return nil, false, nil
	}

	base, rest, _ := strings.Cut(path, ".")
	field, known := modelDef.Fields()[base]
	if !known || field.Type() != "many2one" || field.Relation() == "" {
		return nil, false, nil
	}
	targetDef, targetFound := reg.Get(field.Relation())
	if !targetFound {
		return nil, false, nil
	}

	// The remainder may itself be dotted; Search resolves it recursively.
	targetDomain := dom.Domain{[]interface{}{rest, leaf[1], leaf[2]}}
	ids, err := Search(ctx, dbPool, field.Relation(), targetDef.Table(), targetDomain, 0, 0, "")
	if err != nil {
		return nil, false, err
	}

	values := make([]interface{}, len(ids))
	for i, id := range ids {
		values[i] = id
	}
	return []interface{}{base, "in", values}, true, nil
}
