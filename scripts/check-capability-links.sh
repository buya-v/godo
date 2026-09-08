#!/usr/bin/env bash
set -euo pipefail

# Validate that implementation tasks and pull requests reference capability IDs
# from the compatibility ledger. Each input is a file whose text is checked
# against docs/compatibility/MATRIX.md; use "-" to read one document on stdin.
#
# Usage:
#   scripts/check-capability-links.sh [--ledger PATH] <file> [...]
#   scripts/check-capability-links.sh - < pr-body.txt

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ledger="$repo_root/docs/compatibility/MATRIX.md"

# Allow an explicit ledger override while still forwarding file operands.
if [[ "${1:-}" == "--ledger" ]]; then
  ledger="$2"
  shift 2
fi

if [[ $# -eq 0 ]]; then
  echo "usage: $0 [--ledger PATH] <file> [...]" >&2
  echo "       validate each file (or '-' for stdin) declares a capability ID" >&2
  exit 2
fi

(
  cd "$repo_root/backend"
  exec go run ./cmd/compatlink check --ledger "$ledger" "$@"
)
