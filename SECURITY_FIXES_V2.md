# Security Fixes V2 - Critical Authentication & Authorization Issues

## Issues Identified

1. **OptionalAuthMiddleware Defaulting to Admin (CRITICAL)**
   - The `OptionalAuthMiddleware` was setting `uid = 1` (admin) for ALL unauthenticated requests
   - This meant any request without a token would get full admin access
   - **FIXED**: Now sets `uid = 0` for unauthenticated/invalid requests

2. **Group Name Mismatch**
   - `bootstrap_security.go` creates "Test User Group"
   - `test_security.go` was creating "Test Group"
   - This mismatch caused access rights to not be applied correctly
   - **FIXED**: Standardized on "Test User Group" name

3. **Security Middleware Not Handling Invalid User IDs**
   - Security middleware wasn't properly handling `uid = 0` (invalid/unauthenticated)
   - **FIXED**: Added explicit check for `userID > 0` in security middleware

4. **Access Checker Not Validating User ID**
   - `CheckAccess` wasn't checking for invalid user IDs
   - **FIXED**: Added `userID <= 0` check to deny access

## Changes Made

### 1. `backend/internal/api/middleware/auth.go`
- Changed `OptionalAuthMiddleware` to set `uid = 0` for unauthenticated/invalid requests
- Only valid JWT tokens with correct user IDs are accepted
- Invalid tokens or missing auth headers result in `uid = 0` (no access)

### 2. `backend/internal/api/middleware/security.go`
- Added explicit check for `userID > 0` before setting security context
- Invalid user IDs (0 or negative) are rejected

### 3. `backend/internal/security/service.go`
- Added `userID <= 0` check in `CheckAccess` to deny access for invalid users

### 4. `backend/internal/models/test_security.go`
- Standardized group name to "Test User Group" (matching `bootstrap_security.go`)
- Added compatibility check for both "Test Group" and "Test User Group" names

### 5. `backend/internal/models/debug_security.go`
- Updated to check both group names for compatibility
- Added group name to debug output

## Testing Steps

1. **Restart Backend Server**
   ```bash
   cd backend && go run ./cmd/server
   ```

2. **Check Debug Output**
   - Look for "Test security setup complete" message
   - Check debug output for test user ID (should NOT be 1)
   - Verify test user is assigned to "Test User Group"
   - Verify access rights are set for "Test User Group"

3. **Test Authentication**
   - Login as `test/test` - should get JWT token with correct user ID
   - Login as `admin/admin` - should get JWT token with user ID 1

4. **Test Access Control**
   - Login as `test/test` and try to:
     - View partners: ✅ Should work (read access)
     - Create partner: ❌ Should fail (no create access)
     - View users: ❌ Should fail (no access)
     - View access rights: ❌ Should fail (no access)
   - Login as `admin/admin` and try to:
     - All operations: ✅ Should work (full access)

5. **Test Model Dropdown**
   - Login as `admin/admin`
   - Navigate to Access Rights page
   - Click "Create Access Right"
   - Model dropdown should be populated with all registered models

## Expected Behavior

### Test User (test/test)
- **User ID**: NOT 1 (no superuser bypass)
- **Group**: "Test User Group"
- **Permissions**:
  - `res.partner`: Read only
  - `res.company`: Read + Write
  - `res.users`: No access
  - `ir.model.access`: No access
  - `ir.rule`: No access
  - All other models: No access (default deny)

### Admin User (admin/admin)
- **User ID**: 1 (superuser)
- **Group**: "Administration / Access Rights"
- **Permissions**: Full access to all models

## Next Steps

If issues persist:
1. Check backend logs for authentication errors
2. Verify database state:
   ```sql
   SELECT id, login FROM res_users WHERE login IN ('admin', 'test');
   SELECT g.name, u.login FROM res_groups g
   JOIN res_groups_users_rel rgu ON g.id = rgu.gid
   JOIN res_users u ON rgu.uid = u.id
   WHERE u.login IN ('admin', 'test');
   SELECT im.model, ima.perm_read, ima.perm_write, g.name
   FROM ir_model_access ima
   JOIN ir_model im ON ima.model_id = im.id
   JOIN res_groups g ON ima.group_id = g.id
   WHERE g.name = 'Test User Group';
   ```
3. Check frontend console for JWT token payload (should contain correct user ID)

