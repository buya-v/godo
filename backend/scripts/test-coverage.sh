#!/bin/bash

# Test Coverage Script
# Generates coverage reports for the backend

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BACKEND_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
COVERAGE_DIR="$BACKEND_DIR/coverage"
COVERAGE_FILE="$COVERAGE_DIR/coverage.out"
COVERAGE_HTML="$COVERAGE_DIR/coverage.html"
COVERAGE_TXT="$COVERAGE_DIR/coverage.txt"

echo "🧪 Generating Test Coverage Report..."
echo ""

# Create coverage directory
mkdir -p "$COVERAGE_DIR"

# Change to backend directory
cd "$BACKEND_DIR"

# Set test database environment variables (for Docker test database)
export TEST_DB_HOST="${TEST_DB_HOST:-localhost}"
export TEST_DB_PORT="${TEST_DB_PORT:-5433}"
export TEST_DB_USER="${TEST_DB_USER:-godo}"
export TEST_DB_PASSWORD="${TEST_DB_PASSWORD:-godo}"
export TEST_DB_NAME="${TEST_DB_NAME:-godo_test}"
export JWT_SECRET="${JWT_SECRET:-testsecret123}"

# Run tests with coverage
# Use -p 1 to run packages sequentially and avoid test isolation issues
echo "Running tests with coverage..."
# -timeout matches scripts/test-backend.sh: internal/modules can exceed go's 10m default.
go test ./... -coverprofile="$COVERAGE_FILE" -covermode=atomic -p 1 -timeout 1800s

# Generate text report
echo ""
echo "📊 Coverage Summary:"
go tool cover -func="$COVERAGE_FILE" | tee "$COVERAGE_TXT"

# Calculate total coverage
TOTAL_COVERAGE=$(go tool cover -func="$COVERAGE_FILE" | grep total | awk '{print $3}' | sed 's/%//')
echo ""
echo "✅ Total Coverage: ${TOTAL_COVERAGE}%"

# Generate HTML report
echo ""
echo "Generating HTML report..."
go tool cover -html="$COVERAGE_FILE" -o "$COVERAGE_HTML"

echo ""
echo "📁 Coverage reports generated:"
echo "   - Text: $COVERAGE_TXT"
echo "   - HTML: $COVERAGE_HTML"
echo "   - Raw:  $COVERAGE_FILE"
echo ""
echo "💡 Open HTML report: open $COVERAGE_HTML"

# Check if coverage meets threshold (80%)
THRESHOLD=80
# Use awk for comparison (works without bc)
COVERAGE_NUM=$(echo "$TOTAL_COVERAGE" | sed 's/%//')
if [ -n "$COVERAGE_NUM" ] && [ "$(echo "$COVERAGE_NUM < $THRESHOLD" | awk '{print ($1 < $2)}')" = "1" ]; then
    echo ""
    echo "⚠️  Warning: Coverage (${TOTAL_COVERAGE}%) is below threshold (${THRESHOLD}%)"
    exit 1
else
    echo ""
    echo "✅ Coverage (${TOTAL_COVERAGE}%) meets threshold (${THRESHOLD}%)"
fi

