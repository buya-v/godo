#!/bin/bash

# Benchmark Runner Script
# Runs performance benchmarks for ORM operations and API endpoints

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BACKEND_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
BENCHMARK_DIR="$BACKEND_DIR/benchmarks"

echo "🏃 Running Performance Benchmarks..."
echo ""

# Create benchmarks directory
mkdir -p "$BENCHMARK_DIR"

# Change to backend directory
cd "$BACKEND_DIR"

# Run ORM operation benchmarks
echo "📊 ORM Operations Benchmarks:"
echo "=============================="
go test ./internal/orm/operations -bench=. -benchmem -benchtime=3s > "$BENCHMARK_DIR/orm_operations.txt" 2>&1 || true
cat "$BENCHMARK_DIR/orm_operations.txt"

echo ""
echo "📊 Domain Parser Benchmarks:"
echo "=============================="
go test ./internal/orm/domain -bench=. -benchmem -benchtime=3s > "$BENCHMARK_DIR/domain_parser.txt" 2>&1 || true
cat "$BENCHMARK_DIR/domain_parser.txt"

echo ""
echo "📊 REST API Benchmarks:"
echo "=============================="
go test ./internal/api/rest -bench=. -benchmem -benchtime=3s > "$BENCHMARK_DIR/rest_api.txt" 2>&1 || true
cat "$BENCHMARK_DIR/rest_api.txt"

echo ""
echo "📁 Benchmark results saved to:"
echo "   - ORM Operations: $BENCHMARK_DIR/orm_operations.txt"
echo "   - Domain Parser:  $BENCHMARK_DIR/domain_parser.txt"
echo "   - REST API:       $BENCHMARK_DIR/rest_api.txt"
echo ""

# Generate summary
echo "📈 Benchmark Summary:"
echo "======================"
echo ""
echo "ORM Operations:"
grep -E "^Benchmark" "$BENCHMARK_DIR/orm_operations.txt" | head -10 || echo "No results"
echo ""
echo "Domain Parser:"
grep -E "^Benchmark" "$BENCHMARK_DIR/domain_parser.txt" | head -10 || echo "No results"
echo ""
echo "REST API:"
grep -E "^Benchmark" "$BENCHMARK_DIR/rest_api.txt" | head -10 || echo "No results"

