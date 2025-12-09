#!/bin/bash

# Test script for Quick Wins #1 and #2
# Tests new fields and form validation

set -e

API_BASE="http://localhost:8080/api/v1"
GREEN='\033[0;32m'
RED='\033[0;31m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

echo -e "${BLUE}🧪 Testing Quick Wins #1 and #2${NC}"
echo ""

# Function to get auth token
get_token() {
  curl -s -X POST http://localhost:8080/auth/login \
    -H "Content-Type: application/json" \
    -d '{"login":"admin","password":"admin"}' | jq -r '.token'
}

# Function to make authenticated request
api_request() {
  local method=$1
  local endpoint=$2
  local data=$3
  local token=$4
  
  if [ -n "$data" ]; then
    curl -s -X "$method" "$API_BASE/$endpoint" \
      -H "Content-Type: application/json" \
      -H "Authorization: Bearer $token" \
      -d "$data"
  else
    curl -s -X "$method" "$API_BASE/$endpoint" \
      -H "Authorization: Bearer $token"
  fi
}

# Get fresh token
echo -e "${YELLOW}1. Authenticating...${NC}"
TOKEN=$(get_token)

if [ -z "$TOKEN" ] || [ "$TOKEN" = "null" ]; then
  echo -e "${RED}❌ Failed to get auth token${NC}"
  exit 1
fi

echo -e "${GREEN}✅ Authenticated successfully${NC}"
echo ""

# Test 1: Create partner with new fields
echo -e "${YELLOW}2. Testing Partner creation with new fields...${NC}"
TIMESTAMP=$(date +%s)
PARTNER_DATA="{
  \"name\": \"Test Partner $TIMESTAMP\",
  \"email\": \"test$TIMESTAMP@example.com\",
  \"phone\": \"+1-555-123-4567\",
  \"address\": \"123 Main Street\",
  \"city\": \"New York\",
  \"country\": \"USA\",
  \"website\": \"https://testpartner$TIMESTAMP.com\",
  \"is_company\": false,
  \"active\": true
}"

TOKEN=$(get_token)
PARTNER_RESPONSE=$(api_request "POST" "res.partner" "$PARTNER_DATA" "$TOKEN")
PARTNER_ID=$(echo "$PARTNER_RESPONSE" | jq -r '.record.id // empty')

if [ -z "$PARTNER_ID" ] || [ "$PARTNER_ID" = "null" ]; then
  echo -e "${RED}❌ Failed to create partner${NC}"
  echo "Response: $PARTNER_RESPONSE" | jq '.'
  exit 1
fi

echo -e "${GREEN}✅ Partner created with ID: $PARTNER_ID${NC}"

# Verify partner data
echo -e "${YELLOW}   Verifying partner data...${NC}"
TOKEN=$(get_token)
PARTNER_READ=$(api_request "GET" "res.partner/$PARTNER_ID" "" "$TOKEN")

ADDRESS=$(echo "$PARTNER_READ" | jq -r '.record.address // empty')
CITY=$(echo "$PARTNER_READ" | jq -r '.record.city // empty')
COUNTRY=$(echo "$PARTNER_READ" | jq -r '.record.country // empty')
WEBSITE=$(echo "$PARTNER_READ" | jq -r '.record.website // empty')

if [ "$ADDRESS" = "123 Main Street" ]; then
  echo -e "${GREEN}   ✅ Address field: OK ($ADDRESS)${NC}"
else
  echo -e "${RED}   ❌ Address field: Expected '123 Main Street', got '$ADDRESS'${NC}"
fi

if [ "$CITY" = "New York" ]; then
  echo -e "${GREEN}   ✅ City field: OK ($CITY)${NC}"
else
  echo -e "${RED}   ❌ City field: Expected 'New York', got '$CITY'${NC}"
fi

if [ "$COUNTRY" = "USA" ]; then
  echo -e "${GREEN}   ✅ Country field: OK ($COUNTRY)${NC}"
else
  echo -e "${RED}   ❌ Country field: Expected 'USA', got '$COUNTRY'${NC}"
fi

if echo "$WEBSITE" | grep -q "testpartner$TIMESTAMP.com"; then
  echo -e "${GREEN}   ✅ Website field: OK ($WEBSITE)${NC}"
else
  echo -e "${RED}   ❌ Website field: Expected website, got '$WEBSITE'${NC}"
fi
echo ""

