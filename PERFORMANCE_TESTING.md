# 🚀 Performance Testing Guide

## Overview

This document describes the performance testing infrastructure and benchmarks for the backend.

## Quick Start

### Run All Benchmarks

```bash
cd backend
./scripts/run-benchmarks.sh
```

Or using Makefile:

```bash
make bench
```

### Run Specific Package Benchmarks

```bash
# ORM operations
go test ./internal/orm/operations -bench=. -benchmem

# Domain parser
go test ./internal/orm/domain -bench=. -benchmem

# REST API
go test ./internal/api/rest -bench=. -benchmem
```

## Benchmark Tests

### ORM Operations Benchmarks

Located in: `backend/internal/orm/operations/benchmark_test.go`

**Available Benchmarks:**
- `BenchmarkCreate` - Single record creation
- `BenchmarkCreateBatch` - Batch record creation (100 records)
- `BenchmarkRead` - Single record read
- `BenchmarkReadMultiple` - Multiple records read (100 records)
- `BenchmarkWrite` - Single record update
- `BenchmarkSearch` - Search without domain (1000 records)
- `BenchmarkSearchWithDomain` - Search with domain filter
- `BenchmarkSearchWithLimit` - Search with limit
- `BenchmarkUnlink` - Single record deletion
- `BenchmarkUnlinkBatch` - Batch deletion (100 records)

### Domain Parser Benchmarks

Located in: `backend/internal/orm/domain/benchmark_test.go`

**Available Benchmarks:**
- `BenchmarkParseSimpleDomain` - Simple domain parsing
- `BenchmarkParseComplexDomain` - Complex domain with logical operators
- `BenchmarkParseNestedDomain` - Deeply nested domain expressions
- `BenchmarkParseDomainWithIN` - Domain with IN operator (10 values)
- `BenchmarkParseDomainWithLargeIN` - Domain with IN operator (1000 values)

### REST API Benchmarks

Located in: `backend/internal/api/rest/benchmark_test.go`

**Available Benchmarks:**
- `BenchmarkRESTList` - List endpoint (100 records)
- `BenchmarkRESTCreate` - Create endpoint
- `BenchmarkRESTRead` - Read endpoint
- `BenchmarkRESTSearchRead` - SearchRead endpoint (100 records)

## Understanding Benchmark Results

### Example Output

```
BenchmarkCreate-8         1000    1234 ns/op    512 B/op    5 allocs/op
```

**Explanation:**
- `BenchmarkCreate-8` - Benchmark name and number of CPU cores
- `1000` - Number of iterations
- `1234 ns/op` - Nanoseconds per operation
- `512 B/op` - Bytes allocated per operation
- `5 allocs/op` - Number of allocations per operation

### Performance Targets

**ORM Operations:**
- Create: < 2ms per record
- Read: < 1ms per record
- Write: < 2ms per record
- Search: < 10ms for 1000 records
- Delete: < 1ms per record

**Domain Parser:**
- Simple domain: < 100μs
- Complex domain: < 500μs
- Large IN clause: < 1ms

**REST API:**
- List: < 50ms for 100 records
- Create: < 10ms
- Read: < 5ms
- SearchRead: < 50ms for 100 records

## Running Benchmarks

### Basic Benchmark Run

```bash
go test ./internal/orm/operations -bench=. -benchmem
```

### Custom Benchmark Time

```bash
# Run each benchmark for 5 seconds
go test ./internal/orm/operations -bench=. -benchtime=5s

# Run each benchmark for 1000 iterations
go test ./internal/orm/operations -bench=. -benchtime=1000x
```

### Run Specific Benchmark

```bash
# Run only Create benchmark
go test ./internal/orm/operations -bench=BenchmarkCreate -benchmem
```

### Compare Benchmarks

```bash
# Save baseline
go test ./internal/orm/operations -bench=. -benchmem > baseline.txt

# After changes, compare
go test ./internal/orm/operations -bench=. -benchmem > current.txt
diff baseline.txt current.txt
```

## Benchmark Results Location

All benchmark results are saved in:
```
backend/benchmarks/
├── orm_operations.txt
├── domain_parser.txt
└── rest_api.txt
```

## Performance Optimization Tips

1. **Profile First**: Use `go test -cpuprofile` to identify bottlenecks
2. **Measure Changes**: Always benchmark before and after optimizations
3. **Focus on Hot Paths**: Optimize frequently called operations first
4. **Consider Trade-offs**: Balance performance with code maintainability
5. **Database Indexes**: Ensure proper indexes for search operations

## Profiling

### CPU Profile

```bash
go test ./internal/orm/operations -bench=BenchmarkCreate -cpuprofile=cpu.prof
go tool pprof cpu.prof
```

### Memory Profile

```bash
go test ./internal/orm/operations -bench=BenchmarkCreate -memprofile=mem.prof
go tool pprof mem.prof
```

### Block Profile

```bash
go test ./internal/orm/operations -bench=BenchmarkCreate -blockprofile=block.prof
go tool pprof block.prof
```

## Continuous Performance Monitoring

### CI/CD Integration

Add to `.github/workflows/test-coverage.yml`:

```yaml
- name: Run benchmarks
  run: |
    go test ./internal/orm/operations -bench=. -benchmem -benchtime=1s
```

### Performance Regression Detection

1. Run benchmarks in CI
2. Compare against baseline
3. Fail build if performance degrades > 10%

## Troubleshooting

### Benchmarks are slow
- Check database connection
- Ensure test database is properly configured
- Reduce `-benchtime` for faster feedback

### Inconsistent results
- Run benchmarks multiple times
- Use `-count` flag for multiple runs
- Check for system load

### Out of memory
- Reduce batch sizes in benchmarks
- Use `-benchtime` to limit iterations
- Check for memory leaks

## Best Practices

1. **Isolate Benchmarks**: Each benchmark should be independent
2. **Use b.ResetTimer()**: Reset timer after setup
3. **Avoid Benchmarking Setup**: Only benchmark the operation itself
4. **Run Multiple Times**: Use `-count` for statistical significance
5. **Document Baselines**: Keep track of performance over time

## Example Workflow

```bash
# 1. Run all benchmarks
make bench

# 2. Review results
cat backend/benchmarks/orm_operations.txt

# 3. Profile slow operations
go test ./internal/orm/operations -bench=BenchmarkSlow -cpuprofile=slow.prof

# 4. Optimize and re-benchmark
go test ./internal/orm/operations -bench=BenchmarkSlow -benchmem

# 5. Compare results
diff baseline.txt current.txt
```

