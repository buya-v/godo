-- res.partner's stored complete_name and the _rec_names_search columns.
-- Odoo 18 stores complete_name (res_partner.py `_compute_complete_name`) and
-- routes a display_name search through _rec_names_search =
-- (complete_name, email, ref, vat, company_registry). godo had no stored
-- complete_name and searched only the SQL path's name/parent_id.name columns,
-- so a display_name ilike on an email/ref/vat fragment found nothing, and a
-- contact under a two-level chain (company > address > person) was missed
-- because parent_id.name is the address, not the commercial company's name.
-- Backfill walks the same ancestor chain as partnerParentPrefix: the nearest
-- is_company ancestor, else the direct parent's name.
ALTER TABLE res_partner
    ADD COLUMN IF NOT EXISTS complete_name VARCHAR(255);
ALTER TABLE res_partner
    ADD COLUMN IF NOT EXISTS ref VARCHAR(255);
ALTER TABLE res_partner
    ADD COLUMN IF NOT EXISTS vat VARCHAR(255);
ALTER TABLE res_partner
    ADD COLUMN IF NOT EXISTS company_registry VARCHAR(255);

CREATE INDEX IF NOT EXISTS idx_res_partner_complete_name ON res_partner(complete_name);

WITH RECURSIVE ancestors AS (
    SELECT r.id AS root_id,
           p.id AS ancestor_id,
           p.name AS ancestor_name,
           p.is_company AS ancestor_is_company,
           p.parent_id AS ancestor_parent_id,
           1 AS depth
    FROM res_partner r
    JOIN res_partner p ON p.id = r.parent_id
    UNION ALL
    SELECT a.root_id,
           p.id,
           p.name,
           p.is_company,
           p.parent_id,
           a.depth + 1
    FROM ancestors a
    JOIN res_partner p ON p.id = a.ancestor_parent_id
    WHERE a.depth < 32
),
nearest_company AS (
    SELECT DISTINCT ON (root_id) root_id, ancestor_name
    FROM ancestors
    WHERE ancestor_is_company IS TRUE
    ORDER BY root_id, depth
),
nearest_ancestor AS (
    SELECT DISTINCT ON (root_id) root_id, ancestor_name
    FROM ancestors
    ORDER BY root_id, depth
),
prefix AS (
    SELECT a.root_id,
           COALESCE(c.ancestor_name, a.ancestor_name) AS prefix_name
    FROM nearest_ancestor a
    LEFT JOIN nearest_company c ON c.root_id = a.root_id
)
UPDATE res_partner r
SET complete_name = CASE
        WHEN r.is_company IS TRUE OR r.parent_id IS NULL
            THEN btrim(COALESCE(r.name, ''))
        ELSE btrim(COALESCE(p.prefix_name, '') || ', ' || COALESCE(r.name, ''))
    END
FROM prefix p
WHERE p.root_id = r.id;

-- Companies, parentless partners and rows whose parent_id dangles get the bare
-- name, matching partnerDisplayName's no-parent branch.
UPDATE res_partner
SET complete_name = btrim(COALESCE(name, ''))
WHERE complete_name IS NULL;
