#!/bin/bash
# Auto-test script that runs tests after significant changes
# Usage: ./scripts/auto-test.sh [package]

set -e

PACKAGE=${1:-"./..."}

echo "🧪 Running automated tests for: $PACKAGE"
echo ""

# Format code
echo "📝 Formatting code..."
go fmt $PACKAGE

# Run tests
echo "🧪 Running tests..."
go test $PACKAGE -v -cover

# Check if tests passed
if [ $? -eq 0 ]; then
    echo ""
    echo "✅ All tests passed!"
    exit 0
else
    echo ""
    echo "❌ Tests failed!"
    exit 1
fi

