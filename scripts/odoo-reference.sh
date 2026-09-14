#!/usr/bin/env bash
set -euo pipefail

# Manage the pinned Odoo 18 reference server used for differential testing.
#
# internal/compatdiff drives Odoo over JSON-RPC, so a differential run needs a
# RUNNING Odoo at reference/odoo-18.commit -- verifying the source checkout
# alone is not enough to mark a capability Differentially verified.
#
# Usage: scripts/odoo-reference.sh {up|down|status|verify|init|logs|fingerprint [--update]}

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
compose_file="$repo_root/docker-compose.odoo-ref.yml"
reference_dir="${ODOO_REFERENCE_DIR:-$repo_root/odoo}"
base_url="${ODOO_REFERENCE_URL:-http://localhost:8070}"
db_name="${ODOO_REFERENCE_DB:-godo_ref}"
apps_db_name="${ODOO_REFERENCE_APPS_DB:-${db_name}_apps}"
container="godo-odoo-ref"
fingerprint_file="$repo_root/docs/compatibility/reference-fingerprint.json"

odoo_bin_args=(
  -c /dev/null
  --addons-path=/mnt/odoo/addons,/mnt/odoo/odoo/addons
  --db_host=odoo-ref-db --db_user=odoo --db_password=odoo
  --data-dir=/var/lib/odoo
)

compose() { docker compose -f "$compose_file" "$@"; }

# /web/database/selector 404s once a database exists and dbfilter resolves to a
# single database, so it cannot be used as a readiness probe. The JSON-RPC
# common.version call answers regardless of database state.
wait_for_http() {
  local deadline=$((SECONDS + 180))
  until curl -sf -m 3 -X POST "$base_url/jsonrpc" -H 'Content-Type: application/json' \
    -d '{"jsonrpc":"2.0","method":"call","id":0,"params":{"service":"common","method":"version","args":[]}}' \
    2>/dev/null | grep -q '"result"'; do
    if [[ $SECONDS -ge $deadline ]]; then
      echo "Odoo reference did not become reachable at $base_url" >&2
      docker logs --tail 30 "$container" >&2 || true
      return 1
    fi
    sleep 3
  done
}

# Refuse to serve a reference that is not the pinned commit, and refuse one whose
# running process is not actually the mounted checkout. Certifying against a
# nightly build would silently invalidate every differential claim.
cmd_verify() {
  ODOO_REFERENCE_DIR="$reference_dir" "$repo_root/scripts/verify-odoo-reference.sh"

  local loaded
  loaded="$(docker exec "$container" python3 -c \
    "import sys;sys.path.insert(0,'/mnt/odoo');import odoo;print(odoo.__file__)" 2>/dev/null || true)"
  if [[ "$loaded" != "/mnt/odoo/odoo/__init__.py" ]]; then
    echo "running Odoo is not the mounted pinned checkout: ${loaded:-<unavailable>}" >&2
    return 1
  fi

  if docker exec "$container" test -d /usr/lib/python3/dist-packages/odoo 2>/dev/null; then
    echo "the image's bundled Odoo is still importable; addons would mix with the pin" >&2
    return 1
  fi

  local uid
  uid="$(curl -s -m 15 -X POST "$base_url/jsonrpc" -H 'Content-Type: application/json' \
    -d "{\"jsonrpc\":\"2.0\",\"method\":\"call\",\"id\":1,\"params\":{\"service\":\"common\",\"method\":\"authenticate\",\"args\":[\"$db_name\",\"admin\",\"admin\",{}]}}" \
    | python3 -c 'import sys,json; print(json.load(sys.stdin).get("result") or 0)')"
  if [[ "$uid" == "0" ]]; then
    echo "Odoo reference rejected JSON-RPC authentication against database $db_name" >&2
    return 1
  fi

  echo "reference ready: $base_url db=$db_name uid=$uid"
}

cmd_init() {
  docker exec "$container" python3 /mnt/odoo/odoo-bin "${odoo_bin_args[@]}" \
    -d "$db_name" -i base --stop-after-init --without-demo=all
}

# REF-001: record and compare the reference settings that change what it
# serves. A probe that switched on the Pricelists setting changed
# godo_ref_apps and six unrelated view differentials failed an hour later, so
# `verify` fails with a precise diff and a deliberate change must be recorded
# with `fingerprint --update`. This is not folded into cmd_verify because `up`
# may bring up a reference whose application database is not built yet.
cmd_fingerprint() {
  local mode="check"
  [[ "${1:-}" == "--update" ]] && mode="update"
  python3 "$repo_root/scripts/reference_fingerprint.py" "$mode" \
    --url "$base_url" \
    --databases "$db_name" "$apps_db_name" \
    --file "$fingerprint_file"
}

case "${1:-}" in
  up)
    compose up -d
    wait_for_http
    if ! docker exec "$container" python3 -c "import psycopg2,os;\
c=psycopg2.connect(host='odoo-ref-db',user='odoo',password='odoo',dbname='postgres');\
cur=c.cursor();cur.execute(\"SELECT 1 FROM pg_database WHERE datname=%s\", ('$db_name',));\
raise SystemExit(0 if cur.fetchone() else 1)" 2>/dev/null; then
      echo "initializing $db_name ..."
      cmd_init
    fi
    cmd_verify
    ;;
  down)    compose down ;;
  status)  compose ps ;;
  logs)    docker logs --tail "${2:-50}" "$container" ;;
  init)    cmd_init ;;
  verify)  cmd_verify; cmd_fingerprint ;;
  fingerprint) cmd_fingerprint "${2:-}" ;;
  *)
    echo "usage: $0 {up|down|status|verify|init|logs [n]|fingerprint [--update]}" >&2
    exit 2
    ;;
esac
