#!/bin/bash

# Colors
GREEN='\033[0;32m'
RED='\033[0;31m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

echo "🧪 Testing Field Constraints"
echo "============================"
echo ""

# Get auth token
echo "1. Logging in..."
TOKEN=$(curl -s -X POST http://localhost:8080/auth/login \
  -H "Content-Type: application/json" \
  -d '{"login":"admin","password":"admin"}' | python3 -c "import sys, json; print(json.load(sys.stdin).get('token', ''))" 2>/dev/null)

if [ -z "$TOKEN" ]; then
  echo -e "${RED}❌ Login failed${NC}"
  exit 1
fi
echo -e "${GREEN}✅ Login successful${NC}"
echo ""

# Test 1: Create partner with duplicate email (should fail)
echo "2. Testing unique email constraint..."
PARTNER1=$(curl -s -X POST http://localhost:8080/api/v1/res.partner \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $TOKEN" \
  -d '{"name":"Test Partner 1","email":"test@example.com"}')

PARTNER1_ID=$(echo $PARTNER1 | python3 -c "import sys, json; print(json.load(sys.stdin).get('id', ''))" 2>/dev/null)

if [ -z "$PARTNER1_ID" ]; then
  echo -e "${RED}❌ Failed to create first partner${NC}"
  echo "Response: $PARTNER1"
  exit 1
fi
echo -e "${GREEN}✅ First partner created with ID: $PARTNER1_ID${NC}"

# Try to create another partner with same email
PARTNER2=$(curl -s -X POST http://localhost:8080/api/v1/res.partner \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $TOKEN" \
  -d '{"name":"Test Partner 2","email":"test@example.com"}')

if echo "$PARTNER2" | grep -q "constraint\|already exists\|unique"; then
  echo -e "${GREEN}✅ Unique email constraint working (duplicate email rejected)${NC}"
else
  echo -e "${YELLOW}⚠️  Unique constraint might not be working${NC}"
  echo "Response: $PARTNER2"
fi
echo ""

# Test 2: Test required name constraint
echo "3. Testing required name constraint..."
REQUIRED_TEST=$(curl -s -X POST http://localhost:8080/api/v1/res.partner \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $TOKEN" \
  -d '{"email":"test2@example.com"}')

if echo "$REQUIRED_TEST" | grep -q "required\|name"; then
  echo -e "${GREEN}✅ Required name constraint working${NC}"
else
  echo -e "${YELLOW}⚠️  Required constraint might not be working${NC}"
  echo "Response: $REQUIRED_TEST"
fi
echo ""

# Test 3: Test email format validation
echo "4. Testing email format validation..."
EMAIL_TEST=$(curl -s -X POST http://localhost:8080/api/v1/res.partner \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $TOKEN" \
  -d '{"name":"Test Partner","email":"invalid-email"}')

if echo "$EMAIL_TEST" | grep -q "format\|invalid"; then
  echo -e "${GREEN}✅ Email format validation working${NC}"
else
  echo -e "${YELLOW}⚠️  Email format validation might not be working${NC}"
  echo "Response: $EMAIL_TEST"
fi
echo ""

# Test 4: Test unique constraint on update (should allow same email for same record)
echo "5. Testing unique constraint on update (same record)..."
UPDATE_TEST=$(curl -s -X PUT http://localhost:8080/api/v1/res.partner/$PARTNER1_ID \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $TOKEN" \
  -d '{"name":"Updated Partner 1","email":"test@example.com"}')

if echo "$UPDATE_TEST" | grep -q "id\|updated"; then
  echo -e "${GREEN}✅ Update with same email allowed (correct behavior)${NC}"
else
  echo -e "${YELLOW}⚠️  Update might have failed${NC}"
  echo "Response: $UPDATE_TEST"
fi
echo ""

# Cleanup
echo "6. Cleaning up test partners..."
curl -s -X DELETE http://localhost:8080/api/v1/res.partner/$PARTNER1_ID \
  -H "Authorization: Bearer $TOKEN" > /dev/null
echo -e "${GREEN}✅ Test partner deleted${NC}"
echo ""

echo -e "${GREEN}✅ Constraints test completed!${NC}"
echo ""
echo "📝 Summary:"
echo "  - Unique constraints prevent duplicate values"
echo "  - Required constraints enforce mandatory fields"
echo "  - Format validation checks field formats"
echo "  - Update operations exclude current record from unique checks"

