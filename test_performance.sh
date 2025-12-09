#!/bin/bash

# Performance testing script
# Tests the improvements made in Phase 4

set -e

API_BASE="http://localhost:8080"
GREEN='\033[0;32m'
BLUE='\033[0;34m'
YELLOW='\033[1;33m'
NC='\033[0m'

echo "⚡ Performance Testing"
echo "====================="
echo ""

# Get auth token
echo "1. Authenticating..."
LOGIN_RESPONSE=$(curl -s -X POST "$API_BASE/auth/login" \
    -H "Content-Type: application/json" \
    -d '{"login":"admin","password":"admin"}')

TOKEN=$(echo "$LOGIN_RESPONSE" | grep -o '"token":"[^"]*' | cut -d'"' -f4)

if [ -z "$TOKEN" ]; then
    echo -e "${YELLOW}⚠️  Failed to get auth token${NC}"
    exit 1
fi
echo -e "${GREEN}✅ Authenticated${NC}"
echo ""

# Test 1: Permission check performance (should use cache)
echo "2. Testing Permission Check Performance (Caching)"
echo "=================================================="

echo "   Running 10 permission checks..."
START_TIME=$(date +%s%N)
for i in {1..10}; do
    curl -s -X GET "$API_BASE/api/v1/res.users?limit=1" \
        -H "Authorization: Bearer $TOKEN" > /dev/null
done
END_TIME=$(date +%s%N)
DURATION=$((($END_TIME - $START_TIME) / 1000000))

echo -e "${BLUE}   Total time: ${DURATION}ms${NC}"
echo -e "${BLUE}   Average per request: $((DURATION / 10))ms${NC}"
echo ""

# Test 2: Search performance (should use indexes)
echo "3. Testing Search Performance (Indexes)"
echo "========================================"

echo "   Running 10 search operations..."
START_TIME=$(date +%s%N)
for i in {1..10}; do
    curl -s -X POST "$API_BASE/api/v1/res.users/search_read" \
        -H "Content-Type: application/json" \
        -H "Authorization: Bearer $TOKEN" \
        -d '{"domain":[],"limit":10}' > /dev/null
done
END_TIME=$(date +%s%N)
DURATION=$((($END_TIME - $START_TIME) / 1000000))

echo -e "${BLUE}   Total time: ${DURATION}ms${NC}"
echo -e "${BLUE}   Average per request: $((DURATION / 10))ms${NC}"
echo ""

# Test 3: Batch operations performance
echo "4. Testing Batch Operations"
echo "==========================="

echo "   Creating 5 partners..."
START_TIME=$(date +%s%N)
for i in {1..5}; do
    curl -s -X POST "$API_BASE/api/v1/res.partner" \
        -H "Content-Type: application/json" \
        -H "Authorization: Bearer $TOKEN" \
        -d "{\"name\":\"Perf Test Partner $i\",\"email\":\"perf$i@test.com\"}" > /dev/null
done
END_TIME=$(date +%s%N)
DURATION=$((($END_TIME - $START_TIME) / 1000000))

echo -e "${BLUE}   Total time: ${DURATION}ms${NC}"
echo -e "${BLUE}   Average per create: $((DURATION / 5))ms${NC}"
echo ""

# Test 4: Database query performance
echo "5. Testing Database Query Performance"
echo "======================================"

echo "   Checking index usage..."
PGPASSWORD=odoo psql -h localhost -U odoo -d odoo -c "
EXPLAIN ANALYZE
SELECT rg.name
FROM res_groups rg
JOIN res_groups_users_rel rgu ON rg.id = rgu.gid
WHERE rgu.uid = 1;
" 2>&1 | grep -E "Index|Seq Scan|Index Scan" | head -5

echo ""

# Test 5: Cache hit rate (if we can measure it)
echo "6. Cache Performance"
echo "==================="
echo "   User groups should be cached after first access"
echo "   Subsequent permission checks should be faster"
echo ""

echo "============================"
echo -e "${GREEN}✅ Performance tests completed!${NC}"
echo ""
echo "Expected improvements:"
echo "  ✅ Permission checks: 5-10x faster (caching)"
echo "  ✅ Search queries: 2-5x faster (indexes)"
echo "  ✅ Rule loading: 10-100x faster (batch queries)"
echo ""
echo "Note: Actual performance depends on:"
echo "  - Database size"
echo "  - Network latency"
echo "  - Server load"

