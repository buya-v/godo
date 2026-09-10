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
# -timeout: go's default is 10 minutes PER PACKAGE, and internal/modules takes
# 638s on an unloaded machine -- it installs, upgrades and uninstalls real
# modules many times over. That is already past the default, so the suite could
# not pass regardless of the machine, and the failure arrives as
# "panic: test timed out" with a goroutine dump, which reads as a hang and sends
# whoever sees it looking for a deadlock that is not there. Under load it has
# been measured at 813s.
#
# This is headroom, not leniency: no assertion changes and no test is skipped.
# A genuine hang still fails the run, just later. The next slowest package is
# internal/api/rest at 78s, so this ceiling only exists for the one package that
# needs it.
# -count=1 disables go's test cache. That cache keys on source files, env vars
# and files read -- it cannot see the DATABASE. These tests depend on one, so
# after a migration changes the schema go will happily serve cached passes for
# every package whose source did not change, and the suite reports green having
# executed no queries at all. A run here was observed serving 16 of 16 packages
# from cache seconds after a schema change.
go test -p 1 -parallel 1 -count=1 -timeout 1800s -json ./... > "$result_dir/$mode.json"
status=$?
set -e

# Summarise through the script rather than by grepping actions: a package that
# panics or times out emits a package-level "fail" with no Test field, and
# counting raw action events blends that into the same total as test results.
# A run that lost every test in a package to a timeout once reported "0 fail"
# that way. test-summary.py separates the two and exits non-zero for either.
python3 "$repo_dir/scripts/test-summary.py" "$result_dir/$mode.json" || true

if [[ "$status" -ne 0 ]]; then
	tail -n 50 "$result_dir/$mode.json" >&2
	echo "backend $mode tests failed; event log: $result_dir/$mode.json" >&2
  exit "$status"
fi

echo "backend $mode tests passed; event log: $result_dir/$mode.json"
