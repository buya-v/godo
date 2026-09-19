package operations

import (
	"context"
	"fmt"
	"strconv"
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
			if leaf, handled, err := resolveRelationMembershipLeaf(ctx, dbPool, modelDef, value); err != nil {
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

// resolveRelationMembershipLeaf rewrites a leaf on a stored many2many field --
// ["user_ids", "in", ["user.id"]] -- into a membership test over the field's
// junction table, expressed as an id IN (...) filter on the model's own table.
//
// Without it a many2many field reached SQL as a column of the model's table and
// the query failed with `column ... does not exist`. That is what the
// project.task followers-only rule and the "My Tasks" action domain did once
// their assignee moved from the many2one user_id to the reference's many2many
// user_ids (APP-PROJ-001d). Only list-membership operators are rewritten so a
// leaf this cannot handle keeps its previous behaviour rather than guessing.
func resolveRelationMembershipLeaf(ctx context.Context, dbPool *db.Pool, modelDef *registry.Model, leaf []interface{}) ([]interface{}, bool, error) {
	if len(leaf) != 3 {
		return nil, false, nil
	}
	name, ok := leaf[0].(string)
	if !ok || strings.Contains(name, ".") {
		return nil, false, nil
	}
	field, known := modelDef.Fields()[name]
	if !known || field.Type() != "many2many" {
		return nil, false, nil
	}
	junction, declared := junctionFor(field)
	if !declared {
		return nil, false, nil
	}
	operator, ok := leaf[1].(string)
	if !ok {
		return nil, false, nil
	}
	switch strings.ToLower(strings.TrimSpace(operator)) {
	case "in":
		operator = "in"
	case "not in":
		operator = "not in"
	default:
		return nil, false, nil
	}

	resolved, ok := dom.EvaluateDomainValue(ctx, leaf[2]).([]interface{})
	if !ok {
		return nil, false, nil
	}
	relatedIDs := make([]int64, 0, len(resolved))
	for _, value := range resolved {
		switch typed := value.(type) {
		case int64:
			relatedIDs = append(relatedIDs, typed)
		case int:
			relatedIDs = append(relatedIDs, int64(typed))
		case float64:
			relatedIDs = append(relatedIDs, int64(typed))
		case string:
			if parsed, err := strconv.ParseInt(typed, 10, 64); err == nil {
				relatedIDs = append(relatedIDs, parsed)
			}
		}
	}
	if len(relatedIDs) == 0 {
		return []interface{}{"id", operator, []interface{}{}}, true, nil
	}

	rows, err := dbPool.Query(ctx, fmt.Sprintf(`SELECT DISTINCT "%s" FROM "%s" WHERE "%s" = ANY($1)`, junction.own, junction.table, junction.other), relatedIDs)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	matched := make([]interface{}, 0)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, false, err
		}
		matched = append(matched, id)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	return []interface{}{"id", operator, matched}, true, nil
}
