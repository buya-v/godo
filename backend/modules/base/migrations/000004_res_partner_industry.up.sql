-- ORM-007b: res.partner.industry and res.partner.industry_id as a commercial
-- field.
--
-- The pinned Odoo 18 reference's res.partner._commercial_fields() lists
-- ('vat', 'company_registry', 'industry_id'): the first two were delegated by
-- godo, but godo had no res.partner.industry model and no industry_id field.
-- This creates the table, adds the many2one column and seeds the reference's
-- 21 industries under their base.res_partner_industry_<A..U> xmlids.
--
-- The ids, names, full names and xmlids below are measured read-only from the
-- pinned reference itself (res.partner.industry search_read and its
-- ir.model.data rows), so a client that resolves base.res_partner_industry_C
-- gets the same industry on both sides. The reference's ids are 1..21 in A..U
-- order; the explicit-id insert mirrors that and setval keeps a later insert
-- from colliding with a seeded id.
CREATE TABLE IF NOT EXISTS res_partner_industry (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255),
    full_name VARCHAR(255),
    active BOOLEAN DEFAULT TRUE
);

ALTER TABLE res_partner ADD COLUMN IF NOT EXISTS industry_id INTEGER
    REFERENCES res_partner_industry(id) ON DELETE SET NULL;

INSERT INTO res_partner_industry (id, name, full_name, active) VALUES
    (1,  'Agriculture',              'A - AGRICULTURE, FORESTRY AND FISHING', TRUE),
    (2,  'Mining',                   'B - MINING AND QUARRYING', TRUE),
    (3,  'Manufacturing',            'C - MANUFACTURING', TRUE),
    (4,  'Energy supply',            'D - ELECTRICITY, GAS, STEAM AND AIR CONDITIONING SUPPLY', TRUE),
    (5,  'Water supply',             'E - WATER SUPPLY; SEWERAGE, WASTE MANAGEMENT AND REMEDIATION ACTIVITIES', TRUE),
    (6,  'Construction',             'F - CONSTRUCTION', TRUE),
    (7,  'Wholesale/Retail',         'G - WHOLESALE AND RETAIL TRADE; REPAIR OF MOTOR VEHICLES AND MOTORCYCLES', TRUE),
    (8,  'Transportation/Logistics', 'H - TRANSPORTATION AND STORAGE', TRUE),
    (9,  'Food/Hospitality',         'I - ACCOMMODATION AND FOOD SERVICE ACTIVITIES', TRUE),
    (10, 'IT/Communication',         'J - INFORMATION AND COMMUNICATION', TRUE),
    (11, 'Finance/Insurance',        'K - FINANCIAL AND INSURANCE ACTIVITIES', TRUE),
    (12, 'Real Estate',              'L - REAL ESTATE ACTIVITIES', TRUE),
    (13, 'Scientific',               'M - PROFESSIONAL, SCIENTIFIC AND TECHNICAL ACTIVITIES', TRUE),
    (14, 'Administrative/Utilities', 'N - ADMINISTRATIVE AND SUPPORT SERVICE ACTIVITIES', TRUE),
    (15, 'Public Administration',    'O - PUBLIC ADMINISTRATION AND DEFENCE; COMPULSORY SOCIAL SECURITY', TRUE),
    (16, 'Education',                'P - EDUCATION', TRUE),
    (17, 'Health/Social',            'Q - HUMAN HEALTH AND SOCIAL WORK ACTIVITIES', TRUE),
    (18, 'Entertainment',            'R - ARTS, ENTERTAINMENT AND RECREATION', TRUE),
    (19, 'Other Services',           'S - OTHER SERVICE ACTIVITIES', TRUE),
    (20, 'Households',               'T - ACTIVITIES OF HOUSEHOLDS AS EMPLOYERS; UNDIFFERENTIATED GOODS- AND SERVICES-PRODUCING ACTIVITIES OF HOUSEHOLDS FOR OWN USE', TRUE),
    (21, 'Extraterritorial',         'U - ACTIVITIES OF EXTRATERRITORIAL ORGANISATIONS AND BODIES', TRUE)
ON CONFLICT (id) DO NOTHING;

SELECT setval(
    pg_get_serial_sequence('res_partner_industry', 'id'),
    GREATEST((SELECT COALESCE(MAX(id), 1) FROM res_partner_industry), 1)
);

INSERT INTO ir_model_data (module, name, model, res_id) VALUES
    ('base', 'res_partner_industry_A', 'res.partner.industry', 1),
    ('base', 'res_partner_industry_B', 'res.partner.industry', 2),
    ('base', 'res_partner_industry_C', 'res.partner.industry', 3),
    ('base', 'res_partner_industry_D', 'res.partner.industry', 4),
    ('base', 'res_partner_industry_E', 'res.partner.industry', 5),
    ('base', 'res_partner_industry_F', 'res.partner.industry', 6),
    ('base', 'res_partner_industry_G', 'res.partner.industry', 7),
    ('base', 'res_partner_industry_H', 'res.partner.industry', 8),
    ('base', 'res_partner_industry_I', 'res.partner.industry', 9),
    ('base', 'res_partner_industry_J', 'res.partner.industry', 10),
    ('base', 'res_partner_industry_K', 'res.partner.industry', 11),
    ('base', 'res_partner_industry_L', 'res.partner.industry', 12),
    ('base', 'res_partner_industry_M', 'res.partner.industry', 13),
    ('base', 'res_partner_industry_N', 'res.partner.industry', 14),
    ('base', 'res_partner_industry_O', 'res.partner.industry', 15),
    ('base', 'res_partner_industry_P', 'res.partner.industry', 16),
    ('base', 'res_partner_industry_Q', 'res.partner.industry', 17),
    ('base', 'res_partner_industry_R', 'res.partner.industry', 18),
    ('base', 'res_partner_industry_S', 'res.partner.industry', 19),
    ('base', 'res_partner_industry_T', 'res.partner.industry', 20),
    ('base', 'res_partner_industry_U', 'res.partner.industry', 21)
ON CONFLICT (module, name) DO UPDATE
    SET model = EXCLUDED.model, res_id = EXCLUDED.res_id;
