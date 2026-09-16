-- Revert the customer line to the raw partner id 000013 installed.
UPDATE ir_actions_report
SET template = replace(
        template,
        'Customer: {{displayName "res.partner" .partner_id}}',
        'Customer: {{.partner_id}}'
    )
WHERE report_name = 'account.report_invoice'
  AND model = 'account.move'
  AND template LIKE '%Customer: {{displayName "res.partner" .partner_id}}%';
