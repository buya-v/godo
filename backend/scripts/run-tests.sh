#!/bin/bash
# Test runner script with proper environment variables

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BACKEND_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"

# Set test database environment variables (with defaults for Docker test database)
export TEST_DB_HOST="${TEST_DB_HOST:-localhost}"
export TEST_DB_PORT="${TEST_DB_PORT:-5433}"
export TEST_DB_USER="${TEST_DB_USER:-godo}"
export TEST_DB_PASSWORD="${TEST_DB_PASSWORD:-godo}"
export TEST_DB_NAME="${TEST_DB_NAME:-godo_test}"
export JWT_SECRET="${JWT_SECRET:-testsecret123}"

echo "Running tests with database configuration:"
echo "  Host: $TEST_DB_HOST"
echo "  Port: $TEST_DB_PORT"
echo "  User: $TEST_DB_USER"
echo "  Database: $TEST_DB_NAME"
echo ""

cd "$BACKEND_DIR"

# Run tests
# Use -p 1 for running all tests to avoid test isolation issues
if [ "$1" == "functional" ]; then
    echo "Running functional tests..."
    go test ./internal/api/rest -v -run "TestFunctional" "${@:2}"
elif [ "$1" == "all" ]; then
    echo "Running all tests (sequential to avoid isolation issues)..."
    go test ./... -v -p 1 "${@:2}"
else
    echo "Running tests in: ${1:-./...}"
    go test "${1:-./...}" -v "${@:2}"
fi

