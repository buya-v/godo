#!/usr/bin/env bash
# Acceptance check for a completeness-review report (run 2026-12-08-completeness-review).
# Usage: check-report.sh <report.md> <min scope rows> <min distinct citations>
# Exit 0 and "OK ..." only when: the file exists; it has the brief's six headings
# in order; it has at least <min rows> Scope-coverage rows with a valid status;
# it cites at least <min cites> distinct path:line locations; and every cited
# path exists with at least that many lines.
set -u
f="${1:?report path}"; min_rows="${2:?min rows}"; min_cites="${3:?min cites}"
root="$(git rev-parse --show-toplevel)"
cd "$root" || exit 2
[ -f "$f" ] || { echo "FAIL: $f does not exist"; exit 1; }

prev=0
for h in "## Verdict" "## Scope coverage" "## Gaps" "## Strengths worth keeping" "## Ledger contradictions" "## Unverified"; do
  n=$(grep -nxF "$h" "$f" | head -1 | cut -d: -f1)
  [ -n "$n" ] || { echo "FAIL: missing heading '$h'"; exit 1; }
  [ "$n" -gt "$prev" ] || { echo "FAIL: heading '$h' out of order"; exit 1; }
  prev=$n
done

rows=$(grep -cE '^\|.*\| (Complete|Partial|Missing|Excluded) \|' "$f")
[ "$rows" -ge "$min_rows" ] || { echo "FAIL: $rows scope rows < $min_rows"; exit 1; }

bad=0; cites=0
while IFS= read -r c; do
  cites=$((cites + 1))
  p="${c%:*}"; l="${c##*:}"
  if [ ! -f "$p" ]; then echo "FAIL: cited file missing: $c"; bad=1; continue; fi
  len=$(wc -l < "$p" | tr -d ' ')
  if [ "$l" -gt "$len" ] || [ "$l" -lt 1 ]; then echo "FAIL: line out of range: $c (file has $len)"; bad=1; fi
done < <(grep -oE '(backend|frontend|docs|scripts|\.github)/[A-Za-z0-9_./-]+\.[A-Za-z0-9]+:[0-9]+' "$f" | sort -u)
[ "$bad" -eq 0 ] || exit 1
[ "$cites" -ge "$min_cites" ] || { echo "FAIL: $cites distinct citations < $min_cites"; exit 1; }

gaps=$(grep -cE '^### G[0-9]+\. .* — P[012]$' "$f")
echo "OK rows=$rows cites=$cites gaps=$gaps"
