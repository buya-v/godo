package models

import (
	"context"
	"fmt"
	"strings"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
)

// res.partner's commercial fields are delegated to a contact's commercial
// partner -- the nearest is_company ancestor -- as the pinned Odoo 18 reference
// does in _commercial_fields / _commercial_sync_from_company /
// _commercial_sync_to_children, driven from _fields_sync after create() and
// write(). godo keeps them as plain columns and has no commercial_partner_id,
// so the delegation is registered as create/write hooks instead of related
// fields:
//
//   - a contact created with parent_id copies both fields from its company;
//   - re-parenting a contact copies both fields from the new commercial partner
//     and pushes them down to that contact's own contacts;
//   - writing a commercial field on a commercial entity (a company, or a
//     parentless contact) propagates the written field to its non-company
//     descendants.
//
// industry_id is the third entry of the reference's _commercial_fields(): it is
// a many2one to res.partner.industry, which base ships with seeded industries.
var resPartnerCommercialFields = []string{"vat", "company_registry", "industry_id"}

func init() {
	// The create-time copy runs as a create-time default (before the INSERT)
	// rather than a create-post hook: res.partner already carries a create-post
	// hook installed at runtime by the mail module's auto-follow wiring, and the
	// single-slot registry lets that later registration win. Deriving the values
	// before the INSERT also matches the reference, where the create writes the
	// delegated values directly.
	operations.RegisterCreateDefaults("res.partner", resPartnerCreateCommercialDefaults)
	operations.RegisterWritePost("res.partner", resPartnerSyncCommercialOnWrite)
}

// resPartnerCreateCommercialDefaults fills a new contact's commercial fields
// from its commercial partner, mirroring the create-time branch of
// _fields_sync (res.partner._commercial_sync_from_company). It is a no-op for a
// company (whose commercial partner is itself) and for a parentless record.
func resPartnerCreateCommercialDefaults(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, values map[string]interface{}) error {
	if isCompany, _ := values["is_company"].(bool); isCompany {
		return nil
	}
	parentID, ok := resPartnerRefID(values["parent_id"])
	if !ok || parentID <= 0 {
		return nil
	}
	fields, err := resPartnerCommercialPartnerValues(ctx, dbPool, parentID)
	if err != nil {
		return err
	}
	for _, field := range resPartnerCommercialFields {
		values[field] = fields[field]
	}
	return nil
}

// resPartnerCommercialPartnerValues resolves the commercial partner of
// parentID -- the nearest is_company ancestor, or the topmost parentless
// contact -- and returns its commercial fields keyed by column name. An unset
// field stays nil (SQL NULL), as the reference reads it back as False rather
// than "".
func resPartnerCommercialPartnerValues(ctx context.Context, dbPool *db.Pool, parentID int64) (map[string]interface{}, error) {
	var vat, companyRegistry *string
	var industryID *int64
	err := dbPool.QueryRow(ctx, `
WITH RECURSIVE chain(cur, depth) AS (
    SELECT id, 0 FROM res_partner WHERE id = $1
    UNION ALL
    SELECT p.parent_id, c.depth + 1
    FROM chain c JOIN res_partner p ON p.id = c.cur
    WHERE NOT COALESCE(p.is_company, false) AND p.parent_id IS NOT NULL AND c.depth < 100
)
SELECT p.vat, p.company_registry, p.industry_id
FROM res_partner p
WHERE p.id = (SELECT cur FROM chain ORDER BY depth DESC LIMIT 1)`, parentID).Scan(&vat, &companyRegistry, &industryID)
	if err != nil {
		return nil, fmt.Errorf("resolve commercial partner of res.partner %d: %w", parentID, err)
	}
	return map[string]interface{}{
		"vat":              nullableString(vat),
		"company_registry": nullableString(companyRegistry),
		"industry_id":      nullableInt64(industryID),
	}, nil
}

// nullableString turns a scanned nullable text column into a create value:
// nil for NULL, the string otherwise.
func nullableString(value *string) interface{} {
	if value == nil {
		return nil
	}
	return *value
}

// nullableInt64 is nullableString for an integer (many2one) column.
func nullableInt64(value *int64) interface{} {
	if value == nil {
		return nil
	}
	return *value
}

// resPartnerRefID coerces a many2one value from the several shapes the REST and
// JSON-RPC decoders produce.
func resPartnerRefID(raw interface{}) (int64, bool) {
	switch v := raw.(type) {
	case int:
		return int64(v), true
	case int32:
		return int64(v), true
	case int64:
		return v, true
	case float64:
		return int64(v), true
	case float32:
		return int64(v), true
	}
	return 0, false
}

