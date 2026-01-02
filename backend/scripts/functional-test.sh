#!/bin/bash
# Functional test runner with log capture
# This script runs functional tests and captures both console and server logs

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
BACKEND_DIR="$PROJECT_ROOT/backend"
FRONTEND_DIR="$PROJECT_ROOT/frontend"

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

# Test results directory
TEST_RESULTS_DIR="$PROJECT_ROOT/test-results"
mkdir -p "$TEST_RESULTS_DIR"

echo -e "${GREEN}🧪 Starting Functional Tests with Log Capture${NC}"
echo ""

# Function to capture server logs
capture_server_logs() {
    local container_name=$1
    local output_file=$2
    
    echo "📋 Capturing server logs from $container_name..."
    docker compose logs --tail=1000 "$container_name" > "$output_file" 2>&1 || true
}

# Function to run backend functional tests
run_backend_tests() {
    echo -e "${YELLOW}Running Backend Functional Tests...${NC}"
    cd "$BACKEND_DIR"
    
    # Capture logs before tests
    SERVER_LOG_FILE="$TEST_RESULTS_DIR/backend-server-logs-$(date +%Y%m%d-%H%M%S).log"
    capture_server_logs "backend" "$SERVER_LOG_FILE"
    
    # Run tests
    go test ./internal/api/rest -v -run TestFunctional -timeout 30m 2>&1 | tee "$TEST_RESULTS_DIR/backend-functional-tests.log"
    
    TEST_EXIT_CODE=${PIPESTATUS[0]}
    
    # Capture logs after tests
    capture_server_logs "backend" "$SERVER_LOG_FILE"
    
    if [ $TEST_EXIT_CODE -eq 0 ]; then
        echo -e "${GREEN}✅ Backend functional tests passed${NC}"
    else
        echo -e "${RED}❌ Backend functional tests failed${NC}"
    fi
    
    return $TEST_EXIT_CODE
}

# Function to run frontend functional tests
run_frontend_tests() {
    echo -e "${YELLOW}Running Frontend Functional Tests...${NC}"
    cd "$FRONTEND_DIR"
    
    # Capture logs before tests
    SERVER_LOG_FILE="$TEST_RESULTS_DIR/frontend-server-logs-$(date +%Y%m%d-%H%M%S).log"
    capture_server_logs "backend" "$SERVER_LOG_FILE"
    
    # Run Playwright tests
    npm run test:e2e -- functional.spec.ts 2>&1 | tee "$TEST_RESULTS_DIR/frontend-functional-tests.log"
    
    TEST_EXIT_CODE=${PIPESTATUS[0]}
    
    # Capture logs after tests
    capture_server_logs "backend" "$SERVER_LOG_FILE"
    
    if [ $TEST_EXIT_CODE -eq 0 ]; then
        echo -e "${GREEN}✅ Frontend functional tests passed${NC}"
    else
        echo -e "${RED}❌ Frontend functional tests failed${NC}"
    fi
    
    return $TEST_EXIT_CODE
}

# Function to review logs
review_logs() {
    echo ""
    echo -e "${YELLOW}📊 Test Results Summary${NC}"
    echo "================================"
    
    # Backend test results
    if [ -f "$TEST_RESULTS_DIR/backend-functional-tests.log" ]; then
        echo ""
        echo "Backend Test Results:"
        echo "---------------------"
        grep -E "(PASS|FAIL|===)" "$TEST_RESULTS_DIR/backend-functional-tests.log" | tail -20
    fi
    
    # Frontend test results
    if [ -f "$TEST_RESULTS_DIR/frontend-functional-tests.log" ]; then
        echo ""
        echo "Frontend Test Results:"
        echo "----------------------"
        grep -E "(passed|failed|Error|Warning)" "$TEST_RESULTS_DIR/frontend-functional-tests.log" | tail -20
    fi
    
    # Server logs summary
    echo ""
    echo "Server Logs Summary:"
    echo "-------------------"
    for log_file in "$TEST_RESULTS_DIR"/backend-server-logs-*.log; do
        if [ -f "$log_file" ]; then
            echo "File: $(basename "$log_file")"
            echo "  Errors: $(grep -c -i "error" "$log_file" || echo "0")"
            echo "  Warnings: $(grep -c -i "warn" "$log_file" || echo "0")"
        fi
    done
    
    echo ""
    echo "Test results saved to: $TEST_RESULTS_DIR"
}

# Main execution
main() {
    BACKEND_PASSED=0
    FRONTEND_PASSED=0
    
    # Run backend tests
    if run_backend_tests; then
        BACKEND_PASSED=1
    fi
    
    # Run frontend tests
    if run_frontend_tests; then
        FRONTEND_PASSED=1
    fi
    
    # Review logs
    review_logs
    
    # Final status
    echo ""
    if [ $BACKEND_PASSED -eq 1 ] && [ $FRONTEND_PASSED -eq 1 ]; then
        echo -e "${GREEN}✅ All functional tests passed!${NC}"
        exit 0
    else
        echo -e "${RED}❌ Some functional tests failed${NC}"
        exit 1
    fi
}

# Check if specific test type requested
if [ "$1" == "backend" ]; then
    run_backend_tests
    review_logs
elif [ "$1" == "frontend" ]; then
    run_frontend_tests
    review_logs
else
    main
fi

