#!/bin/bash

# Test Coverage HTML Report Script
# Opens HTML coverage report in browser

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BACKEND_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
COVERAGE_DIR="$BACKEND_DIR/coverage"
COVERAGE_FILE="$COVERAGE_DIR/coverage.out"
COVERAGE_HTML="$COVERAGE_DIR/coverage.html"

# Change to backend directory
cd "$BACKEND_DIR"

# Generate coverage if it doesn't exist
if [ ! -f "$COVERAGE_FILE" ]; then
    echo "Generating coverage file..."
    mkdir -p "$COVERAGE_DIR"
    go test ./... -coverprofile="$COVERAGE_FILE" -covermode=atomic
fi

# Generate HTML report
echo "Generating HTML coverage report..."
go tool cover -html="$COVERAGE_FILE" -o "$COVERAGE_HTML"

echo ""
echo "📁 HTML report generated: $COVERAGE_HTML"

# Open in browser (macOS)
if [[ "$OSTYPE" == "darwin"* ]]; then
    open "$COVERAGE_HTML"
elif [[ "$OSTYPE" == "linux-gnu"* ]]; then
    xdg-open "$COVERAGE_HTML" 2>/dev/null || echo "Please open $COVERAGE_HTML in your browser"
else
    echo "Please open $COVERAGE_HTML in your browser"
fi

