#!/usr/bin/env bash
set -euo pipefail

mode="${1:-unit}"
script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_dir="$(cd "$script_dir/.." && pwd)"
result_dir="${TEST_RESULT_DIR:-$repo_dir/test-results/backend}"
mkdir -p "$result_dir"
export GOCACHE="${GOCACHE:-/tmp/godo-go-cache}"

case "$mode" in
  unit)
    export TEST_DB_REQUIRED=false
    ;;
  integration)
    export TEST_DB_REQUIRED=true
    ;;
  *)
    echo "usage: $0 [unit|integration]" >&2
    exit 2
    ;;
esac

echo "backend test mode: $mode"
echo "database required: $TEST_DB_REQUIRED"

set +e
cd "$repo_dir/backend"
go test -p 1 -parallel 1 -json ./... > "$result_dir/$mode.json"
status=$?
set -e

passed_events="$(grep -c '"Action":"pass"' "$result_dir/$mode.json" || true)"
failed_events="$(grep -c '"Action":"fail"' "$result_dir/$mode.json" || true)"
skipped_events="$(grep -c '"Action":"skip"' "$result_dir/$mode.json" || true)"
echo "events: pass=$passed_events fail=$failed_events skip=$skipped_events"

if [[ "$status" -ne 0 ]]; then
	tail -n 50 "$result_dir/$mode.json" >&2
	echo "backend $mode tests failed; event log: $result_dir/$mode.json" >&2
  exit "$status"
fi

echo "backend $mode tests passed; event log: $result_dir/$mode.json"
