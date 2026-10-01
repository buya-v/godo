#!/usr/bin/env bash
# Purge godo's own differential-test residue from the pinned Odoo reference.
#
# WHY THIS EXISTS, AND WHY IT USES SQL RATHER THAN THE ORM
# -------------------------------------------------------
# The stock differential tests (internal/compatdiff/stock_*_differential_test.go)
# seed pickings named with seedPrefix "ZQ7Diff" and then VALIDATE them, because
# validating is the behaviour under comparison. Odoo then refuses to delete
# them: stock.picking.unlink on a 'done' picking raises
#
#   You cannot cancel a stock move that has been set to 'Done'.
#   Create a return in order to reverse the moves which took place.
#
# So the tests CANNOT clean up through the API, however carefully they are
# written, and the reference grows by roughly 80 pickings per full gate run.
# Measured 2026-10-01: 12,380 ZQ7 pickings out of 13,591, i.e. 90% of the
# table, accumulated since 2026-09-11. `scripts/odoo-reference.sh fingerprint`
# reported clean throughout, because it covers settings, groups, companies and
# installed modules -- not data rows.
#
# This script therefore deletes the residue directly in Postgres, which is the
# only level at which the ORM invariant can be bypassed. It is scoped to rows
# whose picking name starts with the ZQ7 test marker and the children that
# belong to them, and it deletes children before parents because nearly every
# inbound FK is ON DELETE SET NULL rather than CASCADE -- a naive delete of
# stock_picking alone would leave 12,380 orphaned stock_move rows.
#
# It is SAFE BY DEFAULT: it prints what it would delete and exits. Pass
# CONFIRM=1 to actually delete, inside a single transaction.
#
# Out of scope, deliberately: ZQ7-named product_product/product_template rows,
# the ZQ7 inventory-adjustment moves that have no picking, and ZQ7 stock_quant
# rows. They are a smaller, separate layer and are reported, not deleted.
set -euo pipefail

container=${REF_DB_CONTAINER:-godo-odoo-ref-db}
db=${REF_DB_NAME:-godo_ref_apps}
user=${REF_DB_USER:-odoo}
marker=${REF_TEST_MARKER:-ZQ7}

psql() { docker exec -i "$container" psql -U "$user" -d "$db" -v ON_ERROR_STOP=1 "$@"; }

scope_cte="with tp as (select id from stock_picking where name like '${marker}%'),
                tm as (select id from stock_move where picking_id in (select id from tp))"

echo "== reference test residue in $db (marker '${marker}')"
psql -t -A -F'|' -c "$scope_cte
select 'stock_picking', count(*) from tp
union all select 'stock_move', count(*) from tm
union all select 'stock_move_line', count(*) from stock_move_line where move_id in (select id from tm) or picking_id in (select id from tp)
union all select 'stock_valuation_layer', count(*) from stock_valuation_layer where stock_move_id in (select id from tm)
union all select 'stock_return_picking', count(*) from stock_return_picking where picking_id in (select id from tp)
union all select 'stock_return_picking_line', count(*) from stock_return_picking_line where move_id in (select id from tm);" \
  | awk -F'|' '{printf "   %-26s %s\n", $1, $2}'

echo "== totals, for context"
psql -t -A -F'|' -c "
select 'stock_picking total', count(*) from stock_picking
union all select 'stock_move total', count(*) from stock_move;" \
  | awk -F'|' '{printf "   %-26s %s\n", $1, $2}'

echo "== NOT deleted by this script (reported only)"
psql -t -A -F'|' -c "$scope_cte
select 'ZQ7 moves with no ZQ7 picking', count(*) from stock_move
  where id not in (select id from tm) and (reference like '${marker}%' or coalesce(product_id,0) in
    (select pp.id from product_product pp join product_template pt on pt.id=pp.product_tmpl_id where pt.name->>'en_US' like '${marker}%'))
union all select 'ZQ7 product_template', count(*) from product_template where name->>'en_US' like '${marker}%';" \
  | awk -F'|' '{printf "   %-32s %s\n", $1, $2}'

if [[ "${CONFIRM:-}" != "1" ]]; then
  echo
  echo "dry run only; nothing deleted. re-run with CONFIRM=1 to delete the rows listed above."
  exit 0
fi

echo "== deleting (single transaction, children first)"
psql <<SQL
begin;
create temp table _tp on commit drop as select id from stock_picking where name like '${marker}%';
create temp table _tm on commit drop as select id from stock_move where picking_id in (select id from _tp);
delete from stock_return_picking_line where move_id in (select id from _tm);
delete from stock_return_picking      where picking_id in (select id from _tp);
delete from stock_valuation_layer     where stock_move_id in (select id from _tm);
delete from stock_move_line           where move_id in (select id from _tm) or picking_id in (select id from _tp);
delete from stock_move                where id in (select id from _tm);
delete from stock_picking             where id in (select id from _tp);
commit;
SQL

echo "== after"
psql -t -A -F'|' -c "
select 'stock_picking remaining', count(*) from stock_picking
union all select 'of which ${marker}', count(*) from stock_picking where name like '${marker}%'
union all select 'stock_move remaining', count(*) from stock_move
union all select 'orphaned stock_move (picking_id null)', count(*) from stock_move where picking_id is null;" \
  | awk -F'|' '{printf "   %-38s %s\n", $1, $2}'
