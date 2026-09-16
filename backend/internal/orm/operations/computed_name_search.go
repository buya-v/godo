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

// rewriteDisplayNameSearchFields translates a display_name search into SQL over
// the model's declared stored name-search columns.
//
// godo's display_name is computed and not stored, so a domain leaf on it has
// no column and resolveComputedNameDomain answers it by computing display_name
// for every row -- O(table) per search. The reference instead searches stored
// columns: res.partner's _rec_names_search is complete_name, email, ref, vat
// and company_registry, product.product searches its name and default_code,
// and for every operator it applies the leaf to each column and combines the
// results -- a disjunction for a positive operator, a conjunction for a
// negated one. For a model that declares those columns through
// SetNameSearchFields this rewrite mirrors that in SQL; the fallback still
// answers an unmapped model or a leaf this rewrite cannot express.
//
// Exact ('=', '!='), list ('in'/'not in') and substring ('like'/'ilike',
// '=like'/'=ilike', 'not like'/'not ilike') leaves are translated. The
// wrapped substring operators ('like'/'ilike'/'not like'/'not ilike') take a
// value that the reference wraps as %value% and matches against every column;
// a value holding a component separator or wildcard (",[]%_") can span the
// columns display_name is assembled from -- "Company, Contact", "[CODE] Name"
// -- where a single-column match and the computed display_name can diverge, so
// such a value is left for resolveComputedNameDomain. The anchored operators
// ('=like'/'=ilike') instead use the value as the pattern verbatim, exactly as
// the reference applies it per column, so they are translated even when it
// holds a wildcard or separator. A list holding an empty or false element is
// left to the fallback. A negated leaf keeps the reference's NULL handling:
// `not like`/`not ilike` compile to `col NOT ILIKE v OR col IS NULL`, and the
// `!=`/`not in` leaves get that branch added explicitly, because godo's bare
// comparison would otherwise drop a row whose mapped column is NULL.
func rewriteDisplayNameSearchFields(modelDef *registry.Model, domain dom.Domain) dom.Domain {
	if len(domain) == 0 || modelDef == nil {
		return domain
	}
	mapped := modelDef.NameSearchFields()
	if len(mapped) == 0 {
		return domain
	}
	field, ok := modelDef.Fields()["display_name"]
	if !ok || field.Compute() == "" || field.Store() {
		return domain
	}
	columns := make([]string, 0, len(mapped))
	for _, name := range mapped {
		// A dotted mapping traverses a many2one (res.partner's
		// "parent_id.name"); validate the root field here and leave the
		// traversal to resolveTraversalDomain.
		root := name
		if i := strings.IndexByte(name, '.'); i >= 0 {
			root = name[:i]
		}
		if _, known := modelDef.Fields()[root]; known {
			columns = append(columns, name)
		}
	}
	if len(columns) == 0 {
		return domain
	}
	return dom.Domain(rewriteDisplayNameItems([]interface{}(domain), columns))
}

// rewriteDisplayNameItems replaces each translatable display_name leaf with the
// disjunction over the mapped columns, leaving the rest of the domain (and any
// leaf the rewrite does not cover) untouched for the fallback.
func rewriteDisplayNameItems(items []interface{}, columns []string) []interface{} {
	out := make([]interface{}, 0, len(items))
	for _, item := range items {
		switch value := item.(type) {
		case dom.Domain:
			out = append(out, rewriteDisplayNameItems([]interface{}(value), columns))
		case []interface{}:
			if replacement, ok := displayNameColumnSearch(value, columns); ok {
				out = append(out, replacement)
				continue
			}
			out = append(out, rewriteDisplayNameItems(value, columns))
		default:
			out = append(out, item)
		}
	}
	return out
}