// resPartnerSyncCommercialOnWrite mirrors the write() branch of _fields_sync.
func resPartnerSyncCommercialOnWrite(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, model string, ids []int64, values map[string]interface{}) error {
	_, parentChanged := values["parent_id"]

	reparented := []int64(nil)
	if parentChanged {
		// A new parent delegates its commercial fields to the record; the
		// record then hands the whole set down to its own contacts.
		if err := resPartnerCopyCommercialFromPartner(ctx, dbPool, ids); err != nil {
			return err
		}
		var err error
		if reparented, err = resPartnerContactIDs(ctx, dbPool, ids); err != nil {
			return err
		}
	}

	written := make([]string, 0, len(resPartnerCommercialFields))
	for _, field := range resPartnerCommercialFields {
		if _, ok := values[field]; ok {
			written = append(written, field)
		}
	}

	if len(written) > 0 {
		entities, err := resPartnerCommercialEntityIDs(ctx, dbPool, ids)
		if err != nil {
			return err
		}
		for _, id := range entities {
			if err := resPartnerPropagateCommercial(ctx, dbPool, id, written); err != nil {
				return err
			}
		}
	}

	for _, id := range reparented {
		if err := resPartnerPropagateCommercial(ctx, dbPool, id, resPartnerCommercialFields); err != nil {
			return err
		}
	}
	return nil
}

// resPartnerCopyCommercialFromPartner overwrites each record's commercial
// fields with its commercial partner's values. A record that is its own
// commercial partner -- a company, or a parentless contact -- is left
// untouched, matching _commercial_sync_from_company's commercial_partner != self
// guard.
func resPartnerCopyCommercialFromPartner(ctx context.Context, dbPool *db.Pool, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	assignments := make([]string, 0, len(resPartnerCommercialFields)+1)
	for _, field := range resPartnerCommercialFields {
		assignments = append(assignments, fmt.Sprintf("%s = cp.%s", field, field))
	}
	assignments = append(assignments, "write_date = (now() AT TIME ZONE 'UTC')")
	query := fmt.Sprintf(`
WITH RECURSIVE chain(id, cur, depth) AS (
    SELECT p.id, p.id, 0 FROM res_partner p WHERE p.id = ANY($1)
    UNION ALL
    SELECT c.id, p.parent_id, c.depth + 1
    FROM chain c JOIN res_partner p ON p.id = c.cur
    WHERE NOT COALESCE(p.is_company, false) AND p.parent_id IS NOT NULL AND c.depth < 100
),
resolved AS (
    SELECT DISTINCT ON (id) id, cur
    FROM chain
    WHERE id <> cur
    ORDER BY id, depth DESC
)
UPDATE res_partner target
SET %s
FROM resolved r JOIN res_partner cp ON cp.id = r.cur
WHERE target.id = r.id`, strings.Join(assignments, ", "))
	if _, err := dbPool.Exec(ctx, query, ids); err != nil {
		return fmt.Errorf("sync res.partner commercial fields from commercial partner: %w", err)
	}
	return nil
}

// resPartnerContactIDs returns the written ids that are contacts (not companies
// with a parent), i.e. records whose commercial fields come from an ancestor.
func resPartnerContactIDs(ctx context.Context, dbPool *db.Pool, ids []int64) ([]int64, error) {
	return resPartnerIDQuery(ctx, dbPool, `
SELECT id FROM res_partner
WHERE id = ANY($1) AND NOT COALESCE(is_company, false) AND parent_id IS NOT NULL`, ids)
}

// resPartnerCommercialEntityIDs returns the written ids that are their own
// commercial partner: a company, or a parentless contact.
func resPartnerCommercialEntityIDs(ctx context.Context, dbPool *db.Pool, ids []int64) ([]int64, error) {
	return resPartnerIDQuery(ctx, dbPool, `
SELECT id FROM res_partner
WHERE id = ANY($1) AND (COALESCE(is_company, false) OR parent_id IS NULL)`, ids)
}

func resPartnerIDQuery(ctx context.Context, dbPool *db.Pool, sql string, ids []int64) ([]int64, error) {
	rows, err := dbPool.Query(ctx, sql, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// resPartnerPropagateCommercial writes the named fields from the root record to
// every non-company descendant, matching _commercial_sync_to_children: a child
// company neither receives the values nor has its own children traversed.
func resPartnerPropagateCommercial(ctx context.Context, dbPool *db.Pool, rootID int64, fields []string) error {
	if len(fields) == 0 {
		return nil
	}
	assignments := make([]string, 0, len(fields)+1)
	assignments = append(assignments, "write_date = (now() AT TIME ZONE 'UTC')")
	for _, field := range fields {
		assignments = append(assignments, field+" = root."+field)
	}
	sql := fmt.Sprintf(`
WITH RECURSIVE descendants(id) AS (
    SELECT c.id FROM res_partner c WHERE c.parent_id = $1 AND NOT COALESCE(c.is_company, false)
    UNION ALL
    SELECT c.id FROM res_partner c JOIN descendants d ON c.parent_id = d.id WHERE NOT COALESCE(c.is_company, false)
)
UPDATE res_partner target
SET %s
FROM res_partner root
WHERE root.id = $1 AND target.id IN (SELECT id FROM descendants)`, strings.Join(assignments, ", "))
	if _, err := dbPool.Exec(ctx, sql, rootID); err != nil {
		return fmt.Errorf("propagate res.partner commercial fields to descendants: %w", err)
	}
	return nil
}
