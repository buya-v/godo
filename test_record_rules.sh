#!/bin/bash

echo "🧪 Testing Record Rules API"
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

# Step 2: Get a model ID
echo "2. Getting model ID for res.partner..."
MODEL_RESPONSE=$(curl -s -X POST http://localhost:8080/api/v1/ir.model/search_read \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $TOKEN" \
  -d '{"domain":[["model","=","res.partner"]],"fields":["id","model"],"limit":1}')

MODEL_ID=$(echo $MODEL_RESPONSE | python3 -c "import sys, json; data=json.load(sys.stdin); print(data['records'][0]['id'] if data.get('records') else '')" 2>/dev/null)

if [ -z "$MODEL_ID" ]; then
  echo -e "${RED}❌ Failed to get model ID${NC}"
  echo "Response: $MODEL_RESPONSE"
  exit 1
fi

echo -e "${GREEN}✅ Model ID: $MODEL_ID${NC}"
echo ""

# Step 3: Create a test record rule
echo "3. Creating test record rule..."
CREATE_RESPONSE=$(curl -s -X POST http://localhost:8080/api/v1/ir.rule \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $TOKEN" \
  -d "{
    \"name\": \"Test Record Rule\",
    \"model_id\": $MODEL_ID,
    \"domain_force\": \"[[\\\"name\\\", \\\"=\\\", \\\"test\\\"]]\",
    \"active\": true,
    \"global\": false,
    \"groups\": null
  }")

RULE_ID=$(echo $CREATE_RESPONSE | python3 -c "import sys, json; print(json.load(sys.stdin).get('id', ''))" 2>/dev/null)

if [ -z "$RULE_ID" ]; then
  echo -e "${RED}❌ Failed to create record rule${NC}"
  echo "Response: $CREATE_RESPONSE"
  exit 1
fi

echo -e "${GREEN}✅ Record rule created with ID: $RULE_ID${NC}"
echo ""

# Step 4: Read the created rule
echo "4. Reading created record rule..."
READ_RESPONSE=$(curl -s -X GET http://localhost:8080/api/v1/ir.rule/$RULE_ID \
  -H "Authorization: Bearer $TOKEN")

if echo $READ_RESPONSE | python3 -c "import sys, json; data=json.load(sys.stdin); exit(0 if data.get('id') else 1)" 2>/dev/null; then
  echo -e "${GREEN}✅ Successfully read record rule${NC}"
  echo "$READ_RESPONSE" | python3 -m json.tool 2>/dev/null | head -20
else
  echo -e "${RED}❌ Failed to read record rule${NC}"
  echo "Response: $READ_RESPONSE"
fi
echo ""

# Step 5: List all record rules
echo "5. Listing all record rules..."
LIST_RESPONSE=$(curl -s -X POST http://localhost:8080/api/v1/ir.rule/search_read \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $TOKEN" \
  -d '{"domain":[],"fields":["id","name","model_id","domain_force","active","global"],"limit":10}')

COUNT=$(echo $LIST_RESPONSE | python3 -c "import sys, json; print(json.load(sys.stdin).get('count', 0))" 2>/dev/null)
echo -e "${GREEN}✅ Found $COUNT record rule(s)${NC}"
echo ""

# Step 6: Update the rule
echo "6. Updating record rule..."
UPDATE_RESPONSE=$(curl -s -X PUT http://localhost:8080/api/v1/ir.rule/$RULE_ID \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $TOKEN" \
  -d "{
    \"name\": \"Updated Test Record Rule\",
    \"domain_force\": \"[[\\\"name\\\", \\\"!=\\\", \\\"test\\\"]]\"
  }")

if echo $UPDATE_RESPONSE | python3 -c "import sys, json; data=json.load(sys.stdin); exit(0 if data.get('id') else 1)" 2>/dev/null; then
  echo -e "${GREEN}✅ Successfully updated record rule${NC}"
else
  echo -e "${RED}❌ Failed to update record rule${NC}"
  echo "Response: $UPDATE_RESPONSE"
fi
echo ""

# Step 7: Delete the test rule
echo "7. Deleting test record rule..."
DELETE_RESPONSE=$(curl -s -X DELETE http://localhost:8080/api/v1/ir.rule/$RULE_ID \
  -H "Authorization: Bearer $TOKEN")

if echo $DELETE_RESPONSE | python3 -c "import sys, json; data=json.load(sys.stdin); exit(0 if 'deleted' in str(data).lower() or 'success' in str(data).lower() else 1)" 2>/dev/null; then
  echo -e "${GREEN}✅ Successfully deleted record rule${NC}"
else
  echo -e "${YELLOW}⚠️  Delete response: $DELETE_RESPONSE${NC}"
fi
echo ""

echo -e "${GREEN}✅ All API tests completed!${NC}"
echo ""
echo "🌐 Next: Test the UI at http://localhost:3000/record-rules"

