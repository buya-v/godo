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
# reported clean throughout, because it covered settings, groups, companies and
# installed modules -- not data rows; the fingerprint now pins the row counts of
# the tables godo writes on the reference (see scripts/reference_fingerprint.py),
# so a leak fails loudly until this script is run and the baseline re-recorded.
#
# This script therefore deletes the residue directly in Postgres, which is the
# only level at which the ORM invariant can be bypassed. It deletes children
# before parents because nearly every inbound FK is ON DELETE SET NULL rather
# than CASCADE -- a naive delete of stock_picking alone would leave orphaned
# stock_move rows.
#
# SCOPE (two passes, because the name-based pass alone is blind)
# -------------------------------------------------------------
# Pass 1 (marker-named): pickings whose name starts with the ZQ7 test marker,
# and the moves, move lines, valuation layers and return wizards that hang off
# them.
#
# Pass 2 (product-scoped): the stock suites create their products themselves
# and set no name on the picking, so Odoo assigns WH/IN/00001 and similar. Those
# pickings never matched `name like 'ZQ7%'` even though every one of their moves
# references a product whose template name carries the marker. A picking is now
# in scope when a move on it references such a product. A move is in scope when
# its picking is, or when it is one of the picking-less inventory-adjustment
# moves that reference a marker product. The marker products themselves, their
# stock_quant rows and their valuation layers are deleted in the same pass,
# because a product whose template carries the marker is test residue and the
# reference holds no legitimate stock data (its oldest picking is dated
# 2026-09-11, it has no Odoo demo pickings, and every creation date falls inside
# godo's pipeline history).
#
# A picking is also in scope when it is an empty non-'done' picking left behind
# by the harness -- no moves and no move lines. The reference has no legitimate
# stock data, and these are the only pickings neither marker reaches (measured
# 2026-10-01: six of them, every one with a godo sale-order origin or the
# literal 'ZQ7-incoming' origin). They are listed by name before deletion.
#
# BEFORE IT DELETES, it verifies that nothing else depends on the targets: no
# account_move.stock_move_id, no stock_scrap or stock_package_level row, no
# non-marker move on a target picking, no RESTRICT product reference
# (account_move_line, sale_order_line, product_combo_item, stock_lot, ...), and
# no non-target picking backordered/returned into a target. If any of those is
# non-zero it prints the guard and refuses to change anything.
#
# It is SAFE BY DEFAULT: it prints what it would delete and exits. Pass
# CONFIRM=1 to actually delete, inside a single transaction.
set -euo pipefail

container=${REF_DB_CONTAINER:-godo-odoo-ref-db}
db=${REF_DB_NAME:-godo_ref_apps}
user=${REF_DB_USER:-odoo}
marker=${REF_TEST_MARKER:-ZQ7}

psql() { docker exec -i "$container" psql -U "$user" -d "$db" -v ON_ERROR_STOP=1 "$@"; }

# The one scope definition every query below shares.
scope_cte="with mp as (
                 select pp.id from product_product pp
                   join product_template pt on pt.id = pp.product_tmpl_id
                  where pt.name->>'en_US' like '${marker}%'
               ),
               mt as (
                 select id from product_template where name->>'en_US' like '${marker}%'
               ),
               tp as (
                 select p.id from stock_picking p
                  where p.name like '${marker}%'
                     or exists (select 1 from stock_move m
                                  where m.picking_id = p.id and m.product_id in (select id from mp))
                     or (p.state in ('draft', 'cancel')
                         and not exists (select 1 from stock_move m where m.picking_id = p.id)
                         and not exists (select 1 from stock_move_line ml where ml.picking_id = p.id))
               ),
               tm as (
                 select m.id from stock_move m
                  where m.picking_id in (select id from tp)
                     or (m.picking_id is null and m.product_id in (select id from mp))
               )"

echo "== reference test residue in $db (marker '${marker}')"
psql -t -A -F'|' -c "$scope_cte
select 'stock_picking', count(*) from tp
union all select 'stock_move', count(*) from tm
union all select 'stock_move_line', count(*) from stock_move_line where move_id in (select id from tm) or picking_id in (select id from tp) or product_id in (select id from mp)
union all select 'stock_valuation_layer', count(*) from stock_valuation_layer where stock_move_id in (select id from tm) or product_id in (select id from mp)
union all select 'stock_return_picking', count(*) from stock_return_picking where picking_id in (select id from tp)
union all select 'stock_return_picking_line', count(*) from stock_return_picking_line where move_id in (select id from tm)
union all select 'stock_quant', count(*) from stock_quant where product_id in (select id from mp)
union all select 'product_product', count(*) from product_product where product_tmpl_id in (select id from mt)
union all select 'product_template', count(*) from mt;" \
  | awk -F'|' '{printf "   %-28s %s\n", $1, $2}'

echo "== empty non-'done' pickings caught by the third pass (name / origin / state)"
psql -t -A -F'|' -c "$scope_cte
select p.name, coalesce(p.origin, ''), p.state from stock_picking p
 where p.id in (select id from tp)
   and p.name not like '${marker}%'
   and not exists (select 1 from stock_move m where m.picking_id = p.id);" \
  | awk -F'|' '{printf "   %-16s origin=%-14s state=%s\n", $1, $2, $3}'