// displayNameColumnSearch returns the SQL match for one display_name leaf, or
// ok=false when the leaf is not one this rewrite covers.
//
// The leaf's operator is applied to every mapped column and the results are
// combined the way the reference combines its _rec_names_search leaves: a
// positive operator is a disjunction ("|"), a negated one a conjunction ("&").
func displayNameColumnSearch(leaf []interface{}, columns []string) (interface{}, bool) {
	if len(leaf) != 3 {
		return nil, false
	}
	if name, ok := leaf[0].(string); !ok || name != "display_name" {
		return nil, false
	}
	operator, ok := leaf[1].(string)
	if !ok {
		return nil, false
	}
	negative, positive := displayNameOperatorPolarity(operator)
	if !negative && !positive {
		return nil, false
	}
	switch operator {
	case "in", "not in":
		values, ok := leaf[2].([]interface{})
		if !ok || !displayNameStringList(values) {
			return nil, false
		}
	default:
		value, ok := leaf[2].(string)
		if !ok {
			return nil, false
		}
		// A wrapped substring value holding a component separator or a LIKE
		// wildcard can span the stored columns display_name is assembled from
		// ("Company, Contact", "[CODE] Name"), where a single-column match and
		// the computed display_name diverge; leave it for the exact fallback so
		// both paths return the same records. An anchored '=like'/'=ilike'
		// value is the pattern itself, which the reference applies per column
		// verbatim, so it is translated as-is.
		if isDisplayNameWildcardOperator(operator) && strings.ContainsAny(value, ",[]%_") {
			return nil, false
		}
	}
	if negative {
		return foldAnd(columns, operator, leaf[2]), true
	}
	return foldOr(columns, operator, leaf[2]), true
}

// displayNameOperatorPolarity reports whether the operator is one of the string
// operators this rewrite understands and whether the reference combines its
// per-column results with a conjunction (a negation) or a disjunction.
func displayNameOperatorPolarity(operator string) (negative, positive bool) {
	switch operator {
	case "=", "==", "like", "ilike", "=like", "=ilike", "in":
		return false, true
	case "!=", "<>", "not like", "not ilike", "not in":
		return true, true
	}
	return false, false
}

// isDisplayNameWildcardOperator reports whether the operator wraps its value
// as %value% and matches it against every column. The anchored '=like'/'=ilike'
// operators use the value as the pattern verbatim and are not wildcard
// matches in this sense, so the separator guard does not apply to them.
func isDisplayNameWildcardOperator(operator string) bool {
	switch operator {
	case "like", "ilike", "not like", "not ilike":
		return true
	}
	return false
}

// foldOr nests Odoo's binary "|" over one leaf per stored column, producing
// OR(column1 op v, OR(column2 op v, ...)).
func foldOr(columns []string, operator string, value interface{}) interface{} {
	return foldColumns("|", columns, operator, value)
}

// foldAnd nests Odoo's binary "&" the same way, producing
// AND(column1 op v, AND(column2 op v, ...)) for a negated leaf.
func foldAnd(columns []string, operator string, value interface{}) interface{} {
	return foldColumns("&", columns, operator, value)
}

func foldColumns(connector string, columns []string, operator string, value interface{}) interface{} {
	leaves := make([]interface{}, len(columns))
	for i, column := range columns {
		leaves[i] = displayNameColumnLeaf(column, operator, value)
	}
	return foldLeaves(connector, leaves)
}

// displayNameColumnLeaf builds one mapped column's match for a translated
// display_name leaf.
//
// The reference applies the leaf to every _rec_names_search column and, for a
// negated exact or list comparison, also keeps the rows whose column is NULL:
// `(col != v OR col IS NULL)`. godo's `!=`/`<>`/`not in` compile to a bare
// comparison with no NULL branch, so a NULL email or ref would drop a row from
// a negated display_name search where the reference keeps it. The branch is
// added explicitly for those operators; `not like`/`not ilike` already carry it
// in the compiler. The fallback evaluates the computed display_name, which is
// also what the added branch expresses, so the two agree for the mapped models.
func displayNameColumnLeaf(column, operator string, value interface{}) interface{} {
	leaf := []interface{}{column, operator, value}
	switch operator {
	case "!=", "<>", "not in":
		return []interface{}{"|", leaf, []interface{}{column, "=", nil}}
	}
	return leaf
}

// displayNameStringList reports whether a list operand is a set of non-empty
// strings. A list carrying "" or False matches a column with no plain string
// comparison in SQL, so it is left to the fallback rather than translated into
// SQL that might not return the reference's records.
func displayNameStringList(values []interface{}) bool {
	for _, item := range values {
		text, ok := item.(string)
		if !ok || text == "" {
			return false
		}
	}
	return true
}

func foldLeaves(connector string, leaves []interface{}) interface{} {
	if len(leaves) == 1 {
		return leaves[0]
	}
	return []interface{}{connector, leaves[0], foldLeaves(connector, leaves[1:])}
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
