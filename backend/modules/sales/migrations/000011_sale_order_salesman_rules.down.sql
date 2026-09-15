-- SEC-002b: restore the state before 000011 -- remove the two sale.order
-- rules this migration added and put back the single inert rule (and its
-- ir_model_data xmlid) that the module data used to declare.

DELETE FROM rule_group_rel
WHERE rule_id IN (
    SELECT r.id
    FROM ir_rule r
    JOIN ir_model m ON m.id = r.model_id
    WHERE m.model = 'sale.order'
      AND r.name IN ('Personal Orders', 'All Orders')
);

DELETE FROM ir_rule
WHERE name IN ('Personal Orders', 'All Orders')
  AND model_id IN (SELECT id FROM ir_model WHERE model = 'sale.order');

INSERT INTO ir_rule (name, model_id, domain_force, groups, active, global)
SELECT 'Sale Order: User sees own orders', m.id,
       '[["user_id", "=", user.id]]',
       NULL, true, false
FROM ir_model m
WHERE m.model = 'sale.order'
  AND NOT EXISTS (
      SELECT 1 FROM ir_rule r
      WHERE r.name = 'Sale Order: User sees own orders' AND r.model_id = m.id
  );

INSERT INTO ir_model_data (module, name, model, res_id)
SELECT 'sales', 'rule_sale_order_user', 'ir.rule', r.id
FROM ir_rule r
JOIN ir_model m ON m.id = r.model_id
WHERE m.model = 'sale.order'
  AND r.name = 'Sale Order: User sees own orders'
  AND NOT EXISTS (
      SELECT 1 FROM ir_model_data d
      WHERE d.module = 'sales' AND d.name = 'rule_sale_order_user'
  );
