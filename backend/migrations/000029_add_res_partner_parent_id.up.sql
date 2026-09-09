-- Partner hierarchy. The domain parser already implements Odoo's child_of and
-- parent_of with recursive CTEs over a parent_id column, but res_partner had no
-- such column, so ["id", "child_of", N] failed with
-- `column child.parent_id does not exist` while the pinned Odoo 18 reference
-- (where res.partner.parent_id is a many2one to res.partner) returns the record.
ALTER TABLE res_partner
    ADD COLUMN IF NOT EXISTS parent_id INTEGER REFERENCES res_partner(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS idx_res_partner_parent_id ON res_partner(parent_id);
