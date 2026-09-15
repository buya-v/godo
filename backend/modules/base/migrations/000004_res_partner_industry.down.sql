-- Reverse ORM-007b: drop the industry_id column, the seeded xmlids and the
-- res.partner.industry table the up migration created.
DELETE FROM ir_model_data
WHERE module = 'base'
  AND name IN (
    'res_partner_industry_A', 'res_partner_industry_B', 'res_partner_industry_C',
    'res_partner_industry_D', 'res_partner_industry_E', 'res_partner_industry_F',
    'res_partner_industry_G', 'res_partner_industry_H', 'res_partner_industry_I',
    'res_partner_industry_J', 'res_partner_industry_K', 'res_partner_industry_L',
    'res_partner_industry_M', 'res_partner_industry_N', 'res_partner_industry_O',
    'res_partner_industry_P', 'res_partner_industry_Q', 'res_partner_industry_R',
    'res_partner_industry_S', 'res_partner_industry_T', 'res_partner_industry_U'
  );

ALTER TABLE res_partner DROP COLUMN IF EXISTS industry_id;

DROP TABLE IF EXISTS res_partner_industry;
