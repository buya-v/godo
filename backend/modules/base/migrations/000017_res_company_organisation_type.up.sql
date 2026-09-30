-- REF-001j: res.company.organisation_type, a deliberate godo-only
-- classification of the scoping entity as a company, a government body or a
-- non-governmental institution.
--
-- The pinned Odoo 18 reference declares 161 fields on res.company and none
-- classifies the organisation (its only type-ish field is terms_type, invoice
-- terms), so this is a recorded godo extension rather than a parity field, in
-- the same register as product.product.margin. There is no reference
-- vocabulary to copy; the options below are godo's own and are declared in the
-- registry (res_company_model.go) so an out-of-range value is rejected on
-- create and write.
--
-- Existing rows are backfilled to 'company' before anything else applies to
-- the column: every row predates the classification and was created under the
-- old single-meaning "Company" term, so 'company' is the safe default. The
-- ADD COLUMN is guarded and the UPDATE is scoped to NULL, so a fresh install
-- and an upgraded database reach the same state.

ALTER TABLE res_company ADD COLUMN IF NOT EXISTS organisation_type VARCHAR(50);

UPDATE res_company SET organisation_type = 'company' WHERE organisation_type IS NULL;

COMMENT ON COLUMN res_company.organisation_type IS 'Organisation type (godo extension; company, government, ngo, other)';
