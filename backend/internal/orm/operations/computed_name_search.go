package operations

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/db/query"
	dom "github.com/buya-v/godo/internal/orm/domain"
	"github.com/buya-v/godo/internal/orm/registry"
)

// resolveComputedNameDomain makes a non-stored computed display_name searchable
// when it cannot be reduced to a single stored column.
//
// Odoo treats display_name as the model's _rec_name: the web client's quick
// search filters on it, and it is assembled in Python even when it depends on
// more than one field. res.partner.display_name prefixes a contact with its
// company ("Acme, John"), product.product.display_name combines a supplier code
// with the name ("[CODE] Name"). godo computes both correctly for reads, but
// they have no physical column, so a display_name leaf reached SQL as
// `res_partner.display_name` and the query failed with SQLSTATE 42703.
//
// rewriteComputedSearchFields already substitutes a single stored dependency;
// this resolver covers the remaining multi-field case. It evaluates the leaf
// against the computed value of every record, using the same Read/compute path
// a normal read uses, and substitutes the matching ids. The candidate load is
// scoped exactly as a read and the membership test is later intersected with
// the same archive, record-rule and company filters as any other search, so
// only records the caller may see can match.
func resolveComputedNameDomain(ctx context.Context, dbPool *db.Pool, model, table string, domain dom.Domain) (dom.Domain, error) {
	if len(domain) == 0 || dbPool == nil {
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
	field, ok := modelDef.Fields()["display_name"]
	if !ok || field.Compute() == "" || field.Store() {
		return domain, nil
	}
	if !domainReferencesField([]interface{}(domain), "display_name") {
		return domain, nil
	}

	ids, err := allRecordIDs(ctx, dbPool, table)
	if err != nil {
		return nil, fmt.Errorf("load %s ids for display_name search: %w", model, err)
	}
	values := make(map[int64]string, len(ids))
	if len(ids) > 0 {
		records, err := Read(ctx, dbPool, reg, model, table, ids, []string{"display_name"})
		if err != nil {
			return nil, fmt.Errorf("compute display_name for %s search: %w", model, err)
		}
		for _, record := range records {
			id := toInt64(record["id"])
			value, ok := record["display_name"].(string)
			if id > 0 && ok {
				values[id] = value
			}
		}
	}

	rewritten := rewriteComputedNameItems([]interface{}(domain), values)
	return dom.Domain(rewritten), nil
}

// domainReferencesField reports whether any leaf of the domain is a comparison
// on the named field. It is a cheap guard so the resolver only pays for the
// compute sweep when the domain actually mentions display_name.
func domainReferencesField(items []interface{}, field string) bool {
	for _, item := range items {
		switch value := item.(type) {
		case dom.Domain:
			if domainReferencesField([]interface{}(value), field) {
				return true
			}
		case []interface{}:
			if len(value) >= 3 {
				if name, ok := value[0].(string); ok && name == field {
					return true
				}
			}
			if domainReferencesField(value, field) {
				return true
			}
		}
	}
	return false
}

// allRecordIDs loads every primary key of a table so the computed value can be
// evaluated for each record. The table name comes from the registry, and the
// query builder quotes it.
func allRecordIDs(ctx context.Context, dbPool *db.Pool, table string) ([]int64, error) {
	builder := query.NewBuilder(table)
	sql, args := builder.Select("id").BuildSelect()
	rows, err := dbPool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// rewriteComputedNameItems replaces each display_name leaf with an id-membership
// test over the records whose computed value satisfies the leaf.
func rewriteComputedNameItems(items []interface{}, values map[int64]string) []interface{} {
	out := make([]interface{}, 0, len(items))
	for _, item := range items {
		switch value := item.(type) {
		case dom.Domain:
			out = append(out, rewriteComputedNameItems([]interface{}(value), values))
		case []interface{}:
			if len(value) >= 3 {
				if name, ok := value[0].(string); ok && name == "display_name" {
					if operator, ok := value[1].(string); ok && computedNameOperatorSupported(operator) {
						matches := make([]interface{}, 0)
						for id, got := range values {
							if hit, _ := computedNameMatches(operator, value[2], got); hit {
								matches = append(matches, id)
							}
						}
						if len(matches) == 0 {
							out = append(out, []interface{}{"id", "=", int64(0)})
						} else {
							out = append(out, []interface{}{"id", "in", matches})
						}
						continue
					}
				}
			}
			out = append(out, rewriteComputedNameItems(value, values))
		default:
			out = append(out, item)
		}
	}
	return out
}

// computedNameOperatorSupported lists the string operators this resolver can
// evaluate in Go. An unsupported operator is left untouched rather than
// silently answered with an empty match.
func computedNameOperatorSupported(operator string) bool {
	switch operator {
	case "=", "==", "!=", "<>", "like", "not like", "ilike", "not ilike", "=like", "=ilike", "in", "not in":
		return true
	}
	return false
}

// computedNameMatches evaluates a serialized leaf operator against a computed
// display_name, mirroring Odoo's string semantics: '=' is exact, like/ilike are
// substring matches (a bare value is wrapped as %value%), =like/=ilike leave the
// pattern as written, and the negated forms invert the result.
func computedNameMatches(operator string, want interface{}, got string) (bool, bool) {
	switch operator {
	case "=", "==":
		text, ok := want.(string)
		if !ok {
			return false, false
		}
		return got == text, true
	case "!=", "<>":
		text, ok := want.(string)
		if !ok {
			return false, false
		}
		return got != text, true
	case "like":
		return matchComputedLike(got, want, false, false)
	case "not like":
		return invertedComputedMatch(matchComputedLike(got, want, false, false))
	case "ilike":
		return matchComputedLike(got, want, true, false)
	case "not ilike":
		return invertedComputedMatch(matchComputedLike(got, want, true, false))
	case "=like":
		return matchComputedLike(got, want, false, true)
	case "=ilike":
		return matchComputedLike(got, want, true, true)
	case "in":
		return matchComputedIn(got, want, false)
	case "not in":
		return matchComputedIn(got, want, true)
	}
	return false, false
}

func invertedComputedMatch(hit, supported bool) (bool, bool) {
	if !supported {
		return false, false
	}
	return !hit, true
}

func matchComputedLike(got string, want interface{}, insensitive, anchored bool) (bool, bool) {
	text, ok := want.(string)
	if !ok {
		return false, false
	}
	pattern := text
	if !anchored {
		pattern = "%" + text + "%"
	}
	return computedLikeRegexp(pattern, insensitive).MatchString(got), true
}

func matchComputedIn(got string, want interface{}, negate bool) (bool, bool) {
	values, ok := want.([]interface{})
	if !ok {
		return false, false
	}
	found := false
	for _, item := range values {
		if text, ok := item.(string); ok && text == got {
			found = true
			break
		}
	}
	if negate {
		return !found, true
	}
	return found, true
}

func computedLikeRegexp(pattern string, insensitive bool) *regexp.Regexp {
	var builder strings.Builder
	if insensitive {
		builder.WriteString("(?is)")
	} else {
		builder.WriteString("(?s)")
	}
	builder.WriteString("^")
	for _, r := range pattern {
		switch r {
		case '%':
			builder.WriteString(".*")
		case '_':
			builder.WriteString(".")
		default:
			builder.WriteString(regexp.QuoteMeta(string(r)))
		}
	}
	builder.WriteString("$")
	return regexp.MustCompile(builder.String())
}
