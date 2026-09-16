-- Customer invoice report: print the customer's display name, not the raw
-- partner id (TECH-004d1b).
--
-- 000013 rendered {{.partner_id}}, which is the id account_move stores, so a
-- live invoice read "Customer: 25525". The report engine itself has no database
-- handle while rendering, so the HTML path now exposes a report-only
-- displayName template helper (internal/report/engine.go) that resolves a
-- many2one id against the related model. This migration rewrites the single
-- customer line 000013 installed and leaves the rest of its template alone.
-- 000013 is not edited because it is already applied on the dev database.
UPDATE ir_actions_report
SET template = replace(
        template,
        'Customer: {{.partner_id}}',
        'Customer: {{displayName "res.partner" .partner_id}}'
    )
WHERE report_name = 'account.report_invoice'
  AND model = 'account.move'
  AND template LIKE '%Customer: {{.partner_id}}%';
