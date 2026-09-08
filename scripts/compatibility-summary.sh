#!/usr/bin/env bash
set -euo pipefail

ledger="${1:-docs/compatibility/MATRIX.md}"
if [[ ! -f "$ledger" ]]; then
  echo "ledger not found: $ledger" >&2
  exit 1
fi

awk -F'|' '
  /^\| [A-Z0-9-]+ \|/ {
    id=$2; status=$5
    gsub(/^ +| +$/, "", id); gsub(/^ +| +$/, "", status)
    if (id == "ID" || id == "---" || id == "") next
    if (status == "") { print "missing status for " id > "/dev/stderr"; invalid=1; next }
    if (seen[id]++) { print "duplicate capability ID: " id > "/dev/stderr"; invalid=1; next }
    total++
    count[status]++
  }
  END {
    if (invalid) exit 1
    printf "Compatibility ledger: %d capabilities\n", total
    n = split("Not started|Investigating|Implementing|Locally verified|Differentially verified|Partially verified|Accepted exclusion", statuses, "|")
    for (i = 1; i <= n; i++) {
      status = statuses[i]
      if (count[status]) printf "%-24s %d\n", status, count[status]
    }
  }
' "$ledger"
