# 🧪 Quick Wins #1 and #2 - Testing Guide

**Status:** ✅ Migration Applied | ✅ Backend Restarted

---

## ✅ Database Verification

The migration has been successfully applied. New fields are available in:

### res_partner table:
- ✅ `address` (VARCHAR 255)
- ✅ `city` (VARCHAR 100)
- ✅ `country` (VARCHAR 100)
- ✅ `website` (VARCHAR 255)
- ✅ Indexes: `idx_res_partner_city`, `idx_res_partner_country`

### res_company table:
- ✅ `logo` (VARCHAR 255)
- ✅ `tax_id` (VARCHAR 50)
- ✅ `registration_number` (VARCHAR 50)
- ✅ Index: `idx_res_company_tax_id`

---

## 🧪 Manual Testing Steps

### Prerequisites
1. Backend running on `http://localhost:8080`
2. Frontend running on `http://localhost:3000` (if testing UI)
3. Wait 15 minutes if rate limited (auth endpoints: 5 requests per 15 minutes)

---

## Test 1: Partner with New Fields

### Via API (using curl):

```bash
# 1. Get auth token
TOKEN=$(curl -s -X POST http://localhost:8080/auth/login \
  -H "Content-Type: application/json" \
  -d '{"login":"admin","password":"admin"}' | jq -r '.token')

# 2. Create partner with new fields
curl -X POST "http://localhost:8080/api/v1/res.partner" \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $TOKEN" \
  -d '{
    "name": "Test Partner",
    "email": "test@example.com",
    "phone": "+1-555-123-4567",
    "address": "123 Main Street",
    "city": "New York",
    "country": "USA",
    "website": "https://testpartner.com",
    "is_company": false,
    "active": true
  }'

# 3. Verify the partner was created with all fields
# (Use the ID from step 2)
curl -X GET "http://localhost:8080/api/v1/res.partner/{ID}" \
  -H "Authorization: Bearer $TOKEN"
```

### Via Frontend UI:

1. Navigate to `http://localhost:3000/partners/new`
2. Fill in the form:
   - **Name**: Test Partner (required - see asterisk *)
   - **Email**: test@example.com
   - **Phone**: +1-555-123-4567
   - **Address**: 123 Main Street
   - **City**: New York
   - **Country**: USA
   - **Website**: https://testpartner.com
3. Click "Create"
4. Verify partner appears in list with all fields

---

## Test 2: Company with New Fields

### Via API:

```bash
# Create company with new fields
curl -X POST "http://localhost:8080/api/v1/res.company" \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $TOKEN" \
  -d '{
    "name": "Test Company Inc",
    "email": "info@testcompany.com",
    "phone": "+1-555-987-6543",
    "website": "https://testcompany.com",
    "logo": "https://testcompany.com/logo.png",
    "tax_id": "TAX-123456789",
    "registration_number": "REG-987654321",
    "active": true
  }'
```

### Via Frontend UI:

1. Navigate to `http://localhost:3000/companies/new`
2. Fill in the form:
   - **Company Name**: Test Company Inc (required - see asterisk *)
   - **Email**: info@testcompany.com
   - **Phone**: +1-555-987-6543
   - **Website**: https://testcompany.com
   - **Logo URL**: https://testcompany.com/logo.png
   - **Tax ID**: TAX-123456789
   - **Registration Number**: REG-987654321
3. Click "Create"
4. Verify company appears in list

---

## Test 3: Email Format Validation

### Via Frontend UI:

1. Navigate to `http://localhost:3000/partners/new`
2. Fill in the form with:
   - **Name**: Test Partner
   - **Email**: `not-an-email` (invalid format)
   - **Phone**: +1-555-123-4567
3. Click "Create"
4. **Expected**: Error message "Please enter a valid email address" should appear
5. Fix email to `valid@example.com`
6. **Expected**: Error should clear and form should submit

---

## Test 4: Phone Format Validation

### Via Frontend UI:

1. Navigate to `http://localhost:3000/partners/new`
2. Fill in the form with:
   - **Name**: Test Partner
   - **Email**: test@example.com
   - **Phone**: `abc123` (invalid format)
3. Click "Create"
4. **Expected**: Error message "Please enter a valid phone number" should appear
5. Fix phone to `+1-555-123-4567`
6. **Expected**: Error should clear and form should submit

---

## Test 5: Required Field Indicators

### Via Frontend UI:

1. Navigate to `http://localhost:3000/partners/new`
2. **Expected**: 
   - "Name" field should have an asterisk (*) indicating it's required
   - Other fields should not have asterisks
3. Try to submit without filling "Name"
4. **Expected**: Error message "Name is required" should appear

---

## Test 6: Search with New Fields

### Via API:

```bash
# Search partners by city
curl -X GET "http://localhost:8080/api/v1/res.partner/search_read?domain=[[\"city\",\"=\",\"New York\"]]" \
  -H "Authorization: Bearer $TOKEN"

# Search companies by tax_id
curl -X GET "http://localhost:8080/api/v1/res.company/search_read?domain=[[\"tax_id\",\"=\",\"TAX-123456789\"]]" \
  -H "Authorization: Bearer $TOKEN"
```

---

## ✅ Expected Results

### Quick Win #1: New Fields
- ✅ Partners can be created with address, city, country, website
- ✅ Companies can be created with logo, tax_id, registration_number
- ✅ All fields are stored in database
- ✅ All fields are returned in API responses
- ✅ All fields are displayed in frontend forms

### Quick Win #2: Form Validation
- ✅ Email format validation (regex: `/^[^\s@]+@[^\s@]+\.[^\s@]+$/`)
- ✅ Phone format validation (regex: `/^[\d\s\-\+\(\)]+$/`, min 7 digits)
- ✅ Required field indicators (asterisks on labels)
- ✅ Field-specific error messages
- ✅ Errors clear when user starts typing

---

## 🐛 Troubleshooting

### Rate Limiting
If you see "rate limit exceeded" errors:
- Wait 15 minutes for auth endpoint rate limit to reset
- Auth endpoints: 5 requests per 15 minutes
- API endpoints: 100 requests per minute

### Backend Not Running
```bash
cd /Users/buv/godo/backend
go run ./cmd/server
```

### Frontend Not Running
```bash
cd /Users/buv/godo/frontend
npm run dev
```

### Database Connection Issues
```bash
# Check if PostgreSQL is running
psql -h localhost -U odoo -d odoo -c "SELECT 1;"
```

---

## 📊 Test Checklist

- [ ] Partner created with address, city, country, website
- [ ] Company created with logo, tax_id, registration_number
- [ ] Email validation rejects invalid emails
- [ ] Phone validation rejects invalid phones
- [ ] Required field indicators visible (asterisks)
- [ ] Required field validation works
- [ ] Search by new fields works
- [ ] All fields display correctly in list views

---

**Note:** Rate limiting is active on auth endpoints. If testing via API, wait 15 minutes between test runs or use a single token for multiple requests.

