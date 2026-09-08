#!/usr/bin/env bash
set -euo pipefail

ledger="${1:-docs/compatibility/MATRIX.md}"
if [[ ! -f "$ledger" ]]; then
  echo "ledger not found: $ledger" >&2
  exit 1
fi

# Evidence cells legitimately contain escaped pipes (for example a Go test
# selector such as -run 'TestA\|TestB'). Splitting the raw line on "|" would
# shift every later column and silently drop the row's status, so escaped
# pipes are masked before the split and restored afterwards.
awk '
  function unmask(s) { gsub(/\001/, "|", s); return s }
  function trim(s)   { gsub(/^ +| +$/, "", s); return s }

  /^\| [A-Z0-9-]+ \|/ {
    line = $0
    gsub(/\\\|/, "\001", line)
    ncols = split(line, cols, "|")

    id = trim(unmask(cols[2]))
    status = (ncols >= 5) ? trim(unmask(cols[5])) : ""

    if (id == "ID" || id == "---" || id == "") next
    if (status == "") { print "missing status for " id > "/dev/stderr"; invalid=1; next }
    if (!(status in known)) { print "unknown status for " id ": " status > "/dev/stderr"; invalid=1; next }
    if (seen[id]++) { print "duplicate capability ID: " id > "/dev/stderr"; invalid=1; next }
    total++
    count[status]++
  }

  BEGIN {
    n = split("Not started|Investigating|Implementing|Locally verified|Differentially verified|Partially verified|Accepted exclusion", statuses, "|")
    for (i = 1; i <= n; i++) known[statuses[i]] = 1
  }

  END {
    if (invalid) exit 1
    printf "Compatibility ledger: %d capabilities\n", total
    for (i = 1; i <= n; i++) {
      status = statuses[i]
      if (count[status]) printf "%-24s %d\n", status, count[status]
    }
  }
' "$ledger"