echo "== dependency guards (all must be 0 or nothing is deleted)"
psql -t -A -F'|' -c "$scope_cte
select 'account_move -> target move', count(*) from account_move where stock_move_id in (select id from tm)
union all select 'stock_scrap -> target picking', count(*) from stock_scrap where picking_id in (select id from tp)
union all select 'stock_scrap -> target product', count(*) from stock_scrap where product_id in (select id from mp)
union all select 'stock_package_level -> target picking', count(*) from stock_package_level where picking_id in (select id from tp)
union all select 'non-marker move on target picking', count(*) from stock_move m where m.picking_id in (select id from tp) and m.product_id not in (select id from mp)
union all select 'non-marker move anywhere', count(*) from stock_move m where m.product_id is not null and m.product_id not in (select id from mp)
union all select 'account_move_line -> target product', count(*) from account_move_line where product_id in (select id from mp)
union all select 'sale_order_line -> target product', count(*) from sale_order_line where product_id in (select id from mp)
union all select 'sale_order_option -> target product', count(*) from sale_order_option where product_id in (select id from mp)
union all select 'sale_order_template_option -> target product', count(*) from sale_order_template_option where product_id in (select id from mp)
union all select 'product_combo_item -> target product', count(*) from product_combo_item where product_id in (select id from mp)
union all select 'stock_lot -> target product', count(*) from stock_lot where product_id in (select id from mp)
union all select 'non-target backordered into target', count(*) from stock_picking where backorder_id in (select id from tp) and id not in (select id from tp)
union all select 'non-target returned into target', count(*) from stock_picking where return_id in (select id from tp) and id not in (select id from tp);" \
  | awk -F'|' '{printf "   %-38s %s\n", $1, $2}'

guard_total=$(psql -t -A -c "$scope_cte
select (select count(*) from account_move where stock_move_id in (select id from tm))
     + (select count(*) from stock_scrap where picking_id in (select id from tp) or product_id in (select id from mp))
     + (select count(*) from stock_package_level where picking_id in (select id from tp))
     + (select count(*) from stock_move m where m.picking_id in (select id from tp) and m.product_id not in (select id from mp))
     + (select count(*) from stock_move m where m.product_id is not null and m.product_id not in (select id from mp))
     + (select count(*) from account_move_line where product_id in (select id from mp))
     + (select count(*) from sale_order_line where product_id in (select id from mp))
     + (select count(*) from sale_order_option where product_id in (select id from mp))
     + (select count(*) from sale_order_template_option where product_id in (select id from mp))
     + (select count(*) from product_combo_item where product_id in (select id from mp))
     + (select count(*) from stock_lot where product_id in (select id from mp))
     + (select count(*) from stock_picking where backorder_id in (select id from tp) and id not in (select id from tp))
     + (select count(*) from stock_picking where return_id in (select id from tp) and id not in (select id from tp));")

guard_total=${guard_total//[[:space:]]/}
if [[ "$guard_total" != "0" ]]; then
  echo
  echo "REFUSING TO DELETE: $guard_total dependency row(s) point at the targets; see the guards above." >&2
  exit 2
fi

if [[ "${CONFIRM:-}" != "1" ]]; then
  echo
  echo "dry run only; all guards are 0 and nothing was deleted."
  echo "re-run with CONFIRM=1 to delete the rows listed above."
  exit 0
fi

echo "== deleting (single transaction, children first)"
psql <<SQL
begin;
create temp table _mp on commit drop as
  select pp.id from product_product pp
    join product_template pt on pt.id = pp.product_tmpl_id
   where pt.name->>'en_US' like '${marker}%';
create temp table _tp on commit drop as
  select p.id from stock_picking p
   where p.name like '${marker}%'
      or exists (select 1 from stock_move m
                   where m.picking_id = p.id and m.product_id in (select id from _mp))
      or (p.state in ('draft', 'cancel')
          and not exists (select 1 from stock_move m where m.picking_id = p.id)
          and not exists (select 1 from stock_move_line ml where ml.picking_id = p.id));
create temp table _tm on commit drop as
  select m.id from stock_move m
   where m.picking_id in (select id from _tp)
      or (m.picking_id is null and m.product_id in (select id from _mp));
delete from stock_return_picking_line where move_id in (select id from _tm) or product_id in (select id from _mp);
delete from stock_return_picking      where picking_id in (select id from _tp);
delete from stock_valuation_layer     where stock_move_id in (select id from _tm) or product_id in (select id from _mp);
delete from stock_move_line           where move_id in (select id from _tm) or picking_id in (select id from _tp) or product_id in (select id from _mp);
delete from stock_move                where id in (select id from _tm);
delete from stock_picking             where id in (select id from _tp);
delete from stock_quant               where product_id in (select id from _mp);
delete from product_product           where id in (select id from _mp);
delete from product_template          where name->>'en_US' like '${marker}%';
commit;
SQL

echo "== after"
psql -t -A -F'|' -c "
select 'stock_picking remaining', count(*) from stock_picking
union all select 'stock_move remaining', count(*) from stock_move
union all select 'stock_move_line remaining', count(*) from stock_move_line
union all select 'stock_valuation_layer remaining', count(*) from stock_valuation_layer
union all select 'stock_quant remaining', count(*) from stock_quant
union all select 'product_product remaining', count(*) from product_product
union all select 'product_template remaining', count(*) from product_template
union all select 'orphaned stock_move (picking_id null)', count(*) from stock_move where picking_id is null;" \
  | awk -F'|' '{printf "   %-38s %s\n", $1, $2}'
