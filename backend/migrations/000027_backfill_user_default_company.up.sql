-- Give existing users a deterministic default company when one exists.
-- This preserves explicitly configured companies and makes the new membership
-- relation usable for legacy databases created before multi-company support.
UPDATE res_users u
SET company_id = c.id
FROM (SELECT id FROM res_company WHERE active = TRUE ORDER BY id LIMIT 1) c
WHERE u.company_id IS NULL;

INSERT INTO res_users_company_rel (user_id, company_id)
SELECT id, company_id FROM res_users
WHERE company_id IS NOT NULL
ON CONFLICT DO NOTHING;