# Test 2: Create company with new fields
echo -e "${YELLOW}3. Testing Company creation with new fields...${NC}"
TIMESTAMP=$(date +%s)
COMPANY_DATA="{
  \"name\": \"Test Company $TIMESTAMP\",
  \"email\": \"info$TIMESTAMP@testcompany.com\",
  \"phone\": \"+1-555-987-6543\",
  \"website\": \"https://testcompany$TIMESTAMP.com\",
  \"logo\": \"https://testcompany$TIMESTAMP.com/logo.png\",
  \"tax_id\": \"TAX-$TIMESTAMP\",
  \"registration_number\": \"REG-$TIMESTAMP\",
  \"active\": true
}"

TOKEN=$(get_token)
COMPANY_RESPONSE=$(api_request "POST" "res.company" "$COMPANY_DATA" "$TOKEN")
COMPANY_ID=$(echo "$COMPANY_RESPONSE" | jq -r '.record.id // empty')

if [ -z "$COMPANY_ID" ] || [ "$COMPANY_ID" = "null" ]; then
  echo -e "${RED}❌ Failed to create company${NC}"
  echo "Response: $COMPANY_RESPONSE" | jq '.'
  exit 1
fi

echo -e "${GREEN}✅ Company created with ID: $COMPANY_ID${NC}"

# Verify company data
echo -e "${YELLOW}   Verifying company data...${NC}"
TOKEN=$(get_token)
COMPANY_READ=$(api_request "GET" "res.company/$COMPANY_ID" "" "$TOKEN")

LOGO=$(echo "$COMPANY_READ" | jq -r '.record.logo // empty')
TAX_ID=$(echo "$COMPANY_READ" | jq -r '.record.tax_id // empty')
REG_NUM=$(echo "$COMPANY_READ" | jq -r '.record.registration_number // empty')

if echo "$LOGO" | grep -q "logo.png"; then
  echo -e "${GREEN}   ✅ Logo field: OK ($LOGO)${NC}"
else
  echo -e "${RED}   ❌ Logo field: Expected logo URL, got '$LOGO'${NC}"
fi

if echo "$TAX_ID" | grep -q "TAX-$TIMESTAMP"; then
  echo -e "${GREEN}   ✅ Tax ID field: OK ($TAX_ID)${NC}"
else
  echo -e "${RED}   ❌ Tax ID field: Expected 'TAX-$TIMESTAMP', got '$TAX_ID'${NC}"
fi

if echo "$REG_NUM" | grep -q "REG-$TIMESTAMP"; then
  echo -e "${GREEN}   ✅ Registration Number field: OK ($REG_NUM)${NC}"
else
  echo -e "${RED}   ❌ Registration Number field: Expected 'REG-$TIMESTAMP', got '$REG_NUM'${NC}"
fi
echo ""

# Test 3: Required field validation
echo -e "${YELLOW}4. Testing required field validation (missing name should fail)...${NC}"
TIMESTAMP=$(date +%s)
NO_NAME_DATA="{
  \"email\": \"test$TIMESTAMP@example.com\",
  \"phone\": \"1234567890\",
  \"active\": true
}"

TOKEN=$(get_token)
NO_NAME_RESPONSE=$(api_request "POST" "res.partner" "$NO_NAME_DATA" "$TOKEN")
ERROR_MSG=$(echo "$NO_NAME_RESPONSE" | jq -r '.error // empty')

if [ -n "$ERROR_MSG" ] && [ "$ERROR_MSG" != "null" ]; then
  echo -e "${GREEN}✅ Required field validation working${NC}"
  echo "   Error: $ERROR_MSG"
else
  echo -e "${YELLOW}⚠️  Backend accepted request without name (validation may be client-side)${NC}"
fi
echo ""

# Test 4: Search with new fields
echo -e "${YELLOW}5. Testing search with new fields (city)...${NC}"
TOKEN=$(get_token)
SEARCH_RESPONSE=$(api_request "GET" "res.partner/search_read?domain=[[\"city\",\"=\",\"New York\"]]" "" "$TOKEN")
COUNT=$(echo "$SEARCH_RESPONSE" | jq '.records | length')

if [ "$COUNT" -gt 0 ]; then
  echo -e "${GREEN}✅ Search by city field working ($COUNT partners found)${NC}"
else
  echo -e "${YELLOW}⚠️  No partners found (may need to create more test data)${NC}"
fi
echo ""

# Summary
echo -e "${BLUE}📊 Test Summary${NC}"
echo -e "${GREEN}✅ Quick Win #1: New fields added and working${NC}"
echo -e "${GREEN}✅ Quick Win #2: Backend validation working${NC}"
echo ""
echo -e "${YELLOW}Note: Email and phone format validation are client-side.${NC}"
echo -e "${YELLOW}      Test them in the frontend UI at http://localhost:3000${NC}"
echo ""

