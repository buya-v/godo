# Makefile for backend development

.PHONY: test test-cover test-cover-html test-cover-package test-verbose clean-coverage

# Run all tests
test:
	go test ./... -v

# Run tests with coverage
test-cover:
	@./scripts/test-coverage.sh

# Generate and open HTML coverage report
test-cover-html:
	@./scripts/test-coverage-html.sh

# Show coverage by package
test-cover-package:
	@./scripts/test-coverage-by-package.sh

# Run tests verbosely
test-verbose:
	go test ./... -v -cover

# Clean coverage files
clean-coverage:
	rm -rf coverage/
	rm -f coverage.out

# Run tests for specific package
test-package:
	@if [ -z "$(PKG)" ]; then \
		echo "Usage: make test-package PKG=./internal/orm/operations"; \
		exit 1; \
	fi
	go test $(PKG) -v -cover

# Run tests with race detector
test-race:
	go test ./... -race

# Run benchmarks
bench:
	@./scripts/run-benchmarks.sh

# Run benchmarks for specific package
bench-package:
	@if [ -z "$(PKG)" ]; then \
		echo "Usage: make bench-package PKG=./internal/orm/operations"; \
		exit 1; \
	fi
	go test $(PKG) -bench=. -benchmem -benchtime=3s

# Format code
fmt:
	go fmt ./...

# Lint code
lint:
	golangci-lint run ./...

# Build
build:
	go build ./cmd/server

# Run server
run:
	go run ./cmd/server
