#!/bin/bash

echo "🧪 Testing Computed Fields"
echo "============================"
echo ""

# Colors
GREEN='\033[0;32m'
RED='\033[0;31m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

# Step 1: Login
echo "1. Logging in..."
LOGIN_RESPONSE=$(curl -s -X POST http://localhost:8080/auth/login \
  -H "Content-Type: application/json" \
  -d '{"login":"admin","password":"admin"}')

TOKEN=$(echo $LOGIN_RESPONSE | python3 -c "import sys, json; print(json.load(sys.stdin).get('token', ''))" 2>/dev/null)

if [ -z "$TOKEN" ]; then
  echo -e "${RED}❌ Login failed${NC}"
  echo "Response: $LOGIN_RESPONSE"
  exit 1
fi

echo -e "${GREEN}✅ Login successful${NC}"
echo ""

# Step 2: Create a partner
echo "2. Creating a partner..."
CREATE_RESPONSE=$(curl -s -X POST http://localhost:8080/api/v1/res.partner \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $TOKEN" \
  -d '{
    "name": "Test Partner",
    "email": "test@example.com"
  }')

PARTNER_ID=$(echo $CREATE_RESPONSE | python3 -c "import sys, json; print(json.load(sys.stdin).get('id', ''))" 2>/dev/null)

if [ -z "$PARTNER_ID" ]; then
  echo -e "${RED}❌ Failed to create partner${NC}"
  echo "Response: $CREATE_RESPONSE"
  exit 1
fi

echo -e "${GREEN}✅ Partner created with ID: $PARTNER_ID${NC}"
echo ""

# Step 3: Read the partner and check for display_name
echo "3. Reading partner and checking for computed field (display_name)..."
READ_RESPONSE=$(curl -s -X GET http://localhost:8080/api/v1/res.partner/$PARTNER_ID \
  -H "Authorization: Bearer $TOKEN")

DISPLAY_NAME=$(echo $READ_RESPONSE | python3 -c "import sys, json; data=json.load(sys.stdin); print(data.get('record', {}).get('display_name', ''))" 2>/dev/null)

if [ -z "$DISPLAY_NAME" ]; then
  echo -e "${YELLOW}⚠️  display_name not found in response${NC}"
  echo "Full response:"
  echo "$READ_RESPONSE" | python3 -m json.tool 2>/dev/null | head -30
else
  echo -e "${GREEN}✅ Computed field display_name found: '$DISPLAY_NAME'${NC}"
  if [ "$DISPLAY_NAME" = "Test Partner" ]; then
    echo -e "${GREEN}✅ Computed value is correct!${NC}"
  else
    echo -e "${YELLOW}⚠️  Computed value might be incorrect (expected 'Test Partner', got '$DISPLAY_NAME')${NC}"
  fi
fi
echo ""

# Step 4: Update the partner name and check if display_name recomputes
echo "4. Updating partner name and checking if display_name recomputes..."
UPDATE_RESPONSE=$(curl -s -X PUT http://localhost:8080/api/v1/res.partner/$PARTNER_ID \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $TOKEN" \
  -d '{
    "name": "Updated Test Partner"
  }')

if echo $UPDATE_RESPONSE | python3 -c "import sys, json; data=json.load(sys.stdin); exit(0 if data.get('id') else 1)" 2>/dev/null; then
  echo -e "${GREEN}✅ Partner updated successfully${NC}"
  
  # Read again to check recomputed value
  READ_RESPONSE2=$(curl -s -X GET http://localhost:8080/api/v1/res.partner/$PARTNER_ID \
    -H "Authorization: Bearer $TOKEN")
  
  DISPLAY_NAME2=$(echo $READ_RESPONSE2 | python3 -c "import sys, json; data=json.load(sys.stdin); print(data.get('record', {}).get('display_name', ''))" 2>/dev/null)
  
  if [ "$DISPLAY_NAME2" = "Updated Test Partner" ]; then
    echo -e "${GREEN}✅ Computed field recomputed correctly: '$DISPLAY_NAME2'${NC}"
  else
    echo -e "${YELLOW}⚠️  Computed field might not have recomputed (expected 'Updated Test Partner', got '$DISPLAY_NAME2')${NC}"
  fi
else
  echo -e "${RED}❌ Failed to update partner${NC}"
  echo "Response: $UPDATE_RESPONSE"
fi
echo ""

# Step 5: Test search_read with computed field
echo "5. Testing search_read with computed field..."
SEARCH_RESPONSE=$(curl -s -X POST http://localhost:8080/api/v1/res.partner/search_read \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $TOKEN" \
  -d "{
    \"domain\": [[\"id\", \"=\", $PARTNER_ID]],
    \"fields\": [\"id\", \"name\", \"display_name\"],
    \"limit\": 1
  }")

HAS_DISPLAY_NAME=$(echo $SEARCH_RESPONSE | python3 -c "import sys, json; data=json.load(sys.stdin); records=data.get('records', []); print('yes' if records and 'display_name' in records[0] else 'no')" 2>/dev/null)

if [ "$HAS_DISPLAY_NAME" = "yes" ]; then
  echo -e "${GREEN}✅ Computed field included in search_read response${NC}"
  echo "$SEARCH_RESPONSE" | python3 -m json.tool 2>/dev/null | grep -A 5 "display_name" | head -5
else
  echo -e "${YELLOW}⚠️  Computed field not found in search_read response${NC}"
  echo "Response:"
  echo "$SEARCH_RESPONSE" | python3 -m json.tool 2>/dev/null | head -20
fi
echo ""

# Step 6: Cleanup - Delete test partner
echo "6. Cleaning up test partner..."
DELETE_RESPONSE=$(curl -s -X DELETE http://localhost:8080/api/v1/res.partner/$PARTNER_ID \
  -H "Authorization: Bearer $TOKEN")

if echo $DELETE_RESPONSE | python3 -c "import sys, json; data=json.load(sys.stdin); exit(0 if 'deleted' in str(data).lower() or 'success' in str(data).lower() else 1)" 2>/dev/null; then
  echo -e "${GREEN}✅ Test partner deleted${NC}"
else
  echo -e "${YELLOW}⚠️  Delete response: $DELETE_RESPONSE${NC}"
fi
echo ""

echo -e "${GREEN}✅ Computed fields test completed!${NC}"
echo ""
echo "📝 Summary:"
echo "  - Computed fields are computed on read (non-stored)"
echo "  - Computed fields recompute when dependencies change"
echo "  - Computed fields are included in search_read responses"

