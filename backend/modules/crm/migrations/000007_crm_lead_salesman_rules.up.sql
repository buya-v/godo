-- MAIL-001h: the crm.lead salesman record rules the pinned Odoo 18 reference
-- defines in sales_team. A salesman sees their own leads and the unassigned
-- ones; a sale manager sees every lead.
--
-- The reference declares three crm.lead ir.rule rows. Two are reproduced here,
-- bound to the groups godo keeps in base in place of the reference's sales_team
-- module (godo has no implied-groups relation, so each group carries the
-- effective set of the reference's implied chain):
--
--   'Personal Leads' -> base.group_sale_salesman ("User: Own Documents Only")
--       ["|", ["user_id", "=", "user.id"], ["user_id", "=", false]]
--       godo's domain_force is JSON, so the acting user is the string "user.id";
--       its evaluator resolves that string to the current uid (a bare user.id
--       is not a JSON token and makes ParseString drop the whole rule).
--   'All Leads'      -> base.group_sale_manager ("Administrator")
--       [["id", ">", 0]]  (always true; the reference writes [(1,'=',1)] and
--                          its manager group implies all-leads)
--
-- The reference's third rule, the global 'CRM Lead Multi-Company'
-- ([["company_id", "in", company_ids + [False]]]), belongs to SEC-004's
-- multi-company isolation and is deliberately not copied.
--
-- The group ids are resolved through ir_model_data and the model through
-- ir_model so the migration works whatever physical ids the rows have. Each
-- insert is skipped when a rule of that name already exists on the model, so
-- the migration is safe to re-run.

INSERT INTO ir_rule (name, model_id, domain_force, groups, active, global)
SELECT 'Personal Leads', m.id,
       '["|", ["user_id", "=", "user.id"], ["user_id", "=", false]]',
       ARRAY[d.res_id], true, false
FROM ir_model m
JOIN ir_model_data d
  ON d.module = 'base'
 AND d.name = 'group_sale_salesman'
 AND d.model = 'res.groups'
WHERE m.model = 'crm.lead'
  AND NOT EXISTS (
      SELECT 1 FROM ir_rule r
      WHERE r.name = 'Personal Leads' AND r.model_id = m.id
  );

-- godo's rule loader reads a rule's groups from ir_rule.groups and from
-- rule_group_rel, so the relation row is written too (Odoo's own layout).
INSERT INTO rule_group_rel (rule_id, group_id)
SELECT r.id, g.res_id
FROM ir_rule r
JOIN ir_model m ON m.id = r.model_id
JOIN ir_model_data g
  ON g.module = 'base'
 AND g.name = 'group_sale_salesman'
 AND g.model = 'res.groups'
WHERE m.model = 'crm.lead' AND r.name = 'Personal Leads'
ON CONFLICT (rule_id, group_id) DO NOTHING;

INSERT INTO ir_rule (name, model_id, domain_force, groups, active, global)
SELECT 'All Leads', m.id,
       '[["id", ">", 0]]',
       ARRAY[d.res_id], true, false
FROM ir_model m
JOIN ir_model_data d
  ON d.module = 'base'
 AND d.name = 'group_sale_manager'
 AND d.model = 'res.groups'
WHERE m.model = 'crm.lead'
  AND NOT EXISTS (
      SELECT 1 FROM ir_rule r
      WHERE r.name = 'All Leads' AND r.model_id = m.id
  );

INSERT INTO rule_group_rel (rule_id, group_id)
SELECT r.id, g.res_id
FROM ir_rule r
JOIN ir_model m ON m.id = r.model_id
JOIN ir_model_data g
  ON g.module = 'base'
 AND g.name = 'group_sale_manager'
 AND g.model = 'res.groups'
WHERE m.model = 'crm.lead' AND r.name = 'All Leads'
ON CONFLICT (rule_id, group_id) DO NOTHING;
