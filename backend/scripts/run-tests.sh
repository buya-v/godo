#!/bin/bash
# Test runner script with proper environment variables

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BACKEND_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"

# Set test database environment variables
export TEST_DB_HOST=localhost
export TEST_DB_PORT=5433
export TEST_DB_USER=godo
export TEST_DB_PASSWORD=godo
export TEST_DB_NAME=godo_test

echo "Running tests with database configuration:"
echo "  Host: $TEST_DB_HOST"
echo "  Port: $TEST_DB_PORT"
echo "  User: $TEST_DB_USER"
echo "  Database: $TEST_DB_NAME"
echo ""

cd "$BACKEND_DIR"

# Run tests
if [ "$1" == "functional" ]; then
    echo "Running functional tests..."
    go test ./internal/api/rest -v -run "TestFunctional" "$@"
elif [ "$1" == "all" ]; then
    echo "Running all tests..."
    go test ./... -v "$@"
else
    echo "Running tests in: ${1:-./...}"
    go test "${1:-./...}" -v "${@:2}"
fi

