-- SEC-002b: the sale.order salesman record rules the pinned Odoo 18 reference
-- defines in sales_team. A salesman sees their own orders and the unassigned
-- ones; a sale manager sees every order.
--
-- Before this migration godo shipped a single sale.order rule, 'Sale Order:
-- User sees own orders' (xmlid sales.rule_sale_order_user), with no groups and
-- global=false. godo's rule checker applies a non-global rule only to users in
-- one of its groups, so that rule restricted nobody -- a salesman saw every
-- order. It is deleted here (its rule_group_rel rows, its ir_rule row and its
-- ir_model_data xmlid), and the module data no longer declares it.
--
-- The reference declares four sale.order ir.rule rows. Two are reproduced here,
-- bound to the groups godo keeps in base in place of the reference's sales_team
-- module (godo has no implied-groups relation, so each group carries the
-- effective set of the reference's implied chain):
--
--   'Personal Orders' -> base.group_sale_salesman ("User: Own Documents Only")
--       ["|", ["user_id", "=", "user.id"], ["user_id", "=", false]]
--       godo's domain_force is JSON, so the acting user is the string "user.id";
--       its evaluator resolves that string to the current uid (a bare user.id
--       is not a JSON token and makes ParseString drop the whole rule).
--   'All Orders'      -> base.group_sale_manager ("Administrator")
--       [["id", ">", 0]]  (always true; the reference writes [(1,'=',1)] for
--                          sales_team.group_sale_salesman_all_leads and its
--                          manager group implies that all-leads group)
--
-- The reference's other two rules are deliberately not copied and are recorded
-- as open work:
--   'Sale Order Multi-Company' is a global rule
--       (['|', ('company_id','=',False), ('company_id','in',company_ids)])
--       and belongs to SEC-004's multi-company isolation.
--   'Portal Sale Orders' is a non-global rule for base.group_portal, which
--       godo does not model in this module's security data.
--
-- The group ids are resolved through ir_model_data and the model through
-- ir_model so the migration works whatever physical ids the rows have. Each
-- insert is skipped when a rule of that name already exists on the model, so
-- the migration is safe to re-run.

-- Remove the inert, group-less rule. Its relation rows go first, then the rule,
-- then the module-data entry that would otherwise point at a missing row.
DELETE FROM rule_group_rel
WHERE rule_id IN (
    SELECT r.id
    FROM ir_rule r
    JOIN ir_model m ON m.id = r.model_id
    WHERE m.model = 'sale.order'
      AND r.name = 'Sale Order: User sees own orders'
);

DELETE FROM ir_rule
WHERE name = 'Sale Order: User sees own orders'
  AND model_id IN (SELECT id FROM ir_model WHERE model = 'sale.order');

DELETE FROM ir_model_data
WHERE module = 'sales'
  AND name = 'rule_sale_order_user'
  AND model = 'ir.rule';

INSERT INTO ir_rule (name, model_id, domain_force, groups, active, global)
SELECT 'Personal Orders', m.id,
       '["|", ["user_id", "=", "user.id"], ["user_id", "=", false]]',
       ARRAY[d.res_id], true, false
FROM ir_model m
JOIN ir_model_data d
  ON d.module = 'base'
 AND d.name = 'group_sale_salesman'
 AND d.model = 'res.groups'
WHERE m.model = 'sale.order'
  AND NOT EXISTS (
      SELECT 1 FROM ir_rule r
      WHERE r.name = 'Personal Orders' AND r.model_id = m.id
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
WHERE m.model = 'sale.order' AND r.name = 'Personal Orders'
ON CONFLICT (rule_id, group_id) DO NOTHING;

INSERT INTO ir_rule (name, model_id, domain_force, groups, active, global)
SELECT 'All Orders', m.id,
       '[["id", ">", 0]]',
       ARRAY[d.res_id], true, false
FROM ir_model m
JOIN ir_model_data d
  ON d.module = 'base'
 AND d.name = 'group_sale_manager'
 AND d.model = 'res.groups'
WHERE m.model = 'sale.order'
  AND NOT EXISTS (
      SELECT 1 FROM ir_rule r
      WHERE r.name = 'All Orders' AND r.model_id = m.id
  );

INSERT INTO rule_group_rel (rule_id, group_id)
SELECT r.id, g.res_id
FROM ir_rule r
JOIN ir_model m ON m.id = r.model_id
JOIN ir_model_data g
  ON g.module = 'base'
 AND g.name = 'group_sale_manager'
 AND g.model = 'res.groups'
WHERE m.model = 'sale.order' AND r.name = 'All Orders'
ON CONFLICT (rule_id, group_id) DO NOTHING;
