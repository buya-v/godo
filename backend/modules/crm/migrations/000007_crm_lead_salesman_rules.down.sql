-- MAIL-001h: remove the two crm.lead record rules added by 000007.
DELETE FROM ir_rule
WHERE name IN ('Personal Leads', 'All Leads')
  AND model_id IN (SELECT id FROM ir_model WHERE model = 'crm.lead');
