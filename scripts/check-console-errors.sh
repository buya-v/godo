#!/bin/bash

# Script to check browser console errors and fix them automatically
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
FRONTEND_DIR="$ROOT_DIR/frontend"

log_info() {
  echo "INFO: $1"
}

log_error() {
  echo "ERROR: $1" >&2
}

log_info "Checking console errors..."

cd "$FRONTEND_DIR"

# Check if frontend is running
if ! curl -s http://localhost:4000 > /dev/null 2>&1; then
  log_error "Frontend is not running on port 4000"
  log_info "Please start the frontend first: cd frontend && npm run dev"
  exit 1
fi

# Run Playwright tests to check console errors
log_info "Running console error detection tests..."

npm run test:e2e -- console-errors.spec.ts --project=chromium 2>&1 | tee /tmp/console-errors-output.txt

# Check exit code
if [ $? -eq 0 ]; then
  log_info "✅ No console errors detected!"
  exit 0
else
  log_error "❌ Console errors detected. Check the output above for details."
  exit 1
fi

