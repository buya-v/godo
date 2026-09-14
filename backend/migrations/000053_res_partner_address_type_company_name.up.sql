-- res.partner's address `type` and `company_name`, the two fields
-- _get_complete_name reads (odoo/addons/base/models/res_partner.py):
--
--   type         selection 'Address Type' -- contact / invoice / delivery /
--                other -- default 'contact'
--   company_name char 'Company Name'
--
-- godo had neither field, so the reference's branch that names a nameless
-- partner of a displayed type (invoice/delivery/other) after that type could
-- not fire. Existing rows are of the default type, so their complete_name is
-- unchanged; `type` is backfilled to 'contact' explicitly and the column
-- default keeps a create that omits it on the reference's default.
ALTER TABLE res_partner
    ADD COLUMN IF NOT EXISTS type VARCHAR(50) DEFAULT 'contact';
ALTER TABLE res_partner
    ADD COLUMN IF NOT EXISTS company_name VARCHAR(255);

UPDATE res_partner SET type = 'contact' WHERE type IS NULL;
