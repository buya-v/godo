CREATE TABLE IF NOT EXISTS res_users_company_rel (
    user_id BIGINT NOT NULL REFERENCES res_users(id) ON DELETE CASCADE,
    company_id BIGINT NOT NULL REFERENCES res_company(id) ON DELETE CASCADE,
    PRIMARY KEY (user_id, company_id)
);

CREATE INDEX IF NOT EXISTS idx_res_users_company_rel_company
    ON res_users_company_rel(company_id);

-- Existing users retain access to their configured default company.
INSERT INTO res_users_company_rel (user_id, company_id)
SELECT id, company_id FROM res_users
WHERE company_id IS NOT NULL
ON CONFLICT DO NOTHING;
