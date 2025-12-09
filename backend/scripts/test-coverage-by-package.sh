#!/bin/bash

# Test Coverage by Package Script
# Shows coverage breakdown by package

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BACKEND_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
COVERAGE_DIR="$BACKEND_DIR/coverage"
COVERAGE_FILE="$COVERAGE_DIR/coverage.out"

echo "📦 Test Coverage by Package"
echo ""

# Change to backend directory
cd "$BACKEND_DIR"

# Generate coverage if it doesn't exist
if [ ! -f "$COVERAGE_FILE" ]; then
    echo "Generating coverage file..."
    mkdir -p "$COVERAGE_DIR"
    go test ./... -coverprofile="$COVERAGE_FILE" -covermode=atomic
fi

# Show coverage by package
echo "Package Coverage:"
echo "=================="
go tool cover -func="$COVERAGE_FILE" | grep -E "^github.com/odoo-core/platform" | \
    awk '{print $1, $3}' | \
    sed 's|github.com/odoo-core/platform/||' | \
    sort -k2 -rn | \
    column -t

echo ""
echo "📊 Total Coverage:"
go tool cover -func="$COVERAGE_FILE" | grep total

