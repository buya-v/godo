#!/usr/bin/env bash
# Check that every field the frontend names actually exists on the model.
#
# An unknown field is DROPPED from a response rather than rejected, and ignored
# on a write rather than refused. Nothing errors either way, so the failure is
# invisible: a column renders empty, or a control saves nothing. Five instances
# had accumulated in this repo -- res_company.tax_id, ir_rule.domain,
# res.groups.comment, res.groups.category_id and res.users.lang, the last of
# which discarded a language every user who set one.
#
# Two directions are checked, because they fail differently. A dropped read is
# a cosmetic gap someone eventually notices; a dropped write is data loss the
# user believes succeeded.
#
# Usage: ./scripts/frontend-field-check.sh [godo_url]
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_dir="$(cd "$script_dir/.." && pwd)"
godo_url="${1:-${GODO_URL:-http://localhost:8081}}"

token="$(curl -s -m 10 -X POST "$godo_url/auth/login" \
  -H 'Content-Type: application/json' \
  -d '{"login":"admin","password":"admin"}' \
  | python3 -c 'import sys,json;print(json.load(sys.stdin).get("token",""))')"
if [[ -z "$token" ]]; then
  echo "could not authenticate to godo at $godo_url" >&2
  exit 1
fi

GODO_URL="$godo_url" GODO_TOKEN="$token" REPO="$repo_dir" python3 - <<'PY'
import json, os, re, sys, urllib.request

url   = os.environ["GODO_URL"]
token = os.environ["GODO_TOKEN"]
repo  = os.environ["REPO"]
src   = os.path.join(repo, "frontend", "src")

def registered_fields(model):
    payload = {"jsonrpc": "2.0", "method": "call", "id": 1,
               "params": {"service": "object", "method": "execute_kw",
                          "args": ["godo", 2, "admin", model, "fields_get", [[]], {}]}}
    req = urllib.request.Request(url + "/jsonrpc", json.dumps(payload).encode(),
                                 {"Content-Type": "application/json",
                                  "Authorization": "Bearer " + token})
    try:
        data = json.loads(urllib.request.urlopen(req, timeout=30).read())
    except Exception as exc:
        return None, str(exc)
    if data.get("error"):
        return None, str(data["error"].get("data", {}).get("message", data["error"]))[:80]
    return set(data["result"].keys()), None

# Direction 1: read. `searchRead('model', { fields: [...] })`
read_pat  = re.compile(r"searchRead(?:<[^>]*>)?\(\s*'([a-z._]+)'\s*,\s*\{(.*?)\}\s*\)", re.S)
field_pat = re.compile(r"fields:\s*\[(.*?)\]", re.S)

# Direction 2: write. Forms build their payload from a field-definition array,
# so the `name:` values are the keys that will be sent. A static scan of the
# payload literal misses these entirely -- that is how res.users.lang survived
# the first sweep.
write_pat = re.compile(r"apiClient\.(?:create|update)\(\s*'([a-z._]+)'")
name_pat  = re.compile(r"name:\s*'([a-z_][a-z0-9_]*)'")
# An object literal assigned to a payload variable, and the bare keys inside it.
payload_pat = re.compile(r"(?:const|let)\s+(?:data|values|payload)\s*(?::\s*[^=]+?)?=\s*\{(.*?)\n\s*\}", re.S)
key_pat     = re.compile(r"^\s*([a-z_][a-z0-9_]*)\s*:", re.M)

reads, writes = {}, {}
for root, _dirs, files in os.walk(src):
    if "node_modules" in root:
        continue
    for fn in files:
        if not fn.endswith((".ts", ".tsx")):
            continue
        path = os.path.join(root, fn)
        text = open(path, encoding="utf-8").read()

        for m in read_pat.finditer(text):
            fm = field_pat.search(m.group(2))
            if not fm:
                continue
            names = [x.strip().strip("'\"") for x in fm.group(1).split(",")]
            names = [n for n in names if re.fullmatch(r"[a-z_][a-z0-9_]*", n)]
            if names:
                reads.setdefault(m.group(1), {}).setdefault(path, set()).update(names)

        for m in write_pat.finditer(text):
            names = set(name_pat.findall(text))
            # Forms come in two shapes and an earlier version of this check only
            # understood one. UserForm and CompanyForm drive the payload from a
            # field-definition array, so `name: 'x'` gives the keys. GroupForm
            # builds an object literal instead -- `const data = { name: ...,
            # comment: ... }` -- whose keys appear nowhere in that pattern. The
            # category_id bug this script exists to catch was that second shape,
            # so missing it would have made the check useless for the case that
            # motivated it.
            for lit in payload_pat.finditer(text):
                names.update(key_pat.findall(lit.group(1)))
            if names:
                writes.setdefault(m.group(1), {}).setdefault(path, set()).update(names)

problems = 0
checked = 0
cache = {}

def check(direction, table):
    global problems, checked
    for model in sorted(table):
        if model not in cache:
            cache[model] = registered_fields(model)
        have, err = cache[model]
        if have is None:
            print(f"  {direction:5} {model:24} MODEL NOT READABLE: {err}")
            problems += 1
            continue
        for path, names in sorted(table[model].items()):
            checked += 1
            missing = sorted(n for n in names if n not in have)
            if missing:
                rel = os.path.relpath(path, repo)
                print(f"  {direction:5} {model:24} {rel}")
                print(f"        names fields the model does not register: {', '.join(missing)}")
                problems += 1

print("frontend field contract")
print("-" * 78)
check("read", reads)
check("write", writes)
print("-" * 78)
print(f"{checked} call site(s) checked against {len(cache)} model(s); {problems} problem(s)")
if problems:
    print()
    print("A field the model does not register is dropped from reads and ignored on")
    print("writes, silently. Either register it, or stop naming it in the frontend.")
sys.exit(1 if problems else 0)
PY
