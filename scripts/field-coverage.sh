#!/usr/bin/env bash
set -euo pipefail

# Compare every model godo registers against the pinned Odoo reference, field by
# field, and report the differences.
#
# The manual version of this survey covered 19 of godo's 112 models and turned up
# twelve renames and two entirely absent models. The remaining models have never
# been looked at. This does the whole set in one run.
#
# A field present in both under the same name is treated as matching; the
# interesting output is what godo has that the reference does not (usually a
# rename or an extension) and how much of the reference's surface is covered.
#
# Usage:
#   scripts/field-coverage.sh                 # all registered models
#   scripts/field-coverage.sh crm.lead sale.order
#   ODOO_REFERENCE_DB=godo_ref_apps scripts/field-coverage.sh

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
godo_url="${GODO_URL:-http://localhost:8081}"
ref_url="${ODOO_REFERENCE_URL:-http://localhost:8070}"
ref_db="${ODOO_REFERENCE_DB:-godo_ref_apps}"

# godo's audit columns now follow the reference's create_date/write_date names,
# so nothing is excluded here any more. create_uid/write_uid are still absent,
# which shows up as missing rather than as godo-only drift.
audit_fields=""

token="$(curl -s -m 10 -X POST "$godo_url/auth/login" \
  -H 'Content-Type: application/json' \
  -d '{"login":"admin","password":"admin"}' \
  | python3 -c 'import sys,json;print(json.load(sys.stdin).get("token",""))')"
if [[ -z "$token" ]]; then
  echo "could not authenticate to godo at $godo_url" >&2
  exit 1
fi

models=("$@")
if [[ ${#models[@]} -eq 0 ]]; then
  # bash 3.2 (macOS default) has no mapfile, so read the list portably.
  while IFS= read -r line; do
    [[ -n "$line" ]] && models+=("$line")
  done < <(docker exec -i godo-postgres psql -U godo -d godo -tAc \
    "SELECT model FROM ir_model ORDER BY model;")
fi

godo_fields() {
  curl -s -m 15 -X POST "$godo_url/jsonrpc" \
    -H "Authorization: Bearer $token" -H 'Content-Type: application/json' \
    -d "{\"jsonrpc\":\"2.0\",\"method\":\"call\",\"id\":1,\"params\":{\"service\":\"object\",\"method\":\"execute_kw\",\"args\":[\"godo\",2,\"admin\",\"$1\",\"fields_get\",[[]],{}]}}" \
    | python3 -c 'import sys,json
d=json.load(sys.stdin)
print(" ".join(sorted(d["result"].keys())) if not d.get("error") else "__ERR__")' 2>/dev/null || echo "__ERR__"
}

# fields_get answers from the registry, so a model whose table was never
# created still reports a full field list and scores as fully migrated. This
# probes whether the model can actually be read, so the summary does not count
# a model nothing can select from.
godo_readable() {
  curl -s -m 15 -X POST "$godo_url/api/v1/$1/search_read" \
    -H "Authorization: Bearer $token" -H 'Content-Type: application/json' \
    -d '{"domain":[],"fields":["id"],"limit":1}' \
    | python3 -c 'import sys,json
try:
    d=json.load(sys.stdin)
except Exception:
    print("no"); raise SystemExit
print("no" if d.get("error") else "yes")' 2>/dev/null || echo "no"
}

odoo_fields() {
  curl -s -m 25 -X POST "$ref_url/jsonrpc" -H 'Content-Type: application/json' \
    -d "{\"jsonrpc\":\"2.0\",\"method\":\"call\",\"id\":2,\"params\":{\"service\":\"object\",\"method\":\"execute_kw\",\"args\":[\"$ref_db\",2,\"admin\",\"$1\",\"fields_get\",[[]],{\"attributes\":[\"type\"]}]}}" \
    | python3 -c 'import sys,json
d=json.load(sys.stdin)
print(" ".join(sorted(d["result"].keys())) if not d.get("error") else "__ERR__")' 2>/dev/null || echo "__ERR__"
}

printf "%-34s %6s %6s %7s  %s\n" "MODEL" "GODO" "ODOO" "SHARED" "GODO-ONLY"
printf '%.0s-' {1..110}; echo

absent=0; compared=0; unreadable=0
for model in "${models[@]}"; do
  g="$(godo_fields "$model")"
  o="$(odoo_fields "$model")"

  if [[ "$g" == "__ERR__" ]]; then continue; fi
  if [[ "$o" == "__ERR__" ]]; then
    printf "%-34s %6s %6s %7s  %s\n" "$model" "$(wc -w <<<"$g")" "-" "-" "not in the reference (godo-only model)"
    continue
  fi

  if [[ "$(godo_readable "$model")" == "no" ]]; then
    unreadable=$((unreadable + 1))
    printf "%-34s %6s %6s %7s  %s\n" "$model" "$(wc -w <<<"$g")" "$(wc -w <<<"$o")" "-" "NOT READABLE (registered, but nothing can select from it)"
    continue
  fi

  compared=$((compared + 1))
  GODO="$g" ODOO="$o" AUDIT="$audit_fields" MODEL="$model" python3 - <<'PY'
import os
g=set(os.environ["GODO"].split()); o=set(os.environ["ODOO"].split())
audit=set(os.environ["AUDIT"].split())
extra=sorted(g-o-audit)
shown=", ".join(extra[:6]) + (" …" if len(extra)>6 else "")
print("%-34s %6d %6d %7d  %s" % (os.environ["MODEL"], len(g), len(o), len(g&o), shown or "-"))
PY
done

echo
echo "compared $compared model(s) against $ref_db at $ref_url"
if [[ $unreadable -gt 0 ]]; then
  echo "$unreadable model(s) are registered but NOT READABLE and were left out of the"
  echo "      comparison: they have no table, or their module is not installed."
fi
echo "note: godo follows the reference's audit-column names (create_date,"
echo "      write_date, create_uid, write_uid), so none are excluded here."
