# Makefile for backend development

.PHONY: test test-unit test-integration test-parallel test-cover test-cover-html test-cover-package test-verbose clean-coverage dev watch install-tools

# Run all tests (with -p 1 to prevent cross-package test interference)
# Tests share a database and require sequential package execution
test:
	../scripts/test-backend.sh integration

# Run without requiring PostgreSQL; database-backed tests are explicit skips.
test-unit:
	../scripts/test-backend.sh unit

# Require PostgreSQL and fail immediately when test infrastructure is absent.
test-integration:
	../scripts/test-backend.sh integration

# Run tests in parallel (faster but may have race conditions with database)
test-parallel:
	go test ./...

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
	go test -p 1 ./... -v -cover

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
	go test -p 1 ./... -race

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

# Build and test - runs tests after build
build-test: build test

# Run server
run:
	go run ./cmd/server

# Test specific module installer
test-installer:
	go test ./internal/modules -v -run TestBootstrapModuleModels

# Test all module-related tests
test-modules:
	go test ./internal/modules -v

# Test bootstrap security functions
test-bootstrap:
	go test ./internal/models -v -run TestBootstrap

# Test all security-related tests
test-security:
	go test ./internal/models -v -run "TestBootstrap|TestSecurity"
	go test ./internal/security -v

# Auto-test: runs tests automatically after significant changes
auto-test: fmt lint test
	@echo "✅ All tests passed!"

# Development server with hot reload
dev:
	@if command -v air > /dev/null; then \
		air; \
	else \
		echo "Air not installed. Run 'make install-tools' first."; \
		exit 1; \
	fi

# Alias for dev
watch: dev

# Install development tools
install-tools:
	@echo "Installing development tools..."
	go install github.com/air-verse/air@latest
	go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest
	@echo "✅ Development tools installed!"
	@echo ""
	@echo "Available tools:"
	@echo "  air            - Hot reload for Go applications"
	@echo "  golangci-lint  - Go linter aggregator"
	@echo ""
	@echo "Run 'make dev' to start the server with hot reload"
