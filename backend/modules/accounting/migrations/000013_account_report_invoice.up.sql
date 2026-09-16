-- Customer invoice report action (TECH-004d1).
--
-- The template is a Go text/template evaluated by internal/report's HTML path.
-- operations.Read is called with no field list, so a move's line_ids one2many
-- arrives as the child table's columns and the template can range over it
-- directly, exactly as row id 8 ('VIP Partner PDF') does for res.partner.
INSERT INTO ir_actions_report (
    name,
    model,
    report_type,
    report_name,
    template,
    print_report_name,
    multi,
    binding_model,
    binding_type,
    active
)
SELECT
    'Invoice',
    'account.move',
    'html',
    'account.report_invoice',
    $tmpl$<!DOCTYPE html>
<html>
<head>
    <meta charset="utf-8"/>
    <title>{{.report.Name}}</title>
    <style>
        body { font-family: Helvetica, Arial, sans-serif; color: #212529; margin: 24px; }
        h1 { font-size: 20px; margin: 0 0 2px; }
        .meta { color: #555; margin: 0 0 18px; }
        table { border-collapse: collapse; width: 100%; }
        th, td { border: 1px solid #ced4da; padding: 6px 8px; text-align: left; }
        th { background: #f1f3f5; }
        .num { text-align: right; }
        tfoot td { font-weight: bold; }
    </style>
</head>
<body>
{{range .records}}
    <h1>Invoice {{.name}}</h1>
    <p class="meta">
        Customer: {{.partner_id}}<br/>
        Invoice date: {{formatDate .invoice_date}}
    </p>
    <table>
        <thead>
            <tr>
                <th>Description</th>
                <th class="num">Quantity</th>
                <th class="num">Unit price</th>
                <th class="num">Discount</th>
                <th class="num">Amount</th>
            </tr>
        </thead>
        <tbody>
            {{range .line_ids}}
            <tr>
                <td>{{.name}}</td>
                <td class="num">{{formatNumber .quantity}}</td>
                <td class="num">{{formatNumber .price_unit}}</td>
                <td class="num">{{formatNumber .discount}}</td>
                <td class="num">{{formatNumber .price_subtotal}}</td>
            </tr>
            {{end}}
        </tbody>
        <tfoot>
            <tr>
                <td colspan="4">Untaxed amount</td>
                <td class="num">{{formatNumber .amount_untaxed}}</td>
            </tr>
            <tr>
                <td colspan="4">Total</td>
                <td class="num">{{formatNumber .amount_total}}</td>
            </tr>
        </tfoot>
    </table>
{{end}}
</body>
</html>$tmpl$,
    'Invoice',
    FALSE,
    'account.move',
    'report',
    TRUE
WHERE NOT EXISTS (
    SELECT 1 FROM ir_actions_report WHERE report_name = 'account.report_invoice'
);
